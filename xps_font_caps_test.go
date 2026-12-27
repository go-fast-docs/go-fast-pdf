// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// fontCapsXPS returns a document of twelve pages, each naming perPage of
// fonts fonts, beginning with another of them, so that workers that begin
// pages at once name different fonts at once. uri gives the FontUri of
// font f; add adds the fonts to the package. Each font advances its
// letters by its own amount, so that the text set in it stands apart
// from the text set in another or placed by the page's advances.
func fontCapsXPS(fonts, perPage int, uri func(f int) string, add func(p *xpstest.Package)) []byte {
	var pages []string
	for i := range 12 {
		var body strings.Builder
		for k := range perPage {
			f := (i + k) % fonts
			line := xpstest.Glyphs(96, float64(120+40*k), 16, fmt.Sprintf("Page %d, font %d: abcde", i+1, f), "")
			body.WriteString(strings.Replace(line, xpstest.FontName, uri(f), 1))
		}
		pages = append(pages, xpstest.Page(xpstest.XPS, 816, 1056, body.String()))
	}
	pkg := xpstest.Document(xpstest.XPS, pages...)
	add(pkg)
	return pkg.Bytes()
}

// capsFont is font f of fontCapsXPS, padded with bytes after its tables,
// which it does not use, to pad bytes.
func capsFont(f, pad int) []byte {
	adv := map[rune]int{}
	for r := 'a'; r <= 'e'; r++ {
		adv[r] = 300 + 40*f
	}
	prog := xpstest.Font(&xpstest.FontOptions{Name: fmt.Sprintf("Caps %d", f), Advances: adv})
	return append(prog, make([]byte, max(pad-len(prog), 0))...)
}

// fallbackXPS returns a document of twelve pages, each with a line of
// six pieces of text set side by side in fonts the package does not
// have, named in turn from eight names, each piece drawn twice at the
// same place in two of them. A piece drawn again in the same font is a
// repetition of it, which is left out; in another font it is not: so
// which names stand for one font shows in the text.
func fallbackXPS() []byte {
	var pages []string
	for i := range 12 {
		var body strings.Builder
		x := 96.0
		for k := range 6 {
			for _, f := range []int{(i + k) % 8, (i + k + 1) % 8} {
				line := xpstest.Glyphs(x, 120, 16, "ab", `Indices=",60;,60"`)
				body.WriteString(strings.Replace(line, xpstest.FontName, fmt.Sprintf("/Missing/m%d.ttf", f), 1))
			}
			x += 2 * 0.6 * 16
		}
		pages = append(pages, xpstest.Page(xpstest.XPS, 816, 1056, body.String()))
	}
	return xpstest.Document(xpstest.XPS, pages...).Bytes()
}

// TestXPSFontCaps: the bounds on the fonts of a document leave out the
// same fonts, of the same pages, for any number of workers and from one
// reading to the next: those that come last in the order of the pages.
// Each bound is lowered to reach it with a small document. A page with
// fonts left out says so with limit.exceeded, with their count, besides
// xps.font_unreadable.
func TestXPSFontCaps(t *testing.T) {
	runs := 50
	if testing.Short() || pdftest.RaceEnabled {
		runs = 10
	}
	parts := func(fonts, pad int) (func(int) string, func(*xpstest.Package)) {
		return func(f int) string { return fmt.Sprintf("/Resources/f%d.ttf", f) },
			func(p *xpstest.Package) {
				for f := range fonts {
					p.Add(fmt.Sprintf("Resources/f%d.ttf", f), capsFont(f, pad))
				}
			}
	}
	collection := func(fonts int) (func(int) string, func(*xpstest.Package)) {
		return func(f int) string { return fmt.Sprintf("/Resources/c.ttc#%d", f) },
			func(p *xpstest.Package) {
				var progs [][]byte
				for f := range fonts {
					progs = append(progs, capsFont(f, 0))
				}
				p.Add("Resources/c.ttc", xpstest.Collection(progs...))
			}
	}
	big := xps.Bounds()
	for _, c := range []struct {
		name   string
		bounds xps.FontBounds
		data   func() []byte
		// cut is the warning of a page with fonts left out; refused the
		// number of pages, read by one worker, that have it.
		cut     string
		refused int
	}{
		{name: "font parts", bounds: xps.FontBounds{Parts: 3, Faces: big.Faces, Bytes: big.Bytes, PageFonts: big.PageFonts, Fallbacks: big.Fallbacks},
			data: func() []byte { u, a := parts(8, 0); return fontCapsXPS(8, 3, u, a) }, cut: "past the bounds on the fonts of a document", refused: 10},
		{name: "faces", bounds: xps.FontBounds{Parts: big.Parts, Faces: 3, Bytes: big.Bytes, PageFonts: big.PageFonts, Fallbacks: big.Fallbacks},
			data: func() []byte { u, a := collection(8); return fontCapsXPS(8, 3, u, a) }, cut: "past the bounds on the fonts of a document", refused: 10},
		{name: "bytes", bounds: xps.FontBounds{Parts: big.Parts, Faces: big.Faces, Bytes: 200 << 10, PageFonts: big.PageFonts, Fallbacks: big.Fallbacks},
			data: func() []byte { u, a := parts(8, 32<<10); return fontCapsXPS(8, 3, u, a) }, cut: "past the bounds on the fonts of a document", refused: 10},
		{name: "fonts of a page", bounds: xps.FontBounds{Parts: big.Parts, Faces: big.Faces, Bytes: big.Bytes, PageFonts: 2, Fallbacks: big.Fallbacks},
			data: func() []byte { u, a := parts(8, 0); return fontCapsXPS(8, 3, u, a) }, cut: "fonts a page names past 2", refused: 12},
		{name: "fallback names", bounds: xps.FontBounds{Parts: big.Parts, Faces: big.Faces, Bytes: big.Bytes, PageFonts: big.PageFonts, Fallbacks: 2},
			data: fallbackXPS},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer xps.SetFontBounds(c.bounds)()
			data := c.data()
			read := func(workers int) ([]byte, *gofastcore.Document) {
				doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
					&gofastcore.Options{Workers: workers, Spans: true})
				if err != nil {
					t.Fatalf("%d workers: %v", workers, err)
				}
				out, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				return out, doc
			}
			want, doc := read(1)
			refused := 0
			for i := range doc.Parts {
				for _, w := range doc.Parts[i].Warnings {
					if c.cut != "" && w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, c.cut) {
						refused++
						if w.Severity != gofastcore.SeverityError || !xpsWarned(doc.Parts[i].Warnings, gofastpdf.WarnFontUnreadable) {
							t.Errorf("page %d: %v", i+1, doc.Parts[i].Warnings)
						}
					}
				}
			}
			if refused != c.refused {
				t.Fatalf("one worker: %d pages with fonts left out, want %d", refused, c.refused)
			}
			for _, workers := range []int{1, 2, 4, 8} {
				for run := range runs {
					if got, _ := read(workers); !bytes.Equal(got, want) {
						t.Fatalf("%d workers, reading %d: the document differs from the one read by one worker", workers, run+1)
					}
				}
			}
		})
	}
}

// TestXPSFontCapsPage: a page read by itself is given its fonts as the
// first page of a document is, whatever the handle has read before; the
// first page of the document is the same read by itself and with the
// others.
func TestXPSFontCapsPage(t *testing.T) {
	big := xps.Bounds()
	defer xps.SetFontBounds(xps.FontBounds{Parts: 3, Faces: big.Faces, Bytes: big.Bytes, PageFonts: big.PageFonts, Fallbacks: big.Fallbacks})()
	data := fontCapsXPS(8, 3, func(f int) string { return fmt.Sprintf("/Resources/f%d.ttf", f) }, func(p *xpstest.Package) {
		for f := range 8 {
			p.Add(fmt.Sprintf("Resources/f%d.ttf", f), capsFont(f, 0))
		}
	})
	for _, workers := range []int{1, 4} {
		f, err := gofastpdf.OpenBytes(data, &gofastcore.Options{Workers: workers, Spans: true})
		if err != nil {
			t.Fatal(err)
		}
		part := func(n int) string {
			p, err := f.Page(n)
			if err != nil {
				t.Fatal(err)
			}
			pt, err := p.Part()
			if err != nil {
				t.Fatal(err)
			}
			out, _ := json.Marshal(pt)
			return string(out)
		}
		// Before anything else is read, and after the whole document.
		alone := map[int]string{}
		for _, n := range []int{1, 7, 12} {
			alone[n] = part(n)
		}
		doc, err := f.Document(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{12, 7, 1} {
			if got := part(n); got != alone[n] {
				t.Errorf("%d workers: page %d read by itself differs once the document has been read", workers, n)
			}
			if pt := alone[n]; strings.Contains(pt, "past the bounds on the fonts") {
				t.Errorf("%d workers: page %d read by itself has fonts left out", workers, n)
			}
		}
		first, _ := json.Marshal(doc.Parts[0])
		if string(first) != alone[1] {
			t.Errorf("%d workers: page 1 differs read by itself and with the document", workers)
		}
		f.Close()
	}
}

// TestXPSCmapGroups: a font whose cmap says it has more groups of
// characters than one can have (format 12, more than one for each
// character) is read with the first of them, and the page says so with
// input.repaired.
func TestXPSCmapGroups(t *testing.T) {
	for _, c := range []struct {
		groups   uint32
		repaired bool
	}{{0x110000, false}, {0x110001, true}, {0x7FFFFFFF, true}} {
		page := strings.Replace(xpstest.Glyphs(96, 120, 16, "Some text.", ""), xpstest.FontName, "/Resources/long.ttf", 1)
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, page))
		pkg.Add("Resources/long.ttf", xpstest.Font(&xpstest.FontOptions{Groups: c.groups}))
		data := pkg.Bytes()
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			t.Fatal(err)
		}
		ws := doc.Parts[0].Warnings
		said := false
		for _, w := range ws {
			said = said || w.Code == gofastcore.WarnInputRepaired && strings.Contains(w.Message, "1 font of the page says in its cmap that it has more than 1114112 groups")
		}
		if said != c.repaired || xpsWarned(ws, gofastpdf.WarnFontUnreadable) {
			t.Errorf("%d groups: %v", c.groups, ws)
		}
	}
}
