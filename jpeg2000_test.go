// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// jpxFile reads a codestream of internal/jpx/testdata, the data of an
// image.
func jpxFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("internal", "jpx", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// jpxImage is the dictionary of a JPEG 2000 image of the given data.
func jpxImage(dict, data string) string {
	return pdftest.Stream("/Type /XObject /Subtype /Image /Width 45 /Height 37 /Filter /JPXDecode "+dict, data)
}

// maskStream is a soft mask of gray samples, of the given data.
func maskStream(dict, data string) string {
	return pdftest.Stream("/Type /XObject /Subtype /Image /Width 45 /Height 37 /ColorSpace /DeviceGray /BitsPerComponent 8 "+dict, data)
}

// TestJPEG2000Images: JPEG 2000 data is decoded and given as JPEG, or as
// PNG where the picture has a mask or opacity of its own.
func TestJPEG2000Images(t *testing.T) {
	region := jpxFile(t, "region.j2k") // 45 by 37, one gray component
	half := strings.Repeat("\x80", 45*37)
	for _, c := range []struct {
		name, dict, data string
		more             []string
		mime             string
		w, h             int
		alpha            bool
	}{
		{"gray", "", region, nil, "image/jpeg", 45, 37, false},
		{"a soft mask", "/SMask 2 0 R", region, []string{maskStream("", half)}, "image/png", 45, 37, true},
		{"opacity in the data", "/SMaskInData 1", jpxFile(t, "opacity.jp2"), nil, "image/png", 45, 37, true},
		{"a stencil", "/ImageMask true", region, nil, "image/png", 45, 37, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			objects := []string{jpxImage(c.dict, c.data)}
			objects = append(objects, c.more...)
			im, part := imageOf(t, objects)
			if im.MIME != c.mime || im.Width != c.w || im.Height != c.h || len(im.Data) == 0 {
				t.Fatalf("%s, %d by %d, %d bytes", im.MIME, im.Width, im.Height, len(im.Data))
			}
			got, format, err := image.Decode(bytes.NewReader(im.Data))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if "image/"+format != c.mime {
				t.Errorf("data is %s, said to be %s", format, c.mime)
			}
			if b := got.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
				t.Errorf("picture of %v, want %d by %d", b, c.w, c.h)
			}
			if c.alpha {
				opaque := true
				for y := range c.h {
					for x := range c.w {
						if _, _, _, a := got.At(x, y).RGBA(); a != 0xFFFF {
							opaque = false
						}
					}
				}
				if opaque {
					t.Errorf("a PNG of %d bytes with no transparency", len(im.Data))
				}
			}
			if len(part.Warnings) != 1 || !part.Has(gofastcore.WarnPartImageOnly) {
				t.Errorf("warnings %v", part.Warnings)
			}
		})
	}
}

// TestJPEG2000Turned: a JPEG 2000 image turned on the page is given in the
// turned size.
func TestJPEG2000Turned(t *testing.T) {
	region := jpxFile(t, "region.j2k")
	data := synthDoc{Objects: []string{jpxImage("", region)}, Pages: []synthPage{
		{Content: "q 0 100 -100 0 100 100 cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"},
	}}.bytes()
	im := onlyImage(t, mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData}))
	if im.MIME != "image/jpeg" || im.Width != 37 || im.Height != 45 || len(im.Data) == 0 {
		t.Errorf("%s, %d by %d, %d bytes", im.MIME, im.Width, im.Height, len(im.Data))
	}
	if got, err := jpeg.Decode(bytes.NewReader(im.Data)); err != nil || got.Bounds().Dx() != 37 || got.Bounds().Dy() != 45 {
		t.Errorf("decoded %v, %v", got.Bounds(), err)
	}
}

// TestJPEG2000ColourSpace: a colour space in the image's dictionary is
// used in place of the one in the data, and its Decode array is applied.
func TestJPEG2000ColourSpace(t *testing.T) {
	region := jpxFile(t, "region.j2k")
	half := strings.Repeat("\x80", 45*37)
	// A mask makes the picture a PNG, whose samples are not lost to the
	// JPEG that the plain picture is written as: the Decode array is read
	// exactly.
	read := func(dec string) [][]uint8 {
		dict := "/ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 2 0 R " + dec
		im, _ := imageOf(t, []string{jpxImage(dict, region), maskStream("", half)})
		if im.MIME != "image/png" {
			t.Fatalf("%s", im.MIME)
		}
		got, err := png.Decode(bytes.NewReader(im.Data))
		if err != nil {
			t.Fatal(err)
		}
		gray := make([][]uint8, 37)
		for y := range 37 {
			gray[y] = make([]uint8, 45)
			for x := range 45 {
				gray[y][x] = color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA).R
			}
		}
		return gray
	}
	plain, inverted := read(""), read("/Decode [1 0]")
	bad := 0
	for y := range 37 {
		for x := range 45 {
			if plain[y][x] != 255-inverted[y][x] {
				bad++
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d pixels of %d are not the inverse of the others", bad, 45*37)
	}
}

// TestJPEG2000Masks: a mask whose own data is JPEG 2000 is read, as a soft
// mask and as a stencil, for an image of samples.
func TestJPEG2000Masks(t *testing.T) {
	region := jpxFile(t, "region.j2k")
	gray := strings.Repeat("\x40", 45*37)
	for _, c := range []struct {
		name, image, mask string
	}{
		{"a soft mask", maskStream("/SMask 2 0 R", gray), jpxImage("/ColorSpace /DeviceGray", region)},
		{"a stencil", maskStream("/Mask 2 0 R", gray), pdftest.Stream("/Type /XObject /Subtype /Image /Width 45 /Height 37 /ImageMask true /Filter /JPXDecode", region)},
	} {
		t.Run(c.name, func(t *testing.T) {
			im, part := imageOf(t, []string{c.image, c.mask})
			if im.MIME != "image/png" || im.Width != 45 || im.Height != 37 || len(im.Data) == 0 {
				t.Fatalf("%s, %d by %d, %d bytes", im.MIME, im.Width, im.Height, len(im.Data))
			}
			if _, err := png.Decode(bytes.NewReader(im.Data)); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(part.Warnings) != 1 || !part.Has(gofastcore.WarnPartImageOnly) {
				t.Errorf("warnings %v", part.Warnings)
			}
		})
	}
}

// TestJPEG2000NotDecoded: JPEG 2000 data that is not a picture, or that is
// damaged past what can be read, is given as the file holds it, and the
// page says so.
func TestJPEG2000NotDecoded(t *testing.T) {
	region := jpxFile(t, "region.j2k")
	for _, c := range []struct {
		name, data, why string
	}{
		{"not a picture", "not JPEG 2000", "not decoded"},
		{"cut short", region[:len(region)/3], ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			im, part := imageOf(t, []string{jpxImage("", c.data)})
			if len(im.Data) == 0 {
				t.Errorf("no data")
			}
			msg := asStoredMessage(part)
			if c.why != "" {
				if !strings.Contains(msg, c.why) {
					t.Errorf("as_stored %q, want %q", msg, c.why)
				}
				if im.MIME != "image/jp2" {
					t.Errorf("%s", im.MIME)
				}
				return
			}
			// Damaged: either the picture of what could be decoded, with
			// the damage said, or the file's bytes with a reason.
			if msg == "" {
				damaged := false
				for _, w := range part.Warnings {
					if w.Code == gofastcore.WarnInputStreamDamaged {
						damaged = true
					}
				}
				if !damaged {
					t.Errorf("neither as_stored nor damaged: %v", part.Warnings)
				}
			}
		})
	}
}

// largeMask is a mask with more samples than there is room for under a limit
// that the files of testdata fit.
var largeMask = pdftest.Stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width 400 /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode", 20*gofastcore.PictureWork),
	string(pdftest.Deflate(make([]byte, 400*20*gofastcore.PictureWork))))

// TestJPEG2000Limit: a limit that leaves no room to make the picture of a
// JPEG 2000 image gives the file's bytes, and the page says so.
func TestJPEG2000Limit(t *testing.T) {
	region := jpxFile(t, "region.j2k")
	data := synthDoc{Objects: []string{jpxImage("/SMask 2 0 R", region), largeMask}, Pages: []synthPage{{Content: "q 100 0 0 100 72 600 cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}}}.bytes()
	doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 6000}})
	part := &doc.Parts[0]
	im := onlyImage(t, doc)
	if im.MIME != "image/jp2" {
		t.Errorf("%s", im.MIME)
	}
	if !bytes.Equal(im.Data, []byte(region)) {
		t.Errorf("%d bytes, want the %d of the file", len(im.Data), len(region))
	}
	if msg := asStoredMessage(part); !strings.Contains(msg, "not decoded") {
		t.Errorf("as_stored %q, want \"not decoded\"", msg)
	}
	if !part.Has(gofastcore.WarnLimitExceeded) {
		t.Errorf("no limit.exceeded: %v", part.Warnings)
	}
}

// TestJPEG2000LimitTwoImages: with room enough for the first of two JPEG
// 2000 images and not the second, the first is decoded and the second is
// given as the file holds it.
func TestJPEG2000LimitTwoImages(t *testing.T) {
	region := jpxFile(t, "region.j2k") // gray, 45 by 37
	colour := jpxFile(t, "colour.jp2") // RGB, 45 by 37
	data := synthDoc{Objects: []string{jpxImage("", region), jpxImage("/SMask 3 0 R", colour), largeMask}, Pages: []synthPage{{Content: "q 100 0 0 100 72 600 cm /Im1 Do Q q 100 0 0 100 150 600 cm /Im2 Do Q", Resources: "/XObject << /Im1 1 0 R /Im2 2 0 R >>"}}}.bytes()
	doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 6000}})
	part := &doc.Parts[0]
	blocks := imageBlocks(doc)
	if len(blocks) != 2 {
		t.Fatalf("%d images", len(blocks))
	}
	first, second := blocks[0].Image, blocks[1].Image
	if first.MIME != "image/jpeg" || len(first.Data) == 0 {
		t.Errorf("first: %s, %d bytes", first.MIME, len(first.Data))
	}
	if second.MIME != "image/jp2" || !bytes.Equal(second.Data, []byte(colour)) {
		t.Errorf("second: %s, %d bytes, want the %d of the file", second.MIME, len(second.Data), len(colour))
	}
	if msg := asStoredMessage(part); !strings.Contains(msg, "not decoded") {
		t.Errorf("as_stored %q, want \"not decoded\"", msg)
	}
	if !part.Has(gofastcore.WarnLimitExceeded) {
		t.Errorf("no limit.exceeded: %v", part.Warnings)
	}
}

// TestJPEG2000Meta: without the data asked for, nothing is decoded, and the
// block says the type and size from the dictionaries.
func TestJPEG2000Meta(t *testing.T) {
	region := jpxFile(t, "region.j2k")
	data := synthDoc{Objects: []string{jpxImage("", region)}, Pages: []synthPage{{Content: "q 100 0 0 100 72 600 cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}}}.bytes()
	im := onlyImage(t, mustExtract(t, data, nil))
	if im.MIME != "image/jpeg" || im.Width != 45 || im.Height != 37 || im.Data != nil {
		t.Errorf("%s, %d by %d, %d bytes", im.MIME, im.Width, im.Height, len(im.Data))
	}
}
