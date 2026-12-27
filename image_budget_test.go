// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// What the data of an image takes of the limit on decoded bytes: its
// samples, each row rounded up to a byte, and the pixels made of them
// where pixels are made. Samples that are the indices of a table of
// colours have none made. With that much left the image is read, with a
// byte less it is not.
func TestWhatAnImageTakes(t *testing.T) {
	const w, h = 103, 7
	indexed := "[/Indexed /DeviceRGB 1 <000000FFFFFF>]"
	ink := "[/Separation /Ink /DeviceGray << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >>]"
	for _, c := range []struct {
		space       string
		bpc         int
		row, pixels int64 // bytes of a row of samples, and of the pixels made of it
	}{
		{"", 1, 13, 0}, // a stencil
		{"/DeviceGray", 1, 13, 0},
		{"/DeviceGray", 2, 26, 0},
		{"/DeviceGray", 4, 52, 0},
		{"/DeviceGray", 8, w, w},
		{"/DeviceGray", 16, 2 * w, w},
		{indexed, 1, 13, 0},
		{indexed, 4, 52, 0},
		{indexed, 8, w, 0},
		{indexed, 16, 2 * w, 4 * w},
		{ink, 1, 13, w},
		{ink, 8, w, w},
		{ink, 16, 2 * w, 4 * w},
		{"/DeviceRGB", 1, 39, 4 * w},
		{"/DeviceRGB", 8, 3 * w, 4 * w},
		{"/DeviceCMYK", 8, 4 * w, 4 * w},
	} {
		dict := fmt.Sprintf("/Subtype /Image /Width %d /Height %d /BitsPerComponent %d ", w, h, c.bpc)
		if c.space == "" {
			dict += "/ImageMask true"
		} else {
			dict += "/ColorSpace " + c.space
		}
		b := pdftest.New()
		b.AddStream(dict, make([]byte, c.row*h))
		b.Add("<< /Type /Catalog /Pages 3 0 R >>")
		b.Add("<< /Type /Pages /Kids [] /Count 0 >>")
		b.Root = 2
		fl, err := file.Open(b.Bytes(), file.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		src := imageSrc{v: fl.Object(1)}
		kind := testKind(fl, src)
		want := corepicture.Floor + (c.row+c.pixels+16)*h // 16 for a row of the PNG
		if c.space == indexed {
			want += 2 * 4 // the colours of the table
		}
		out, n, err := testData(fl, src, kind, want)
		if err != nil || len(out) == 0 || n != want {
			t.Errorf("%s of %d bits: %d bytes taken (%v), want %d", c.space, c.bpc, n, err, want)
		}
		if _, _, err := testData(fl, src, kind, want-1); !errors.Is(err, file.ErrTruncated) {
			t.Errorf("%s of %d bits with %d bytes left: %v, want %v", c.space, c.bpc, want-1, err, file.ErrTruncated)
		}
	}
}

// A long scan in black and white is read whole, each page with its
// picture, within the bytes of its samples: at a byte a pixel, eight
// times as much, it ended after its first pages.
func TestLongScanWithinTheLimit(t *testing.T) {
	const pages, w, h = 24, 1728, 2200
	const samples = w / 8 * h
	limited := func(doc *gofastcore.Document) bool {
		return slices.ContainsFunc(doc.Warnings, func(w gofastcore.Warning) bool { return w.Code == gofastcore.WarnLimitExceeded })
	}
	white := bytes.Repeat([]byte{0xFF}, h/8) // CCITT group 4: a bit for each row
	for _, c := range []struct{ name, dict, data string }{
		{"fax", "/ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /CCITTFaxDecode /DecodeParms << /K -1 /Columns 1728 >>", string(white)},
		{"fax stencil", "/ImageMask true /Filter /CCITTFaxDecode /DecodeParms << /K -1 /Columns 1728 >>", string(white)},
		{"Flate", "/ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /FlateDecode", string(pdftest.Deflate(make([]byte, samples)))},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := pdftest.New()
			b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
			b.Reserve()
			var kids strings.Builder
			for i := range pages {
				im := b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d %s", w, h, c.dict), []byte(c.data))
				content := b.AddStream("", fmt.Appendf(nil, "q 600 0 0 780 0 0 cm /I Do Q BT /F 12 Tf 20 20 Td (Page %d) Tj ET", i+1))
				page := b.Add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /XObject << /I %d 0 R >> /Font << /F << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> >>", content, im))
				fmt.Fprintf(&kids, "%d 0 R ", page)
			}
			b.Set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pages))
			read := func(limit int64) *gofastcore.Document {
				doc, err := Extract(context.Background(), bytes.NewReader(b.Bytes()), int64(len(b.Bytes())), &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
				if err != nil {
					t.Fatal(err)
				}
				return doc
			}
			// Beside the samples, the data as it is stored and the pages.
			doc := read(pages * (samples + 8<<10))
			pictures := 0
			for i, p := range doc.Parts {
				text := ""
				for _, bl := range p.Blocks {
					text += bl.Text
					if bl.Image != nil && len(bl.Image.Data) > 0 {
						pictures++
					}
				}
				if want := fmt.Sprintf("Page %d", i+1); text != want {
					t.Errorf("page %d: %q, want %q", i+1, text, want)
				}
			}
			if len(doc.Parts) != pages || pictures != pages || limited(doc) {
				t.Errorf("%d pages and %d pictures, want %d of each; %v", len(doc.Parts), pictures, pages, doc.Warnings)
			}
			// The samples themselves do count.
			if doc := read(pages * samples / 2 / pictureWork); !limited(doc) {
				t.Error("an eighth of half the bytes of the samples: no limit.exceeded")
			}
		})
	}
}
