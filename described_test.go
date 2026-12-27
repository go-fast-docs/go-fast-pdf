// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// formulaDoc is a tagged page of a paragraph with two formulas in it, a
// table with one in a cell, and a formula that is a picture. The formulas
// are the objects 4, 5, 9 and 10; the page is object 16.
func formulaDoc(first string) synthDoc {
	mc := func(role string, n int, content string) string {
		return fmt.Sprintf("/%s << /MCID %d >> BDC %sEMC\n", role, n, content)
	}
	objects := []string{
		"<< /Type /StructTreeRoot /K 2 0 R /ParentTree << /Nums [0 [3 0 R 4 0 R 3 0 R 5 0 R 8 0 R 9 0 R 10 0 R 5 0 R]] >> >>",
		"<< /Type /StructElem /S /Document /P 1 0 R /K [3 0 R 6 0 R 10 0 R] >>",
		"<< /Type /StructElem /S /P /P 2 0 R /Pg 16 0 R /K [0 4 0 R 2 5 0 R] >>",
		"<< /Type /StructElem /S /Formula /P 3 0 R /Pg 16 0 R /K 1" + first + " >>",
		"<< /Type /StructElem /S /Formula /P 3 0 R /Pg 16 0 R /K [3 7] /Alt (y squared) >>",
		"<< /Type /StructElem /S /Table /P 2 0 R /K 7 0 R >>",
		"<< /Type /StructElem /S /TR /P 6 0 R /K [8 0 R 11 0 R] >>",
		"<< /Type /StructElem /S /TD /P 7 0 R /Pg 16 0 R /K 4 >>",
		"<< /Type /StructElem /S /Formula /P 11 0 R /Pg 16 0 R /K 5 /Alt (one over z) >>",
		"<< /Type /StructElem /S /Formula /P 2 0 R /Pg 16 0 R /K 6 /Alt (a picture of a sum) >>",
		"<< /Type /StructElem /S /TD /P 7 0 R /K 9 0 R >>",
	}
	content := mc("P", 0, set("F1", 10, 72, 720, "Let")) + mc("Formula", 1, set("F1", 10, 96, 720, "x2")) +
		mc("P", 2, set("F1", 10, 114, 720, "and")) + mc("Formula", 3, set("F1", 10, 138, 720, "y")) + mc("Formula", 7, set("F1", 6, 144, 724, "2")) +
		mc("TD", 4, set("F1", 10, 72, 600, "Ratio")) + mc("Formula", 5, set("F1", 10, 200, 600, "1/z")) +
		mc("Formula", 6, "q 50 0 0 50 300 400 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q ")
	return synthDoc{Font: fontCourier, Objects: objects, Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >>",
		Pages: []synthPage{{Content: content, Extra: "/StructParents 0"}}}
}

// The description of a formula follows the block its text is in, once,
// with the place of the formula; one drawn as a picture is the picture's.
func TestFormulaDescription(t *testing.T) {
	const alt = " /Alt (x squared)"
	describe := func(doc *gofastcore.Document) string {
		var out []string
		for _, b := range doc.Parts[0].Blocks {
			s := b.Kind.String() + " " + b.Text
			if b.Kind == gofastcore.KindNote {
				if b.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || b.Attrs["attribute"] != "Alt" || b.Origin != gofastcore.OriginNative {
					t.Errorf("note %q: attributes %v, origin %q", b.Text, b.Attrs, b.Origin)
				}
				s += fmt.Sprintf(" [%.0f %.0f]", b.Loc.BBox.X0, b.Loc.BBox.X1)
			}
			if b.Display != 0 {
				s += " " + b.Display.String()
			}
			out = append(out, strings.TrimSpace(s))
		}
		return strings.Join(out, "\n")
	}
	const rest = "\ntable\nnote one over z [200 218]\n"
	for _, c := range []struct {
		name, first string
		change      func(*synthDoc)
		images      gofastcore.ImageMode
		want        string
	}{
		{"", alt, nil, gofastcore.ImagesMeta,
			"paragraph Let x2 and y2\nnote x squared [96 108]\nnote y squared [138 148]" + rest + "image a picture of a sum"},
		{"without images", alt, nil, gofastcore.ImagesNone,
			"paragraph Let x2 and y2\nnote x squared [96 108]\nnote y squared [138 148]" + rest + "note a picture of a sum [300 350]"},
		{"a formula that has none", "", nil, gofastcore.ImagesMeta,
			"paragraph Let x2 and y2\nnote y squared [138 148]" + rest + "image a picture of a sum"},
		{"one of white space", " /Alt (  )", nil, gofastcore.ImagesMeta,
			"paragraph Let x2 and y2\nnote y squared [138 148]" + rest + "image a picture of a sum"},
		{"by a name of the file's own", alt, func(d *synthDoc) {
			d.Objects[0] = strings.Replace(d.Objects[0], "/K 2 0 R", "/K 2 0 R /RoleMap << /math /Formula >>", 1)
			d.Objects[3] = strings.Replace(d.Objects[3], "/Formula", "/math", 1)
		}, gofastcore.ImagesMeta,
			"paragraph Let x2 and y2\nnote x squared [96 108]\nnote y squared [138 148]" + rest + "image a picture of a sum"},
		{"drawn with no ink", alt, func(d *synthDoc) {
			d.Pages[0].Content = "3 Tr " + d.Pages[0].Content
		}, gofastcore.ImagesMeta,
			"paragraph Let x2 and y2 no_ink\nnote x squared [96 108] no_ink\nnote y squared [138 148] no_ink\n" +
				"paragraph Ratio\t1/z no_ink\nnote one over z [200 218] no_ink\nimage a picture of a sum"},
	} {
		d := formulaDoc(c.first)
		if c.change != nil {
			c.change(&d)
		}
		doc := mustExtract(t, d.bytes(), &gofastcore.Options{Images: c.images})
		if got := describe(doc); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

// The description of a figure that has no image stands where an image in
// its place would, with the box of what is drawn of it, whatever
// Options.Images is.
func TestFigureWithoutImage(t *testing.T) {
	const chart = "10 0 0 10 100 500 cm 0 0 m 20 0 l S 0 0 m 5 5 10 12 20 10 c S "
	for _, c := range []struct {
		name, before, figure, want string
	}{
		{"lines", "", chart, "note a chart [100 172 300 292]"},
		{"labels on it", "", chart + "0.1 0 0 0.1 0 0 cm " + set("F1", 10, 40, 60, "2026"), "note a chart [100 172 300 292]\nparagraph 2026"},
		{"text alone", "", set("F1", 10, 100, 500, "WORDS"), "note a chart [100 284 130 294]\nparagraph WORDS"},
		{"a clip", "", "100 500 50 60 re W n " + chart, "note a chart [100 232 150 292]"},
		{"a shading in a clip", "", "100 500 50 60 re W n /Sh1 sh ", "note a chart [100 232 150 292]"},
		{"a path not painted", "", "0 0 600 700 re n " + chart, "note a chart [100 172 300 292]"},
		{"no ink", "/G0 gs ", chart, "note a chart [100 172 300 292] no_ink"},
		{"a layer that is off", "/OC /Off BDC ", chart + "EMC ", "note a chart [100 172 300 292] hidden"},
		{"nothing drawn", "", "", ""},
		{"lines and then text of its own", "", chart + "EMC /Figure << /MCID 3 >> BDC 0.1 0 0 0.1 0 0 cm " + set("F1", 10, 40, 60, "2026"), "note a chart [100 172 300 292]\nparagraph 2026"},
		{"an image too", "", chart + "BI /W 1 /H 1 /CS /G /BPC 8 ID x EI ", "image a chart"},
	} {
		for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesNone} {
			if images == gofastcore.ImagesNone && c.name == "an image too" {
				continue // TestImageDisplayOnDescription
			}
			objects := []string{
				"<< /Type /StructTreeRoot /K 2 0 R /ParentTree << /Nums [0 [3 0 R 4 0 R 3 0 R 4 0 R]] >> /IDTree << /Names [(fig) 4 0 R] >> >>",
				"<< /Type /StructElem /S /Document /P 1 0 R /K [3 0 R 4 0 R] >>",
				"<< /Type /StructElem /S /P /P 2 0 R /Pg 10 0 R /K [0 2] >>",
				"<< /Type /StructElem /S /Figure /P 2 0 R /Pg 10 0 R /K [1 3] /Alt (a chart) /ID (fig) >>",
				"<< /Type /OCG /Name (Off) >>",
			}
			figure := "q " + c.before + "/Figure << /MCID 1 >> BDC " + c.figure + "EMC Q\n"
			if c.name == "a layer that is off" {
				figure = "q /Figure << /MCID 1 >> BDC " + c.before + c.figure + "EMC Q\n"
			}
			d := synthDoc{Font: fontCourier, Objects: objects,
				Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >> /OCProperties << /OCGs [5 0 R] /D << /OFF [5 0 R] >> >>",
				Pages: []synthPage{{Extra: "/StructParents 0",
					Resources: "/ExtGState << /G0 << /ca 0 /CA 0 >> >> /Properties << /Off 5 0 R >> /Shading << /Sh1 << /ShadingType 2 /ColorSpace /DeviceGray /Coords [0 0 1 1] /Function << /FunctionType 2 /Domain [0 1] /N 1 >> >> >>",
					Content:   "/P << /MCID 0 >> BDC " + set("F1", 10, 72, 720, "Above") + "EMC\n" + figure + "/P << /MCID 2 >> BDC " + set("F1", 10, 72, 300, "Below") + "EMC\n"}}}
			doc := mustExtract(t, d.bytes(), &gofastcore.Options{Images: images})
			want := "paragraph Above\n" + c.want + "\nparagraph Below"
			if c.want == "" {
				want = "paragraph Above\nparagraph Below"
			}
			var got []string
			for _, b := range doc.Parts[0].Blocks {
				s := b.Kind.String() + " " + b.Text
				if b.Kind == gofastcore.KindNote {
					r := b.Loc.BBox
					s += fmt.Sprintf(" [%.0f %.0f %.0f %.0f]", r.X0, r.Y0, r.X1, r.Y1)
					if b.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || b.Attrs["attribute"] != "Alt" || b.Origin != gofastcore.OriginNative || b.Loc.Anchor != "fig" {
						t.Errorf("%s: note %+v", c.name, b)
					}
				}
				if b.Display != 0 {
					s += " " + b.Display.String()
				}
				got = append(got, s)
			}
			if strings.Join(got, "\n") != want {
				t.Errorf("%s, images %v:\n%s\nwant\n%s", c.name, images, strings.Join(got, "\n"), want)
			}
		}
	}
}

// A page with a described figure and no text is still one without text: the
// description is the figure's.
func TestFigureWithoutImageIsNoText(t *testing.T) {
	d := synthDoc{Font: fontCourier, Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >>",
		Objects: []string{"<< /Type /StructTreeRoot /ParentTree << /Nums [0 [2 0 R]] >> >>", "<< /Type /StructElem /S /Figure /P 1 0 R /K 0 /Alt (a logo) >>"},
		Pages:   []synthPage{{Extra: "/StructParents 0", Content: "/Figure << /MCID 0 >> BDC 72 72 100 100 re f EMC"}}}
	part := mustExtract(t, d.bytes(), nil).Parts[0]
	if len(part.Blocks) != 1 || part.Blocks[0].Text != "a logo" || !part.Has(gofastcore.WarnPartNoText) {
		t.Errorf("blocks %+v, warnings %+v", part.Blocks, part.Warnings)
	}
}
