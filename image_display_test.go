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

// imageDisplayCase is a page of ordinary text with images added. Object
// 1 is a layer (an optional content group), object 2 a one-pixel gray
// image; objects are further objects, from 3.
type imageDisplayCase struct {
	name      string
	content   string
	resources string
	objects   []string
	// catalog is the document's optional content, layer 1 off if empty.
	catalog string
	extra   string
	// want are the display reasons of the image blocks of the page, in
	// their order.
	want []gofastcore.Display
}

const (
	hidden = gofastcore.DisplayHidden
	noInk  = gofastcore.DisplayNoInk
	// drawn draws /Im, object 2, in a box of its own below the text.
	drawn      = "q 100 0 0 100 72 400 cm /Im Do Q\n"
	drawnAgain = "q 100 0 0 100 300 400 cm /Im Do Q\n"
	layerOff   = "/OCProperties << /OCGs [1 0 R] /D << /OFF [1 0 R] >> >>"
	withImage  = "/XObject << /Im 2 0 R >> /Properties << /Layer 1 0 R >> /ExtGState << /Clear << /ca 0 >> /Stroke0 << /CA 0 >> /Half << /ca 0.5 >> >>"
	cellOfIm   = "/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 20 20] /XStep 20 /YStep 20 /Resources << /XObject << /Im 2 0 R >> >>"
	drawsInBox = "q 20 0 0 20 0 0 cm /Im Do Q"
)

var imageDisplayCases = []imageDisplayCase{
	// --- what the file declares, as for text ---
	{name: "optional content that is off", content: "/OC /Layer BDC " + drawn + "EMC", want: []gofastcore.Display{hidden}},
	{name: "optional content off by its base state", content: "/OC /Layer BDC " + drawn + "EMC",
		catalog: "/OCProperties << /OCGs [1 0 R] /D << /BaseState /OFF >> >>", want: []gofastcore.Display{hidden}},
	{name: "optional content off through a membership dictionary", content: "/OC /Members BDC " + drawn + "EMC",
		objects:   []string{"<< /Type /OCMD /OCGs [1 0 R] /P /AllOn >>"},
		resources: "/XObject << /Im 2 0 R >> /Properties << /Members 3 0 R >>", want: []gofastcore.Display{hidden}},
	{name: "a visibility expression that is off", content: "/OC /Members BDC " + drawn + "EMC",
		objects:   []string{"<< /Type /OCMD /VE [/Not [/Not 1 0 R]] >>"},
		resources: "/XObject << /Im 2 0 R >> /Properties << /Members 3 0 R >>", want: []gofastcore.Display{hidden}},
	{name: "one image in content that is off and one outside it", content: "/OC /Layer BDC " + drawn + "EMC " + drawnAgain,
		want: []gofastcore.Display{hidden, 0}},
	{name: "a form in optional content that is off, and the image again outside it", content: "/Box Do " + drawnAgain,
		objects:   []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /OC 1 0 R /Resources << /XObject << /Im 2 0 R >> >>", drawn)},
		resources: "/XObject << /Im 2 0 R /Box 3 0 R >>", want: []gofastcore.Display{hidden, 0}},
	{name: "a form drawn in content that is off, with a form inside it", content: "/OC /Layer BDC /Outer Do EMC",
		objects: []string{
			pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Resources << /XObject << /Inner 4 0 R >> >>", "/Inner Do"),
			pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Resources << /XObject << /Im 2 0 R >> >>", drawn)},
		resources: "/XObject << /Outer 3 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{hidden}},
	{name: "an image that is optional content itself, off", content: "q 100 0 0 100 72 400 cm /Own Do Q " + drawnAgain,
		objects:   []string{pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /OC 1 0 R", "\x80")},
		resources: "/XObject << /Im 2 0 R /Own 3 0 R >>", want: []gofastcore.Display{hidden, 0}},
	{name: "an inline image in content that is off, and one outside it",
		content: "/OC /Layer BDC q 100 0 0 100 72 400 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q EMC q 100 0 0 100 300 400 cm BI /W 1 /H 1 /CS /G /BPC 8 ID y EI Q",
		want:    []gofastcore.Display{hidden, 0}},
	{name: "an image mask in content that is off", content: "/OC /Layer BDC q 100 0 0 100 72 400 cm /Stencil Do Q EMC",
		objects:   []string{pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ImageMask true /BitsPerComponent 1", "\x00")},
		resources: "/XObject << /Stencil 3 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{hidden}},
	{name: "the appearance of a hidden annotation", content: "",
		objects: []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100] /Resources << /XObject << /Im 2 0 R >> >>", "q 100 0 0 100 0 0 cm /Im Do Q")},
		extra:   "/Annots [<< /Type /Annot /Subtype /Stamp /F 2 /Rect [300 400 400 500] /AP << /N 3 0 R >> >>]", want: []gofastcore.Display{hidden}},
	{name: "the appearance of an annotation not to be viewed", content: "",
		objects: []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100] /Resources << /XObject << /Im 2 0 R >> >>", "q 100 0 0 100 0 0 cm /Im Do Q")},
		extra:   "/Annots [<< /Type /Annot /Subtype /Stamp /F 32 /Rect [300 400 400 500] /AP << /N 3 0 R >> >>]", want: []gofastcore.Display{hidden}},
	{name: "the appearance of an annotation in optional content that is off", content: "",
		objects: []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100] /Resources << /XObject << /Im 2 0 R >> >>", "q 100 0 0 100 0 0 cm /Im Do Q")},
		extra:   "/Annots [<< /Type /Annot /Subtype /Stamp /OC 1 0 R /Rect [300 400 400 500] /AP << /N 3 0 R >> >>]", want: []gofastcore.Display{hidden}},
	{name: "opacity 0", content: "q /Clear gs " + drawn + "Q " + drawnAgain, want: []gofastcore.Display{noInk, 0}},
	{name: "an image mask painted with opacity 0", content: "q /Clear gs 100 0 0 100 72 400 cm /Stencil Do Q",
		objects:   []string{pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ImageMask true /BitsPerComponent 1", "\x00")},
		resources: "/XObject << /Stencil 3 0 R >> /ExtGState << /Clear << /ca 0 >> >>", want: []gofastcore.Display{noInk}},
	{name: "an inline image painted with opacity 0", content: "q /Clear gs 100 0 0 100 72 400 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q",
		want: []gofastcore.Display{noInk}},
	{name: "opacity 0 of the form that draws it", content: "q /Clear gs /Box Do Q",
		objects:   []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Group << /S /Transparency >> /Resources << /XObject << /Im 2 0 R >> /ExtGState << /Opaque << /ca 1 >> >> >>", "/Opaque gs "+drawn)},
		resources: "/XObject << /Box 3 0 R >> /ExtGState << /Clear << /ca 0 >> >>", want: []gofastcore.Display{noInk}},
	{name: "off and painted with opacity 0", content: "/OC /Layer BDC q /Clear gs " + drawn + "Q EMC", want: []gofastcore.Display{hidden | noInk}},
	{name: "a pattern that fills in content that is off", content: "/OC /Layer BDC /Pattern cs /P1 scn 100 400 200 100 re f EMC",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{hidden}},
	{name: "a pattern that fills with opacity 0", content: "q /Clear gs /Pattern cs /P1 scn 100 400 200 100 re f Q",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R >> /ExtGState << /Clear << /ca 0 >> >>", want: []gofastcore.Display{noInk}},
	{name: "a pattern whose cell switches its image off, filling twice",
		content:   "/Pattern cs /P1 scn 100 400 200 100 re f /OC /Layer BDC 350 100 100 50 re f EMC",
		objects:   []string{pdftest.Stream(strings.Replace(cellOfIm, "/XObject", "/Properties << /Layer 1 0 R >> /XObject", 1), "/OC /Layer BDC "+drawsInBox+" EMC")},
		resources: "/Pattern << /P1 3 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{hidden}},

	// --- one image for several areas: only what holds for each ---
	{name: "a pattern that fills in content that is off and in content that is not",
		content:   "/OC /Layer BDC /Pattern cs /P1 scn 100 400 200 100 re f EMC /Pattern cs /P1 scn 350 100 100 50 re f",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{0}},
	{name: "a pattern that fills with opacity 0 and then with opacity 1",
		content:   "q /Clear gs /Pattern cs /P1 scn 100 400 200 100 re f Q /Pattern cs /P1 scn 350 100 100 50 re f",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R >> /ExtGState << /Clear << /ca 0 >> >>", want: []gofastcore.Display{0}},
	{name: "a pattern that fills twice in content that is off",
		content:   "/OC /Layer BDC /Pattern cs /P1 scn 100 400 200 100 re f 350 100 100 50 re f EMC",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{hidden}},
	{name: "two patterns of one image, one filling in content that is off",
		content:   "/OC /Layer BDC /Pattern cs /P1 scn 100 400 200 100 re f EMC /Pattern cs /P2 scn 350 100 100 50 re f",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox), pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R /P2 4 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{0}},
	{name: "two patterns of one image, both filling in content that is off",
		content:   "/OC /Layer BDC /Pattern cs /P1 scn 100 400 200 100 re f /Pattern cs /P2 scn 350 100 100 50 re f EMC",
		objects:   []string{pdftest.Stream(cellOfIm, drawsInBox), pdftest.Stream(cellOfIm, drawsInBox)},
		resources: "/Pattern << /P1 3 0 R /P2 4 0 R >> /Properties << /Layer 1 0 R >>", want: []gofastcore.Display{hidden}},

	// --- no reason: what is shown, and what is not declared ---
	{name: "an image", content: drawn, want: []gofastcore.Display{0}},
	{name: "optional content that is on", content: "/OC /Layer BDC " + drawn + "EMC",
		catalog: "/OCProperties << /OCGs [1 0 R] /D << /ON [1 0 R] >> >>", want: []gofastcore.Display{0}},
	{name: "marked content that is not optional", content: "/Span << /MCID 0 >> BDC " + drawn + "EMC", want: []gofastcore.Display{0}},
	{name: "an annotation that is shown", content: "",
		objects: []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100] /Resources << /XObject << /Im 2 0 R >> >>", "q 100 0 0 100 0 0 cm /Im Do Q")},
		extra:   "/Annots [<< /Type /Annot /Subtype /Stamp /F 4 /Rect [300 400 400 500] /AP << /N 3 0 R >> >>]", want: []gofastcore.Display{0}},
	{name: "half transparent", content: "q /Half gs " + drawn + "Q", want: []gofastcore.Display{0}},
	{name: "stroke opacity 0, which paints no image", content: "q /Stroke0 gs " + drawn + "Q", want: []gofastcore.Display{0}},
	{name: "after content that is off has ended", content: "/OC /Layer BDC EMC q /Clear gs Q " + drawn, want: []gofastcore.Display{0}},
	{name: "an image with a soft mask", content: "q 100 0 0 100 72 400 cm /Masked Do Q",
		objects:   []string{pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 2 0 R", "\x80")},
		resources: "/XObject << /Masked 3 0 R >>", want: []gofastcore.Display{0}},
	{name: "an image beyond the edge of the page", content: "q 100 0 0 100 900 400 cm /Im Do Q", want: []gofastcore.Display{0}},
	{name: "an image outside a clipping path", content: "q 0 0 10 10 re W n " + drawn + "Q", want: []gofastcore.Display{0}},
	{name: "an image of no size", content: "q 0.01 0 0 0.01 72 400 cm /Im Do Q", want: []gofastcore.Display{0}},
	{name: "an image under a shape drawn later", content: drawn + "1 g 60 390 200 200 re f 0 g", want: []gofastcore.Display{0}},
}

func (c imageDisplayCase) doc(with bool) synthDoc {
	catalog, resources := c.catalog, c.resources
	if catalog == "" {
		catalog = layerOff
	}
	if resources == "" {
		resources = withImage
	}
	p := synthPage{Content: visibleLines, Resources: resources}
	if with {
		p.Content, p.Extra = visibleLines+c.content, c.extra
	}
	objects := append([]string{"<< /Type /OCG /Name (A layer) >>", grayImage}, c.objects...)
	return synthDoc{Objects: objects, Catalog: catalog, Pages: []synthPage{p}}
}

// TestImageDisplay: an image that the file itself declares not shown, or
// painted with no ink, has the reason text in the same state has, by the
// same switches; an image the file says nothing of has none, whatever
// covers, clips or masks it.
func TestImageDisplay(t *testing.T) {
	for _, c := range imageDisplayCases {
		t.Run(c.name, func(t *testing.T) {
			doc := mustExtract(t, c.doc(true).bytes(), nil)
			part := &doc.Parts[0]
			var got []gofastcore.Display
			for _, b := range part.Blocks {
				if b.Kind == gofastcore.KindImage {
					got = append(got, b.Display)
					if len(b.Spans) != 0 || b.Image == nil {
						t.Errorf("image block %+v", b)
					}
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("reasons of the images %q, want %q\n%s", got, c.want, describe(part))
			}
			// The text of the page is what it is without the images.
			plain := mustExtract(t, c.doc(false).bytes(), nil)
			if got, want := visibleBlocks(part), visibleBlocks(&plain.Parts[0]); got != want {
				t.Errorf("text blocks with the images:\n%swithout them:\n%s", got, want)
			}
			// The same for any number of workers and with the bytes.
			for _, opts := range []gofastcore.Options{{Workers: 4}, {Images: gofastcore.ImagesData}} {
				other := mustExtract(t, c.doc(true).bytes(), &opts)
				var again []gofastcore.Display
				for _, b := range other.Parts[0].Blocks {
					if b.Kind == gofastcore.KindImage {
						again = append(again, b.Display)
					}
				}
				if fmt.Sprint(again) != fmt.Sprint(got) {
					t.Errorf("with %+v: reasons %q, and %q without", opts, again, got)
				}
			}
			// A caller can leave out what is declared not shown: the
			// images with a reason are then not in the Markdown.
			var sb strings.Builder
			if err := doc.WriteMarkdown(&sb, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayAny}); err != nil {
				t.Fatal(err)
			}
			shown := 0
			for _, d := range c.want {
				if d == 0 {
					shown++
				}
			}
			if n := strings.Count(sb.String(), "<!-- image -->"); n != shown { // their data is not asked for
				t.Errorf("%d images in the Markdown with every reason excluded, want %d:\n%s", n, shown, sb.String())
			}
		})
	}
}

// TestImageDisplayOnDescription: with no image blocks (ImagesNone), the
// note that keeps a figure's description (/Alt) has the reasons the
// image block has with them.
func TestImageDisplayOnDescription(t *testing.T) {
	const figure = "/Figure << /MCID 2 >> BDC q 50 0 0 50 300 500 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q EMC\n"
	for _, c := range []struct {
		name, figure, resources string
		want                    gofastcore.Display
	}{
		{"shown", figure, "", 0},
		{"in optional content that is off", "/OC /Layer BDC " + figure + "EMC\n", "/Properties << /Layer 11 0 R >>", hidden},
		{"painted with opacity 0", "q /Clear gs " + figure + "Q\n", "/ExtGState << /Clear << /ca 0 >> >>", noInk},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := taggedDoc()
			// The layer is one object more, after those of the tree, which
			// are numbered in what refers to them.
			d.Objects = append(append([]string(nil), d.Objects...), "<< /Type /OCG /Name (A layer) >>")
			d.Catalog += " /OCProperties << /OCGs [11 0 R] /D << /OFF [11 0 R] >> >>"
			d.Pages[0].Content = strings.Replace(d.Pages[0].Content, figure, c.figure, 1)
			d.Pages[0].Resources = c.resources
			// The catalog of taggedDoc refers to the page as object 15:
			// with one object more it is 16.
			for i := range d.Objects {
				d.Objects[i] = strings.ReplaceAll(d.Objects[i], "/Pg 15 0 R", "/Pg 16 0 R")
			}
			var image, note *gofastcore.Block
			with := mustExtract(t, d.bytes(), nil)
			for i, b := range with.Parts[0].Blocks {
				if b.Kind == gofastcore.KindImage {
					image = &with.Parts[0].Blocks[i]
				}
			}
			none := mustExtract(t, d.bytes(), &gofastcore.Options{Images: gofastcore.ImagesNone})
			for i, b := range none.Parts[0].Blocks {
				if b.Kind == gofastcore.KindNote {
					note = &none.Parts[0].Blocks[i]
				}
			}
			if image == nil || note == nil {
				t.Fatalf("image block %v, note %v", image != nil, note != nil)
			}
			if image.Text != "A red square on white" || image.Display != c.want {
				t.Errorf("image %q with reasons %q, want %q", image.Text, image.Display, c.want)
			}
			if note.Text != image.Text || note.Display != c.want || note.Loc != image.Loc || len(note.Attrs) != 2 ||
				note.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || note.Attrs["attribute"] != "Alt" {
				t.Errorf("note %q with reasons %q at %+v, attrs %v; the image has %q at %+v", note.Text, note.Display, note.Loc, note.Attrs, image.Display, image.Loc)
			}
		})
	}
}
