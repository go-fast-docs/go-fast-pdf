// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"image/color"
	"os"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// A mask four times as fine as the picture of these tests, and one of
// more columns and fewer rows.
const fineW, fineH, wideW, wideH = 4 * picW, 4 * picH, 4 * picW, picH / 2

// opaqueAt is a pattern that only a mask of that many pixels holds.
func opaqueAt(x, y int) bool { return (x*x+3*y+x*y)%11 < 6 }

// gridMask is a mask of w by h pixels of bits each, opaque where opaqueAt
// is, which the samples value.
func gridMask(dict string, w, h, bits int, clear, opaque uint32) string {
	var out []byte
	for y := range h {
		acc, n := uint32(0), 0
		for x := range w {
			v := clear
			if opaqueAt(x, y) {
				v = opaque
			}
			if acc, n = acc<<bits|v, n+bits; n == 8 {
				out, acc, n = append(out, byte(acc)), 0, 0
			}
		}
		if n > 0 {
			out = append(out, byte(acc<<(8-n)))
		}
	}
	return pdftest.Stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d %s", w, h, dict), string(out))
}

// finerCases are pictures whose mask has more pixels than they have: they
// are given with as many as it has.
func finerCases() []pictureCase {
	gray8, gray1 := "/ColorSpace /DeviceGray /BitsPerComponent 8", "/ColorSpace /DeviceGray /BitsPerComponent 1"
	samples := func(dict string) string {
		return pdftest.Stream(picDict+"/ColorSpace /DeviceRGB /BitsPerComponent 8 "+dict, rgbRows())
	}
	fineAt := func(x, y int) color.NRGBA {
		c := colourAt(x/4, y/4)
		if !opaqueAt(x, y) {
			c.A = 0
		}
		return c
	}
	wideAt := func(x, y int) color.NRGBA {
		c := colourAt(x/4, y)
		if !opaqueAt(x, y/2) {
			c.A = 0
		}
		return c
	}
	// Two by two pixels of one colour, whose mask is the picture.
	red := color.NRGBA{200, 30, 20, 255}
	one := func(dict string) string {
		return pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 "+dict, strings.Repeat("\xC8\x1E\x14", 4))
	}
	redAt := func(a uint8) func(x, y int) color.NRGBA {
		return func(x, y int) color.NRGBA {
			c := red
			if c.A = a; !opaqueAt(x, y) {
				c.A = 0
			}
			return c
		}
	}
	fax, err := os.ReadFile("internal/ccitt/testdata/g4.bin")
	if err != nil {
		panic(err)
	}
	pbm, err := os.ReadFile("internal/ccitt/testdata/image.pbm")
	if err != nil {
		panic(err)
	}
	pbm = pbm[len(pbm)-61*26:]
	spot := "/ColorSpace [/Separation /Black /DeviceGray << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >>] "
	const png = "image/png"
	return []pictureCase{
		{name: "samples, a finer soft mask", objects: []string{samples("/SMask 2 0 R"), gridMask(gray8, fineW, fineH, 8, 0, 255)}, at: fineAt, mime: png, w: fineW, h: fineH},
		{name: "samples, a finer soft mask of 1 bit", objects: []string{samples("/SMask 2 0 R"), gridMask(gray1, fineW, fineH, 1, 0, 1)}, at: fineAt, mime: png, w: fineW, h: fineH},
		{name: "samples, a finer stencil", objects: []string{samples("/Mask 2 0 R"), gridMask("/ImageMask true", fineW, fineH, 1, 1, 0)}, at: fineAt, mime: png, w: fineW, h: fineH},
		{name: "samples, a mask of more columns and fewer rows", objects: []string{samples("/SMask 2 0 R"), gridMask(gray8, wideW, wideH, 8, 0, 255)}, at: wideAt, mime: png, w: wideW, h: picH},
		{name: "JPEG, a finer soft mask", objects: []string{dct("/ColorSpace /DeviceRGB /SMask 2 0 R", rgbJPEG(colourAt)), gridMask(gray1, fineW, fineH, 1, 0, 1)}, at: fineAt, mime: png, w: fineW, h: fineH},
		{name: "JPEG, a mask of more columns and fewer rows", objects: []string{dct("/ColorSpace /DeviceRGB /SMask 2 0 R", rgbJPEG(colourAt)), gridMask(gray8, wideW, wideH, 8, 0, 255)}, at: wideAt, mime: png, w: wideW, h: picH},
		{name: "an ink, a finer soft mask", objects: []string{pdftest.Stream(picDict+spot+"/BitsPerComponent 8 /SMask 2 0 R",
			rows(8, func(x, y int) []uint32 { return []uint32{255 - uint32(grayAt(x, y).R)} })), gridMask(gray1, fineW, fineH, 1, 0, 1)}, at: func(x, y int) color.NRGBA {
			c := grayAt(x/4, y/4)
			if !opaqueAt(x, y) {
				c.A = 0
			}
			return c
		}, mime: png, w: fineW, h: fineH},
		{name: "one colour, a mask of 1 bit", objects: []string{one("/SMask 2 0 R"), gridMask(gray1, 91, 40, 1, 0, 1)}, at: redAt(255), mime: png, w: 91, h: 40},
		{name: "one colour, a mask of 8 bits", objects: []string{one("/SMask 2 0 R"), gridMask(gray8, 91, 40, 8, 0, 90)}, at: redAt(90), mime: png, w: 91, h: 40},
		{name: "one colour, a stencil", objects: []string{one("/Mask 2 0 R"), gridMask("/ImageMask true", 91, 40, 1, 1, 0)}, at: redAt(255), mime: png, w: 91, h: 40},
		{name: "one colour, CCITT fax as its mask", objects: []string{one("/SMask 2 0 R"),
			pdftest.Stream("/Type /XObject /Subtype /Image /Width 203 /Height 61 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /CCITTFaxDecode /DecodeParms << /K -1 /Columns 203 /BlackIs1 true >>", string(fax))},
			at: func(x, y int) color.NRGBA {
				c := red
				if pbm[y*26+x/8]&(0x80>>(x%8)) == 0 {
					c.A = 0
				}
				return c
			}, mime: png, w: 203, h: 61},
	}
}

// TestFinerMaskRoom: where there is no room for the pixels of the mask the
// picture has its own, and the page says so; it is never given without the
// mask.
func TestFinerMaskRoom(t *testing.T) {
	for _, c := range finerCases()[:5] {
		data := synthDoc{Objects: c.objects, Pages: []synthPage{{Content: "q " + positions[4].cm + " cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}}}.bytes()
		const coarse, fine = picW * picH, fineW * fineH
		seen := map[string]bool{}
		step := int64(300)
		if pdftest.RaceEnabled {
			step = 2100
		}
		for limit := int64(1000); limit < fine; limit += step {
			doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
			im, p := onlyImage(t, doc), &doc.Parts[0]
			msg, limited := asStoredMessage(p), p.Has(gofastcore.WarnLimitExceeded)
			switch {
			case len(im.Data) == 0:
				seen["none"] = true
				if !limited {
					t.Errorf("%s, limit %d: no data, and no word of it", c.name, limit)
				}
			case im.MIME == "image/jpeg":
				if !limited || msg == "" || im.Width != picW {
					t.Errorf("%s, limit %d: the JPEG, %d wide, %v", c.name, limit, im.Width, p.Warnings)
				}
			case im.Width*im.Height == coarse:
				seen["coarse"] = true
				if !limited || !strings.Contains(msg, "more pixels") {
					t.Errorf("%s, limit %d: %v", c.name, limit, p.Warnings)
				}
			default:
				seen["fine"] = true
				if limited || msg != "" {
					t.Errorf("%s, limit %d: %v", c.name, limit, p.Warnings)
				}
				samePicture(t, im, shownAs(positions[4].cm, 0, c.w, c.h, c.at))
			}
		}
		if !seen["coarse"] || !seen["fine"] || !seen["none"] && !strings.HasPrefix(c.name, "JPEG") {
			t.Errorf("%s: %v", c.name, seen)
		}
	}
}
