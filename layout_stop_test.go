package gofastpdf

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// A page that is called off while it is laid out, which compares its words
// and its images with its links, is thrown away: it is a page that was
// abandoned, with nothing in it, and no reading of the document gives it. It
// was looked at only as the content of a page was read.
func TestPageCalledOffInItsLayout(t *testing.T) {
	t.Cleanup(func() { panicHook = nil })
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	link := func(rect string) string {
		return fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [%s] /A << /S /URI /URI (https://example.org/) >> >>", rect)
	}
	b = pdftest.Doc(pdftest.DocOptions{Base: b, Configure: func(b *pdftest.Builder) { b.ObjStm = true }}, pdftest.PageSpec{
		Content:   strings.Repeat(" ", 3000) + "q 100 0 0 100 72 500 cm /Im Do Q BT /F1 12 Tf 72 720 Td (text of a link) Tj ET",
		Resources: "/Font << /F1 20 0 R >> /XObject << /Im 1 0 R >>",
		Extra:     "/Annots [" + link("60 710 200 740") + link("72 500 172 600") + "]",
	})
	// The font is in an object stream of its own, which the page is the first
	// to use.
	b.Update()
	b.Set(20, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Pad ("+strings.Repeat("x", 3000)+") >>")
	pdf := b.Bytes()
	const ns = "http://schemas.microsoft.com/xps/2005/06"
	pkg := xpstest.Document(ns, xpstest.Page(ns, 816, 1056,
		`<Canvas FixedPage.NavigateUri="https://example.org/">`+xpstest.Glyphs(96, 120, 16, "text of a link", "")+
			`<Path Data="M 96,200 L 196,200 L 196,300 L 96,300 Z"><Path.Fill><ImageBrush ImageSource="/Resources/Images/1.png" Viewbox="0,0,1,1" Viewport="96,200,100,100" ViewboxUnits="Absolute" ViewportUnits="Absolute"/></Path.Fill></Path></Canvas>`))
	xps := pkg.Bytes()
	for _, c := range []struct {
		name string
		data []byte
	}{{"PDF", pdf}, {"XPS", xps}} {
		for _, spans := range []bool{true, false} {
			opts := &gofastcore.Options{Spans: spans, Workers: 1}
			f, err := OpenBytes(c.data, opts)
			if err != nil {
				t.Fatal(err)
			}
			panicHook = nil
			whole, err := f.Document(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			said := fmt.Sprint(whole.Parts)
			if !strings.Contains(said, "text of a link") || len(whole.Parts[0].Blocks) != 2 || whole.Parts[0].Blocks[1].Image == nil || whole.Parts[0].Blocks[1].Image.Href == "" {
				t.Fatalf("%s: a page of %d blocks, without the text or the image with its link: the test shows nothing", c.name, len(whole.Parts[0].Blocks))
			}

			var stop atomic.Bool
			panicHook = func(at string) { stop.Store(stop.Load() || at == "layout") }
			out := f.readPage(0, want{stop: &stop}, nil)
			if p := &out.part; len(p.Blocks) > 0 || len(out.images) > 0 || len(out.lines) > 0 || len(p.Warnings) == 0 ||
				!strings.Contains(fmt.Sprint(p.Warnings), extract.ErrStopped.Error()) {
				t.Errorf("%s, spans %v: a page called off has %d blocks, %d images, and says %v", c.name, spans, len(p.Blocks), len(out.images), p.Warnings)
			}

			for _, workers := range []int{1, 4} {
				for _, at := range []int{0, 1} {
					// The context ends in this layout of the page. It is read a
					// second time where its content and its object streams fit
					// the limit on decoded bytes, and not both.
					var f *File
					var whole *gofastcore.Document
					n := 0
					panicHook = func(where string) {
						if where == "layout" {
							n++
						}
					}
					for limit := int64(0); n != at+1 && limit < 8000; limit += 100 {
						f, err = OpenBytes(c.data, &gofastcore.Options{Spans: spans, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
						if err != nil {
							continue // nothing is read under it
						}
						n = 0
						if whole, err = f.Document(context.Background()); err != nil {
							t.Fatal(err)
						}
					}
					if n != at+1 {
						if c.name == "PDF" {
							t.Fatalf("no limit has the page laid out %d times", at+1)
						}
						continue
					}
					ctx, cancel := context.WithCancel(context.Background())
					n = 0
					panicHook = func(where string) {
						if where == "layout" {
							if n++; n > at {
								cancel()
							}
						}
					}
					if doc, err := f.Document(ctx); n > at && (!errors.Is(err, context.Canceled) || doc != nil) {
						t.Errorf("%s, spans %v, %d workers, ended in layout %d: a document %v, error %v", c.name, spans, workers, at+1, doc != nil, err)
					}
					cancel()
					ctx, cancel = context.WithCancel(context.Background())
					n = 0
					var last error
					for part, err := range f.Parts(ctx) {
						// The second reading may have been done when the end
						// of the context was seen: the page is then whole.
						if last = err; err == nil && n > at && (at == 0 || !reflect.DeepEqual(part, whole.Parts[0])) {
							t.Errorf("%s, spans %v, %d workers, ended in layout %d: a page is given: %v", c.name, spans, workers, at+1, part)
						}
					}
					if n > at && !errors.Is(last, context.Canceled) {
						t.Errorf("%s, spans %v, %d workers, ended in layout %d: the parts end with %v", c.name, spans, workers, at+1, last)
					}
					cancel()
					panicHook = nil
				}
			}
		}
	}
}
