// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

const (
	imageText = gofastcore.WarnPartImageText
	textUnder = gofastcore.AttrTextUnder
	noData    = gofastcore.AttrNoData
)

// The pictures that the pages of these tests draw, from object 1.
var scanObjects = []string{
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x10\x20\x30\x40"),
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ImageMask true /BitsPerComponent 1", "\x00"),
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 1 0 R", "\x10\x20\x30\x40"),
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /JBIG2Decode", "not a picture"),
	"<< /Type /OCG /Name (Layer) >>",
	pdftest.Stream("/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 20 20] /XStep 20 /YStep 20 /Resources << /XObject << /Im 1 0 R >> >>", "q 20 0 0 20 0 0 cm /Im Do Q"),
	pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Group << /S /Transparency >> /Resources << /XObject << /Im 1 0 R >> >>", "q 612 0 0 792 0 0 cm /Im Do Q"),
	pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 306 100] /Matrix [2 0 0 2 0 592] /Resources << /XObject << /Im 1 0 R >> >>", "q 306 0 0 396 0 -296 cm /Im Do Q"),
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8 /Mask 2 0 R", "\x10\x20\x30\x40"),
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8 /SMask null /SMaskInData 0", "\x10\x20\x30\x40"),
	pdftest.Stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /Filter /JPXDecode /SMaskInData 1", "not a picture"),
	pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Group << /S /Transparency >> /Resources << /XObject << /Im 1 0 R >> /ExtGState << /Normal << /BM /Normal >> >> >>", "/Normal gs q 612 0 0 792 0 0 cm /Im Do Q"),
}

// scanDoc is a document whose pages have the contents given.
func scanDoc(contents ...string) []byte {
	b := pdftest.New()
	for _, o := range scanObjects {
		b.Add(o)
	}
	font := len(scanObjects) + 3
	var pages []pdftest.PageSpec
	for _, c := range contents {
		pages = append(pages, pdftest.PageSpec{Content: c, Resources: fmt.Sprintf("/Font << /F1 %d 0 R >> "+
			"/XObject << /Im 1 0 R /Stencil 2 0 R /Masked 3 0 R /JBIG2 4 0 R /Group 7 0 R /Form 8 0 R /KeyMask 9 0 R /NoMask 10 0 R /InData 11 0 R /NormalGroup 12 0 R >> /Properties << /Layer 5 0 R >> "+
			"/Pattern << /P1 6 0 R >> /ExtGState << /Clear << /ca 0 >> /Half << /ca 0.5 >> /Multiply << /BM /Multiply >> /Normal << /BM [/Normal] /SMask /None >> /Compatible << /BM /Compatible >> /Soft << /SMask << /S /Alpha /G 7 0 R >> >> >>", font)})
	}
	doc := pdftest.Doc(pdftest.DocOptions{Base: b}, pages...)
	doc.Set(font-2, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /OCProperties << /OCGs [5 0 R] /D << /OFF [5 0 R] >> >> >>", font-1))
	return doc.Bytes()
}

// drawAt draws a picture in a box of the page, of 612 by 792 points.
func drawAt(name string, x, y, w, h int) string {
	return fmt.Sprintf("q %d 0 0 %d %d %d cm /%s Do Q\n", w, h, x, y, name)
}

// words sets text at a height of the page in render mode mode.
func words(mode, y int, text string) string {
	return fmt.Sprintf("BT /F1 12 Tf %d Tr 72 %d Td (%s) Tj ET\n", mode, y, text)
}

func full(name string) string { return drawAt(name, 0, 0, 612, 792) }

// message returns the message of a warning of a part, "" for none.
func message(p *gofastcore.Part, code string) string {
	for _, w := range p.Warnings {
		if w.Code == code {
			return w.Message
		}
	}
	return ""
}

// attrs lists the attribute of the image blocks of a part, "-" for an
// image without it.
func attrs(p *gofastcore.Part, key string) string {
	var got []string
	for _, b := range p.Blocks {
		if b.Image != nil {
			got = append(got, cmp.Or(b.Attrs[key], "-"))
		}
	}
	return strings.Join(got, " ")
}

// TestScanWithText: which pages are said to be scans that hold their
// text, and how much text each picture says is under it.
func TestScanWithText(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one worker, and nothing for the race detector to find; TestSkipScanImages reads such pages with several")
	}
	const covers = "pictures cover %d%% of the page; %d of its %d characters have no ink or lie under a picture"
	mark := func(cover, under, all int) string { return fmt.Sprintf(covers, cover, under, all) }
	for _, c := range []struct {
		name, content string
		want          string // the message, "" for no warning
		under         string
	}{
		{"text with no ink over the picture", full("Im") + words(3, 700, "Some words here"), mark(100, 13, 13), "13"},
		{"text with no ink before the picture", words(3, 700, "Some words here") + full("Im"), mark(100, 13, 13), "13"},
		{"text painted before the picture", words(0, 700, "Some words here") + full("Im"), mark(100, 13, 13), "13"},
		{"text painted over the picture", full("Im") + words(0, 700, "Some words here"), "", "-"},
		{"text of opacity 0", full("Im") + "/Clear gs " + words(0, 700, "Some words here"), mark(100, 13, 13), "13"},
		{"text painted before a stencil", words(0, 700, "Some words here") + full("Stencil"), "", "-"},
		{"text painted before a picture with a mask", words(0, 700, "Some words here") + full("Masked"), "", "-"},
		{"text painted before a picture seen through", words(0, 700, "Some words here") + "q /Half gs " + full("Im") + "Q", "", "-"},
		{"text painted before a picture that is multiplied with it", words(0, 700, "Some words here") + "q /Multiply gs " + full("Im") + "Q", "", "-"},
		{"text painted before a picture under a soft mask", words(0, 700, "Some words here") + "q /Soft gs " + full("Im") + "Q", "", "-"},
		{"text painted before a picture of the normal blend mode", words(0, 700, "Some words here") + "q /Multiply gs /Normal gs " + full("Im") + "Q", mark(100, 13, 13), "13"},
		{"text painted before a group with a picture", words(0, 700, "Some words here") + "/Group Do ", mark(100, 13, 13), "13"},
		{"text painted before a group that is multiplied with it", words(0, 700, "Some words here") + "q /Multiply gs /Group Do Q", "", "-"},
		{"text painted before a group that is multiplied with it and sets the normal blend mode", words(0, 700, "Some words here") + "q /Multiply gs /NormalGroup Do Q", "", "-"},
		{"text painted before a picture that is drawn twice", words(0, 700, "Some words here") + full("Im") + full("Im"), mark(100, 13, 13), "13 13"},
		{"text painted over a picture, and a small one after it", full("Im") + words(0, 700, "Some words here") + drawAt("Im", 0, 0, 50, 50), "", "- -"},
		{"text painted before an inline picture", words(0, 700, "Some words here") + "q 612 0 0 792 0 0 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q", mark(100, 13, 13), "13"},
		{"text painted before an inline stencil", words(0, 700, "Some words here") + "q 612 0 0 792 0 0 cm BI /W 1 /H 1 /IM true ID x EI Q", "", "-"},
		{"text painted before the tiles of a pattern", words(0, 700, "Some words here") + "/Pattern cs /P1 scn 0 0 612 792 re f", "", "-"},
		{"text with no ink under a stencil", full("Stencil") + words(3, 700, "Some words here"), mark(100, 13, 13), "13"},
		{"text painted before and after the picture", words(0, 700, "under") + full("Im") + words(0, 100, "above"), "", "5"},
		// Text with ink that only a picture hides: nearly all of it is hidden
		// under a scan, and part of it under a photo of a designed page.
		{"17 of 20 characters covered", words(0, 700, "abcdefghijklmnopq") + full("Im") + words(0, 100, "rst"), mark(100, 17, 20), "17"},
		{"16 of 20 characters covered", words(0, 700, "abcdefghijklmnop") + full("Im") + words(0, 100, "qrst"), "", "16"},
		{"half with no ink, some covered", words(0, 700, "ab") + full("Im") + words(3, 400, "abcde") + words(0, 100, "fgh"), mark(100, 7, 10), "7"},
		{"less than half with no ink, some covered", words(0, 700, "abc") + full("Im") + words(3, 400, "abcd") + words(0, 100, "fgh"), "", "7"},
		{"a longer line painted over the picture", full("Im") + words(3, 700, "Some words here") + words(0, 100, "Copied from a library book"), "", "13"},
		{"a page number painted over the picture", full("Im") + words(3, 700, "Some words here") + words(0, 50, "12"), mark(100, 13, 15), "13"},
		{"a picture under half of the page", drawAt("Im", 0, 400, 612, 390) + words(3, 700, "Some words here"), "", "13"},
		{"a picture over half of the page", drawAt("Im", 0, 392, 612, 400) + words(3, 700, "Some words here"), mark(50, 13, 13), "13"},
		{"text with no ink outside the picture", drawAt("Im", 0, 392, 612, 400) + words(3, 100, "Some words here"), mark(50, 13, 13), "-"},
		{"strips that cover the page together", drawAt("Im", 0, 528, 612, 264) + drawAt("Im", 0, 264, 612, 264) + drawAt("Im", 0, 0, 612, 264) +
			words(3, 700, "Some words") + words(3, 300, "here"), mark(100, 13, 13), "9 4 -"},
		{"pictures that cover the same third of the page", strings.Repeat(drawAt("Im", 0, 528, 612, 264), 3) + words(3, 700, "Some words"), "", "9 9 9"},
		{"a picture mostly outside the page", drawAt("Im", -500, 0, 612, 792) + words(3, 700, "Some words"), "", "9"},
		{"a picture that is off", "/OC /Layer BDC " + full("Im") + "EMC " + words(3, 700, "Some words"), "", "-"},
		{"a picture of opacity 0", "q /Clear gs " + full("Im") + "Q " + words(3, 700, "Some words"), "", "-"},
		{"a picture and no text", full("Im"), "", "-"},
		{"a picture and text of spaces", full("Im") + words(3, 700, "   "), "", "-"},
		{"text and no picture", words(3, 700, "Some words"), "", ""},
		{"text painted before a picture that is off", words(0, 700, "Some words") + "/OC /Layer BDC " + full("Im") + "EMC ", "", "-"},
		{"text painted before a picture of opacity 0", words(0, 700, "Some words") + "q /Clear gs " + full("Im") + "Q ", "", "-"},
		{"text painted before a picture with a stencil for a mask", words(0, 700, "Some words here") + full("KeyMask"), "", "-"},
		{"text painted before a picture whose masks are none", words(0, 700, "Some words here") + full("NoMask"), mark(100, 13, 13), "13"},
		{"text painted before a JPEG 2000 that says it has an alpha", words(0, 700, "Some words here") + full("InData"), "", "-"},
		{"text painted before a picture of the compatible blend mode", words(0, 700, "Some words here") + "q /Compatible gs " + full("Im") + "Q", mark(100, 13, 13), "13"},
		{"text painted before an inline picture that is no stencil", words(0, 700, "Some words here") + "q 612 0 0 792 0 0 cm BI /W 1 /H 1 /CS /G /BPC 8 /IM false ID x EI Q", mark(100, 13, 13), "13"},
		// What counts: the characters, half of them at least, and half of
		// the page, by the middle of a run.
		{"half of the characters", full("Im") + words(3, 700, "abcd") + words(0, 600, "efgh"), mark(100, 4, 8), "4"},
		{"fewer than half of the characters", full("Im") + words(3, 700, "abcd") + words(0, 600, "efghi"), "", "4"},
		{"characters of two bytes, and a space that is not the usual one", full("Im") + words(3, 700, "\\351\\351\\240\\351") + words(0, 600, "abc"), mark(100, 3, 6), "3"},
		{"a picture just under half of the page", drawAt("Im", 0, 397, 612, 395) + words(3, 700, "Some words here"), "", "13"},
		{"two pictures that cover most of the page together", drawAt("Im", 0, 436, 612, 356) + drawAt("Im", 0, 79, 612, 357) + words(3, 700, "Some words here"), mark(90, 13, 13), "13 -"},
		{"text whose middle is in the picture", drawAt("Im", 102, 600, 50, 200) + words(3, 700, "Some words here"), "", "13"},
		{"text that only begins in the picture", drawAt("Im", 60, 600, 40, 200) + words(3, 700, "Some words here"), "", "-"},
		{"text with its baseline just under the picture", drawAt("Im", 0, 702, 612, 10) + words(3, 700, "Some words here"), "", "13"},
		{"turned text with its baseline just beside the picture", drawAt("Im", 280, 0, 20, 792) + "BT /F1 12 Tf 3 Tr 0 1 -1 0 302 300 Tm (Some words here) Tj ET", "", "13"},
		// A picture that is cropped: what shows of it counts.
		{"text painted before a picture that is clipped", words(0, 700, "Some words here") + "q 0 0 612 690 re W n " + full("Im") + "Q", "", "-"},
		{"text painted before a picture clipped to all of the page", words(0, 700, "Some words here") + "q 0 0 612 792 re W n " + full("Im") + "Q", mark(100, 13, 13), "13"},
		{"text painted before and beside a photo that is cropped", words(0, 700, "Some words here") + words(0, 150, "under") + "q 72 100 200 150 re W n 900 0 0 1100 -100 -100 cm /Im Do Q", "", "5"},
		{"text with no ink beside a picture that is clipped", "q 0 0 612 690 re W n " + full("Im") + "Q " + words(3, 700, "Some words here"), mark(87, 13, 13), "-"},
		{"a picture clipped to less than half of the page", "q 0 400 612 392 re W n " + full("Im") + "Q " + words(3, 700, "Some words here"), "", "13"},
		{"a picture after the clip has ended", words(0, 700, "Some words here") + "q 0 0 612 690 re W n Q " + full("Im"), mark(100, 13, 13), "13"},
		{"a picture clipped to nothing", words(0, 700, "Some words here") + "q 0 0 0 0 re W n " + full("Im") + "Q", "", "-"},
		{"a picture clipped to a triangle", words(0, 100, "Some words here") + "q 0 0 m 612 0 l 0 792 l h W n " + full("Im") + "Q", "", "-"},
		{"a picture clipped to a triangle, and a small one", words(0, 100, "Some words here") + "q 0 0 m 612 0 l 0 792 l h W n " + full("Im") + "Q " + drawAt("Im", 0, 0, 50, 50), "", "- -"},
		{"text with no ink and a picture clipped to a triangle", words(3, 100, "Some words here") + "q 0 0 m 612 0 l 0 792 l h W n " + full("Im") + "Q", mark(100, 13, 13), "13"},
		{"a picture painted through text", words(0, 700, "Some words here") + "BT /F1 60 Tf 7 Tr 72 300 Td (PHOTO) Tj ET " + full("Im"), "", "-"},
		{"text painted before and beside a form that its box clips", words(0, 700, "Some words here") + words(0, 100, "beside") + "/Form Do ", "", "13"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := scanDoc(c.content)
			for _, mode := range imageModes {
				part := &mustExtract(t, data, &gofastcore.Options{Images: mode}).Parts[0]
				if got := message(part, imageText); got != c.want {
					t.Errorf("images %v: %q, want %q", mode, got, c.want)
				}
				if part.Has(imageText) && part.Has(gofastcore.WarnPartImageOnly) {
					t.Errorf("images %v: both warnings on one page", mode)
				}
				if mode == gofastcore.ImagesNone {
					continue
				}
				if got := attrs(part, textUnder); got != c.under {
					t.Errorf("images %v: text under the images %q, want %q", mode, got, c.under)
				}
				if got := attrs(part, noData); strings.Trim(got, "- ") != "" {
					t.Errorf("images %v: %q, with nothing asked to be held back", mode, got)
				}
				if mode == gofastcore.ImagesData {
					for _, b := range part.Blocks {
						if b.Image != nil && b.Image.ID == "obj-1" && b.Image.Data != nil {
							return
						}
					}
					if strings.Contains(c.content, "/Im Do") {
						t.Error("no data")
					}
				}
			}
		})
	}
}

// TestScanTurned: the boxes are those of the page as it is displayed.
func TestScanTurned(t *testing.T) {
	for _, rotate := range []int{90, 180, 270} {
		b := pdftest.New()
		b.Add(scanObjects[0])
		data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
			Content:   words(3, 700, "Some words") + drawAt("Im", 0, 392, 612, 400),
			Resources: "/Font << /F1 4 0 R >> /XObject << /Im 1 0 R >>",
			Extra:     fmt.Sprintf("/Rotate %d /CropBox [0 92 612 792]", rotate),
		}).Bytes()
		part := &mustExtract(t, data, nil).Parts[0]
		if got := message(part, imageText); !strings.HasPrefix(got, "pictures cover 57% of the page; 9 of its 9 ") || attrs(part, textUnder) != "9" {
			t.Errorf("turned by %d: %q, text under %q", rotate, got, attrs(part, textUnder))
		}
	}
}

// TestScanClipTurned: the part of a picture that shows is that of the
// page as it is displayed.
func TestScanClipTurned(t *testing.T) {
	for _, rotate := range []int{0, 90, 180, 270} {
		b := pdftest.New()
		b.Add(scanObjects[0])
		data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
			Content:   words(0, 700, "Some words here and there") + words(0, 100, "too") + "q 0 392 612 400 re W n " + full("Im") + "Q",
			Resources: "/Font << /F1 4 0 R >> /XObject << /Im 1 0 R >>",
			Extra:     fmt.Sprintf("/Rotate %d", rotate),
		}).Bytes()
		part := &mustExtract(t, data, nil).Parts[0]
		if got := message(part, imageText); !strings.HasPrefix(got, "pictures cover 50% of the page; 21 of its 24 ") || attrs(part, textUnder) != "21" {
			t.Errorf("turned by %d: %q, text under %q", rotate, got, attrs(part, textUnder))
		}
	}
}

// TestScanOffPage: text that is left out is no text that the page holds.
func TestScanOffPage(t *testing.T) {
	data := scanDoc(full("Im") + "BT /F1 12 Tf 3 Tr 2000 700 Td (Outside the page) Tj ET")
	for _, leave := range []bool{false, true} {
		part := &extractWith(t, &gofastpdf.Extractor{NoOffPageText: leave, SkipScanImages: 1}, data, &gofastcore.Options{Images: gofastcore.ImagesData}).Parts[0]
		if got, held := message(part, imageText) != "", attrs(part, noData) == imageText; got == leave || held == leave {
			t.Errorf("left out %v: warning %v, held back %v", leave, got, held)
		}
	}
}

// TestScanBoundSaid: a page of more images and runs than are compared
// says how many images were left out.
func TestScanBoundSaid(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one worker, and nothing for the race detector to find")
	}
	const n = 4200 // more than 1<<24 pairs
	var content strings.Builder
	for i := range n {
		fmt.Fprintf(&content, "q 1 0 0 1 %d %d cm /Im Do Q\n", i%600, i/600)
	}
	content.WriteString("BT /F1 1 Tf 3 Tr\n")
	for i := range n {
		fmt.Fprintf(&content, "1 0 0 1 %d %d Tm (x) Tj\n", 10*(i%60), 100+10*(i/60))
	}
	content.WriteString("ET")
	doc := mustExtract(t, scanDoc(content.String()), nil)
	want := fmt.Sprintf("under them (%d images)", n-(1<<24)/n)
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, want) {
			return
		}
	}
	t.Errorf("no warning with %q", want)
}

// extractWith reads data with an extractor.
func extractWith(t *testing.T, e *gofastpdf.Extractor, data []byte, opts *gofastcore.Options) *gofastcore.Document {
	t.Helper()
	doc, err := e.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkContract(doc, opts); err != nil {
		t.Fatalf("contract: %v", err)
	}
	return doc
}

// TestSkipScanImages: the data of the images of scanned pages with enough
// text is held back, that of all others is given, and the images are
// still listed; the same for any number of workers.
func TestSkipScanImages(t *testing.T) {
	data := scanDoc(
		full("Im")+words(3, 700, "Some words here"),                       // 13 characters
		full("JBIG2")+words(3, 700, "Some words here"),                    // a warning when it is read
		full("Im")+words(3, 700, "Two"),                                   // 3
		full("Im"),                                                        // a scan without text
		drawAt("Im", 0, 0, 100, 100)+words(0, 700, "Some words here too"), // an ordinary page
	)
	// What holds an image's data once, in the order of the pages: the
	// first page that is not held back.
	for _, c := range []struct {
		skip int
		held string // by page
		data string // the pages with data
	}{
		{0, "00000", "1"}, {-1, "00000", "1"}, {1, "11100", "4"}, {3, "11100", "4"}, {4, "11000", "3"}, {13, "11000", "3"}, {14, "00000", "1"},
	} {
		var first *gofastcore.Document
		for _, workers := range []int{1, 2, 8} {
			doc := extractWith(t, &gofastpdf.Extractor{SkipScanImages: c.skip}, data, &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers})
			if first == nil {
				first = doc
			} else if !reflect.DeepEqual(doc.Parts, first.Parts) {
				t.Errorf("hold back from %d: %d workers give another result than 1", c.skip, workers)
			}
			held, with := "", ""
			for i := range doc.Parts {
				p := &doc.Parts[i]
				is := attrs(p, noData) == imageText
				if is {
					held += "1"
				} else {
					held += "0"
				}
				if said := strings.HasSuffix(message(p, imageText), "; the data of its pictures is held back, as asked (Extractor.SkipScanImages)"); said != is {
					t.Errorf("hold back from %d: page %d says %q", c.skip, i+1, message(p, imageText))
				}
				for _, b := range p.Blocks {
					if b.Image == nil {
						continue
					}
					if b.Image.ID == "" || b.Image.Width != 2 || b.Loc.BBox == (gofastcore.Rect{}) {
						t.Errorf("hold back from %d: page %d: the image is %+v at %v", c.skip, i+1, b.Image, b.Loc.BBox)
					}
					if len(b.Image.Data) > 0 {
						with += fmt.Sprint(i + 1)
					}
				}
			}
			if held != c.held || with != c.data {
				t.Errorf("hold back from %d: pages held back %s, want %s; pages with data %q, want %q", c.skip, held, c.held, with, c.data)
			}
			// An image that is held back is not read, so nothing is said
			// of how it is stored.
			if got, want := doc.Parts[1].Has(gofastcore.WarnImageUnsupportedEncoding), c.held[1] == '0'; got != want {
				t.Errorf("hold back from %d: the JBIG2 image is said to be unsupported: %v", c.skip, got)
			}
		}
	}
	// Without the data of the images there is nothing to hold back.
	for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesNone} {
		opts := &gofastcore.Options{Images: mode}
		if got, want := extractWith(t, &gofastpdf.Extractor{SkipScanImages: 1}, data, opts), extractWith(t, &gofastpdf.Extractor{}, data, opts); !reflect.DeepEqual(got.Parts, want.Parts) {
			t.Errorf("images %v: holding back changes the document", mode)
		}
	}
}

// TestSkipScanImagesPage: a page read by itself holds back the same.
func TestSkipScanImagesPage(t *testing.T) {
	data := scanDoc(full("Im")+words(3, 700, "Some words here"), full("Im"))
	f, err := (&gofastpdf.Extractor{SkipScanImages: 5}).OpenBytes(data, &gofastcore.Options{Images: gofastcore.ImagesData})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for n, want := range []string{imageText, "-"} {
		page, err := f.Page(n + 1)
		if err != nil {
			t.Fatal(err)
		}
		part, err := page.Part()
		if err != nil {
			t.Fatal(err)
		}
		if got := attrs(&part, noData); got != want {
			t.Errorf("page %d: %q, want %q", n+1, got, want)
		}
		for _, b := range part.Blocks {
			if b.Image != nil && (len(b.Image.Data) > 0) != (want == "-") {
				t.Errorf("page %d: %d bytes of data", n+1, len(b.Image.Data))
			}
		}
	}
}

// TestXPSScanWithText: the same for an XPS page, but for text painted
// before a picture: whether an image has an alpha is in its data.
func TestXPSScanWithText(t *testing.T) {
	picture := `<Path Data="M 0,0 L 816,0 L 816,1056 L 0,1056 Z"><Path.Fill><ImageBrush ImageSource="/Resources/a.png" Viewbox="0,0,2,2" Viewport="0,0,816,1056" ViewportUnits="Absolute" ViewboxUnits="Absolute"/></Path.Fill></Path>`
	clear := xpstest.Glyphs(96, 60, 16, "Some words here", `Opacity="0"`)
	black := xpstest.Glyphs(96, 60, 16, "Some words here", "")
	const want = "pictures cover 100% of the page; 13 of its 13 characters have no ink or lie under a picture"
	for _, c := range []struct{ name, body, want, under string }{
		{"text of opacity 0 over the picture", picture + clear, want, "13"},
		{"text of opacity 0 before the picture", clear + picture, want, "13"},
		{"text over the picture", picture + black, "", "-"},
		{"text painted before the picture", black + picture, "", "-"},
	} {
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, c.body))
		pkg.Add("Resources/a.png", xpsPNG(t, 2, 2))
		for _, skip := range []int{0, 5} {
			part := &extractWith(t, &gofastpdf.Extractor{SkipScanImages: skip}, pkg.Bytes(), &gofastcore.Options{Images: gofastcore.ImagesData}).Parts[0]
			held := skip > 0 && c.want != ""
			msg, _, said := strings.Cut(message(part, imageText), "; the data of")
			if msg != c.want || said != held || attrs(part, textUnder) != c.under || (attrs(part, noData) == imageText) != held {
				t.Errorf("%s, hold back from %d: %q, text under %q, no data %q", c.name, skip, message(part, imageText), attrs(part, textUnder), attrs(part, noData))
			}
			for _, b := range part.Blocks {
				if b.Image != nil && (len(b.Image.Data) == 0) != held {
					t.Errorf("%s, hold back from %d: %d bytes of data", c.name, skip, len(b.Image.Data))
				}
			}
		}
	}
}
