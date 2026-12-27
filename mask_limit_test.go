// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// An image whose mask does not fit the limit on decoded bytes is given
// without its data, and the page says so. It is never given without its
// mask: what the mask leaves out would show. What the pages take of the
// limit is not taken from the pictures.
func TestMaskOverTheLimit(t *testing.T) {
	const w, h = 800, 600
	const before = 2_500
	const flate = "/Filter /FlateDecode "
	const gray1, gray8 = "/ColorSpace /DeviceGray /BitsPerComponent 1 ", "/ColorSpace /DeviceGray /BitsPerComponent 8 "
	zeros := func(n int) string { return string(pdftest.Deflate(make([]byte, n))) }
	size := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d ", w, h)
	for _, c := range []struct {
		name        string
		image       string
		bytes       int // of the samples of the image
		mask        string
		maskBytes   int
		maskSamples string
	}{
		{"a table of colours, a soft mask of 8 bits", "/ColorSpace [/Indexed /DeviceRGB 1 <FF0000000000>] /BitsPerComponent 8 /SMask 6 0 R ", w * h, gray8, w * h, zeros(w * h)},
		{"1 bit, a soft mask of 8 bits", gray1 + "/SMask 6 0 R ", w / 8 * h, gray8, w * h, zeros(w * h)},
		{"1 bit, a mask of 1 bit", gray1 + "/Mask 6 0 R ", w / 8 * h, "/ImageMask true ", w / 8 * h, string(pdftest.Deflate(bytes.Repeat([]byte{0xFF}, w/8*h)))},
		{"1 bit, a colour left out", gray1 + "/Mask [0 0] ", w / 8 * h, "", 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := pdftest.New()
			b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
			b.Add("<< /Type /Pages /Kids [7 0 R 4 0 R] /Count 2 >>")
			content := b.AddStream("", []byte("q 600 0 0 700 0 0 cm /I Do Q"))
			b.Add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /XObject << /I 5 0 R >> >> >>", content))
			b.AddStream(size+flate+c.image, []byte(zeros(c.bytes)))
			b.AddStream(size+flate+c.mask, []byte(c.maskSamples))
			// The page before: nothing but white space.
			b.Add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 8 0 R >>")
			b.AddStream(flate, pdftest.Deflate(bytes.Repeat([]byte{' '}, before)))
			data := b.Bytes()
			// The samples of the image and of its mask, the mask as a byte
			// a pixel, four bytes a pixel for the image with its mask, 16 a
			// row, four a colour of the table, and what any picture counts
			// for.
			whole := int64(corepicture.Floor + c.bytes + c.maskBytes + w*h + 4*w*h + 16*h)
			if strings.Contains(c.image, "/Indexed") {
				whole += 2 * 4
			}
			given := false
			for _, room := range []int64{
				int64(c.bytes) + 2000, // the image and not its mask
				int64(c.bytes+c.maskBytes) + 2000,
				int64(c.bytes+c.maskBytes+w*h) + 2000,
				whole - pictureWork, whole + pictureWork - 1, 0,
			} {
				limit := room / pictureWork
				doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
					&gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
				if err != nil {
					t.Fatal(err)
				}
				im := doc.Parts[1].Blocks[0].Image
				said := strings.Contains(doc.Remarks("-max-decoded-bytes"), "raise -max-decoded-bytes")
				if len(doc.Parts) != 2 || doc.Parts[1].Has(gofastcore.WarnLimitExceeded) != said {
					t.Errorf("limit %d: %d pages, and the limit is not said on the page", limit, len(doc.Parts))
				}
				if given = len(im.Data) > 0; given == said {
					t.Errorf("limit %d: data given %v, limit.exceeded %v", limit, given, said)
				}
				if want := room == 0 || room >= whole; given != want {
					t.Errorf("limit %d: data given %v, want %v", limit, given, want)
				}
				if !given {
					continue
				}
				img, err := png.Decode(bytes.NewReader(im.Data))
				if err != nil {
					t.Fatal(err)
				}
				if _, _, _, a := img.At(10, 10).RGBA(); a != 0 {
					t.Errorf("limit %d: a pixel that the mask leaves out is given", limit)
				}
			}
		})
	}
}
