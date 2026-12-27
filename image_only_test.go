// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// warningsOf are the codes of the warnings of a part that say what kind
// of page it is.
func warningsOf(p *gofastcore.Part) string {
	var got []string
	for _, code := range []string{gofastcore.WarnPartImageOnly, gofastcore.WarnPartNoText} {
		if p.Has(code) {
			got = append(got, code)
		}
	}
	return strings.Join(got, " ")
}

var imageModes = []gofastcore.ImageMode{gofastcore.ImagesNone, gofastcore.ImagesMeta, gofastcore.ImagesData}

// TestImageOnlyWithDescription: what a figure says its image shows is
// the image's, not text of the page. A page of images alone has
// part.image_only whether they are described or not, the same with image
// blocks and without them (ImagesNone), where the description stands as
// a note; what else makes a page one with text is as it was.
func TestImageOnlyWithDescription(t *testing.T) {
	const figure = "/Figure << /MCID 2 >> BDC q 50 0 0 50 300 500 cm BI /W 1 /H 1 /CS /G /BPC 8 ID x EI Q EMC\n"
	for _, c := range []struct {
		name, content, extra string
		want                 string
	}{
		{"a described figure alone", figure, "", gofastcore.WarnPartImageOnly},
		{"a described figure and text of spaces alone", figure + "BT /F1 12 Tf 72 720 Td (   ) Tj ET\n", "", gofastcore.WarnPartImageOnly},
		{"a described figure and an image of no figure", figure + "q 50 0 0 50 100 100 cm BI /W 1 /H 1 /CS /G /BPC 8 ID y EI Q\n", "", gofastcore.WarnPartImageOnly},
		{"a described figure and text", figure + "BT /F1 12 Tf 72 720 Td (Words on the page.) Tj ET\n", "", ""},
		{"a described figure and text that is not painted", figure + "BT /F1 12 Tf 3 Tr 72 720 Td (Words on the page.) Tj ET\n", "", ""},
		{"a described figure and what an annotation says", figure,
			"/Annots [<< /Type /Annot /Subtype /Text /Rect [100 600 120 620] /Contents (A reviewer's remark) >>]", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := taggedDoc()
			d.Pages[0].Content = c.content
			d.Pages[0].Extra += " " + c.extra
			for _, mode := range imageModes {
				for _, workers := range []int{1, 4} {
					part := &mustExtract(t, d.bytes(), &gofastcore.Options{Images: mode, Workers: workers}).Parts[0]
					if got := warningsOf(part); got != c.want {
						t.Errorf("images %v, %d workers: warnings %q, want %q\n%s", mode, workers, got, c.want, describe(part))
					}
					described := 0
					for _, b := range part.Blocks {
						if b.Text == "A red square on white" {
							described++
							if (b.Kind == gofastcore.KindNote) != (mode == gofastcore.ImagesNone) || b.Kind != gofastcore.KindNote && b.Kind != gofastcore.KindImage {
								t.Errorf("images %v: the description is a %s block", mode, b.Kind)
							}
						}
					}
					if described != 1 {
						t.Errorf("images %v: the description is given %d times\n%s", mode, described, describe(part))
					}
				}
			}
		})
	}
}

// TestXPSImageOnlyWithDescription: the same for an XPS page, by either
// attribute that says what an image shows.
func TestXPSImageOnlyWithDescription(t *testing.T) {
	img := func(attrs string) string {
		return fmt.Sprintf(`<Path Data="M 96,100 L 296,100 L 296,200 L 96,200 Z" %s><Path.Fill><ImageBrush ImageSource="/Resources/a.png" Viewbox="0,0,1,1" Viewport="0,0,1,1"/></Path.Fill></Path>`, attrs)
	}
	for _, c := range []struct {
		name, body, want string
	}{
		{"an image with help text", img(`AutomationProperties.HelpText="A map"`), gofastcore.WarnPartImageOnly},
		{"an image with a name", img(`AutomationProperties.Name="A map"`), gofastcore.WarnPartImageOnly},
		{"an image that says nothing", img(""), gofastcore.WarnPartImageOnly},
		{"an image with help text, and text", img(`AutomationProperties.HelpText="A map"`) + xpstest.Glyphs(96, 60, 16, "Words on the page.", ""), ""},
		{"an image with help text, and text of no opacity", img(`AutomationProperties.HelpText="A map"`) + xpstest.Glyphs(96, 60, 16, "Words on the page.", `Opacity="0"`), ""},
		{"nothing", "", gofastcore.WarnPartNoText},
	} {
		t.Run(c.name, func(t *testing.T) {
			pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, c.body))
			pkg.Types["png"] = "image/png"
			pkg.Add("Resources/a.png", xpsPNG(t, 4, 4))
			data := pkg.Bytes()
			for _, mode := range imageModes {
				for _, workers := range []int{1, 4} {
					part := &xpsExtract(t, &gofastcore.Options{Images: mode, Workers: workers}, data).Parts[0]
					if got := warningsOf(part); got != c.want {
						t.Errorf("images %v, %d workers: warnings %q, want %q: %q", mode, workers, got, c.want, xpsBlocks(part))
					}
				}
			}
		})
	}
}

// TestAttributeNoteDisplay: a note of type attribute has the display
// reasons the file declares for what its attribute is on: what an
// annotation or a field keeps for a reader who cannot see it (Contents,
// TU) is hidden when the annotation's flags say Hidden or NoView, or it
// is in optional content that is off, and has no reason otherwise.
func TestAttributeNoteDisplay(t *testing.T) {
	for _, c := range []struct {
		name, annot string
		want        map[string]gofastcore.Display // by the name of the attribute
	}{
		{"a link", "/Subtype /Link /Rect [72 695 300 715] /Contents (To the site)", map[string]gofastcore.Display{"Contents": 0}},
		{"a hidden link", "/Subtype /Link /F 2 /Rect [72 695 300 715] /Contents (To the site)", map[string]gofastcore.Display{"Contents": gofastcore.DisplayHidden}},
		{"a link not to be viewed", "/Subtype /Link /F 32 /Rect [72 695 300 715] /Contents (To the site)", map[string]gofastcore.Display{"Contents": gofastcore.DisplayHidden}},
		{"a link in optional content that is off", "/Subtype /Link /OC 1 0 R /Rect [72 695 300 715] /Contents (To the site)", map[string]gofastcore.Display{"Contents": gofastcore.DisplayHidden}},
		{"a field", "/Subtype /Widget /FT /Tx /T (city) /TU (City of residence) /V (Lyon) /Rect [72 600 300 620]", map[string]gofastcore.Display{"TU": 0}},
		{"a hidden field", "/Subtype /Widget /FT /Tx /T (city) /TU (City of residence) /V (Lyon) /F 2 /Rect [72 600 300 620]", map[string]gofastcore.Display{"TU": gofastcore.DisplayHidden}},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := mustExtract(t, synthDoc{Objects: []string{"<< /Type /OCG /Name (A layer) >>"},
				Catalog: "/OCProperties << /OCGs [1 0 R] /D << /OFF [1 0 R] >> >>",
				Pages:   []synthPage{{Content: visibleLines, Extra: "/Annots [<< /Type /Annot " + c.annot + " >>]"}}}.bytes(), nil)
			got := map[string]gofastcore.Display{}
			for _, b := range doc.Parts[0].Blocks {
				if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrNoteType] == gofastcore.NoteAttribute {
					got[b.Attrs["attribute"]] = b.Display
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("attribute notes %v, want %v\n%s", got, c.want, describe(&doc.Parts[0]))
			}
		})
	}
}
