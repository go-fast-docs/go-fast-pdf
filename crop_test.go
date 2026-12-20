package gofastpdf

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestCutOf checks cutOf on images of the page: what the clip in force
// cuts off, in parts of the picture as it is stored. The corners of the
// picture's Quad are, in order: the end of its first column, the one
// opposite its first pixel, the end of its first row, and its first pixel
// (extract.Image.Quad, internal/extract/state.go).
func TestCutOf(t *testing.T) {
	// Upright, in the unit square.
	upright := extract.Quad{0, 0, 1, 0, 1, 1, 0, 1}
	// Turned a quarter turn to the left: its first row, at the top, runs
	// down the page's left side.
	quarter := extract.Quad{0, 0, 0, 1, -1, 1, -1, 0}
	for _, c := range []struct {
		name string
		img  extract.Image
		want corepicture.Cut
	}{
		{"no clip", extract.Image{Quad: upright, Width: 4, Height: 2}, corepicture.Cut{}},
		{"a clip that covers the picture", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0, 1, 1}, Clipped: true}, corepicture.Cut{}},
		{"a clip on the left half", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0, 0.5, 1}, Clipped: true}, corepicture.Cut{Right: 0.5}},
		{"turned a quarter, a clip on the left of the page", extract.Image{Quad: quarter, Width: 4, Height: 2, Clip: [4]float64{-0.5, 0, 0.5, 1}, Clipped: true}, corepicture.Cut{Top: 0.5}},
		{"a clip beside the picture", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{2, 2, 3, 3}, Clipped: true}, corepicture.Cut{Left: 1, Bottom: 1}},
		{"a picture that tiles", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0, 0.5, 1}, Clipped: true, Tiled: true}, corepicture.Cut{}},
		{"a picture of no area", extract.Image{Quad: extract.Quad{}, Width: 4, Height: 2, Clip: [4]float64{0, 0, 1, 1}, Clipped: true}, corepicture.Cut{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := cutOf(&c.img); got != c.want {
				t.Errorf("cutOf = %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestImageCrop: a page that draws a picture through a clip states in
// Image.Crop what the clip cuts off, and the picture is given whole. The
// clip lets the left half of a 4 by 2 pixel picture show; with ImagesMeta
// and with ImagesData the crop is the right half, the size is the stored
// one and the ID has no crop, and with ImagesData the data is the whole
// picture.
func TestImageCrop(t *testing.T) {
	const dict = "/Type /XObject /Subtype /Image /Width 4 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8"
	const px = "\x00\x40\x80\xc0\x00\x00\x00\x00"
	page := func(content string) []byte {
		b := pdftest.New()
		b.Add(pdftest.Stream(dict, px))
		return pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: content, Resources: "/XObject << /Im0 1 0 R >>"}).Bytes()
	}
	// The clip is a rectangle over the left half of the picture's area.
	clipped := "q 0 0 50 100 re W n q 100 0 0 100 0 0 cm /Im0 Do Q Q"
	plain := "q 100 0 0 100 0 0 cm /Im0 Do Q"
	crop := &gofastcore.ImageCrop{Right: 0.5, Width: 4, Height: 2}
	for _, c := range []struct {
		name, content string
		want          *gofastcore.ImageCrop
	}{
		{"a picture half shown", clipped, crop},
		{"a picture wholly shown", plain, nil},
	} {
		for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
			data := page(c.content)
			doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: mode})
			if err != nil {
				t.Fatal(err)
			}
			var img *gofastcore.Image
			for i := range doc.Parts[0].Blocks {
				if doc.Parts[0].Blocks[i].Kind == gofastcore.KindImage {
					img = doc.Parts[0].Blocks[i].Image
				}
			}
			if img == nil {
				t.Fatalf("%s, %d: no image block", c.name, mode)
			}
			if c.want == nil {
				if img.Crop != nil {
					t.Errorf("%s, %d: Crop = %+v, want nil", c.name, mode, img.Crop)
				}
			} else if img.Crop == nil || *img.Crop != *c.want {
				t.Errorf("%s, %d: Crop = %+v, want %+v", c.name, mode, img.Crop, c.want)
			}
			if img.Width != 4 || img.Height != 2 {
				t.Errorf("%s, %d: size %d by %d, want 4 by 2", c.name, mode, img.Width, img.Height)
			}
			if strings.Contains(img.ID, "-crop") {
				t.Errorf("%s, %d: ID %q says it is cropped", c.name, mode, img.ID)
			}
			if mode == gofastcore.ImagesData {
				got, err := png.Decode(bytes.NewReader(img.Data))
				if err != nil {
					t.Errorf("%s: %v", c.name, err)
				} else if b := got.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
					t.Errorf("%s: data %v, want 4 by 2 pixels", c.name, b)
				}
			}
		}
	}
}
