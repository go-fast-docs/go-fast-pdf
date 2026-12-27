// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"fmt"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The layers of the scanned page of these tests, on a page of 600 by 800:
// the paper, of one colour; ink of another colour seen through a mask of
// one bit a pixel, in the upper left quarter of the page; and a stencil
// over the whole page, painted in blue.
const (
	layerPageW, layerPageH = 600, 800
	inkW, inkH             = 120, 160 // the mask of the ink, on a quarter of the page
	stencilW, stencilH     = 60, 80   // the stencil, on the whole page
)

var paperColour, inkColour, stencilColour = [3]uint8{200, 180, 40}, [3]uint8{20, 150, 30}, [3]uint8{0, 0, 255}

// inkAt and stencilAt say where each paints, by its own pixels: a block in
// the middle of the ink, and one in the lower right of the stencil.
func inkAt(x, y int) bool     { return x >= 40 && x < 80 && y >= 60 && y < 100 }
func stencilAt(x, y int) bool { return x >= 40 && x < 55 && y >= 50 && y < 70 }

// bitImage is an image of one bit a pixel whose samples are 0 where paints
// holds.
func bitImage(dict string, w, h int, paints func(x, y int) bool) string {
	stride := (w + 7) / 8
	out := bytes.Repeat([]byte{0xFF}, stride*h)
	for y := range h {
		for x := range w {
			if paints(x, y) {
				out[y*stride+x/8] &^= 0x80 >> (x % 8)
			}
		}
	}
	return pdftest.Stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /BitsPerComponent 1 %s", w, h, dict), string(out))
}

// layeredPage is the page: between is drawn after the paper, and place is
// where the ink is drawn.
func layeredPage(between, place string) []byte {
	one := func(c [3]uint8) string { return string(c[:]) }
	if place == "" {
		place = "300 0 0 400 0 400"
	}
	return synthDoc{
		Objects: []string{
			pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8", one(paperColour)),
			pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Mask 4 0 R", one(inkColour)),
			bitImage("/ImageMask true", stencilW, stencilH, stencilAt),
			bitImage("/ImageMask true", inkW, inkH, inkAt),
		},
		Pages: []synthPage{{
			MediaBox: fmt.Sprintf("[0 0 %d %d]", layerPageW, layerPageH),
			Content: "BT 3 Tr /F1 12 Tf 100 700 Td (Words that a program read) Tj ET " +
				fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q ", layerPageW, layerPageH) + between +
				" q " + place + " cm /Im2 Do Q " +
				fmt.Sprintf("q 0 0 1 rg %d 0 0 %d 0 0 cm /Im3 Do Q", layerPageW, layerPageH),
			Resources: "/XObject << /Im1 1 0 R /Im2 2 0 R /Im3 3 0 R >>",
		}},
	}.bytes()
}

func layerBlocks(p *gofastcore.Part) (out []*gofastcore.Block) {
	for i := range p.Blocks {
		if p.Blocks[i].Image != nil {
			out = append(out, &p.Blocks[i])
		}
	}
	return out
}

// A scanned page stored in layers is one picture: the paper, with the ink
// and the stencil over it, each in its place and its colour, at the
// resolution of the finest; one block, with the IDs of all three.
func TestLayersAreOnePicture(t *testing.T) {
	data := layeredPage("", "")
	// The ink has 120 pixels on 300 units of the page: 240 on its width.
	const w, h = 2 * inkW, 2 * inkH
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesData, gofastcore.ImagesMeta} {
		doc := mustExtract(t, data, &gofastcore.Options{Images: images})
		part := &doc.Parts[0]
		blocks := layerBlocks(part)
		if len(blocks) != 1 {
			t.Fatalf("%v: %d image blocks, want 1", images, len(blocks))
		}
		b, im := blocks[0], blocks[0].Image
		if im.ID != "obj-1+obj-2+obj-3" || b.Attrs[gofastcore.AttrLayers] != "3" || im.MIME != "image/jpeg" || im.Width != w || im.Height != h {
			t.Errorf("%v: %s, layers %q, %s, %d by %d", images, im.ID, b.Attrs[gofastcore.AttrLayers], im.MIME, im.Width, im.Height)
		}
		if !strings.Contains(part.Text(), "Words that a program read") {
			t.Errorf("%v: the text of the page is %q", images, part.Text())
		}
		if images != gofastcore.ImagesData {
			if im.Data != nil {
				t.Errorf("%v: %d bytes of data", images, len(im.Data))
			}
			continue
		}
		img, err := jpeg.Decode(bytes.NewReader(im.Data))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Bounds().Size(); got.X != w || got.Y != h {
			t.Fatalf("the picture has %v pixels", got)
		}
		// In the middle of each area, away from where JPEG blurs an edge.
		for _, c := range []struct {
			name string
			x, y int
			want [3]uint8
		}{
			{"paper", 200, 30, paperColour},
			{"paper, lower left", 20, 300, paperColour},
			{"ink", 60, 80, inkColour},           // the middle of inkAt, a pixel of the ink for one of the picture
			{"stencil", 190, 240, stencilColour}, // the middle of stencilAt, four pixels of the picture for one
		} {
			r, g, bl, _ := img.At(c.x, c.y).RGBA()
			got := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)}
			for k := range got {
				if d := int(got[k]) - int(c.want[k]); d < -12 || d > 12 {
					t.Errorf("%s at %d, %d: %v, want %v", c.name, c.x, c.y, got, c.want)
					break
				}
			}
		}
	}
}

// What is not such a page stays as it is: its images apart.
func TestLayersLeftApart(t *testing.T) {
	for _, c := range []struct{ name, between, place string }{
		{"a path painted between", "0 0 10 10 re f", ""},
		{"text with ink between", "BT 0 Tr /F1 12 Tf 10 10 Td (x) Tj ET", ""},
		{"ink that reaches past the paper", "", "300 0 0 400 400 600"},
		{"ink turned", "", "0 300 -400 0 400 400"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, images := range []gofastcore.ImageMode{gofastcore.ImagesData, gofastcore.ImagesMeta} {
				doc := mustExtract(t, layeredPage(c.between, c.place), &gofastcore.Options{Images: images})
				blocks := layerBlocks(&doc.Parts[0])
				if len(blocks) != 3 {
					t.Fatalf("%v: %d image blocks, want 3", images, len(blocks))
				}
				for _, b := range blocks {
					if _, ok := b.Attrs[gofastcore.AttrLayers]; ok || strings.Contains(b.Image.ID, "+") {
						t.Errorf("%v: %s, %v", images, b.Image.ID, b.Attrs)
					}
				}
			}
		})
	}
}

// Where there is no room for the picture of the layers, each is given as
// it would be alone.
func TestLayersWithoutRoom(t *testing.T) {
	data := layeredPage("", "")
	whole := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData})
	if n := len(layerBlocks(&whole.Parts[0])); n != 1 {
		t.Fatalf("%d image blocks with room, want 1", n)
	}
	// Room for the layers, each of few pixels, and not for one of all.
	doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 240_000 / gofastcore.PictureWork}})
	blocks := layerBlocks(&doc.Parts[0])
	if len(blocks) != 3 {
		t.Fatalf("%d image blocks, want 3", len(blocks))
	}
	for _, b := range blocks {
		if b.Image.Data == nil || strings.Contains(b.Image.ID, "+") {
			t.Errorf("%s: %d bytes", b.Image.ID, len(b.Image.Data))
		}
	}
}

// A page whose layers are black and white is a PNG, and loses nothing: the
// paper in its gray, the ink black.
func TestLayersBlackAndWhite(t *testing.T) {
	data := synthDoc{
		Objects: []string{
			pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\xF0"),
			bitImage("/ImageMask true", stencilW, stencilH, stencilAt),
		},
		Pages: []synthPage{{
			MediaBox: fmt.Sprintf("[0 0 %d %d]", layerPageW, layerPageH),
			Content: fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q q 0 g %d 0 0 %d 0 0 cm /Im2 Do Q",
				layerPageW, layerPageH, layerPageW, layerPageH),
			Resources: "/XObject << /Im1 1 0 R /Im2 2 0 R >>",
		}},
	}.bytes()
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesData, gofastcore.ImagesMeta} {
		doc := mustExtract(t, data, &gofastcore.Options{Images: images})
		blocks := layerBlocks(&doc.Parts[0])
		if len(blocks) != 1 {
			t.Fatalf("%v: %d image blocks, want 1", images, len(blocks))
		}
		im := blocks[0].Image
		if im.ID != "obj-1+obj-2" || im.MIME != "image/png" || im.Width != stencilW || im.Height != stencilH {
			t.Fatalf("%v: %s, %s, %d by %d", images, im.ID, im.MIME, im.Width, im.Height)
		}
		if images != gofastcore.ImagesData {
			continue
		}
		img, err := png.Decode(bytes.NewReader(im.Data))
		if err != nil {
			t.Fatal(err)
		}
		if pal, ok := img.ColorModel().(color.Palette); !ok || len(pal) != 2 {
			t.Errorf("the PNG is of %T, want one of two tones", img.ColorModel())
		}
		for y := range stencilH {
			for x := range stencilW {
				want := uint32(0xF0)
				if stencilAt(x, y) {
					want = 0
				}
				if r, g, b, _ := img.At(x, y).RGBA(); r>>8 != want || g != r || b != r {
					t.Fatalf("at %d, %d: %d, want %d", x, y, r>>8, want)
				}
			}
		}
	}
}

// A layer that an earlier page has given alone, as a mark that is on all
// pages can be, is a layer of the pages after it all the same, with data as
// without; and where there is no room for the picture of the layers, it has
// its data once.
func TestLayersGivenBefore(t *testing.T) {
	doc := synthDoc{Objects: []string{
		pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8", string(paperColour[:])),
		pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Mask 3 0 R", string(inkColour[:])),
		bitImage("/ImageMask true", inkW, inkH, inkAt),
	}}
	mark := "q 300 0 0 400 0 400 cm /Im2 Do Q"
	paper := fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im1 Do Q ", layerPageW, layerPageH)
	for i, content := range []string{mark, paper + mark, paper + mark, mark, paper + mark} {
		doc.Pages = append(doc.Pages, synthPage{MediaBox: fmt.Sprintf("[0 0 %d %d]", layerPageW, layerPageH),
			Content: fmt.Sprintf("BT 3 Tr /F1 12 Tf 100 700 Td (Page %d) Tj ET ", i+1) + content, Resources: "/XObject << /Im1 1 0 R /Im2 2 0 R >>"})
	}
	data := doc.bytes()
	const alone, both = "obj-2", "obj-1+obj-2"
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesData, gofastcore.ImagesMeta} {
		for _, workers := range []int{1, 4} {
			got := mustExtract(t, data, &gofastcore.Options{Images: images, Workers: workers})
			var pages [][]byte
			for i, want := range []string{alone, both, both, alone, both} {
				blocks := layerBlocks(&got.Parts[i])
				if len(blocks) != 1 || blocks[0].Image.ID != want {
					t.Fatalf("%v, %d workers, page %d: %d blocks, the first %s, want %s", images, workers, i+1, len(blocks), blocks[0].Image.ID, want)
				}
				if has := blocks[0].Image.Data != nil; has != (images == gofastcore.ImagesData && i != 3) {
					t.Errorf("%v, %d workers, page %d: data %v", images, workers, i+1, has)
				}
				if want == both {
					pages = append(pages, blocks[0].Image.Data)
				}
			}
			if !bytes.Equal(pages[0], pages[1]) || !bytes.Equal(pages[0], pages[2]) {
				t.Errorf("%v, %d workers: the same layers give other pictures", images, workers)
			}
		}
	}
	// Room for the layers, and not for the picture.
	got := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 240_000 / gofastcore.PictureWork}})
	with := map[string]int{}
	for i := range got.Parts {
		for _, b := range layerBlocks(&got.Parts[i]) {
			if strings.Contains(b.Image.ID, "+") {
				t.Errorf("page %d: %s", i+1, b.Image.ID)
			}
			if b.Image.Data != nil {
				with[b.Image.ID]++
			}
		}
		if got.Parts[i].Has(gofastcore.WarnLimitExceeded) {
			t.Errorf("page %d: %v", i+1, got.Parts[i].Warnings)
		}
	}
	if len(with) != 2 || with["obj-1"] != 1 || with[alone] != 1 {
		t.Errorf("without room the data is given %v times, want each once", with)
	}
}
