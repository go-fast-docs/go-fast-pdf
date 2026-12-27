// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

// taggedDoc is a tagged PDF of one page.
func taggedDoc() synthDoc {
	// The page is object 15: the catalog is 11, after the objects here.
	objects := []string{
		"<< /Type /StructTreeRoot /K 2 0 R /ParentTree 9 0 R /RoleMap << /Title /H1 /Heading /Title >> /IDTree 10 0 R >>",
		"<< /Type /StructElem /S /Document /P 1 0 R /K [3 0 R 4 0 R 5 0 R 6 0 R] /ID (doc) >>", // its first content has an identifier nearer
		"<< /Type /StructElem /S /Heading /P 2 0 R /K 0 /Pg 15 0 R /ID (head-1) >>",            // Heading is Title is H1
		"<< /Type /StructElem /S /P /P 2 0 R /K [<< /Type /MCR /MCID 1 /Pg 15 0 R >>] /ID (para-1) >>",
		"<< /Type /StructElem /S /Figure /P 2 0 R /Alt (A red square on white) /K 2 /Pg 15 0 R /ID (fig) >>",
		"<< /Type /StructElem /S /Sect /P 2 0 R /K 7 0 R /ID (sect-1) >>",
		"<< /Type /StructElem /S /Sect /P 6 0 R /K 8 0 R >>",
		"<< /Type /StructElem /S /H /P 7 0 R /K 3 /Pg 15 0 R >>", // in two sections: level 2
		"<< /Nums [0 [3 0 R 4 0 R 5 0 R 8 0 R]] >>",
		"<< /Names [(doc) 2 0 R (fig) 5 0 R (head-1) 3 0 R (para-1) 4 0 R (sect-1) 6 0 R] >>",
	}
	content := "/Heading << /MCID 0 >> BDC " + set("F1", 10, 72, 720, "The Title Set Plain") + "EMC\n" +
		"/P << /MCID 1 >> BDC " + set("F1", 20, 72, 680, "Large Text Tagged as Text") + para(640, "The body") + "EMC\n" +
		"/Figure << /MCID 2 >> BDC q 50 0 0 50 300 500 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q EMC\n" +
		"/H << /MCID 3 >> BDC " + set("F1", 10, 72, 450, "A Subsection") + "EMC\n" +
		set("F1", 10, 72, 420, "Untagged text at the end.")
	return synthDoc{Font: fontCourier, Objects: objects, Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >>",
		Pages: []synthPage{{Content: content, Extra: "/StructParents 0"}}}

}

// A tagged PDF: what its structure tree says of its content.
func TestTaggedPDF(t *testing.T) {
	d := taggedDoc()
	objects := d.Objects
	check := func(t *testing.T, part gofastcore.Part) {
		t.Helper()
		var got []string
		for _, b := range part.Blocks {
			switch {
			case b.Kind == gofastcore.KindHeading:
				got = append(got, fmt.Sprintf("H%d %s %s", b.Level, b.Origin, b.Text))
			case b.Kind == gofastcore.KindImage:
				got = append(got, "image "+b.Text)
			}
		}
		want := []string{"H1 native The Title Set Plain", "image A red square on white", "H2 native A Subsection"}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		// The identifiers of elements, each on the first block of its
		// content.
		got = anchorsOf(part)
		want = []string{"head-1: The Title Set Plain", "para-1: Large Text Tagged as Text", "fig: A red square on white", "sect-1: A Subsection"}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("anchors:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	doc := mustExtract(t, d.bytes(), nil)
	check(t, doc.Parts[0])
	if md := doc.Markdown(); !strings.Contains(md, "# The Title Set Plain") || !strings.Contains(md, "## A Subsection") {
		t.Errorf("markdown %q", md)
	}

	t.Run("a page read by itself", func(t *testing.T) {
		f, err := gofastpdf.OpenBytes(d.bytes(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		p, err := f.Page(1)
		if err != nil {
			t.Fatal(err)
		}
		part, err := p.Part()
		if err != nil {
			t.Fatal(err)
		}
		check(t, part)
	})

	t.Run("an identifier longer than a name can be", func(t *testing.T) {
		long := append([]string{}, objects...)
		long[3] = strings.Replace(long[3], "/ID (para-1)", "/ID ("+strings.Repeat("p", 600)+")", 1)
		d := d
		d.Objects = long
		doc := mustExtract(t, d.bytes(), nil)
		if got := anchorsOf(doc.Parts[0]); strings.Contains(strings.Join(got, "\n"), "ppp") || len(got) != 3 {
			t.Errorf("anchors %q", got)
		}
		want := "names of places longer than 512 bytes are not anchors (1 names, 600 bytes)"
		if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded); !ok || w.Message != want {
			t.Errorf("warnings %+v", doc.Parts[0].Warnings)
		}
	})

	t.Run("a tree that leads back to itself", func(t *testing.T) {
		loop := append([]string{}, objects...)
		loop[1] = "<< /Type /StructElem /S /Document /P 8 0 R /K [3 0 R 4 0 R 5 0 R 6 0 R] /ID (doc) >>"
		d := d
		d.Objects = loop
		mustExtract(t, d.bytes(), nil) // ends, and keeps the contract
	})
}

// TestFigureDescriptionOnce: a figure of the structure tree that holds
// two images has its description (/Alt) once, as the text of the first
// image drawn under it; with no image blocks (ImagesNone), the
// description is kept, as a note of type attribute (/Alt) where that
// image stands, and a page with nothing else is not said to have no
// text (PDF-R31).
func TestFigureDescriptionOnce(t *testing.T) {
	d := taggedDoc()
	img := "q 50 0 0 50 300 500 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q"
	d.Pages[0].Content = strings.Replace(d.Pages[0].Content, img, img+" q 50 0 0 50 300 400 cm BI /W 1 /H 1 /CS /G /BPC 8 ID y EI Q", 1)
	blocks := func(opts *gofastcore.Options) string {
		doc := mustExtract(t, d.bytes(), opts)
		var got []string
		for _, b := range doc.Parts[0].Blocks {
			line := fmt.Sprintf("%s %q", b.Kind, b.Text)
			if b.Kind == gofastcore.KindNote {
				line += fmt.Sprintf(" %s %s %s", b.Origin, b.Attrs[gofastcore.AttrNoteType], b.Attrs["attribute"])
			}
			got = append(got, line)
		}
		return strings.Join(got, "\n")
	}
	head := `heading "The Title Set Plain"` + "\n" + `paragraph "Large Text Tagged as Text"` + "\n" +
		`paragraph "The body and some more words of the body that go on for a second line of the same paragraph and end on a third line here."` + "\n"
	tail := "\n" + `heading "A Subsection"` + "\n" + `paragraph "Untagged text at the end."`
	for _, c := range []struct {
		images gofastcore.ImageMode
		want   string
	}{
		{gofastcore.ImagesMeta, head + `image "A red square on white"` + "\n" + `image ""` + tail},
		{gofastcore.ImagesNone, head + `note "A red square on white" native attribute Alt` + tail},
	} {
		if got := blocks(&gofastcore.Options{Images: c.images}); got != c.want {
			t.Errorf("images %v:\n%s\nwant:\n%s", c.images, got, c.want)
		}
	}

	// A page with the figure alone.
	d.Pages[0].Content = "/Figure << /MCID 2 >> BDC q 50 0 0 50 300 500 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q EMC\n"
	for _, c := range []struct {
		images gofastcore.ImageMode
		want   string
	}{
		{gofastcore.ImagesMeta, `image "A red square on white"`},
		{gofastcore.ImagesData, `image "A red square on white"`},
		{gofastcore.ImagesNone, `note "A red square on white" native attribute Alt`},
	} {
		if got := blocks(&gofastcore.Options{Images: c.images}); got != c.want {
			t.Errorf("figure alone, images %v:\n%s\nwant:\n%s", c.images, got, c.want)
		}
		part := mustExtract(t, d.bytes(), &gofastcore.Options{Images: c.images}).Parts[0]
		// The description is the image's, not text of the page: a page
		// of images alone has part.image_only with image blocks and
		// without them.
		if !part.Has(gofastcore.WarnPartImageOnly) || part.Has(gofastcore.WarnPartNoText) {
			t.Errorf("figure alone, images %v: warnings %+v", c.images, part.Warnings)
		}
	}
}

// TestFigureDescriptionWithoutImages: with no image blocks (ImagesNone),
// the note that keeps a figure's description (/Alt) is where the image
// is, and an image that has none gives no block: one drawn outside the
// structure tree, one of a figure that has no /Alt, and one of a figure
// whose /Alt is empty or white space. With image blocks each image is a
// block, as before.
func TestFigureDescriptionWithoutImages(t *testing.T) {
	const untagged = " q 50 0 0 50 300 300 cm BI /W 1 /H 1 /CS /G /BPC 8 ID z EI Q"
	blocks := func(d synthDoc, mode gofastcore.ImageMode) (string, []gofastcore.Rect) {
		doc := mustExtract(t, d.bytes(), &gofastcore.Options{Images: mode})
		var got []string
		var boxes []gofastcore.Rect
		for _, b := range doc.Parts[0].Blocks {
			switch b.Kind {
			case gofastcore.KindImage:
				got = append(got, fmt.Sprintf("image %q", b.Text))
			case gofastcore.KindNote:
				got = append(got, fmt.Sprintf("note %q %s %s %d", b.Text, b.Attrs[gofastcore.AttrNoteType], b.Attrs["attribute"], len(b.Attrs)))
			default:
				continue
			}
			boxes = append(boxes, b.Loc.BBox)
		}
		return strings.Join(got, "\n"), boxes
	}

	// The figure described, and an image outside the tree.
	d := taggedDoc()
	d.Pages[0].Content += untagged
	with, at := blocks(d, gofastcore.ImagesMeta)
	if want := `image "A red square on white"` + "\n" + `image ""`; with != want {
		t.Fatalf("with image blocks:\n%s\nwant:\n%s", with, want)
	}
	none, noted := blocks(d, gofastcore.ImagesNone)
	if want := `note "A red square on white" attribute Alt 2`; none != want {
		t.Fatalf("without image blocks:\n%s\nwant:\n%s", none, want)
	}
	if noted[0] != at[0] || noted[0] == (gofastcore.Rect{}) {
		t.Errorf("the note is at %+v, the image at %+v", noted[0], at[0])
	}

	// A figure that says nothing of what it shows.
	for _, alt := range []string{"", " /Alt ()", " /Alt (  )"} {
		d := taggedDoc()
		d.Objects = append([]string(nil), d.Objects...)
		d.Objects[4] = strings.Replace(d.Objects[4], " /Alt (A red square on white)", alt, 1)
		if with, _ := blocks(d, gofastcore.ImagesMeta); with != `image ""` {
			t.Errorf("figure%s, with image blocks: %s", alt, with)
		}
		if none, _ := blocks(d, gofastcore.ImagesNone); none != "" {
			t.Errorf("figure%s, without image blocks: %s", alt, none)
		}
	}
}
