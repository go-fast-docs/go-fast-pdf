// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

const fixtures = "../../testdata/fixtures"

// command runs the command and returns what it wrote and its status.
func command(t *testing.T, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var out, errs bytes.Buffer
	status = run(context.Background(), args, &out, &errs)
	return out.String(), errs.String(), status
}

// document decodes one JSON document and checks it against the
// contract of the shared model.
func document(t *testing.T, data string) *gofastcore.Document {
	t.Helper()
	var doc gofastcore.Document
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatalf("the output is not a document: %v\n%.200s", err, data)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("the document breaks the contract: %v", err)
	}
	return &doc
}

// write puts a synthetic document into a temporary file.
func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestEveryFixture: every file of the fixture corpus gives a document
// that keeps the contract, or a message and status 1 when it needs a
// password; nothing but the document goes to standard output.
func TestEveryFixture(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join(fixtures, "*.pdf"))
	if len(paths) < 30 {
		t.Fatalf("%d fixtures found", len(paths))
	}
	read, locked := 0, 0
	for _, path := range paths {
		stdout, stderr, status := command(t, path)
		switch status {
		case 0:
			doc := document(t, stdout)
			if doc.Source.Name != filepath.Base(path) || len(doc.Parts) == 0 {
				t.Errorf("%s: source %+v, %d parts", path, doc.Source, len(doc.Parts))
			}
			if !strings.HasPrefix(stdout, "{\n  \"") {
				t.Errorf("%s: one document is not indented: %.40q", path, stdout)
			}
			read++
		case 1:
			if stdout != "" || !strings.Contains(stderr, filepath.Base(path)) || !strings.Contains(stderr, "password") {
				t.Errorf("%s: status 1 with output %.60q and message %q", path, stdout, stderr)
			}
			locked++
		default:
			t.Errorf("%s: status %d: %s", path, status, stderr)
		}
	}
	if read < 30 || locked == 0 {
		t.Errorf("%d fixtures read and %d that need a password", read, locked)
	}
}

func TestFormats(t *testing.T) {
	english := filepath.Join(fixtures, "english.pdf")
	text, _, status := command(t, "-format", "text", english)
	if status != 0 || !strings.HasPrefix(text, "Extracting text from documents\n") {
		t.Errorf("text: status %d, %.80q", status, text)
	}
	md, _, status := command(t, "--format=markdown", english)
	if status != 0 || !strings.Contains(md, "Extracting text from documents") || strings.HasPrefix(md, "{") {
		t.Errorf("markdown: status %d, %.80q", status, md)
	}
	// The double dash and the single one are the same flag.
	if again, _, _ := command(t, "--format", "text", english); again != text {
		t.Error("--format and -format differ")
	}
}

func TestSeveralInputs(t *testing.T) {
	english, multi := filepath.Join(fixtures, "english.pdf"), filepath.Join(fixtures, "multilingual.pdf")
	missing := filepath.Join(fixtures, "no-such-file.pdf")

	// One document per line, in the order given; a file that fails is
	// reported, the others are written, and the status says so.
	stdout, stderr, status := command(t, english, missing, multi)
	lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
	if status != 1 || len(lines) != 2 || !strings.Contains(stderr, "no-such-file.pdf") {
		t.Fatalf("status %d, %d lines, stderr %q", status, len(lines), stderr)
	}
	for i, want := range []string{"english.pdf", "multilingual.pdf"} {
		if doc := document(t, lines[i]); doc.Source.Name != want {
			t.Errorf("line %d is %q, want %q", i, doc.Source.Name, want)
		}
	}

	// A directory stands for the PDF files in it and below it, in order.
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	for _, name := range []string{"b.pdf", "a.PDF", "sub/c.pdf", "notes.txt"} {
		os.WriteFile(filepath.Join(dir, name), pdftest.OnePage(pdftest.TextPage("page of "+name)), 0o644)
	}
	stdout, stderr, status = command(t, dir)
	lines = strings.Split(strings.TrimRight(stdout, "\n"), "\n")
	if status != 0 || len(lines) != 3 || stderr != "" {
		t.Fatalf("a directory: status %d, %d lines, stderr %q", status, len(lines), stderr)
	}
	for i, want := range []string{"a.PDF", "b.pdf", "c.pdf"} {
		if doc := document(t, lines[i]); doc.Source.Name != want {
			t.Errorf("line %d is %q, want %q", i, doc.Source.Name, want)
		}
	}

	// Text and Markdown of several inputs say which file each is.
	text, _, _ := command(t, "-format", "text", english, multi)
	if !strings.HasPrefix(text, "==> "+english+" <==\n") || !strings.Contains(text, "\n==> "+multi+" <==\n") {
		t.Errorf("text of two files: %.80q", text)
	}
	md, _, _ := command(t, "-format", "markdown", english, multi)
	if !strings.HasPrefix(md, "<!-- "+english+" -->\n") || !strings.Contains(md, "<!-- "+multi+" -->") {
		t.Errorf("markdown of two files: %.80q", md)
	}
}

func TestPasswordAndPages(t *testing.T) {
	locked := filepath.Join(fixtures, "enc-aes-256-userpw.pdf")
	if _, stderr, status := command(t, locked); status != 1 || !strings.Contains(stderr, "password") {
		t.Errorf("without the password: status %d, %q", status, stderr)
	}
	if _, stderr, status := command(t, "-password", "wrong", locked); status != 1 || !strings.Contains(stderr, "password") {
		t.Errorf("with a wrong password: status %d, %q", status, stderr)
	}
	stdout, stderr, status := command(t, "--password", "user", locked)
	if status != 0 {
		t.Fatalf("with the password: status %d, %q", status, stderr)
	}
	if doc := document(t, stdout); !doc.Metadata.Encrypted || len(doc.Parts) == 0 {
		t.Errorf("encrypted %v, %d parts", doc.Metadata.Encrypted, len(doc.Parts))
	}

	five := write(t, "five.pdf", pdftest.Doc(pdftest.DocOptions{},
		pdftest.PageSpec{Content: pdftest.TextPage("one")}, pdftest.PageSpec{Content: pdftest.TextPage("two")},
		pdftest.PageSpec{Content: pdftest.TextPage("three")}, pdftest.PageSpec{Content: pdftest.TextPage("four")},
		pdftest.PageSpec{Content: pdftest.TextPage("five")}).Bytes())
	for pages, want := range map[string]string{"3": "three", "2-4": "two three four", "4-": "four five", "-2": "one two", "1-9": "one two three four five"} {
		text, stderr, status := command(t, "-format", "text", "-pages", pages, five)
		if got := strings.Join(strings.Fields(text), " "); status != 0 || got != want {
			t.Errorf("-pages %s: status %d, %q, want %q (%s)", pages, status, got, want, stderr)
		}
	}
	// The numbers of the parts are those of the pages in the file.
	stdout, _, _ = command(t, "-pages", "4-", five)
	if doc := document(t, stdout); len(doc.Parts) != 2 || doc.Parts[0].Number != 4 {
		t.Errorf("-pages 4-: %d parts, the first is page %d", len(doc.Parts), doc.Parts[0].Number)
	}
	if _, stderr, status := command(t, "-pages", "7-", five); status != 1 || !strings.Contains(stderr, "five.pdf") {
		t.Errorf("pages the file does not have: status %d, %q", status, stderr)
	}
}

// hiddenPage has a visible line, a line in render mode 3 and white
// text on a white box over a dark page, which only the deep checks
// find.
const hiddenPage = "BT /F1 12 Tf 72 720 Td (in plain sight) Tj ET\n" +
	"BT /F1 12 Tf 3 Tr 72 600 Td (not painted) Tj ET\n" +
	"0.1 g 0 300 612 200 re f 1 g 60 390 300 30 re f BT /F1 12 Tf 0 Tr 72 400 Td (white on white) Tj ET\n"

func TestDisplay(t *testing.T) {
	path := write(t, "display.pdf", pdftest.OnePage(hiddenPage))
	reasons := func(args ...string) map[string]string {
		t.Helper()
		stdout, stderr, status := command(t, append(args, path)...)
		if status != 0 {
			t.Fatalf("%v: status %d, %s", args, status, stderr)
		}
		got := map[string]string{}
		for _, b := range document(t, stdout).Parts[0].Blocks {
			got[b.Text] = b.Display.String()
		}
		return got
	}
	// JSON has everything, with what the file declares: text drawn with
	// no ink is no_ink; white text on a white box is text like any other.
	if got := reasons(); got["in plain sight"] != "" || got["not painted"] != "no_ink" || got["white on white"] != "" {
		t.Errorf("by default: %v", got)
	}
	// -exclude-display changes nothing in JSON.
	if got := reasons("-exclude-display"); len(got) != 3 {
		t.Errorf("JSON with -exclude-display: %v", got)
	}
	if _, stderr, _ := command(t, "-quiet", path); stderr != "" {
		t.Errorf("with -quiet: %q", stderr)
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{}, "in plain sight not painted white on white"},
		{[]string{"-exclude-display"}, "in plain sight white on white"},
		{[]string{"--exclude-display=no_ink"}, "in plain sight white on white"},
		{[]string{"-exclude-display=hidden"}, "in plain sight not painted white on white"},
		{[]string{"-exclude-display=hidden+no_ink"}, "in plain sight white on white"},
		{[]string{"-exclude-display=no_ink,hidden"}, "in plain sight white on white"},
		{[]string{"-exclude-display=all"}, "in plain sight white on white"},
		{[]string{"-exclude-display=true"}, "in plain sight white on white"},
		// Empty or false: nothing is left out, as in every go-fast command.
		{[]string{"-exclude-display="}, "in plain sight not painted white on white"},
		{[]string{"-exclude-display=false"}, "in plain sight not painted white on white"},
	} {
		for _, format := range []string{"text", "markdown"} {
			out, stderr, status := command(t, append(append([]string{"-quiet", "-format", format}, c.args...), path)...)
			if got := strings.Join(strings.Fields(out), " "); status != 0 || got != c.want {
				t.Errorf("%s %v: status %d, %q, want %q (%s)", format, c.args, status, got, c.want, stderr)
			}
		}
	}
	// A reason that is not one, as the old ones are not; the error names
	// the reasons.
	for _, old := range []string{"-exclude-display=low_contrast", "-exclude-display=unknown", "-deep-hidden", "-exclude-hidden"} {
		_, stderr, status := command(t, old, path)
		if status != 2 {
			t.Errorf("%s: status %d", old, status)
		}
		if strings.HasPrefix(old, "-exclude-display") && !strings.Contains(stderr, "the reasons are hidden, no_ink\n") {
			t.Errorf("%s: %q", old, stderr)
		}
	}
}

// TestRenderFlags checks the flags for the renderers that every go-fast
// command has (go-fast-core's documentation, "Commands").
func TestRenderFlags(t *testing.T) {
	var pages []pdftest.PageSpec
	for n := 1; n <= 4; n++ {
		spec := pdftest.PageSpec{Content: fmt.Sprintf("BT /F1 9 Tf 72 760 Td (Annual Report of the Society) Tj ET "+
			"BT /F1 12 Tf 72 600 Td (The body of page %d says something of its own.) Tj ET", n)}
		if n == 1 {
			spec.Extra = "/AA << /O << /S /JavaScript /JS (console.println\\('page'\\)) >> >>"
		}
		pages = append(pages, spec)
	}
	b := pdftest.New()
	file := b.Add("<< /Type /Filespec /F (notes.txt) /EF << /F " + strconv.Itoa(b.AddStream("/Type /EmbeddedFile", []byte("a note"))) + " 0 R >> >>")
	// A document variable: stored data of another kind than the scripts.
	b.Trailer = fmt.Sprintf("/Info %d 0 R", b.Add("<< /Company (A Company) >>"))
	b = pdftest.Doc(pdftest.DocOptions{Base: b}, pages...)
	b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /Names << /EmbeddedFiles << /Names [(notes.txt) %d 0 R] >> "+
		"/JavaScript << /Names [(init) << /S /JavaScript /JS (this.print\\(\\);) >>] >> >> >>", b.Root+1, file))
	path := write(t, "render.pdf", b.Bytes())

	for _, c := range []struct {
		args      []string
		has, hasn []string
	}{
		{nil, []string{"page 4 says", "[child 1: notes.txt]"}, []string{"Annual Report", "console", "this.print", "Company", "[page 1]"}},
		{[]string{"-furniture"}, []string{"Annual Report", "page 4 says"}, nil},
		// A page's script in its place on the page, and the stored part.
		{[]string{"-stored"}, []string{"console.println", "this.print", "Company: A Company"}, nil},
		{[]string{"-stored=all"}, []string{"console.println", "this.print", "Company: A Company"}, nil},
		{[]string{"-stored=true"}, []string{"console.println", "this.print", "Company: A Company"}, nil},
		{[]string{"-stored="}, []string{"page 4 says"}, []string{"console", "this.print", "Company"}},
		{[]string{"-stored=false"}, []string{"page 4 says"}, []string{"console", "this.print", "Company"}},
		// The kinds named, wherever they are.
		{[]string{"-stored=macro"}, []string{"console.println", "this.print", "page 4 says"}, []string{"Company"}},
		{[]string{"--stored=custom_property"}, []string{"Company: A Company"}, []string{"console", "this.print"}},
		{[]string{"-stored=macro+custom_property"}, []string{"console.println", "this.print", "Company: A Company"}, nil},
		// A kind named twice is the same as once.
		{[]string{"-stored=custom_property,macro,macro"}, []string{"console.println", "this.print", "Company: A Company"}, nil},
		{[]string{"-stored=form_field"}, []string{"page 4 says"}, []string{"console", "this.print", "Company"}},
		{[]string{"-part-markers"}, []string{"[page 1]", "[page 4]"}, nil},
		{[]string{"-children=false"}, []string{"page 4 says"}, []string{"[child"}},
	} {
		out, stderr, status := command(t, append(append([]string{"-quiet", "-format", "text"}, c.args...), path)...)
		if status != 0 {
			t.Fatalf("%v: status %d, %s", c.args, status, stderr)
		}
		for _, s := range c.has {
			if !strings.Contains(out, s) {
				t.Errorf("%v: no %q in %q", c.args, s, out)
			}
		}
		for _, s := range c.hasn {
			if strings.Contains(out, s) {
				t.Errorf("%v: %q in %q", c.args, s, out)
			}
		}
	}
	if out, _, _ := command(t, "-quiet", "-stored", "-format", "text", path); strings.Index(out, "console") > strings.Index(out, "page 2 says") {
		t.Errorf("the script of page 1 is not on page 1: %q", out)
	}
	if out, _, _ := command(t, "-quiet", "-part-markers", "-format", "markdown", path); !strings.Contains(out, "<!-- page 1 -->") {
		t.Errorf("markdown with -part-markers: %q", out)
	}
	if out, _, _ := command(t, "-quiet", "-stored=macro", "-format", "markdown", path); !strings.Contains(out, "console.println") || strings.Contains(out, "Company") {
		t.Errorf("markdown with -stored=macro: %q", out)
	}
	// JSON has everything, whatever is asked for.
	if out, _, _ := command(t, "-quiet", "-stored=", path); !strings.Contains(out, "console.println") || !strings.Contains(out, "A Company") {
		t.Errorf("JSON with -stored=: %q", out)
	}
	for _, bad := range []string{"-stored=macros", "-stored=macro,unknown", "-stored=,", "-stored=+"} {
		_, stderr, status := command(t, bad, path)
		if status != 2 || !strings.Contains(stderr, "the kinds are "+strings.Join(gofastcore.StoredKindNames(), ", ")+"\n") {
			t.Errorf("%s: status %d, %q", bad, status, stderr)
		}
	}
}

func TestImagesAndWorkers(t *testing.T) {
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "q 100 0 0 100 72 500 cm /Im Do Q BT /F1 12 Tf 72 720 Td (a picture) Tj ET",
		Resources: "/Font << /F1 4 0 R >> /XObject << /Im 1 0 R >>",
	})
	path := write(t, "image.pdf", b.Bytes())
	images := func(mode string) (blocks, withData int) {
		stdout, stderr, status := command(t, "-images", mode, "-workers", "3", path)
		if status != 0 {
			t.Fatalf("-images %s: status %d, %s", mode, status, stderr)
		}
		for _, b := range document(t, stdout).Parts[0].Blocks {
			if b.Kind == gofastcore.KindImage {
				blocks++
				if len(b.Image.Data) > 0 {
					withData++
				}
			}
		}
		return blocks, withData
	}
	for mode, want := range map[string][2]int{"none": {0, 0}, "meta": {1, 0}, "data": {1, 1}} {
		if blocks, data := images(mode); blocks != want[0] || data != want[1] {
			t.Errorf("-images %s: %d image blocks, %d with data", mode, blocks, data)
		}
	}
	// Without the flag the images are listed: a picture is content.
	stdout, _, status := command(t, path)
	listed := 0
	for _, b := range document(t, stdout).Parts[0].Blocks {
		if b.Kind == gofastcore.KindImage {
			listed++
		}
	}
	if status != 0 || listed != 1 {
		t.Errorf("without -images: status %d, %d image blocks", status, listed)
	}
}

// -exclude-off-page leaves out the text outside the page, which is in
// the document without it.
func TestExcludeOffPage(t *testing.T) {
	b := pdftest.New()
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "BT /F1 12 Tf 72 720 Td (on the page) Tj ET BT /F1 12 Tf 72 -200 Td (below the page) Tj ET",
		Resources: "/Font << /F1 4 0 R >>",
	})
	path := write(t, "offpage.pdf", b.Bytes())
	for _, off := range []bool{false, true} {
		args := []string{"-format", "text", path}
		if off {
			args = append([]string{"-exclude-off-page"}, args...)
		}
		stdout, stderr, status := command(t, args...)
		if status != 0 {
			t.Fatalf("status %d, %s", status, stderr)
		}
		if !strings.Contains(stdout, "on the page") || strings.Contains(stdout, "below the page") != !off {
			t.Errorf("-exclude-off-page %v:\n%s", off, stdout)
		}
	}
}

// -skip-scan-images holds back the data of the pictures on a scanned
// page with at least that many characters under them.
func TestSkipScanImages(t *testing.T) {
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "q 612 0 0 792 0 0 cm /Im Do Q BT /F1 12 Tf 3 Tr 72 720 Td (recognised) Tj ET",
		Resources: "/Font << /F1 4 0 R >> /XObject << /Im 1 0 R >>",
	})
	path := write(t, "scan.pdf", b.Bytes())
	for _, c := range []struct {
		args string
		held bool
	}{{"", false}, {"-skip-scan-images=11", false}, {"-skip-scan-images=10", true}} {
		stdout, stderr, status := command(t, append(strings.Fields(c.args), "-images", "data", path)...)
		if status != 0 {
			t.Fatalf("%q: status %d, %s", c.args, status, stderr)
		}
		if !strings.Contains(stdout, `"part.image_text"`) || !strings.Contains(stdout, `"text_under": "10"`) ||
			strings.Contains(stdout, `"no_data"`) != c.held || strings.Contains(stdout, `"data"`) == c.held {
			t.Errorf("%q:\n%s", c.args, stdout)
		}
		// Said on standard error too: Markdown and text do not show it.
		for _, more := range []string{"", "-quiet"} {
			args := append(strings.Fields(c.args+" "+more), "-images", "data", "-format", "markdown", path)
			want := ""
			if c.held && more == "" {
				want = path + ": pictures on scanned pages whose data is held back (-skip-scan-images 10): 1\n"
			}
			if _, stderr, _ := command(t, args...); stderr != want {
				t.Errorf("%q says %q, want %q", args, stderr, want)
			}
		}
	}
}

func TestOutputFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.json")
	stdout, stderr, status := command(t, "-o", out, filepath.Join(fixtures, "english.pdf"))
	if status != 0 || stdout != "" || stderr != "" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	document(t, string(data))
	if _, stderr, status := command(t, "-o", filepath.Join(t.TempDir(), "no", "such", "dir", "out.json"), filepath.Join(fixtures, "english.pdf")); status != 1 || stderr == "" {
		t.Errorf("an output file that cannot be made: status %d, %q", status, stderr)
	}
}

func TestCommandLine(t *testing.T) {
	english := filepath.Join(fixtures, "english.pdf")
	for _, args := range [][]string{
		{}, {"-format", "xhtml", english}, {"-images", "all", english}, {"-pages", "x", english}, {"-pages", "5-2", english},
		{"-pages", "0", english}, {"-pages", "-", english}, {"-workers", "-1", english}, {"-exclude-hidden=nonsense", english},
		{"-no-such-flag", english},
	} {
		if stdout, stderr, status := command(t, args...); status != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: status %d, stdout %.40q, stderr %.60q", args, status, stdout, stderr)
		}
	}
	if stdout, _, status := command(t, "-version"); status != 0 || !strings.HasPrefix(stdout, "gofastpdf ") {
		t.Errorf("-version: status %d, %q", status, stdout)
	}
	if _, stderr, status := command(t, "-h"); status != 0 || !strings.Contains(stderr, "usage: gofastpdf") {
		t.Errorf("-h: status %d, %.60q", status, stderr)
	}
	// A file that is not a PDF: a message, status 1, nothing written.
	notPDF := write(t, "notes.pdf", []byte("just some text"))
	if stdout, stderr, status := command(t, notPDF); status != 1 || stdout != "" || !strings.Contains(stderr, "notes.pdf") {
		t.Errorf("not a PDF: status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// TestCancelled: a context that has ended stops the command, with
// status 1.
func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errs bytes.Buffer
	if status := run(ctx, []string{filepath.Join(fixtures, "english.pdf")}, &out, &errs); status != 1 || out.Len() != 0 {
		t.Errorf("status %d, output %.40q, %q", status, out.String(), errs.String())
	}
}

func TestSpans(t *testing.T) {
	b := pdftest.New()
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "BT /F1 12 Tf 72 720 Td (a link here) Tj ET",
		Resources: "/Font << /F1 4 0 R >>",
		Extra:     "/Annots [<< /Type /Annot /Subtype /Link /Rect [70 715 200 735] /A << /S /URI /URI (https://example.com/) >> >>]",
	})
	path := write(t, "spans.pdf", b.Bytes())
	for _, spans := range []bool{false, true} {
		args := []string{path}
		if spans {
			args = append([]string{"-spans"}, args...)
		}
		stdout, stderr, status := command(t, args...)
		if status != 0 {
			t.Fatalf("status %d, %s", status, stderr)
		}
		if strings.Contains(stdout, `"href": "https://example.com/"`) != spans {
			t.Errorf("-spans %v:\n%s", spans, stdout)
		}
	}
}

// TestRemarks: the line on standard error names a document's warnings
// of severity error only (go-fast-core's Document.Remarks), as in every
// go-fast command; input.decrypted (info) is in the JSON, not there.
func TestRemarks(t *testing.T) {
	stdout, stderr, status := command(t, filepath.Join(fixtures, "enc-aes-128.pdf"))
	if status != 0 || stderr != "" {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	found := false
	for _, w := range document(t, stdout).Warnings {
		found = found || w.Code == gofastcore.WarnInputDecrypted
	}
	if !found {
		t.Error("no input.decrypted in the JSON")
	}
}

// --max-text-bytes and --max-decoded-bytes set the library's two limits:
// a file that passes one is cut there and says which, 0 is the default and
// -1 no limit.
func TestLimitFlags(t *testing.T) {
	file := filepath.Join(fixtures, "english.pdf")
	whole, _, _ := command(t, file)
	for flag, field := range map[string]string{"--max-text-bytes": "Limits.MaxTextBytes", "--max-decoded-bytes": "Limits.MaxDecodedBytes"} {
		stdout, stderr, status := command(t, flag, "100", file)
		if status != 0 || !strings.Contains(stderr, "limit.exceeded (2); part of the file was cut or left out at a limit: raise "+flag[1:]+" to read more of it") || len(stdout) >= len(whole) {
			t.Errorf("%s 100: status %d, %q, %d bytes of %d", flag, status, stderr, len(stdout), len(whole))
		} else {
			said := false
			for _, w := range document(t, stdout).AllWarnings() {
				said = said || w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, field)
			}
			if !said {
				t.Errorf("%s 100: no warning names %s", flag, field)
			}
		}
		for _, n := range []string{"0", "-1"} {
			if stdout, stderr, status := command(t, flag, n, file); stdout != whole || stderr != "" || status != 0 {
				t.Errorf("%s %s: not the output with the default: status %d, %q", flag, n, status, stderr)
			}
		}
	}
}

// -key opens a file encrypted for a certificate (the public-key security
// handler): with the key that opens it the text is read; without, or
// with a file that holds no key, the command says why.
func TestKeyFlag(t *testing.T) {
	dir := os.Getenv("GOFASTPDF_CACHE")
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			t.Skip("no cache directory")
		}
		dir = filepath.Join(base, "gofastpdf-corpus")
	}
	dir = filepath.Join(dir, ".pubsec")
	file, key := filepath.Join(dir, "AESkeylength128.pdf"), filepath.Join(dir, "PDFBOX-4421.pem")
	if _, err := os.Stat(file); err != nil {
		t.Skipf("no files encrypted for a certificate in %s; run testdata/fetch.sh pubsec", dir)
	}
	stdout, stderr, status := command(t, "-key", key, "-format", "text", file)
	if status != 0 || !strings.Contains(stdout, "Key length: 128") {
		t.Errorf("with its key: status %d, %q, %s", status, stdout, stderr)
	}
	if stdout, stderr, status := command(t, "-format", "text", file); status == 0 || strings.Contains(stdout, "Key length") {
		t.Errorf("without a key: status %d, %q, %s", status, stdout, stderr)
	}
	notKey := filepath.Join(t.TempDir(), "not-a-key.pem")
	os.WriteFile(notKey, []byte("SECRET"), 0o600)
	if _, stderr, status := command(t, "-key", notKey, file); status == 0 || !strings.Contains(stderr, "not-a-key.pem") || strings.Contains(stderr, "SECRET") {
		t.Errorf("a file with no key: status %d, %s", status, stderr)
	}
}

// -children=separate writes each attached file as a document of its own
// after its PDF, with where it stands.
func TestChildrenSeparate(t *testing.T) {
	dir := t.TempDir()
	base := pdftest.New()
	file := base.AddStream("/Type /EmbeddedFile /Subtype /text#2Fplain /Params << /Size 11 >>", []byte("hello world"))
	spec := base.Add(fmt.Sprintf("<< /Type /Filespec /F (notes.txt) /EF << /F %d 0 R >> >>", file))
	data := pdftest.Doc(pdftest.DocOptions{Base: base}, pdftest.PageSpec{Content: pdftest.TextPage("Page."),
		Extra: fmt.Sprintf("/Annots [<< /Type /Annot /Subtype /FileAttachment /Rect [10 10 30 30] /FS %d 0 R >>]", spec)}).Bytes()
	path := filepath.Join(dir, "a.pdf")
	os.WriteFile(path, data, 0o600)
	stdout, stderr, status := command(t, "-children=separate", path)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if status != 0 || len(lines) != 2 {
		t.Fatalf("status %d, %d documents: %s %s", status, len(lines), stdout, stderr)
	}
	child := document(t, lines[1])
	if o := child.Source.Origin; o == nil || o.Path != "1" || o.Parent != "a.pdf" || o.Part != 1 || child.Source.Name != "notes.txt" {
		t.Errorf("child %+v", child.Source)
	}
}
