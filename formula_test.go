package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// formulaDoc is a tagged page of a paragraph with two formulas in it, a
// table with one in a cell, and a formula that is a picture. The formulas
// are the objects 4, 5, 9 and 10; the page is object 12.
func formulaDoc(first string) synthDoc {
	mc := func(role string, n int, content string) string {
		return fmt.Sprintf("/%s << /MCID %d >> BDC %sEMC\n", role, n, content)
	}
	objects := []string{
		"<< /Type /StructTreeRoot /K 2 0 R /ParentTree << /Nums [0 [3 0 R 4 0 R 3 0 R 5 0 R 8 0 R 9 0 R 10 0 R 5 0 R]] >> >>",
		"<< /Type /StructElem /S /Document /P 1 0 R /K [3 0 R 6 0 R 10 0 R] >>",
		"<< /Type /StructElem /S /P /P 2 0 R /Pg 12 0 R /K [0 4 0 R 2 5 0 R] >>",
		"<< /Type /StructElem /S /Formula /P 3 0 R /Pg 12 0 R /K 1" + first + " >>",
		"<< /Type /StructElem /S /Formula /P 3 0 R /Pg 12 0 R /K [3 7] /Alt (y squared) >>",
		"<< /Type /StructElem /S /Table /P 2 0 R /K 7 0 R >>",
		"<< /Type /StructElem /S /TR /P 6 0 R /K [8 0 R 11 0 R] >>",
		"<< /Type /StructElem /S /TD /P 7 0 R /Pg 12 0 R /K 4 >>",
		"<< /Type /StructElem /S /Formula /P 11 0 R /Pg 12 0 R /K 5 /Alt (one over z) >>",
		"<< /Type /StructElem /S /Formula /P 2 0 R /Pg 12 0 R /K 6 /Alt (a picture of a sum) >>",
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
