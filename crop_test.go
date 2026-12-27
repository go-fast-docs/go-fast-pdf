// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"math"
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
	// Turned a quarter to the right: its first row runs down the page's
	// right side, its first column to the left.
	turn90 := extract.Quad{0, 0, 0, -1, 1, -1, 1, 0}
	// Turned half round: its first row runs to the left, its first column up.
	turn180 := extract.Quad{0, 0, -1, 0, -1, -1, 0, -1}
	// Turned three quarters: the same as quarter, turned a quarter to the left.
	turn270 := extract.Quad{0, 0, 0, 1, -1, 1, -1, 0}
	// Mirrored left to right: its first row runs to the left.
	mirror := extract.Quad{0, 0, -1, 0, -1, 1, 0, 1}
	// Sheared: its top row is shifted one to the right.
	sheared := extract.Quad{0, 0, 1, 0, 2, 1, 1, 1}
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
		// A clip on each single side of an upright picture: the picture is
		// 4 by 2, and a quarter of a side is 0.25 in parts of it.
		{"a clip on the left side", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0.25, 0, 1, 1}, Clipped: true}, corepicture.Cut{Left: 0.25}},
		{"a clip on the right side", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0, 0.75, 1}, Clipped: true}, corepicture.Cut{Right: 0.25}},
		{"a clip on the top side", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0, 1, 0.75}, Clipped: true}, corepicture.Cut{Top: 0.25}},
		{"a clip on the bottom side", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0.25, 1, 1}, Clipped: true}, corepicture.Cut{Bottom: 0.25}},
		{"a clip on two sides", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0.25, 0, 1, 0.75}, Clipped: true}, corepicture.Cut{Left: 0.25, Top: 0.25}},
		{"a clip on all four sides", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0.25, 0.25, 0.75, 0.75}, Clipped: true}, corepicture.Cut{Left: 0.25, Top: 0.25, Right: 0.25, Bottom: 0.25}},
		// What shows is less than one pixel: the pixel in the middle of the
		// part 0.30 to 0.32 of the width is kept (0.25 to 0.5 of it), so the
		// cut is a quarter on the left and a half on the right.
		{"a clip that shows less than a pixel", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0.30, 0, 0.32, 1}, Clipped: true}, corepicture.Cut{Left: 0.25, Right: 0.5}},
		// The clip touches the picture only along its right edge: nothing of
		// it shows, which cutOf states as a left side of 1.
		{"a clip that touches only the edge", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{1, 0, 2, 1}, Clipped: true}, corepicture.Cut{Left: 1}},
		{"clipped off, with a clip", extract.Image{Quad: upright, Width: 4, Height: 2, Clip: [4]float64{0, 0, 0.5, 1}}, corepicture.Cut{}},
		// A Quad with no area of a number: nothing is cut.
		{"NaN in the quad", extract.Image{Quad: extract.Quad{math.NaN(), 0, 1, 0, 1, 1, 0, 1}, Width: 4, Height: 2, Clip: [4]float64{0, 0, 1, 1}, Clipped: true}, corepicture.Cut{}},
		{"Inf in the quad", extract.Image{Quad: extract.Quad{0, 0, 1, 0, math.Inf(1), 1, 0, 1}, Width: 4, Height: 2, Clip: [4]float64{0, 0, 1, 1}, Clipped: true}, corepicture.Cut{}},
		// Turned and mirrored, a clip on one side of the page cuts the
		// right side of the stored picture (its last column), wherever that
		// side is drawn: at the top for a quarter turn to the right, at the
		// right for half a turn and for a mirror, at the bottom for a
		// quarter turn to the left.
		{"turned 90 degrees, clipped at the top of the page", extract.Image{Quad: turn90, Width: 4, Height: 2, Clip: [4]float64{0, -0.5, 1, 0}, Clipped: true}, corepicture.Cut{Right: 0.5}},
		{"turned 180 degrees, clipped at the right of the page", extract.Image{Quad: turn180, Width: 4, Height: 2, Clip: [4]float64{-0.5, -1, 0, 0}, Clipped: true}, corepicture.Cut{Right: 0.5}},
		{"turned 270 degrees, clipped at the bottom of the page", extract.Image{Quad: turn270, Width: 4, Height: 2, Clip: [4]float64{-1, 0, 0, 0.5}, Clipped: true}, corepicture.Cut{Right: 0.5}},
		{"mirrored, clipped at the right of the page", extract.Image{Quad: mirror, Width: 4, Height: 2, Clip: [4]float64{-0.5, 0, 0, 1}, Clipped: true}, corepicture.Cut{Right: 0.5}},
		// Sheared, a clip over the left of the page leaves only the bottom
		// right triangle of the picture: the smallest rectangle along rows
		// and columns around it is from 0.5 to 1 of the columns and from 0
		// to 0.5 of the rows, so the top and the right half are cut.
		{"sheared, a clip over a corner", extract.Image{Quad: sheared, Width: 4, Height: 2, Clip: [4]float64{0, 0, 0.5, 1}, Clipped: true}, corepicture.Cut{Top: 0.5, Right: 0.5}},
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

// The image used by the on-page tests: a 4 by 2 gray picture, object 1.
const (
	imgDict = "/Type /XObject /Subtype /Image /Width 4 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8"
	imgPx   = "\x00\x40\x80\xc0\x00\x00\x00\x00"
	imgDraw = "q 100 0 0 100 0 0 cm /Im0 Do Q"
)

// imagePage builds a one-page document whose objects are the given object
// bodies (object 1 is the image for the cases that draw /Im0) and whose
// page has the given content and resources.
func imagePage(t *testing.T, objects []string, content, resources string) []byte {
	t.Helper()
	b := pdftest.New()
	for _, o := range objects {
		b.Add(o)
	}
	return pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: content, Resources: resources}).Bytes()
}

// pageImages extracts the one page of data and returns its document and
// its image blocks.
func pageImages(t *testing.T, data []byte, mode gofastcore.ImageMode) (*gofastcore.Document, []*gofastcore.Image) {
	t.Helper()
	doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: mode})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Parts) != 1 {
		t.Fatalf("%d parts, want 1", len(doc.Parts))
	}
	var imgs []*gofastcore.Image
	for i := range doc.Parts[0].Blocks {
		if doc.Parts[0].Blocks[i].Kind == gofastcore.KindImage {
			imgs = append(imgs, doc.Parts[0].Blocks[i].Image)
		}
	}
	return doc, imgs
}

// TestImageCropOnPage states Image.Crop for clips of every kind, through
// Extract, with ImagesMeta and with ImagesData (which must state the same
// crop). The picture is drawn whole in every case, and the crop is stated,
// not done.
func TestImageCropOnPage(t *testing.T) {
	img := pdftest.Stream(imgDict, imgPx) // object 1
	// A form whose box [0 0 50 100] clips the picture it draws to its left
	// half.
	form := pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 50 100] /Resources << /XObject << /Im0 1 0 R >> >>", imgDraw)
	// A tiling pattern whose cell draws the picture.
	pattern := pdftest.Stream("/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 20 20] /XStep 20 /YStep 20 /Resources << /XObject << /Im0 1 0 R >> >>", "q 20 0 0 20 0 0 cm /Im0 Do Q")

	cases := []struct {
		name       string
		objects    []string
		content    string
		resources  string
		want       *gofastcore.ImageCrop
		checkWhole bool // with ImagesData, the data is the whole 4 by 2 picture
	}{
		{"a clip on the left side", []string{img}, "q 25 0 75 100 re W n " + imgDraw + " Q", "/XObject << /Im0 1 0 R >>", &gofastcore.ImageCrop{Left: 0.25, Width: 4, Height: 2}, false},
		{"a clip on the right side", []string{img}, "q 0 0 75 100 re W n " + imgDraw + " Q", "/XObject << /Im0 1 0 R >>", &gofastcore.ImageCrop{Right: 0.25, Width: 4, Height: 2}, false},
		{"a clip on the top side", []string{img}, "q 0 0 100 75 re W n " + imgDraw + " Q", "/XObject << /Im0 1 0 R >>", &gofastcore.ImageCrop{Top: 0.25, Width: 4, Height: 2}, false},
		{"a clip on the bottom side", []string{img}, "q 0 25 100 75 re W n " + imgDraw + " Q", "/XObject << /Im0 1 0 R >>", &gofastcore.ImageCrop{Bottom: 0.25, Width: 4, Height: 2}, false},
		{"a clip of less than half a pixel", []string{img}, "q 2 0 98 100 re W n " + imgDraw + " Q", "/XObject << /Im0 1 0 R >>", nil, false},
		{"the box of a form", []string{img, form}, "q 1 0 0 1 0 0 cm /Fm0 Do Q", "/XObject << /Fm0 2 0 R >>", &gofastcore.ImageCrop{Right: 0.5, Width: 4, Height: 2}, false},
		{"a clip inside another", []string{img}, "q 0 0 75 100 re W n q 25 0 75 100 re W n " + imgDraw + " Q Q", "/XObject << /Im0 1 0 R >>", &gofastcore.ImageCrop{Left: 0.25, Right: 0.25, Width: 4, Height: 2}, false},
		{"a clip that lets nothing show", []string{img}, "q 200 0 100 100 re W n " + imgDraw + " Q", "/XObject << /Im0 1 0 R >>", &gofastcore.ImageCrop{Left: 1, Width: 4, Height: 2}, true},
		{"an inline image under a clip", nil, "q 0 0 50 100 re W n q 100 0 0 100 0 0 cm BI /W 4 /H 2 /CS /G /BPC 8 ID \x00\x40\x80\xc0\x00\x00\x00\x00 EI Q Q", "", &gofastcore.ImageCrop{Right: 0.5, Width: 4, Height: 2}, false},
		{"a pattern cell under a clip", []string{img, pattern}, "q 0 0 60 60 re W n /Pattern cs /P1 scn 10 10 100 20 re f Q", "/Pattern << /P1 2 0 R >>", nil, false},
	}

	for _, c := range cases {
		for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
			data := imagePage(t, c.objects, c.content, c.resources)
			_, imgs := pageImages(t, data, mode)
			if len(imgs) != 1 {
				t.Errorf("%s, %d: %d image blocks, want 1", c.name, mode, len(imgs))
				continue
			}
			got := imgs[0]
			if c.want == nil {
				if got.Crop != nil {
					t.Errorf("%s, %d: Crop = %+v, want nil", c.name, mode, got.Crop)
				}
			} else if got.Crop == nil || *got.Crop != *c.want {
				t.Errorf("%s, %d: Crop = %+v, want %+v", c.name, mode, got.Crop, c.want)
			}
			if c.checkWhole && mode == gofastcore.ImagesData {
				if d, err := png.Decode(bytes.NewReader(got.Data)); err != nil {
					t.Errorf("%s: %v", c.name, err)
				} else if b := d.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
					t.Errorf("%s: data %v, want 4 by 2 pixels", c.name, b)
				}
			}
		}
	}

	// A picture turned a quarter turn (the matrix maps the unit square so
	// its first row runs up the page and its first column to the right, at
	// [0 100] by [0 100]): a clip over the left of the page cuts the
	// picture's bottom half. The crop is stated in the pixels it is stored
	// with (Width 4, Height 2) though the picture on the page is 2 by 4
	// (Image.Width and Image.Height, the shown size), and its ID has the
	// position "-r270".
	t.Run("a picture turned a quarter turn", func(t *testing.T) {
		const content = "q 0 0 50 100 re W n q 0 100 -100 0 100 0 cm /Im0 Do Q Q"
		wantCrop := &gofastcore.ImageCrop{Bottom: 0.5, Width: 4, Height: 2}
		for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
			data := imagePage(t, []string{img}, content, "/XObject << /Im0 1 0 R >>")
			_, imgs := pageImages(t, data, mode)
			if len(imgs) != 1 {
				t.Fatalf("%d: %d image blocks, want 1", mode, len(imgs))
			}
			got := imgs[0]
			if got.Crop == nil || *got.Crop != *wantCrop {
				t.Errorf("%d: Crop = %+v, want %+v", mode, got.Crop, wantCrop)
			}
			if got.Width != 2 || got.Height != 4 {
				t.Errorf("%d: size %d by %d, want 2 by 4 (shown)", mode, got.Width, got.Height)
			}
			if got.ID != "obj-1-r270" {
				t.Errorf("%d: ID %q, want obj-1-r270", mode, got.ID)
			}
			if strings.Contains(got.ID, "-crop") {
				t.Errorf("%d: ID %q says it is cropped", mode, got.ID)
			}
		}
	})

	// The same image drawn whole and clipped: two blocks, the same ID
	// (the crop changes neither the ID nor the data), one crop nil and one
	// the cut, and with ImagesData the first block holds the whole picture.
	t.Run("the same image whole and clipped", func(t *testing.T) {
		const content = imgDraw + " q 0 0 50 100 re W n " + imgDraw + " Q"
		wantCrop := &gofastcore.ImageCrop{Right: 0.5, Width: 4, Height: 2}
		for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
			data := imagePage(t, []string{img}, content, "/XObject << /Im0 1 0 R >>")
			_, imgs := pageImages(t, data, mode)
			if len(imgs) != 2 {
				t.Fatalf("%d: %d image blocks, want 2", mode, len(imgs))
			}
			var whole, clipped *gofastcore.Image
			for _, im := range imgs {
				if im.Crop == nil {
					whole = im
				} else {
					clipped = im
				}
			}
			if whole == nil || clipped == nil {
				t.Fatalf("%d: crops %+v, %+v", mode, imgs[0].Crop, imgs[1].Crop)
			}
			if clipped.Crop == nil || *clipped.Crop != *wantCrop {
				t.Errorf("%d: clipped Crop = %+v, want %+v", mode, clipped.Crop, wantCrop)
			}
			if whole.ID != "obj-1" || clipped.ID != "obj-1" {
				t.Errorf("%d: IDs %q and %q, want obj-1 for both", mode, whole.ID, clipped.ID)
			}
			if mode == gofastcore.ImagesData {
				if d, err := png.Decode(bytes.NewReader(whole.Data)); err != nil {
					t.Errorf("whole: %v", err)
				} else if b := d.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
					t.Errorf("whole data %v, want 4 by 2", b)
				}
				// The second block shares the ID and its data; per go-fast-core
				// only the first block of an ID is guaranteed to have it.
				if clipped.Data != nil {
					if d, err := png.Decode(bytes.NewReader(clipped.Data)); err != nil {
						t.Errorf("clipped: %v", err)
					} else if b := d.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
						t.Errorf("clipped data %v, want 4 by 2", b)
					}
				}
			}
		}
	})
}

// TestImageCropJSON: the document marshalled with encoding/json states the
// crop as an object with the sides left, top, right and bottom (a zero side
// omitted) and the stored size, and no crop key for the picture shown whole.
func TestImageCropJSON(t *testing.T) {
	const content = imgDraw + " q 0 0 50 100 re W n " + imgDraw + " Q"
	data := imagePage(t, []string{pdftest.Stream(imgDict, imgPx)}, content, "/XObject << /Im0 1 0 R >>")
	doc, imgs := pageImages(t, data, gofastcore.ImagesMeta)
	if len(imgs) != 2 {
		t.Fatalf("%d image blocks, want 2", len(imgs))
	}
	var whole, clipped *gofastcore.Image
	for _, im := range imgs {
		if im.Crop == nil {
			whole = im
		} else {
			clipped = im
		}
	}
	if whole == nil || clipped == nil {
		t.Fatalf("crops %+v, %+v", imgs[0].Crop, imgs[1].Crop)
	}
	// The crop object omits the zero sides (left, top and bottom here) and
	// has right, width and height.
	const wantCrop = `{"right":0.5,"width":4,"height":2}`
	if got, err := json.Marshal(clipped.Crop); err != nil || string(got) != wantCrop {
		t.Errorf("crop JSON = %s, %v; want %s", got, err, wantCrop)
	}
	docJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(docJSON, []byte(`"crop":`+wantCrop)) {
		t.Errorf("document JSON has no crop object %s: %s", wantCrop, docJSON)
	}
	if n := bytes.Count(docJSON, []byte(`"crop":`)); n != 1 {
		t.Errorf("%d crop keys in the document, want 1", n)
	}
	if wholeJSON, err := json.Marshal(whole); err != nil || bytes.Contains(wholeJSON, []byte("crop")) {
		t.Errorf("whole image JSON has a crop: %s, %v", wholeJSON, err)
	}
}
