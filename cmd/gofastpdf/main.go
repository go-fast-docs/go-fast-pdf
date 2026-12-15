// Command gofastpdf extracts the text and structure of PDF files, and
// of XPS and OpenXPS documents.
//
//	gofastpdf [flags] <file or directory>...
//
// Each input is written to standard output, or to the file given with
// -o, in the format asked for: the shared document model of the go-fast
// libraries as JSON, or its text as Markdown or plain text. A directory
// stands for the files named .pdf, .xps and .oxps in it and below it. What
// goes wrong is
// reported on standard error, and the exit status is 1 if any input
// could not be read and 2 if the command line is wrong. Files attached
// to a document are listed only: the command gofast of
// github.com/go-fast-docs/go-fast reads documents with files of other formats
// in them, such as a Factur-X invoice's XML.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

// pageRange reads the value of -pages: "3", "2-5", "4-" or "-7".
func pageRange(v string) (gofastcore.PartRange, error) {
	bad := fmt.Errorf("%q is not a range of pages; write 3, 2-5, 4- or -7", v)
	number := func(s string) (int, error) {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return 0, bad
		}
		return n, nil
	}
	first, last, dash := strings.Cut(v, "-")
	var r gofastcore.PartRange
	var err error
	switch {
	case !dash:
		if r.First, err = number(first); err != nil {
			return r, err
		}
		r.Last = r.First
	case first == "" && last == "":
		return r, bad
	default:
		if first != "" {
			if r.First, err = number(first); err != nil {
				return r, err
			}
		}
		if last != "" {
			if r.Last, err = number(last); err != nil {
				return r, err
			}
		}
		if r.Last != 0 && r.First > r.Last {
			return r, bad
		}
	}
	return r, nil
}

// version is what -version prints: the version of the module the
// command was built from.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// run is the command: its arguments, where it writes, and its exit
// status.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gofastpdf", flag.ContinueOnError)
	flags.SetOutput(stderr)
	format := flags.String("format", "json", "what to write: json, markdown or text")
	output := flags.String("o", "", "write to this `file` and not to standard output")
	password := flags.String("password", "", "the password of an encrypted file")
	keys := gofastcore.AddKeyFlag(flags)
	pages := flags.String("pages", "", "the pages to read: 3, 2-5, 4- or -7 (default: all)")
	images := flags.String("images", "meta", "images: meta (a block for each, with where it is and how large), data (their bytes too) or none")
	workers := flags.Int("workers", 0, "pages read at a time (default: one per processor)")
	offPage := flags.Bool("exclude-off-page", false, "leave out the text that is wholly outside the visible box of its page")
	spans := flags.Bool("spans", false, "report bold, italic and the like, and links, as spans; with them the names of destinations are anchors")
	// The flags for the renderers, which every go-fast command has.
	renderFlags := gofastcore.AddRenderFlags(flags)
	flags.Lookup("stored").Usage += "; a PDF file has macro, custom_property, custom_xml, form_field and after_end"
	maxBytes := flags.Int64("max-decoded-bytes", 0, "decompressed bytes read from a file and the files embedded in it (0: the default, 1 GiB; -1: no limit)")
	maxText := flags.Int64("max-text-bytes", 0, "bytes of text a document and the files embedded in it may hold (0: the default, 256 MiB and 8 times the size of the file; -1: no limit)")
	timeout := flags.Duration("timeout", defaultTimeout, timeoutHelp)
	quiet := flags.Bool("quiet", false, "say nothing about files that were read; failures are still reported")
	showVersion := flags.Bool("version", false, "print the version and exit")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: gofastpdf [flags] <file or directory>...")
		fmt.Fprintln(stderr, "Extracts PDF files, and XPS and OpenXPS documents, into JSON (the go-fast document model), Markdown or text.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "gofastpdf", version())
		return 0
	}
	usage := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "gofastpdf: "+format+"\n", a...)
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}

	opts := &gofastcore.Options{Workers: *workers, Password: *password, Keys: keys.Keys(), Spans: *spans}
	opts.Limits.MaxDecodedBytes, opts.Limits.MaxTextBytes = *maxBytes, *maxText
	render := &gofastcore.RenderOptions{}
	renderFlags.Apply(render)
	switch *format {
	case "json", "markdown", "text":
	default:
		return usage("-format %q: write json, markdown or text", *format)
	}
	switch *images {
	case "none":
		opts.Images = gofastcore.ImagesNone
	case "meta":
		opts.Images = gofastcore.ImagesMeta
	case "data":
		opts.Images = gofastcore.ImagesData
	default:
		return usage("-images %q: write none, meta or data", *images)
	}
	if *pages != "" {
		r, err := pageRange(*pages)
		if err != nil {
			return usage("-pages: %v", err)
		}
		opts.Parts = r
	}
	if *timeout < 0 {
		return usage("-timeout %v: 0 for no limit, or more", *timeout)
	}
	if *workers < 0 {
		return usage("-workers %d: not a number of workers", *workers)
	}

	// The inputs: files as given, and of directories the files named as
	// those of the formats that are read.
	var inputs []string
	status := 0
	failed := func(path string, err error) {
		fmt.Fprintf(stderr, "gofastpdf: %s: %v\n", path, err)
		status = 1
	}
	for _, arg := range flags.Args() {
		info, err := os.Stat(arg)
		switch {
		case err != nil:
			failed(arg, err)
		case info.IsDir():
			var found []string
			err := filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					failed(path, err)
					return nil
				}
				if !d.IsDir() && readable(filepath.Ext(path)) {
					found = append(found, path)
				}
				return nil
			})
			if err != nil {
				failed(arg, err)
			}
			sort.Strings(found)
			inputs = append(inputs, found...)
		default:
			inputs = append(inputs, arg)
		}
	}

	out := stdout
	if *output != "" {
		file, err := os.Create(*output)
		if err != nil {
			fmt.Fprintf(stderr, "gofastpdf: %v\n", err)
			return 1
		}
		defer func() {
			if err := file.Close(); err != nil {
				failed(*output, err)
			}
		}()
		out = file
	}
	several := len(inputs) > 1 || len(flags.Args()) > 1
	extractor := &gofastpdf.Extractor{NoOffPageText: *offPage}
	// JSON: indented for one input, one line per document for several.
	var jsonOpts *gofastcore.JSONOptions
	if !several {
		jsonOpts = &gofastcore.JSONOptions{Indent: "  "}
	}
	var buf []byte // see jsonBufferLimit

	for _, path := range inputs {
		if ctx.Err() != nil {
			failed(path, ctx.Err())
			break
		}
		fctx, timed := startFile(ctx, *timeout)
		doc, err := extractor.ExtractFile(fctx, path, opts)
		err = timed(err)
		if err != nil {
			failed(path, err)
			continue
		}
		if note := doc.Remarks(); note != "" && !*quiet {
			fmt.Fprintf(stderr, "%s: %s\n", path, note)
		}
		// With -children=separate, each attached file is a document of
		// its own after its PDF, traced to where it stands.
		docs := []*gofastcore.Document{doc}
		if renderFlags.Separate() {
			docs = doc.Separate()
		}
		for i, d := range docs {
			if err != nil {
				break
			}
			switch *format {
			case "json":
				o := jsonOpts
				if len(docs) > 1 {
					o = nil // one line per document
				}
				buf, err = d.AppendJSON(buf[:0], o)
				if err == nil {
					buf = append(buf, '\n')
					_, err = out.Write(buf)
				}
				if cap(buf) > jsonBufferLimit {
					buf = nil
				}
			case "markdown":
				if several && i == 0 {
					fmt.Fprintf(out, "<!-- %s -->\n\n", path)
				}
				if i > 0 {
					fmt.Fprintln(out)
				}
				err = d.WriteMarkdown(out, render)
			case "text":
				if several && i == 0 {
					fmt.Fprintf(out, "==> %s <==\n", path)
				}
				if i > 0 {
					fmt.Fprintln(out)
				}
				err = d.WriteText(out, render)
			}
		}
		if err != nil {
			failed(path, err)
		}
	}
	return status
}

// jsonBufferLimit is the largest JSON buffer kept from one document to
// the next. Each goroutine that writes JSON appends a document's JSON to a
// buffer of its own, reused for every document it writes; a buffer larger
// than this after a document is dropped, so that one huge document does
// not hold its memory for the rest of the run.
const jsonBufferLimit = 64 << 20 // 64 MiB

// readable reports whether ext is the extension of a format the command
// reads. A file given by its name is read whatever it is called: what a
// file is, is said by its content.
func readable(ext string) bool {
	return strings.EqualFold(ext, ".pdf") || strings.EqualFold(ext, ".xps") || strings.EqualFold(ext, ".oxps")
}
