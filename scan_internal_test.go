// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"math"
	"math/rand/v2"
	"sync/atomic"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// TestCharacters: white space of any kind is not counted.
func TestCharacters(t *testing.T) {
	for text, want := range map[string]int{"": 0, " \t\n": 0, "a b": 2, "a\u00a0\u2003\u3000b": 2, "\u00e9\u4e2d": 2} {
		if got := characters([]byte(text)); got != want {
			t.Errorf("%+q: %d characters, want %d", text, got, want)
		}
	}
}

// TestCoverOf: the share that boxes cover together is that of the cells
// whose middle lies in one of them, however the boxes lie.
func TestCoverOf(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one worker, and nothing for the race detector to find")
	}
	rng := rand.New(rand.NewPCG(1, 2))
	page := &layout.Page{Width: 612, Height: 792}
	for range 50 {
		boxes := make([]pictureBox, 1+rng.IntN(12))
		for i := range boxes {
			x, y := rng.Float64()*800-100, rng.Float64()*1000-100
			boxes[i] = pictureBox{x0: x, y0: y, x1: x + rng.Float64()*400, y1: y + rng.Float64()*400}
		}
		want := 0
		for y := range coverCells {
			for x := range coverCells {
				px, py := (float64(x)+0.5)/coverCells*page.Width, (float64(y)+0.5)/coverCells*page.Height
				for _, b := range boxes {
					if px >= b.x0 && px < b.x1 && py >= b.y0 && py < b.y1 {
						want++
						break
					}
				}
			}
		}
		if got := coverOf(boxes, page); math.Abs(got*coverCells*coverCells-float64(want)) > 0.5 {
			t.Fatalf("%v of the page, want %d cells of %d: %+v", got, want, coverCells*coverCells, boxes)
		}
	}
}

// TestScanPairsBound: a page of very many images and runs compares only
// its largest images with the text, and says how many it left out.
func TestScanPairsBound(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one worker, and nothing for the race detector to find")
	}
	const runs, images = 1 << 18, 100
	c := &extract.Content{Text: []byte("x"), Runs: make([]extract.Run, runs), Images: make([]extract.Image, images)}
	for i := range c.Runs {
		c.Runs[i] = extract.Run{Len: 1, X0: 5, X1: 5, Y0: 5, Y1: 5, Mode: 3}
	}
	for i := range c.Images {
		w := float64(10 + i)
		c.Images[i].Quad = [8]float64{0, 0, w, 0, w, 10, 0, 10}
	}
	s, boxes := scanOf(c, &layout.Page{M: [6]float64{1, 0, 0, 1, 0, 0}, Width: 612, Height: 792})
	if n := maxUnderPairs / runs; len(boxes) != n || s.left != images-n {
		t.Fatalf("%d images compared, %d left out; want %d of %d", len(boxes), s.left, n, images)
	}
	for _, b := range boxes {
		if b.under != runs || b.image < images-int32(len(boxes)) {
			t.Errorf("image %d: %d characters under it", b.image, b.under)
		}
	}
}

// TestScanUnionPastTheBound: the share of the page counts every image,
// those too that are not compared with the text.
func TestScanUnionPastTheBound(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one worker, and nothing for the race detector to find")
	}
	const runs, images = 1 << 18, 100
	c := &extract.Content{Text: []byte("x"), Runs: make([]extract.Run, runs), Images: make([]extract.Image, images)}
	for i := range c.Runs {
		c.Runs[i] = extract.Run{Len: 1, X0: 5, X1: 5, Y0: 5, Y1: 5, Mode: 3}
	}
	for i := range c.Images { // strips side by side
		x := float64(i)
		c.Images[i].Quad = [8]float64{x, 0, x + 1, 0, x + 1, 100, x, 100}
	}
	s, _ := scanOf(c, &layout.Page{M: [6]float64{1, 0, 0, 1, 0, 0}, Width: 100, Height: 100})
	if s.left == 0 || s.cover != 1 {
		t.Errorf("%d images left out, %v of the page covered; want some, and all of it", s.left, s.cover)
	}
}

// TestScanOfAPageCalledOff: a page that is abandoned says nothing of being a scan.
func TestScanOfAPageCalledOff(t *testing.T) {
	t.Cleanup(func() { panicHook = nil })
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	pdf := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "q 612 0 0 792 0 0 cm /Im Do Q BT /F1 12 Tf 3 Tr 72 720 Td (recognised) Tj ET",
		Resources: "/Font << /F1 4 0 R >> /XObject << /Im 1 0 R >>",
	}).Bytes()
	body := xpstest.Glyphs(96, 120, 16, "recognised", `Opacity="0"`) +
		`<Path Data="M 0,0 L 816,0 L 816,1056 L 0,1056 Z"><Path.Fill><ImageBrush ImageSource="/Resources/1.png" Viewbox="0,0,1,1" Viewport="0,0,816,1056" ViewboxUnits="Absolute" ViewportUnits="Absolute"/></Path.Fill></Path>`
	xps := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, body)).Bytes()
	for i, data := range [][]byte{pdf, xps} {
		f, err := OpenBytes(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, off := range []bool{false, true} {
			var stop atomic.Bool
			panicHook = func(at string) { stop.Store(stop.Load() || off && at == "layout") }
			out := f.readPage(0, want{stop: &stop}, nil)
			if said := out.part.Has(gofastcore.WarnPartImageText); said == off || out.scan.is() == off {
				t.Errorf("format %d, called off %v: the page says that it is a scan: %v", i, off, said)
			}
		}
		panicHook = nil
	}
}
