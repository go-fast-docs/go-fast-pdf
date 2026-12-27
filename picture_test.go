// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // the pictures given as JPEG
	"image/png"
	"math"
	"os"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The data of an image is the picture as the page shows it: upright, in
// its colours and with its mask.

// The picture of these tests is of 64 by 48 pixels, in four columns and
// three rows of squares of different colours: no two of its eight
// positions are the same.
const picW, picH, square = 64, 48, 16

func squareAt(x, y int) int { return y/square*4 + x/square }

func colourAt(x, y int) color.NRGBA {
	i := squareAt(x, y)
	return color.NRGBA{uint8(40 + 18*i), uint8(230 - 15*i), uint8(60 + 70*(i%3)), 255}
}

func grayAt(x, y int) color.NRGBA {
	g := uint8(20 + 18*squareAt(x, y))
	return color.NRGBA{g, g, g, 255}
}

// bwAt is black where the bit of the square is set.
func bwAt(x, y int) color.NRGBA {
	if 0b0110_0010_1011>>squareAt(x, y)&1 != 0 {
		return color.NRGBA{0, 0, 0, 255}
	}
	return color.NRGBA{255, 255, 255, 255}
}

// maskedAt is colourAt with three squares left out.
func maskedAt(x, y int) color.NRGBA {
	c := colourAt(x, y)
	if i := squareAt(x, y); i == 0 || i == 5 || i == 6 {
		c.A = 0
	}
	return c
}

// rows writes the samples of the picture, each row from a new byte.
func rows(bits int, at func(x, y int) []uint32) string {
	var out []byte
	for y := range picH {
		acc, n := uint32(0), 0
		for x := range picW {
			for _, v := range at(x, y) {
				if acc, n = acc<<bits|v, n+bits; n == 8 {
					out, acc, n = append(out, byte(acc)), 0, 0
				}
			}
		}
		if n > 0 {
			out = append(out, byte(acc<<(8-n)))
		}
	}
	return string(out)
}

func rgbRows() string {
	return rows(8, func(x, y int) []uint32 {
		c := colourAt(x, y)
		return []uint32{uint32(c.R), uint32(c.G), uint32(c.B)}
	})
}

func maskRows() string { // of 8 bits
	return rows(8, func(x, y int) []uint32 { return []uint32{uint32(maskedAt(x, y).A)} })
}

const picDict = "/Type /XObject /Subtype /Image /Width 64 /Height 48 "

func softMask() string {
	return pdftest.Stream(picDict+"/ColorSpace /DeviceGray /BitsPerComponent 8", maskRows())
}

// ycc returns a colour as the YCbCr that a JPEG holds of it.
func ycc(c color.NRGBA) [4]uint8 {
	y, cb, cr := color.RGBToYCbCr(c.R, c.G, c.B)
	return [4]uint8{y, cb, cr}
}

func rgbJPEG(at func(x, y int) color.NRGBA) pdftest.JPEG {
	return pdftest.JPEG{Width: picW, Height: picH, Components: 3, JFIF: true, At: func(x, y int) [4]uint8 { return ycc(at(x, y)) }}
}

func grayJPEG(at func(x, y int) uint8) pdftest.JPEG {
	return pdftest.JPEG{Width: picW, Height: picH, Components: 1, At: func(x, y int) [4]uint8 { return [4]uint8{at(x, y)} }}
}

// inks returns the inks of a pixel of the CMYK pictures, without black.
func inks(c color.NRGBA) [4]uint8 { return [4]uint8{255 - c.R, 255 - c.G, 255 - c.B, 0} }

// printed returns the colour that inks are shown in: between those of
// the solid inks.
func printed(v [4]uint8) color.NRGBA {
	solids := [8][3]float64{{255, 255, 255}, {0, 160, 229}, {237, 32, 131}, {36, 52, 132}, {255, 236, 0}, {0, 145, 79}, {229, 37, 52}, {29, 27, 21}}
	var a [4]float64
	for i, tone := range [4]float64{0.12, 0.12, 0.08, 0.24} {
		x := float64(v[i]) / 255
		a[i] = x - tone*x*(1-x)
	}
	var sum [3]float64
	for i, solid := range solids {
		w := 1 - a[3]
		for ink := range 3 {
			if i>>ink&1 == 1 {
				w *= a[ink]
			} else {
				w *= 1 - a[ink]
			}
		}
		for j := range sum {
			sum[j] += w * solid[j]
		}
	}
	return color.NRGBA{uint8(sum[0] + 0.5), uint8(sum[1] + 0.5), uint8(sum[2] + 0.5), 255}
}

// printedAt is colourAt as the CMYK pictures show it, and printedMaskedAt
// maskedAt.
func printedAt(x, y int) color.NRGBA { return printed(inks(colourAt(x, y))) }

func printedMaskedAt(x, y int) color.NRGBA {
	c := printedAt(x, y)
	c.A = maskedAt(x, y).A
	return c
}

func cmykJPEG(inverted bool, adobe *byte) pdftest.JPEG {
	return pdftest.JPEG{Width: picW, Height: picH, Components: 4, Adobe: adobe, At: func(x, y int) [4]uint8 {
		v := inks(colourAt(x, y))
		if inverted {
			for i := range v {
				v[i] = 255 - v[i]
			}
		}
		if adobe != nil && *adobe == 2 {
			// The three inks as the YCbCr of their opposites.
			k := v[3]
			v = ycc(color.NRGBA{255 - v[0], 255 - v[1], 255 - v[2], 255})
			v[3] = k
		}
		return v
	}}
}

type pictureCase struct {
	name    string
	objects []string // the first is the image
	at      func(x, y int) color.NRGBA
	mime    string
	// file is set where the image drawn upright is given as the bytes of
	// its JPEG.
	file []byte
	// w and h are the size of the picture where its mask is finer than it
	// is; 0 for 64 by 48.
	w, h int
}

func dct(dict string, j pdftest.JPEG) string {
	return pdftest.Stream(picDict+"/BitsPerComponent 8 /Filter /DCTDecode "+dict, string(j.Bytes()))
}

func pictureCases() []pictureCase {
	pal := "<" + fmt.Sprintf("%x", func() (b []byte) {
		for i := range 12 {
			c := colourAt(i%4*square, i/4*square)
			b = append(b, c.R, c.G, c.B)
		}
		return b
	}()) + ">"
	index := func(x, y int) []uint32 { return []uint32{uint32(squareAt(x, y))} }
	bit := func(x, y int) []uint32 { return []uint32{uint32(bwAt(x, y).R & 1)} }
	stencil := pdftest.Stream(picDict+"/ImageMask true", rows(1, func(x, y int) []uint32 { return []uint32{uint32(1 - maskedAt(x, y).A&1)} }))
	plain, masked := rgbJPEG(colourAt), rgbJPEG(colourAt)
	gray := grayJPEG(func(x, y int) uint8 { return grayAt(x, y).R })
	spot := "/ColorSpace [/Separation /Black /DeviceGray << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >>] "
	const png, jpg = "image/png", "image/jpeg"
	return []pictureCase{
		{name: "RGB samples", objects: []string{pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8", rgbRows())}, at: colourAt, mime: png},
		{name: "gray samples", objects: []string{pdftest.Stream(picDict+"/ColorSpace /DeviceGray /BitsPerComponent 8",
			rows(8, func(x, y int) []uint32 { return []uint32{uint32(grayAt(x, y).R)} }))}, at: grayAt, mime: png},
		{name: "colours of a table, of 4 bits", objects: []string{pdftest.Stream(picDict+"/ColorSpace [/Indexed /DeviceRGB 11 "+pal+"] /BitsPerComponent 4", rows(4, index))}, at: colourAt, mime: png},
		{name: "colours of a table, of 8 bits", objects: []string{pdftest.Stream(picDict+"/ColorSpace [/Indexed /DeviceRGB 11 "+pal+"] /BitsPerComponent 8", rows(8, index))}, at: colourAt, mime: png},
		{name: "black and white", objects: []string{pdftest.Stream(picDict+"/ColorSpace /DeviceGray /BitsPerComponent 1", rows(1, bit))}, at: bwAt, mime: png},
		{name: "a stencil", objects: []string{pdftest.Stream(picDict+"/ImageMask true", rows(1, bit))}, at: bwAt, mime: png},
		{name: "an ink, of 8 bits", objects: []string{pdftest.Stream(picDict+spot+"/BitsPerComponent 8",
			rows(8, func(x, y int) []uint32 { return []uint32{255 - uint32(grayAt(x, y).R)} }))}, at: grayAt, mime: png},
		{name: "RGB samples with a soft mask", objects: []string{pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8 /SMask 2 0 R", rgbRows()), softMask()}, at: maskedAt, mime: png},

		{name: "JPEG", objects: []string{dct("/ColorSpace /DeviceRGB", plain)}, at: colourAt, mime: jpg, file: plain.Bytes()},
		{name: "JPEG, its colour space left out", objects: []string{dct("", plain)}, at: colourAt, mime: jpg, file: plain.Bytes()},
		{name: "JPEG with no end", objects: []string{dct("/ColorSpace /DeviceRGB", func() pdftest.JPEG { j := plain; j.NoEnd = true; return j }())}, at: colourAt, mime: jpg,
			file: func() []byte { j := plain; j.NoEnd = true; return j.Bytes() }()},
		{name: "progressive JPEG", objects: []string{dct("/ColorSpace /DeviceRGB", func() pdftest.JPEG { j := plain; j.Progressive, j.Scans = true, 3; return j }())}, at: colourAt, mime: jpg,
			file: func() []byte { j := plain; j.Progressive, j.Scans = true, 3; return j.Bytes() }()},
		{name: "gray JPEG", objects: []string{dct("/ColorSpace /DeviceGray /Decode [0 1]", gray)}, at: grayAt, mime: jpg, file: gray.Bytes()},
		{name: "gray JPEG inverted by Decode", objects: []string{dct("/ColorSpace /DeviceGray /Decode [1 0]", grayJPEG(func(x, y int) uint8 { return 255 - grayAt(x, y).R }))}, at: grayAt, mime: jpg},
		{name: "gray JPEG of an ink", objects: []string{dct(spot, grayJPEG(func(x, y int) uint8 { return 255 - grayAt(x, y).R }))}, at: grayAt, mime: jpg},
		{name: "gray JPEG of an ink in colour", objects: []string{dct("/ColorSpace [/Separation /Red /DeviceRGB << /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [1 0 0] /N 1 >>]",
			grayJPEG(func(x, y int) uint8 { return grayAt(x, y).R }))}, at: func(x, y int) color.NRGBA {
			v := 255 - grayAt(x, y).R
			return color.NRGBA{255, v, v, 255}
		}, mime: jpg},
		{name: "RGB JPEG inverted by Decode", objects: []string{dct("/ColorSpace /DeviceRGB /Decode [1 0 1 0 1 0]", rgbJPEG(func(x, y int) color.NRGBA {
			c := colourAt(x, y)
			return color.NRGBA{255 - c.R, 255 - c.G, 255 - c.B, 255}
		}))}, at: colourAt, mime: jpg},

		{name: "CMYK JPEG, no marker", objects: []string{dct("/ColorSpace /DeviceCMYK", cmykJPEG(false, nil))}, at: printedAt, mime: jpg},
		{name: "CMYK JPEG, no marker, inverted by Decode", objects: []string{dct("/ColorSpace /DeviceCMYK /Decode [1 0 1 0 1 0 1 0]", cmykJPEG(true, nil))}, at: printedAt, mime: jpg},
		{name: "CMYK JPEG, Adobe's marker", objects: []string{dct("/ColorSpace /DeviceCMYK", cmykJPEG(false, new(byte(0))))}, at: printedAt, mime: jpg},
		{name: "CMYK JPEG, Adobe's marker, inverted by Decode", objects: []string{dct("/ColorSpace /DeviceCMYK /Decode [1 0 1 0 1 0 1 0]", cmykJPEG(true, new(byte(0))))}, at: printedAt, mime: jpg},
		{name: "YCCK JPEG", objects: []string{dct("/ColorSpace [/ICCBased << /N 4 >>]", cmykJPEG(false, new(byte(2))))}, at: printedAt, mime: jpg},
		{name: "YCCK JPEG inverted by Decode", objects: []string{dct("/ColorSpace /DeviceCMYK /Decode [1 0 1 0 1 0 1 0]", cmykJPEG(true, new(byte(2))))}, at: printedAt, mime: jpg},
		{name: "YCCK JPEG, said by ColorTransform", objects: []string{dct("/ColorSpace /DeviceCMYK /DecodeParms << /ColorTransform 1 >>",
			func() pdftest.JPEG { j := cmykJPEG(false, new(byte(2))); j.Adobe = nil; return j }())}, at: printedAt, mime: jpg},

		{name: "JPEG of RGB, said by Adobe's marker", objects: []string{dct("/ColorSpace /DeviceRGB", rawJPEG(pdftest.JPEG{Adobe: new(byte(0))}))}, at: colourAt, mime: jpg,
			file: rawJPEG(pdftest.JPEG{Adobe: new(byte(0))}).Bytes()},
		{name: "JPEG of RGB, said by the names", objects: []string{dct("/ColorSpace /DeviceRGB", rawJPEG(pdftest.JPEG{IDs: "RGB"}))}, at: colourAt, mime: jpg,
			file: rawJPEG(pdftest.JPEG{IDs: "RGB"}).Bytes()},
		{name: "JPEG of RGB, said by ColorTransform alone", objects: []string{dct("/ColorSpace /DeviceRGB /DecodeParms [<< /ColorTransform 0 >>]", rawJPEG(pdftest.JPEG{}))}, at: colourAt, mime: jpg},
		{name: "JPEG of RGB, JFIF's marker against Adobe's", objects: []string{dct("/ColorSpace /DeviceRGB", rawJPEG(pdftest.JPEG{JFIF: true, Adobe: new(byte(0))}))}, at: colourAt, mime: jpg},

		{name: "JPEG with a soft mask", objects: []string{dct("/ColorSpace /DeviceRGB /SMask 2 0 R", masked), softMask()}, at: maskedAt, mime: png},
		{name: "JPEG with a JPEG as soft mask", objects: []string{dct("/ColorSpace /DeviceRGB /SMask 2 0 R", masked),
			dct("/ColorSpace /DeviceGray", grayJPEG(func(x, y int) uint8 { return maskedAt(x, y).A }))}, at: maskedAt, mime: png},
		{name: "JPEG with a stencil mask", objects: []string{dct("/ColorSpace /DeviceRGB /Mask 2 0 R", masked), stencil}, at: maskedAt, mime: png},
		{name: "JPEG with colours left out", objects: []string{dct("/ColorSpace /DeviceGray /Mask [18 58]", gray)}, at: func(x, y int) color.NRGBA {
			c := grayAt(x, y)
			if c.R <= 58 {
				c.A = 0
			}
			return c
		}, mime: png},
		{name: "JPEG of RGB, by the names, with JFIF's marker, which is YCbCr", objects: []string{dct("/ColorSpace /DeviceRGB", func() pdftest.JPEG { j := plain; j.IDs = "RGB"; return j }())}, at: colourAt, mime: jpg,
			file: func() []byte { j := plain; j.IDs = "RGB"; return j.Bytes() }()},
		{name: "CMYK JPEG with a soft mask", objects: []string{dct("/ColorSpace /DeviceCMYK /SMask 2 0 R", cmykJPEG(false, new(byte(0)))), softMask()}, at: printedMaskedAt, mime: png},
	}
}

// rawJPEG is a JPEG whose components are red, green and blue.
func rawJPEG(j pdftest.JPEG) pdftest.JPEG {
	j.Width, j.Height, j.Components = picW, picH, 3
	j.At = func(x, y int) [4]uint8 { c := colourAt(x, y); return [4]uint8{c.R, c.G, c.B} }
	return j
}

// The eight positions, by the matrix that draws the picture in a box of
// 200 by 150 points, or of 150 by 200.
var positions = []struct{ name, cm string }{
	{"upright", "200 0 0 150 100 300"},
	{"half a turn", "-200 0 0 -150 300 450"},
	{"mirrored", "-200 0 0 150 300 300"},
	{"upside down", "200 0 0 -150 100 450"},
	{"a quarter turn", "0 200 -150 0 250 300"},
	{"three quarters", "0 -200 150 0 100 500"},
	{"transposed", "0 200 150 0 100 300"},
	{"transposed the other way", "0 -200 -150 0 250 500"},
}

// shownAs returns the picture of w by h pixels that a page of 612 by 792
// points, turned by rotate, shows of the picture stored by at: for each
// pixel, the place on the page, the place in the unit square the matrix
// places, and the pixel stored there. It has as many pixels as it.
func shownAs(cm string, rotate, w, h int, at func(x, y int) color.NRGBA) *image.NRGBA {
	var m [6]float64
	fmt.Sscan(cm, &m[0], &m[1], &m[2], &m[3], &m[4], &m[5])
	display := func(x, y float64) (float64, float64) {
		switch rotate {
		case 90: // clockwise: the left edge of the page goes to the top
			return y, x
		case 180:
			return 612 - x, y
		case 270:
			return 792 - y, 612 - x
		}
		return x, 792 - y
	}
	user := func(x, y float64) (float64, float64) {
		switch rotate {
		case 90:
			return y, x
		case 180:
			return 612 - x, y
		case 270:
			return 612 - y, 792 - x
		}
		return x, 792 - y
	}
	x0, y0 := display(m[4], m[5])
	x1, y1 := display(m[0]+m[2]+m[4], m[1]+m[3]+m[5])
	x0, x1, y0, y1 = min(x0, x1), max(x0, x1), min(y0, y1), max(y0, y1)
	sw, sh := w, h
	if across := math.Abs(m[0]) > math.Abs(m[1]); across != (rotate%180 == 0) {
		sw, sh = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	for y := range sh {
		for x := range sw {
			px, py := user(x0+(float64(x)+0.5)*(x1-x0)/float64(sw), y0+(float64(y)+0.5)*(y1-y0)/float64(sh))
			px, py = px-m[4], py-m[5]
			det := m[0]*m[3] - m[1]*m[2]
			u, v := (px*m[3]-py*m[2])/det, (py*m[0]-px*m[1])/det
			out.SetNRGBA(x, y, at(int(u*float64(w)), int((1-v)*float64(h))))
		}
	}
	return out
}

// samePicture compares the data of an image with what it should be.
func samePicture(t *testing.T, im *gofastcore.Image, want *image.NRGBA) {
	t.Helper()
	data := im.Data
	if im.MIME == "image/jpeg" {
		// Given as the file holds it, it may have no end, which other
		// decoders do without.
		data = append(data[:len(data):len(data)], 0xFF, 0xD9)
	}
	got, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%d bytes: %v", len(im.Data), err)
	}
	if "image/"+format != im.MIME {
		t.Errorf("%s said to be %s", format, im.MIME)
	}
	b := want.Bounds()
	if got.Bounds().Size() != b.Size() || im.Width != b.Dx() || im.Height != b.Dy() {
		t.Fatalf("%v, said to be %d by %d, want %v", got.Bounds(), im.Width, im.Height, b)
	}
	bad, first := 0, ""
	for y := range b.Dy() {
		for x := range b.Dx() {
			g, w := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA), want.NRGBAAt(x, y)
			if g.A == 0 && w.A == 0 || near(g, w, 4) {
				continue
			}
			if bad++; bad == 1 {
				first = fmt.Sprintf("at %d, %d: %v, want %v", x, y, g, w)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d pixels of %d are wrong; %s", bad, b.Dx()*b.Dy(), first)
	}
}

// onlyImage returns the one image of the first page.
func onlyImage(t *testing.T, doc *gofastcore.Document) *gofastcore.Image {
	t.Helper()
	var im *gofastcore.Image
	for i := range doc.Parts[0].Blocks {
		if b := &doc.Parts[0].Blocks[i]; b.Kind == gofastcore.KindImage {
			if im != nil {
				t.Fatal("more than one image")
			}
			im = b.Image
		}
	}
	if im == nil {
		t.Fatal("no image")
	}
	return im
}

// sameWithoutData checks that an image is described with ImagesMeta as
// it is with its data.
func sameWithoutData(t *testing.T, data []byte, im *gofastcore.Image) {
	t.Helper()
	meta := onlyImage(t, mustExtract(t, data, nil))
	if meta.ID != im.ID || meta.MIME != im.MIME || meta.Width != im.Width || meta.Height != im.Height {
		t.Errorf("without its data %s, %s, %d by %d; with it %s, %s, %d by %d",
			meta.ID, meta.MIME, meta.Width, meta.Height, im.ID, im.MIME, im.Width, im.Height)
	}
}

// TestPictureAsShown: each kind of image in each of the eight positions,
// on a page turned each way.
func TestPictureAsShown(t *testing.T) {
	cases := append(pictureCases(), finerCases()...)
	fax, err := os.ReadFile("internal/ccitt/testdata/g4.bin")
	if err != nil {
		t.Fatal(err)
	}
	pbm, err := os.ReadFile("internal/ccitt/testdata/image.pbm")
	if err != nil {
		t.Fatal(err)
	}
	const faxW, faxH = 203, 61
	pbm = pbm[len(pbm)-faxH*((faxW+7)/8):] // a 1 bit black
	cases = append(cases, pictureCase{name: "CCITT fax", mime: "image/png",
		objects: []string{pdftest.Stream("/Type /XObject /Subtype /Image /Width 203 /Height 61 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /CCITTFaxDecode /DecodeParms << /K -1 /Columns 203 /BlackIs1 true >>", string(fax))},
		at: func(x, y int) color.NRGBA {
			if pbm[y*((faxW+7)/8)+x/8]&(0x80>>(x%8)) != 0 {
				return color.NRGBA{0, 0, 0, 255}
			}
			return color.NRGBA{255, 255, 255, 255}
		}})
	rotates := []int{0, 90, 180, 270}
	if pdftest.RaceEnabled {
		rotates = rotates[:1] // one worker, and all eight positions
	}
	for _, c := range cases {
		w, h := picW, picH
		if c.name == "CCITT fax" {
			w, h = faxW, faxH
		}
		if c.w > 0 {
			w, h = c.w, c.h
		}
		t.Run(c.name, func(t *testing.T) {
			ids := map[string]string{}
			for _, rotate := range rotates {
				for _, p := range positions {
					t.Run(fmt.Sprintf("%s on a page turned by %d", p.name, rotate), func(t *testing.T) {
						data := synthDoc{Objects: c.objects, Pages: []synthPage{{Content: "q " + p.cm + " cm /Im1 Do Q",
							Resources: "/XObject << /Im1 1 0 R >>", Extra: fmt.Sprintf("/Rotate %d", rotate)}}}.bytes()
						doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData})
						im := onlyImage(t, doc)
						if im.MIME != c.mime || doc.Parts[0].Has(asStored) {
							t.Errorf("%s, want %s; %v", im.MIME, c.mime, doc.Parts[0].Warnings)
						}
						want := shownAs(p.cm, rotate, w, h, c.at)
						samePicture(t, im, want)
						sameWithoutData(t, data, im)
						upright := rotate == 0 && p.name == "upright"
						if upright && im.ID != "obj-1" {
							t.Errorf("ID %q", im.ID)
						}
						if c.file != nil && bytes.Equal(im.Data, c.file) != (im.ID == "obj-1") {
							t.Errorf("%s: %d bytes, the file has %d", im.ID, len(im.Data), len(c.file))
						}
						// One ID for each picture, and one picture for each.
						if was, ok := ids[im.ID]; ok && was != string(want.Pix) {
							t.Errorf("%s is two pictures", im.ID)
						}
						ids[im.ID] = string(want.Pix)
					})
				}
			}
			if len(ids) != 8 {
				t.Errorf("%d IDs for eight pictures", len(ids))
			}
		})
	}
}

// TestPictureInForms: the matrices of the forms around an image, and of
// the pattern whose cell it is in, turn it too. That of a pattern goes on
// from the start of the content that names it, not from where it fills.
func TestPictureInForms(t *testing.T) {
	image := pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8", rgbRows())
	form := func(matrix, resources, content string) string {
		return pdftest.Stream("/Type /XObject /Subtype /Form /BBox [-1000 -1000 1000 1000] /Matrix ["+matrix+"] /Resources << "+resources+" >>", content)
	}
	cell := func(matrix, content string) string {
		return pdftest.Stream("/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 64 48] /XStep 64 /YStep 48 /Matrix ["+matrix+"] /Resources << /XObject << /Im 1 0 R >> >>", content)
	}
	const fill = "/Pattern cs /P scn 100 300 200 150 re f"
	for _, c := range []struct {
		name    string
		objects []string
		content string
		want    string // a position
	}{
		{"a form turned", []string{image, form("0 1 -1 0 0 0", "/XObject << /Im 1 0 R >>", "q 200 0 0 150 0 0 cm /Im Do Q")}, "q 1 0 0 1 300 300 cm /Fm Do Q", "a quarter turn"},
		{"a form turned in one mirrored", []string{image, form("-1 0 0 1 0 0", "/XObject << /Fm 3 0 R >>", "/Fm Do"),
			form("0 1 -1 0 0 0", "/XObject << /Im 1 0 R >>", "q 200 0 0 150 0 0 cm /Im Do Q")}, "q 1 0 0 1 300 300 cm /Fm Do Q", "transposed"},
		{"a pattern upright", []string{image, cell("1 0 0 1 0 0", "q 64 0 0 48 0 0 cm /Im Do Q")}, fill, "upright"},
		{"a pattern upside down", []string{image, cell("1 0 0 -1 0 792", "q 64 0 0 48 0 0 cm /Im Do Q")}, fill, "upside down"},
		{"a pattern upside down with the image so too", []string{image, cell("1 0 0 -1 0 792", "q 64 0 0 -48 0 48 cm /Im Do Q")}, fill, "upright"},
		{"a pattern where the page is upside down", []string{image, cell("1 0 0 1 0 0", "q 64 0 0 48 0 0 cm /Im Do Q")},
			"q 1 0 0 -1 0 792 cm /Pattern cs /P scn 100 300 200 150 re f Q", "upright"},
		{"a pattern in a form upside down", []string{image, cell("1 0 0 1 0 0", "q 64 0 0 48 0 0 cm /Im Do Q"),
			form("1 0 0 -1 0 0", "/Pattern << /P 2 0 R >>", fill)}, "q 1 0 0 1 0 792 cm /Fn Do Q", "upside down"},
		// Listed at the larger of its two areas, as it is there.
		{"a pattern on the page, and larger in a form", []string{image, cell("1 0 0 1 0 0", "q 64 0 0 48 0 0 cm /Im Do Q"),
			form("-1 0 0 1 0 0", "/Pattern << /P 2 0 R >>", "/Pattern cs /P scn 0 0 300 300 re f")}, fill + " q 1 0 0 1 400 0 cm /Fn Do Q", "mirrored"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := synthDoc{Objects: c.objects, Pages: []synthPage{{Content: c.content, Resources: "/XObject << /Fm 2 0 R /Fn 3 0 R >> /Pattern << /P 2 0 R >>"}}}.bytes()
			for _, p := range positions {
				if p.name == c.want {
					im := onlyImage(t, mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData}))
					samePicture(t, im, shownAs(p.cm, 0, picW, picH, colourAt))
					sameWithoutData(t, data, im)
				}
			}
		})
	}
}

// TestPictureSlanted: a picture drawn at an angle is given in the nearest
// position, and one that is drawn with no size, or halfway, as it is
// stored.
func TestPictureSlanted(t *testing.T) {
	image := pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8", rgbRows())
	turned := func(degrees float64) string {
		s, c := math.Sincos(degrees * math.Pi / 180)
		return fmt.Sprintf("%.6f %.6f %.6f %.6f 300 300", 200*c, 200*s, -150*s, 150*c)
	}
	for _, c := range []struct{ cm, id string }{
		{turned(3), "obj-1"}, {turned(-40), "obj-1"}, {turned(45), "obj-1"}, {turned(50), "obj-1-r270"}, {turned(93), "obj-1-r270"},
		{turned(178), "obj-1-r180"}, {turned(225), "obj-1-r180"}, {turned(268), "obj-1-r90"},
		// Sheared: its rows along the page, its columns far from down it.
		{"200 0 300 150 100 300", "obj-1"},
		{"200 0 0 0 100 300", "obj-1"}, {"0 0 0 0 100 300", "obj-1"}, {"0 0 0 -150 100 300", "obj-1-m180"},
	} {
		data := synthDoc{Objects: []string{image}, Pages: []synthPage{{Content: "q " + c.cm + " cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}}}.bytes()
		if im := onlyImage(t, mustExtract(t, data, nil)); im.ID != c.id {
			t.Errorf("%s: %s, want %s", c.cm, im.ID, c.id)
		}
	}
}

// TestPictureDrawnAgain: the data of an image is given once for each
// position it is drawn in, under an ID of its own.
func TestPictureDrawnAgain(t *testing.T) {
	plain := rgbJPEG(colourAt)
	for _, c := range []struct {
		name  string
		image string
	}{
		{"samples", pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8", rgbRows())},
		{"JPEG", dct("/ColorSpace /DeviceRGB", plain)},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := func(at ...int) synthPage {
				var s strings.Builder
				for i, p := range at {
					fmt.Fprintf(&s, "q 1 0 0 1 0 %d cm %s cm /Im1 Do Q\n", -100*i, positions[p].cm)
				}
				return synthPage{Content: s.String(), Resources: "/XObject << /Im1 1 0 R >>"}
			}
			doc := mustExtract(t, synthDoc{Objects: []string{c.image}, Pages: []synthPage{page(1, 0), page(0, 1, 4), page(4, 0)}}.bytes(),
				&gofastcore.Options{Images: gofastcore.ImagesData, Workers: 1})
			var got []string
			for i := range doc.Parts {
				for _, b := range doc.Parts[i].Blocks {
					if b.Image == nil {
						continue
					}
					s := fmt.Sprintf("%s %dx%d", b.Image.ID, b.Image.Width, b.Image.Height)
					if b.Image.Data != nil {
						s += " data"
						at := map[string]int{"obj-1": 0, "obj-1-r180": 1, "obj-1-r270": 4}[b.Image.ID]
						samePicture(t, b.Image, shownAs(positions[at].cm, 0, picW, picH, colourAt))
					}
					got = append(got, s)
				}
			}
			want := "obj-1-r180 64x48 data, obj-1 64x48 data, obj-1 64x48, obj-1-r180 64x48, obj-1-r270 48x64 data, obj-1-r270 48x64, obj-1 64x48"
			if s := strings.Join(got, ", "); s != want {
				t.Errorf("%s\nwant %s", s, want)
			}
		})
	}
}

// TestPictureInline: an image in the content stream is shown as any
// other, and its ID is that of its place.
func TestPictureInline(t *testing.T) {
	data := onePage("q 0 200 -150 0 250 300 cm BI /W 64 /H 48 /CS /RGB /BPC 8 ID " + rgbRows() + " EI Q").bytes()
	im := onlyImage(t, mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData}))
	if im.ID != "inline-1-1" {
		t.Errorf("ID %q", im.ID)
	}
	samePicture(t, im, shownAs(positions[4].cm, 0, picW, picH, colourAt))
	sameWithoutData(t, data, im)
}

// asStored is the code of the warning that data is not as the page shows it.
const asStored = "image.as_stored"

// asStoredMessage returns the message of the warning that data is not as
// the page shows it, "" for none.
func asStoredMessage(p *gofastcore.Part) string {
	for _, w := range p.Warnings {
		if w.Code == asStored {
			return w.Message
		}
	}
	return ""
}

// TestPictureAsStored: what cannot be made as the page shows it is given
// as the file holds it, described as that, and the page says so; what the
// page shows as it is stored is given without a word, whatever it is.
func TestPictureAsStored(t *testing.T) {
	plain := rgbJPEG(colourAt).Bytes()
	damaged := string(plain[:len(plain)-30]) + "\xFF\xD9"
	jpeg := func(dict, data string) string { // data is not looked at before it is decoded
		return pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode "+dict, data)
	}
	jpx := func(dict string) string {
		return pdftest.Stream(picDict+"/Filter /JPXDecode "+dict, "a JPEG 2000 file")
	}
	badMask := pdftest.Stream(picDict+"/ImageMask true /BitsPerComponent 1 /Filter /DCTDecode", "a JPEG")
	const up, down, quarter = 0, 1, 4
	for _, c := range []struct {
		name     string
		objects  []string
		at       int
		why      string // in the warning; "" for none
		id, mime string
		w, h     int
	}{
		{"damaged, upright", []string{jpeg("", damaged)}, up, "", "obj-1", "image/jpeg", 64, 48},
		{"damaged, half a turn", []string{jpeg("", damaged)}, down, "a JPEG that is not decoded", "obj-1", "image/jpeg", 64, 48},
		{"damaged, a quarter turn", []string{jpeg("", damaged)}, quarter, "a JPEG that is not decoded", "obj-1", "image/jpeg", 64, 48},
		{"damaged, with a mask", []string{jpeg("/SMask 2 0 R", damaged), softMask()}, up, "a JPEG that is not decoded", "obj-1", "image/jpeg", 64, 48},
		{"no JPEG at all, upright", []string{jpeg("", "nothing")}, up, "", "obj-1", "image/jpeg", 64, 48},
		{"no JPEG at all, a quarter turn", []string{jpeg("", "nothing")}, quarter, "header", "obj-1", "image/jpeg", 64, 48},
		{"no JPEG at all, inverted", []string{jpeg("/Decode [1 0 1 0 1 0]", "nothing")}, up, "header", "obj-1", "image/jpeg", 64, 48},
		{"of a colour space that is not read", []string{pdftest.Stream(picDict+"/ColorSpace /Pattern /BitsPerComponent 8 /Filter /DCTDecode", string(plain))}, up, "Pattern", "obj-1", "image/jpeg", 64, 48},
		{"JPEG, its mask not read", []string{jpeg("/Mask 2 0 R", string(plain)), badMask}, up, "without its mask", "obj-1", "image/jpeg", 64, 48},
		{"samples, their mask not read", []string{pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Mask 2 0 R", rgbRows()), badMask}, up, "without its mask", "obj-1", "image/png", 64, 48},
		{"JPEG with a mask and a matte", []string{jpeg("/SMask 2 0 R", string(plain)), strings.Replace(softMask(), "/Width", "/Matte [0 0 0] /Width", 1)}, up, "matte", "obj-1", "image/png", 64, 48},
		{"gray JPEG, its mask not read", []string{dct("/ColorSpace /DeviceGray /Mask 2 0 R", grayJPEG(func(x, y int) uint8 { return grayAt(x, y).R })), badMask}, up, "without its mask", "obj-1", "image/jpeg", 64, 48},
		{"JPEG, its mask damaged", []string{jpeg("/SMask 2 0 R", string(plain)), strings.Replace(softMask(), "/BitsPer", "/Filter /FlateDecode /BitsPer", 1)}, up, "without its mask", "obj-1", "image/jpeg", 64, 48},
		{"JPEG inverted, its mask not read", []string{jpeg("/Decode [1 0 1 0 1 0] /Mask 2 0 R", string(plain)), badMask}, up, "without its mask", "obj-1", "image/jpeg", 64, 48},
		{"JPEG turned, its mask not read", []string{jpeg("/Mask 2 0 R", string(plain)), badMask}, quarter, "without its mask", "obj-1-r270", "image/jpeg", 48, 64},
		{"samples, a finer mask not read", []string{pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Mask 2 0 R", rgbRows()), strings.Replace(badMask, "/Width 64", "/Width 640", 1)}, up, "without its mask", "obj-1", "image/png", 64, 48},
		{"samples, a finer mask damaged", []string{pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8 /SMask 2 0 R", rgbRows()), strings.Replace(softMask(), "/Width 64", "/Width 640", 1)}, up, "without its mask", "obj-1", "image/png", 64, 48},
		{"JPEG 2000, not a picture, upright", []string{jpx("/ColorSpace /DeviceRGB")}, up, "not decoded", "obj-1", "image/jp2", 64, 48},
		{"JPEG 2000, not a picture, a quarter turn", []string{jpx("")}, quarter, "not decoded", "obj-1", "image/jp2", 64, 48},
		{"JPEG 2000, not a picture, with a mask", []string{jpx("/SMask 2 0 R"), softMask()}, up, "not decoded", "obj-1", "image/jp2", 64, 48},
		{"JPEG 2000, not a picture, of inks", []string{jpx("/ColorSpace /DeviceCMYK")}, up, "not decoded", "obj-1", "image/jp2", 64, 48},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := synthDoc{Objects: c.objects, Pages: []synthPage{{Content: "q " + positions[c.at].cm + " cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}}}.bytes()
			doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData})
			im := onlyImage(t, doc)
			if im.ID != c.id || im.MIME != c.mime || im.Width != c.w || im.Height != c.h || len(im.Data) == 0 {
				t.Errorf("%s, %s, %d by %d, %d bytes", im.ID, im.MIME, im.Width, im.Height, len(im.Data))
			}
			if msg := asStoredMessage(&doc.Parts[0]); (msg == "") != (c.why == "") || !strings.Contains(msg, c.why) {
				t.Errorf("warning %q, want it to say %q", msg, c.why)
			}
			if strings.HasPrefix(c.name, "JPEG, its mask not") || strings.HasPrefix(c.name, "gray JPEG") {
				// It is not written again for a mask that is not laid over it.
				if file, _, _ := strings.Cut(c.objects[0][strings.Index(c.objects[0], "stream\n")+7:], "\nendstream"); string(im.Data) != file {
					t.Errorf("%d bytes, the file has %d", len(im.Data), len(file))
				}
				sameWithoutData(t, data, im)
			}
			if doc := mustExtract(t, data, nil); len(doc.Parts[0].Warnings) != 1 || !doc.Parts[0].Has(gofastcore.WarnPartImageOnly) {
				t.Errorf("without data: %v", doc.Parts[0].Warnings)
			}
		})
	}

	// One that is given once and drawn in two positions: the second has no
	// data, and both say that it is not a picture.
	two := func(dict string, first, second int) *gofastcore.Document {
		return mustExtract(t, synthDoc{Objects: []string{jpx(dict), softMask()}, Pages: []synthPage{
			{Content: "q " + positions[first].cm + " cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"},
			{Content: "q " + positions[second].cm + " cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"},
		}}.bytes(), &gofastcore.Options{Images: gofastcore.ImagesData})
	}
	for i, at := range [][2]int{{up, quarter}, {quarter, up}, {quarter, quarter}, {up, quarter}, {quarter, up}} {
		dict := ""
		if i > 2 {
			dict = "/SMask 2 0 R"
		}
		doc := two(dict, at[0], at[1])
		for i := range 2 {
			im := doc.Parts[i].Blocks[0].Image
			if im.ID != "obj-1" || (im.Data != nil) != (i == 0) {
				t.Errorf("%v, page %d: %s, %d bytes", at, i+1, im.ID, len(im.Data))
			}
			if msg := asStoredMessage(&doc.Parts[i]); !strings.Contains(msg, "not decoded") {
				t.Errorf("%v, page %d: %q", at, i+1, msg)
			}
		}
	}
}

// TestPictureRoom: what decoding JPEG takes is bounded by 16 times the limit
// on decoded bytes, in a count of the pictures' own: past it they are given as
// the file holds them, the page says so, and no page is lost.
func TestPictureRoom(t *testing.T) {
	const pages = 5
	doc, most := synthDoc{}, 0
	for i := range pages {
		file := cmykJPEG(false, new(byte(2*(i%2))))
		most = max(most, len(file.Bytes()))
		doc.Objects = append(doc.Objects, dct("/ColorSpace /DeviceCMYK", file))
		doc.Pages = append(doc.Pages, synthPage{Content: fmt.Sprintf("BT /F1 12 Tf 72 700 Td (Page %d.) Tj ET q 100 0 0 75 72 300 cm /Im1 Do Q", i+1),
			Resources: fmt.Sprintf("/XObject << /Im1 %d 0 R >>", i+1)})
	}
	// One takes 64*48*12 bytes while it is made and counts for 64*48*4,
	// for its file and for 1,024: there is room for two in 16 times the
	// limit, and the third does not fit what they leave.
	const px = picW * picH
	got := mustExtract(t, doc.bytes(), &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: (12*px + 4*px + int64(most) + 1024 + 100) / gofastcore.PictureWork}})
	if len(got.Parts) != pages {
		t.Fatalf("%d pages", len(got.Parts))
	}
	for i := range got.Parts {
		p := &got.Parts[i]
		made := i < 2
		for _, b := range p.Blocks {
			if b.Image == nil {
				continue
			}
			if made {
				samePicture(t, b.Image, shownAs(positions[0].cm, 0, picW, picH, printedAt))
			} else if len(b.Image.Data) == 0 {
				t.Errorf("page %d: no data", i+1)
			}
		}
		if p.Has(gofastcore.WarnLimitExceeded) == made || (asStoredMessage(p) == "") != made {
			t.Errorf("page %d: %v", i+1, p.Warnings)
		}
	}
}

// TestXPSPictureAsShown: the canvas, the path and the brush turn an
// image. PNG and JPEG are given as the page shows them, the others as the
// package holds them.
func TestXPSPictureAsShown(t *testing.T) {
	var buf bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, picW, picH))
	for y := range picH {
		for x := range picW {
			src.SetNRGBA(x, y, maskedAt(x, y))
		}
	}
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	pkgOf := func(name string, data []byte, body string) []byte {
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, body))
		pkg.Types["png"], pkg.Types["jpg"], pkg.Types["tif"] = "image/png", "image/jpeg", "image/tiff"
		return pkg.Add("Resources/"+name, data).Bytes()
	}
	path := func(name, attrs, brush string) string {
		return `<Path Data="M 0,0 L 64,0 L 64,48 L 0,48 Z" ` + attrs + `><Path.Fill><ImageBrush ImageSource="/Resources/` + name +
			`" Viewbox="0,0,64,48" Viewport="0,0,64,48" ViewboxUnits="Absolute" ViewportUnits="Absolute" ` + brush + `/></Path.Fill></Path>`
	}
	canvas := func(m, body string) string { return `<Canvas RenderTransform="` + m + `">` + body + `</Canvas>` }
	for _, c := range []struct {
		body   func(string) string
		at     int
		suffix string
	}{
		{func(n string) string { return path(n, "", "") }, 0, ""},
		{func(n string) string { return path(n, `RenderTransform="-1,0,0,-1,300,300"`, "") }, 1, "-r180"},
		{func(n string) string { return canvas("0,1,-1,0,300,300", path(n, "", "")) }, 5, "-r90"},
		{func(n string) string {
			return canvas("0,1,-1,0,300,300", path(n, `RenderTransform="-1,0,0,1,64,0"`, ""))
		}, 6, "-m90"},
		{func(n string) string { return path(n, "", `Transform="1,0,0,-1,0,48"`) }, 3, "-m180"},
	} {
		for _, f := range []struct {
			name string
			data []byte
			at   func(x, y int) color.NRGBA
		}{{"a.png", buf.Bytes(), maskedAt}, {"a.jpg", rgbJPEG(colourAt).Bytes(), colourAt}} {
			data := pkgOf(f.name, f.data, c.body(f.name))
			doc := xpsExtract(t, &gofastcore.Options{Images: gofastcore.ImagesData}, data)
			im := onlyImage(t, doc)
			if im.ID != "Resources/"+f.name+c.suffix {
				t.Errorf("ID %q, want %s", im.ID, c.suffix)
			}
			samePicture(t, im, shownAs(positions[c.at].cm, 0, picW, picH, f.at))
			sameWithoutData(t, data, im)
			if c.at == 0 && !bytes.Equal(im.Data, f.data) {
				t.Errorf("%s: not the bytes of the package", f.name)
			}
		}
	}

	tiff := append([]byte("II*\x00\x08\x00\x00\x00\x02\x00"), []byte("\x00\x01\x03\x00\x01\x00\x00\x00\x40\x01\x00\x00"+"\x01\x01\x03\x00\x01\x00\x00\x00\xF0\x00\x00\x00"+"\x00\x00\x00\x00")...)
	jpg := rgbJPEG(colourAt).Bytes()
	for _, c := range []struct {
		name string
		data []byte
		id   string
		w, h int
	}{
		{"a.tif", tiff, "Resources/a.tif", 320, 240},
		{"a.jpg", append(jpg[:len(jpg)-30:len(jpg)-30], 0xFF, 0xD9), "Resources/a.jpg", 64, 48},
	} {
		doc := xpsExtract(t, &gofastcore.Options{Images: gofastcore.ImagesData}, pkgOf(c.name, c.data, canvas("0,1,-1,0,300,300", path(c.name, "", ""))))
		im := onlyImage(t, doc)
		if im.ID != c.id || im.Width != c.w || im.Height != c.h || !bytes.Equal(im.Data, c.data) || asStoredMessage(&doc.Parts[0]) == "" {
			t.Errorf("%s: %s, %d by %d, %d bytes, %v", c.name, im.ID, im.Width, im.Height, len(im.Data), doc.Parts[0].Warnings)
		}
	}
}
