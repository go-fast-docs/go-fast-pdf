// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// ASCIIHexDecode data written with white space among its digits is
// longer than twice what it decodes to. A stream of it cut at a limit
// was given the limit's length whatever had been decoded: the bytes
// after those decoded were whatever the buffer held, the content of the
// stream read into it before, of another document read by the same
// process included, or the length was more than the buffer had, which
// stopped the page, the image or the attached file with an internal
// error. The tests below read such files and want only their own bytes.

// hexDump writes data as hexadecimal digits with sep after every per
// bytes, and the '>' that ends the data.
func hexDump(data []byte, per int, sep string) []byte {
	var b bytes.Buffer
	for i, c := range data {
		fmt.Fprintf(&b, "%02X", c)
		if (i+1)%per == 0 {
			b.WriteString(sep)
		}
	}
	b.WriteString(">")
	return b.Bytes()
}

// hexLines is a content stream of n lines of text that begin with word.
func hexLines(word string, n int) []byte {
	var b bytes.Buffer
	for i := range n {
		fmt.Fprintf(&b, "BT /F1 9 Tf 72 %d Td (%s %04d) Tj ET\n", 760-(i%70)*10, word, i)
	}
	return b.Bytes()
}

// wholeLines counts the lines of content that end within its first n
// bytes.
func wholeLines(content []byte, n int) int {
	return bytes.Count(content[:min(n, len(content))], []byte("\n"))
}

// onePageWith is a document of one page whose content stream has the
// dictionary entries and the data given.
func onePageWith(dict string, content []byte) []byte {
	b := pdftest.New()
	catalog, tree, font := b.Reserve(), b.Reserve(), b.Reserve()
	b.Root = catalog
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", tree))
	b.Set(font, pdftest.FontHelvetica)
	stm := b.AddStream(dict, content)
	page := b.Add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", tree, font, stm))
	b.Set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R] /Count 1 >>", page))
	return b.Bytes()
}

func hexText(d *gofastcore.Document) string {
	var sb strings.Builder
	for i := range d.Parts {
		sb.WriteString(d.Parts[i].Text())
		sb.WriteString("\n")
	}
	return sb.String()
}

func hexLimitWarnings(d *gofastcore.Document) string {
	var out []string
	for _, w := range d.Warnings {
		if w.Code == gofastcore.WarnLimitExceeded {
			out = append(out, w.Message)
		}
	}
	for i := range d.Parts {
		for _, w := range d.Parts[i].Warnings {
			if w.Code == gofastcore.WarnLimitExceeded {
				out = append(out, w.Message)
			}
		}
	}
	return strings.Join(out, "\n")
}

// noInternalError fails when a warning of the document, of a page or of
// an attached file reports a recovered failure.
func noInternalError(t *testing.T, d *gofastcore.Document) {
	t.Helper()
	check := func(ws []gofastcore.Warning) {
		for _, w := range ws {
			if strings.Contains(w.Message, "internal error") || w.Code == gofastcore.WarnPartFailed {
				t.Errorf("%s: %s", w.Code, w.Message)
			}
		}
	}
	check(d.Warnings)
	for i := range d.Parts {
		check(d.Parts[i].Warnings)
	}
	for _, c := range d.Children {
		check(c.Warnings)
	}
}

// An attached file written as a hex dump, "48 65 6C ...": three
// characters a byte. With a limit between what it decodes to and half
// its length it is read whole; with a limit below what it decodes to it
// is reported as too long for the limit. It was an internal error
// ("slice bounds out of range") in both cases.
func TestHexAttachmentWithSpaces(t *testing.T) {
	payload := bytes.Repeat([]byte("Attached text line.\n"), 200) // 4,000 bytes
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (Host) Tj ET"})
	ef := b.AddStream("/Type /EmbeddedFile /Filter /ASCIIHexDecode", hexDump(payload, 1, " "))
	spec := b.Add(fmt.Sprintf("<< /Type /Filespec /F (note.txt) /EF << /F %d 0 R >> >>", ef))
	b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /Names << /EmbeddedFiles << /Names [(note.txt) %d 0 R] >> >> >>", b.Root+1, spec))
	data := b.Bytes()
	for _, c := range []struct {
		limit int64
		whole bool
	}{
		{0, true},     // the default
		{5000, true},  // above the 4,000 bytes, below half of the 12,000 characters
		{4000, true},  // exactly what it decodes to
		{3999, false}, // one byte short
		{1000, false},
	} {
		t.Run(fmt.Sprint(c.limit), func(t *testing.T) {
			var got [][]byte
			child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
				buf := make([]byte, size)
				if _, err := r.ReadAt(buf, 0); err != nil && err != io.EOF {
					return nil, err
				}
				got = append(got, buf)
				return gofastcore.New("text"), nil
			}
			e := &gofastpdf.Extractor{MaxStreamBytes: c.limit}
			doc, err := e.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Child: child})
			if err != nil {
				t.Fatal(err)
			}
			noInternalError(t, doc)
			limits := hexLimitWarnings(doc)
			if c.whole {
				if len(got) != 1 || !bytes.Equal(got[0], payload) {
					t.Errorf("the attached file was given %d times; want once, its %d bytes as they are", len(got), len(payload))
				}
				if limits != "" {
					t.Errorf("limit.exceeded for a file within the limit: %s", limits)
				}
				return
			}
			if len(got) != 0 {
				t.Errorf("an attached file longer than the limit was given, %d bytes", len(got[0]))
			}
			if want := fmt.Sprintf("attached files that decode to more than the limit of %d bytes for one stream were not extracted (1 files)", c.limit); !strings.Contains(limits, want) {
				t.Errorf("limit.exceeded %q, want %q", limits, want)
			}
		})
	}
}

// Two pages read by one worker: the content of the second is hex with a
// line break after every 16 bytes, cut at the limit on one stream. It
// was given the limit's length, of which only a part had been decoded:
// the rest was the content of the first page, still in the buffer, and
// the second page had lines of the first.
func TestHexCutKeepsNothingOfThePageBefore(t *testing.T) {
	const limit = 2500
	first := hexLines("FIRST-PAGE-ONLY", 80)
	second := hexLines("Second page line", 80)
	b := pdftest.New()
	catalog, tree, font := b.Reserve(), b.Reserve(), b.Reserve()
	b.Root = catalog
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", tree))
	b.Set(font, pdftest.FontHelvetica)
	var kids []string
	for _, stm := range []int{b.AddStream("", first), b.AddStream("/Filter /ASCIIHexDecode", hexDump(second, 16, "\r\n"))} {
		kids = append(kids, fmt.Sprintf("%d 0 R", b.Add(fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", tree, font, stm))))
	}
	b.Set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count 2 >>", strings.Join(kids, " ")))
	data := b.Bytes()
	e := &gofastpdf.Extractor{MaxStreamBytes: limit}
	doc, err := e.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	noInternalError(t, doc)
	if len(doc.Parts) != 2 {
		t.Fatalf("%d parts, want 2", len(doc.Parts))
	}
	text := doc.Parts[1].Text()
	if strings.Contains(text, "FIRST-PAGE") {
		t.Errorf("the second page holds text of the first")
	}
	if got, want := strings.Count(text, "Second page line"), wholeLines(second, limit); got != want {
		t.Errorf("the second page has %d of its lines, want the %d before the cut", got, want)
	}
	want := fmt.Sprintf("a content stream decodes to more than the limit of %d bytes on one stream; it was cut there, its first %d bytes are read and the rest is not", limit, limit)
	if limits := hexLimitWarnings(doc); !strings.Contains(limits, want) {
		t.Errorf("limit.exceeded %q, want %q", limits, want)
	}
}

// crossDocuments are an ordinary document and one whose content is hex
// with line breaks, longer than the limit the test reads it with.
func crossDocuments() (ordinary, hexed, hexContent []byte) {
	hexContent = hexLines("Bravo line", 80)
	return onePageWith("", hexLines("OTHER-DOCUMENT text", 80)),
		onePageWith("/Filter /ASCIIHexDecode", hexDump(hexContent, 16, "\r\n")), hexContent
}

// The buffers that content is decoded into are kept from one document
// to the next (extract.Worker, a pool of the process). A document read
// after another, by an Extractor of its own, had text of the other in
// its output: with a limit on one stream, and with the caller's limit
// on decoded bytes.
func TestHexCutKeepsNothingOfAnotherDocument(t *testing.T) {
	const limit = 2000
	ordinary, hexed, content := crossDocuments()
	// With the collector off: a collection between the two readings would
	// empty the pool, and with it what the second could hold of the first.
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for _, mode := range []string{"MaxStreamBytes", "Limits.MaxDecodedBytes"} {
		for _, workers := range []int{1, 0} {
			t.Run(fmt.Sprintf("%s, %d workers", mode, workers), func(t *testing.T) {
				first := mustExtract(t, ordinary, &gofastcore.Options{Workers: workers})
				if !strings.Contains(hexText(first), "OTHER-DOCUMENT text 0079") {
					t.Fatal("the first document was not read")
				}
				e := &gofastpdf.Extractor{}
				opts := &gofastcore.Options{Workers: workers}
				want := fmt.Sprintf("a content stream decodes to more than the limit of %d bytes on one stream; it was cut there, its first %d bytes are read and the rest is not", limit, limit)
				if mode == "MaxStreamBytes" {
					e.MaxStreamBytes = limit
				} else {
					opts.Limits.MaxDecodedBytes = limit
					want = fmt.Sprintf("a content stream decodes to more than the %d bytes left of the page's limit on decoded bytes (Limits.MaxDecodedBytes); it was cut there, its first %d bytes are read and the rest is not", limit, limit)
				}
				doc, err := e.Extract(context.Background(), bytes.NewReader(hexed), int64(len(hexed)), opts)
				if err != nil {
					t.Fatal(err)
				}
				noInternalError(t, doc)
				text := hexText(doc)
				if strings.Contains(text, "OTHER-DOCUMENT") {
					t.Errorf("the document holds text of the document read before it")
				}
				if got, want := strings.Count(text, "Bravo line"), wholeLines(content, limit); got != want {
					t.Errorf("%d of the document's lines, want the %d before the cut", got, want)
				}
				if limits := hexLimitWarnings(doc); !strings.Contains(limits, want) {
					t.Errorf("limit.exceeded %q, want %q", limits, want)
				}
			})
		}
	}
}

// The same with the two documents read at the same time by goroutines
// of one process: 251 of 400 readings of the second held text of the
// first.
func TestHexCutKeepsNothingOfAnotherDocumentConcurrent(t *testing.T) {
	const limit, rounds = 2000, 50
	ordinary, hexed, content := crossDocuments()
	wantLines := wholeLines(content, limit)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var leaks, wrong, failed int
	// With the collector off: a collection between the two readings would
	// empty the pool, and with it what the second could hold of the first.
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for g := range 4 {
		wg.Go(func() {
			for range rounds {
				if g%2 == 0 {
					if _, err := gofastpdf.Extract(context.Background(), bytes.NewReader(ordinary), int64(len(ordinary)), &gofastcore.Options{Workers: 1}); err != nil {
						mu.Lock()
						failed++
						mu.Unlock()
					}
					continue
				}
				e := &gofastpdf.Extractor{MaxStreamBytes: limit}
				doc, err := e.Extract(context.Background(), bytes.NewReader(hexed), int64(len(hexed)), &gofastcore.Options{Workers: 1})
				mu.Lock()
				switch {
				case err != nil:
					failed++
				case strings.Contains(hexText(doc), "OTHER-DOCUMENT"):
					leaks++
				case strings.Count(hexText(doc), "Bravo line") != wantLines:
					wrong++
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if leaks != 0 || wrong != 0 || failed != 0 {
		t.Errorf("of %d readings beside readings of another document: %d hold its text, %d do not have their own %d lines, %d failed",
			2*rounds, leaks, wrong, wantLines, failed)
	}
}

// With no limit set by the caller. The page draws a form of 1 MiB of
// spaces 511 times, which leaves 2,000 bytes of the page's 512 MiB of
// decoded bytes, then a form whose content, in a form of its own, is hex
// with a space after every byte: it is cut at the 2,000 bytes left. The
// document read before it has a form in a form too, whose content was
// in the buffer. The file is of 1 MB and is read in a few MiB.
func TestHexCutAtTheDefaultLimits(t *testing.T) {
	if pdftest.RaceEnabled {
		// 511 MiB are decoded to reach the limit, on one goroutine:
		// a quarter of a second, and many times that under the race
		// detector, which has nothing to find here. The tests above
		// read the same cut with a limit set, under it too.
		t.Skip("not run under the race detector")
	}
	const left = 2000
	form := func(b *pdftest.Builder, font int, xobjects, filter string, content []byte) int {
		return b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> /XObject << %s >> >> %s",
			font, xobjects, filter), content)
	}
	build := func(page string, inner []byte, innerFilter string, fill bool) []byte {
		b := pdftest.New()
		catalog, tree, font := b.Reserve(), b.Reserve(), b.Reserve()
		b.Root = catalog
		b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", tree))
		b.Set(font, pdftest.FontHelvetica)
		y := form(b, font, "", innerFilter, inner)
		x := form(b, font, fmt.Sprintf("/Y %d 0 R", y), "", []byte("/Y Do\n"))
		xobjects := fmt.Sprintf("/X %d 0 R", x)
		if fill {
			xobjects += fmt.Sprintf(" /Fill %d 0 R", form(b, font, "", "/Filter /FlateDecode", pdftest.Deflate(bytes.Repeat([]byte(" "), 1<<20))))
		}
		stm := b.AddStream("", []byte(page))
		p := b.Add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /XObject << %s >> >> /Contents %d 0 R >>", tree, xobjects, stm))
		b.Set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R] /Count 1 >>", p))
		return b.Bytes()
	}
	ordinary := build("/X Do\n", hexLines("OTHER-DOCUMENT text", 80), "", false)

	// The page's content, the 511 forms and the form /X use all but
	// left bytes of the 512 MiB.
	fills, draw, inner := strings.Repeat("/Fill Do\n", 511), "/X Do\n", "/Y Do\n"
	pad := 1<<20 - len(fills) - len(draw) - len(inner) - left
	content := hexLines("Bravo line", 80)
	hexed := build(fills+strings.Repeat(" ", pad)+draw, hexDump(content, 1, " "), "/Filter /ASCIIHexDecode", true)

	var first, doc *gofastcore.Document
	var err error
	// With the collector off, which then cannot empty the pool between the
	// two readings; and the heap grows by all that the second allocates,
	// whenever the watchdog looks.
	measured(func() {
		first = mustExtract(t, ordinary, &gofastcore.Options{Workers: 1})
		defer heapWatchdog(t, 300<<20)()
		doc, err = gofastpdf.Extract(context.Background(), bytes.NewReader(hexed), int64(len(hexed)), &gofastcore.Options{Workers: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hexText(first), "OTHER-DOCUMENT text 0079") {
		t.Fatal("the first document was not read")
	}
	noInternalError(t, doc)
	text := hexText(doc)
	if strings.Contains(text, "OTHER-DOCUMENT") {
		t.Errorf("the document holds text of the document read before it")
	}
	if got, want := strings.Count(text, "Bravo line"), wholeLines(content, left); got != want {
		t.Errorf("%d of the document's lines, want the %d before the cut", got, want)
	}
	want := fmt.Sprintf("a content stream decodes to more than the %d bytes left of the page's limit on decoded bytes; it was cut there, its first %d bytes are read and the rest is not", left, left)
	if limits := hexLimitWarnings(doc); !strings.Contains(limits, want) {
		t.Errorf("limit.exceeded %q, want %q", limits, want)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("a file of %d bytes; %d MiB of heap in use after it", len(hexed), m.HeapInuse>>20)
}

// heapWatchdog stops the test run when the heap in use has grown by
// more than most since the call: a test of a hostile file must not be
// what fills the memory. What the tests before it left in use is not
// counted.
func heapWatchdog(t *testing.T, most uint64) (stop func()) {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	base := m.HeapInuse
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		var m runtime.MemStats
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			runtime.ReadMemStats(&m)
			if m.HeapInuse > base+most {
				fmt.Fprintf(os.Stderr, "%s: the heap in use grew by %d MiB, more than the %d MiB the test allows: stopped\n", t.Name(), (m.HeapInuse-base)>>20, most>>20)
				os.Exit(3)
			}
		}
	})
	return func() { close(done); wg.Wait() }
}

// An ordinary file: an indexed image whose table of 256 colours is an
// ASCIIHexDecode stream written "RR GG BB " for each colour, 768 bytes
// in 2,305 characters. The table is read with a limit of 1,024 bytes,
// less than half of that: the image was lost to an internal error.
// Written with no white space, or with a line break after every 32
// bytes, it was read, and all three now give the same image.
func TestIndexedImageTableAsHexDump(t *testing.T) {
	table := make([]byte, 768)
	for i := range table {
		table[i] = byte(i/3) ^ byte(i%3*40)
	}
	pixels := make([]byte, 16*16)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	for _, c := range []struct {
		name string
		hex  []byte
	}{
		{"a space after every byte", hexDump(table, 1, " ")},
		{"no white space", hexDump(table, len(table), "")},
		{"a line break after every 32 bytes", hexDump(table, 32, "\n")},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := pdftest.New()
			lookup := b.AddStream("/Filter /ASCIIHexDecode", c.hex)
			image := b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width 16 /Height 16 /BitsPerComponent 8 /ColorSpace [/Indexed /DeviceRGB 255 %d 0 R]", lookup), pixels)
			data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
				Content:   "q 100 0 0 100 72 600 cm /Im0 Do Q BT /F1 12 Tf 72 720 Td (Indexed image page) Tj ET",
				Resources: fmt.Sprintf("/Font << /F1 %d 0 R >> /XObject << /Im0 %d 0 R >>", image+3, image),
			}).Bytes()
			doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData})
			noInternalError(t, doc)
			var found bool
			for _, blk := range doc.Parts[0].Blocks {
				if blk.Kind != gofastcore.KindImage || blk.Image == nil {
					continue
				}
				found = true
				img, err := png.Decode(bytes.NewReader(blk.Image.Data))
				if err != nil {
					t.Fatalf("the image's data (%d bytes): %v", len(blk.Image.Data), err)
				}
				if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 16 {
					t.Fatalf("an image of %v", img.Bounds())
				}
				for i, p := range pixels {
					got := color.NRGBAModel.Convert(img.At(i%16, i/16)).(color.NRGBA)
					want := color.NRGBA{table[3*int(p)], table[3*int(p)+1], table[3*int(p)+2], 255}
					if got != want {
						t.Fatalf("pixel %d: %v, want %v", i, got, want)
					}
				}
			}
			if !found {
				t.Error("no image block")
			}
		})
	}
}
