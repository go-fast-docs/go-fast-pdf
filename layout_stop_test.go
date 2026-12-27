// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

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

// A deadline ends the search for the blocks that named destinations are at,
// and for the link of an image among the annotations of its Link element, at
// the next name and the next annotation. The page is thrown away, and the
// next reading of the same File is whole.
func TestCalledOffAmongNamesAndLinks(t *testing.T) {
	const n = 20
	var names, kids strings.Builder
	for i := range n {
		fmt.Fprintf(&names, "/n%d [4 0 R /XYZ 72 %d 0] ", i, 730-30*i)
		kids.WriteString("12 0 R ")
	}
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R /Dests << " + names.String() + ">> /MarkInfo << /Marked true >> /StructTreeRoot 10 0 R >>")
	b.Add("<< /Type /Pages /Kids [4 0 R] /Count 1 >>")
	b.Add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	b.Add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> /XObject << /Im 6 0 R >> >> /Contents 5 0 R /StructParents 0 /Annots [13 0 R] >>")
	var text strings.Builder
	for i := range n {
		fmt.Fprintf(&text, "BT /F1 12 Tf 72 %d Td (place %d) Tj ET ", 720-30*i, i)
	}
	b.Add(pdftest.Stream("", text.String()+"/Figure << /MCID 0 >> BDC q 50 0 0 50 400 100 cm /Im Do Q EMC"))
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	for range 3 {
		b.Add("null")
	}
	b.Add("<< /Type /StructTreeRoot /K 11 0 R /ParentTree << /Nums [0 [11 0 R]] >> >>")
	// The link of the image is the last that its element names.
	b.Add("<< /S /Link /P 10 0 R /Pg 4 0 R /K [0 " + kids.String() + "14 0 R] >>")
	b.Add("<< /Type /OBJR /Obj 4 0 R >>")
	b.Add("<< /Type /Annot /Subtype /Link /Rect [1 1 9 9] /A << /S /URI /URI (https://example.org/) >> >>")
	b.Add("<< /Type /OBJR /Obj 13 0 R >>")
	data := b.Bytes()

	t.Cleanup(func() { panicHook = nil })
	for _, workers := range []int{1, 4} {
		for where, all := range map[string]int{"name": n, "link": n + 1} {
			asked := 0
			panicHook = func(at string) {
				if at == where {
					asked++
				}
			}
			opts := &gofastcore.Options{Spans: true, Workers: workers}
			f, err := OpenBytes(data, opts)
			if err != nil {
				t.Fatal(err)
			}
			whole, err := f.Document(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			last := whole.Parts[0].Blocks[len(whole.Parts[0].Blocks)-1]
			if asked != all || whole.Parts[0].Blocks[0].Loc.Anchor == "" || last.Image == nil || last.Image.Href == "" {
				t.Fatalf("%s: %d asked, want %d; or a block without its name or its link", where, asked, all)
			}
			for _, at := range []int{1, 7, all} {
				if where == "link" {
					// Told directly: a context tells a page from another goroutine.
					var stop atomic.Bool
					asked = 0
					panicHook = func(s string) {
						if s == where {
							if asked++; asked == at {
								stop.Store(true)
							}
						}
					}
					if out := f.readPage(0, want{stop: &stop, structure: f.describe().structure, dests: f.describe().dests}, nil); len(out.part.Blocks) > 0 || len(out.images) > 0 || asked != at {
						t.Errorf("ended at annotation %d: %d asked, a page of %d blocks", at, asked, len(out.part.Blocks))
					}
				}
				for _, parts := range []bool{false, true} {
					ctx, cancel := context.WithCancel(context.Background())
					asked = 0
					panicHook = func(s string) {
						if s != where {
							return
						}
						if asked++; asked == at {
							cancel()
						}
					}
					var doc *gofastcore.Document
					given, err := 0, error(nil)
					if parts {
						for _, e := range f.Parts(ctx) {
							if err = e; e == nil {
								given++
							}
						}
					} else {
						doc, err = f.Document(ctx)
					}
					cancel()
					if !errors.Is(err, context.Canceled) || doc != nil || given > 0 || where == "name" && asked != at {
						t.Errorf("%s, %d workers, parts %v, ended at %d: %d asked, %d parts and a document %v are given, error %v", where, workers, parts, at, asked, given, doc != nil, err)
					}
				}
			}
			panicHook = nil
			again, err := f.Document(context.Background())
			if err != nil || !reflect.DeepEqual(again, whole) {
				t.Errorf("%s: the next reading is not whole: %v", where, err)
			}
		}
	}
}

// ownContext is a context of a caller's own type, which says that it has
// ended before it closes its channel: what is made from it ends later.
type ownContext struct {
	context.Context
	over atomic.Bool
	done chan struct{}
}

func (c *ownContext) Done() <-chan struct{} { return c.done }
func (c *ownContext) Err() error {
	if c.over.Load() {
		return context.Canceled
	}
	return nil
}

// A page that is not handed on because the caller's context ended among its
// names ends the document with that error, also when the context that the
// pages are read with, made from the caller's, has not ended yet.
func TestCalledOffAmongNamesByAnOwnContext(t *testing.T) {
	const pages = furnitureReach + 3 // the first ones are handed on while others are read
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R /Dests 3 0 R >>")
	b.Reserve()
	b.Reserve()
	b.Add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	var kids, names strings.Builder
	for p := range pages {
		content := b.AddStream("", []byte(fmt.Sprintf("BT /F1 12 Tf 72 400 Td (page %d) Tj ET", p)))
		page := b.Add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents %d 0 R >>", content))
		fmt.Fprintf(&kids, "%d 0 R ", page)
		fmt.Fprintf(&names, "/n%d [%d 0 R /XYZ 72 412 0] ", p, page)
	}
	b.Set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pages))
	b.Set(3, "<< "+names.String()+">>")
	data := b.Bytes()

	t.Cleanup(func() { panicHook = nil })
	for _, workers := range []int{1, 4} {
		f, err := OpenBytes(data, &gofastcore.Options{Spans: true, Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		for at := 1; at <= pages; at++ { // one name on each page
			for _, parts := range []bool{false, true} {
				ctx := &ownContext{Context: context.Background(), done: make(chan struct{})}
				asked := 0
				panicHook = func(s string) {
					if s == "name" {
						if asked++; asked == at {
							ctx.over.Store(true)
						}
					}
				}
				given, err := 0, error(nil)
				if parts {
					for _, e := range f.Parts(ctx) {
						if err = e; e == nil {
							given++
						}
					}
				} else if doc, e := f.Document(ctx); doc != nil {
					t.Errorf("%d workers, ended on page %d: a document is given", workers, at)
				} else {
					err = e
				}
				ctx.over.Store(true)
				close(ctx.done)
				if !errors.Is(err, context.Canceled) || asked != at || parts && given != at-1 {
					t.Errorf("%d workers, parts %v, ended on page %d: %d asked, %d parts are given, error %v", workers, parts, at, asked, given, err)
				}
			}
		}
	}
}
