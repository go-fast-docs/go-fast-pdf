// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The defect: an object of more than 65,536 elements (a "big" object) that
// is named as the colour space or colour key of many images was parsed
// whole again for each of them. The fix reads at most the first 65,536
// elements of such an object, once, treats it as unreadable, and says so
// with one limit.exceeded for the file.

const bigUsedMessage = "some objects of more than 65536 elements were named as the colour space, colour key, decode array or filters of an image, where only a small one has a meaning; they were not read (4 objects)"

// heavyBody is the body of one of the four big objects: a DeviceN colour
// space of elems colourants (hv2), or a colour key of elems numbers (hv4).
func heavyBody(shape string, elems int) string {
	switch shape {
	case "hv2":
		names := strings.Repeat("/a ", elems-1) + "/a"
		return "[/DeviceN [" + names + "] /DeviceRGB 500 0 R]"
	case "hv4":
		nums := strings.Repeat("0 1 ", elems/2)
		if elems%2 == 1 {
			nums += "0 "
		}
		return "[" + strings.TrimSpace(nums) + "]"
	}
	panic("shape")
}

// heavyDoc builds two pages of 40 images, each naming one of four big
// objects of elems elements as its colour space (hv2) or colour key (hv4).
func heavyDoc(shape string, elems int) []byte {
	const nBig, nImages, perPage = 4, 40, 20
	b := pdftest.New()
	big := make([]int, nBig)
	for i := range nBig {
		big[i] = b.Add(heavyBody(shape, elems))
	}
	img := make([]int, nImages)
	for i := range nImages {
		dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width 1 /Height 1 /BitsPerComponent 8 /ColorSpace %d 0 R", big[i%nBig])
		if shape == "hv4" {
			dict = fmt.Sprintf("/Type /XObject /Subtype /Image /Width 1 /Height 1 /BitsPerComponent 8 /ColorSpace /DeviceGray /Mask %d 0 R", big[i%nBig])
		}
		img[i] = b.AddStream(dict, []byte{0x80})
	}
	specs := make([]pdftest.PageSpec, 2)
	for p := range 2 {
		var content, res strings.Builder
		res.WriteString("/XObject << ")
		for i := range perPage {
			n := p*perPage + i
			fmt.Fprintf(&res, "/Im%d %d 0 R ", i, img[n])
			fmt.Fprintf(&content, "q 10 0 0 10 %d 400 cm /Im%d Do Q\n", 20+i*20, i)
		}
		res.WriteString(">>")
		specs[p] = pdftest.PageSpec{Content: content.String(), Resources: res.String()}
	}
	pdftest.Doc(pdftest.DocOptions{Base: b}, specs...)
	return b.Bytes()
}

// imageBlocks returns the image blocks of a document, over its parts.
func imageBlocks(doc *gofastcore.Document) []*gofastcore.Block {
	var out []*gofastcore.Block
	for i := range doc.Parts {
		for j := range doc.Parts[i].Blocks {
			if doc.Parts[i].Blocks[j].Kind == gofastcore.KindImage {
				out = append(out, &doc.Parts[i].Blocks[j])
			}
		}
	}
	return out
}

// warningsByCode returns the warnings with the given code, over the whole
// document.
func warningsByCode(doc *gofastcore.Document, code string) []gofastcore.Warning {
	var out []gofastcore.Warning
	for _, w := range doc.AllWarnings() {
		if w.Code == code {
			out = append(out, w)
		}
	}
	return out
}

func TestBigObjectNamedByImages(t *testing.T) {
	type want struct {
		blocks int
		mime   string
		data   bool // whether the first image block holds data
		big    bool // whether the bigused limit.exceeded is expected
	}
	cases := []struct {
		shape string
		elems int
		big   bool
		want  [3]want // ImagesNone, ImagesMeta, ImagesData
	}{
		{
			shape: "hv2", elems: 70000, big: true,
			// The colour space is read in every mode; it is unreadable, so
			// the images have no data and no media type.
			want: [3]want{
				{blocks: 0, big: true},
				{blocks: 40, mime: "", big: true},
				{blocks: 40, mime: "", big: true},
			},
		},
		{
			shape: "hv2", elems: 100, big: false,
			// The colour space of 100 inks is read, and is no colour space.
			want: [3]want{
				{blocks: 0},
				{blocks: 40, mime: ""},
				{blocks: 40, mime: ""},
			},
		},
		{
			shape: "hv4", elems: 70000, big: true,
			// The colour key is read with the data and the size of the image,
			// not when no image is asked for at all.
			want: [3]want{
				{blocks: 0},
				{blocks: 40, mime: "image/png", big: true},
				{blocks: 40, mime: "image/png", data: true, big: true},
			},
		},
		{
			shape: "hv4", elems: 100, big: false,
			// The colour key of 100 numbers is read, and the image is as it
			// should be.
			want: [3]want{
				{blocks: 0},
				{blocks: 40, mime: "image/png"},
				{blocks: 40, mime: "image/png", data: true},
			},
		},
	}

	for _, c := range cases {
		data := heavyDoc(c.shape, c.elems)
		for i, mode := range []gofastcore.ImageMode{gofastcore.ImagesNone, gofastcore.ImagesMeta, gofastcore.ImagesData} {
			w := c.want[i]
			t.Run(fmt.Sprintf("%s/%d/%v", c.shape, c.elems, mode), func(t *testing.T) {
				doc := mustExtract(t, data, &gofastcore.Options{Images: mode, Workers: 1})
				im := imageBlocks(doc)
				if len(im) != w.blocks {
					t.Fatalf("%d image blocks, want %d", len(im), w.blocks)
				}
				if w.blocks > 0 {
					if im[0].Image.MIME != w.mime || (im[0].Image.Data != nil) != w.data {
						t.Errorf("first image: mime %q, data %v; want mime %q, data %v", im[0].Image.MIME, im[0].Image.Data != nil, w.mime, w.data)
					}
				}
				// The document is the same for any number of workers.
				doc8 := mustExtract(t, data, &gofastcore.Options{Images: mode, Workers: 8})
				if diff := sameDocument(doc, doc8); diff != "" {
					t.Errorf("Workers 1 and 8 differ: %s", diff)
				}
				les := warningsByCode(doc, gofastcore.WarnLimitExceeded)
				if w.big {
					if len(les) != 1 || les[0].Message != bigUsedMessage {
						t.Errorf("limit.exceeded = %v; want exactly %q", les, bigUsedMessage)
					}
				} else if len(les) != 0 {
					t.Errorf("limit.exceeded = %v; want none", les)
				}
			})
		}
	}

	// The big object is unreadable where a small one has a meaning, and the
	// images say so as for one they cannot read.
	t.Run("hv2/unreadable", func(t *testing.T) {
		doc := mustExtract(t, heavyDoc("hv2", 70000), &gofastcore.Options{Images: gofastcore.ImagesData})
		ws := warningsByCode(doc, gofastcore.WarnImageUnsupportedEncoding)
		if len(ws) == 0 || !strings.Contains(ws[0].Message, "an image without a colour space") {
			t.Errorf("image.unsupported_encoding = %v; want one saying the colour space is missing", ws)
		}
	})
	t.Run("hv4/unreadable-mask", func(t *testing.T) {
		doc := mustExtract(t, heavyDoc("hv4", 70000), &gofastcore.Options{Images: gofastcore.ImagesData})
		ws := warningsByCode(doc, gofastcore.WarnImageAsStored)
		if len(ws) == 0 || !strings.Contains(ws[0].Message, "without its mask, which is not read: its colour key has more elements than are read here") {
			t.Errorf("image.as_stored = %v; want one saying the colour key was not read", ws)
		}
	})
}
