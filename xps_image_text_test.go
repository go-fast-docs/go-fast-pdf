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

// TestXPSImageTextWithoutImages: with no image blocks (ImagesNone), what
// the file says an image shows is kept where the image stands, once for
// each image that says it: a note of type attribute with the name of
// the attribute that says it, AutomationProperties.HelpText or, where
// there is none, AutomationProperties.Name. An image that says nothing
// gives no note; with image blocks, the page is as it was.
func TestXPSImageTextWithoutImages(t *testing.T) {
	g := xpstest.Glyphs
	img := func(y float64, attrs string) string {
		return fmt.Sprintf(`<Path Data="M 96,%g L 296,%g L 296,%g L 96,%g Z" %s><Path.Fill><ImageBrush ImageSource="/Resources/a.png" Viewbox="0,0,1,1" Viewport="0,0,1,1"/></Path.Fill></Path>`, y, y, y+100, y+100, attrs)
	}
	build := func() []byte {
		pkg := xpstest.Document(xpstest.XPS,
			// Text, a described image, text; then an image named and not
			// described, one that says both, one that says nothing, one
			// whose description is white space, and the first again.
			xpstest.Page(xpstest.XPS, 816, 1056, g(96, 80, 16, "A picture follows.", "")+
				img(100, `AutomationProperties.HelpText="  Sales by region "`)+
				g(96, 240, 16, "And text after it.", "")+
				img(260, `AutomationProperties.Name="Logo"`)+
				img(380, `AutomationProperties.Name="Chart 2" AutomationProperties.HelpText="Costs by year"`)+
				img(500, "")+
				img(620, `AutomationProperties.HelpText=" " AutomationProperties.Name="Unused"`)+
				img(740, `AutomationProperties.HelpText="Sales by region"`)),
			// A described image alone, and an image alone that says nothing.
			xpstest.Page(xpstest.XPS, 816, 1056, img(100, `AutomationProperties.HelpText="A map"`)),
			xpstest.Page(xpstest.XPS, 816, 1056, img(100, "")))
		pkg.Types["png"] = "image/png"
		pkg.Add("Resources/a.png", xpsPNG(t, 4, 4))
		return pkg.Bytes()
	}
	blocks := func(p *gofastcore.Part) string {
		var got []string
		for _, b := range p.Blocks {
			line := fmt.Sprintf("%s %q", b.Kind, b.Text)
			if b.Kind == gofastcore.KindNote {
				line += fmt.Sprintf(" %s %s %s %d", b.Origin, b.Attrs[gofastcore.AttrNoteType], b.Attrs["attribute"], len(b.Attrs))
			}
			if (b.Image != nil) != (b.Kind == gofastcore.KindImage) {
				line += " image?"
			}
			got = append(got, line)
		}
		return strings.Join(got, "\n")
	}

	with := xpsExtract(t, &gofastcore.Options{Images: gofastcore.ImagesMeta}, build())
	const page1 = `paragraph "A picture follows."` + "\n" + `image "Sales by region"` + "\n" + `paragraph "And text after it."` + "\n" +
		`image "Logo"` + "\n" + `image "Costs by year"` + "\n" + `image ""` + "\n" + `image ""` + "\n" + `image "Sales by region"`
	if got := blocks(&with.Parts[0]); got != page1 {
		t.Errorf("with image blocks:\n%s\nwant:\n%s", got, page1)
	}
	if got := blocks(&with.Parts[1]); got != `image "A map"` {
		t.Errorf("with image blocks, page 2: %s", got)
	}
	for i := 1; i <= 2; i++ {
		if p := &with.Parts[i]; !p.Has(gofastcore.WarnPartImageOnly) {
			t.Errorf("with image blocks, page %d: warnings %+v", i+1, p.Warnings)
		}
	}

	none := xpsExtract(t, &gofastcore.Options{Images: gofastcore.ImagesNone}, build())
	const noted = `paragraph "A picture follows."` + "\n" + `note "Sales by region" native attribute AutomationProperties.HelpText 2` + "\n" + `paragraph "And text after it."` + "\n" +
		`note "Logo" native attribute AutomationProperties.Name 2` + "\n" + `note "Costs by year" native attribute AutomationProperties.HelpText 2` + "\n" +
		`note "Sales by region" native attribute AutomationProperties.HelpText 2`
	if got := blocks(&none.Parts[0]); got != noted {
		t.Errorf("without image blocks:\n%s\nwant:\n%s", got, noted)
	}
	// Each note is where its image is, and has no Display reason.
	k := 0
	for _, b := range with.Parts[0].Blocks {
		if b.Kind != gofastcore.KindImage || b.Text == "" {
			continue
		}
		for ; k < len(none.Parts[0].Blocks) && none.Parts[0].Blocks[k].Kind != gofastcore.KindNote; k++ {
		}
		if k == len(none.Parts[0].Blocks) {
			t.Fatalf("no note for the image %q", b.Text)
		}
		n := &none.Parts[0].Blocks[k]
		if n.Loc.BBox != b.Loc.BBox || n.Loc.BBox == (gofastcore.Rect{}) || n.Text != b.Text || n.Display != 0 || len(n.Spans) != 0 {
			t.Errorf("note %q at %+v, the image %q at %+v", n.Text, n.Loc.BBox, b.Text, b.Loc.BBox)
		}
		k++
	}
	// What an image says it shows is the image's, not text of the page:
	// a page with a described image alone has part.image_only, as it has
	// with image blocks, and so has one whose image says nothing.
	if got := blocks(&none.Parts[1]); got != `note "A map" native attribute AutomationProperties.HelpText 2` {
		t.Errorf("without image blocks, page 2: %s", got)
	}
	if p := &none.Parts[1]; !p.Has(gofastcore.WarnPartImageOnly) || p.Has(gofastcore.WarnPartNoText) {
		t.Errorf("without image blocks, page 2: warnings %+v", p.Warnings)
	}
	if p := &none.Parts[2]; len(p.Blocks) != 0 || !p.Has(gofastcore.WarnPartImageOnly) {
		t.Errorf("without image blocks, page 3: %s, warnings %+v", blocks(p), p.Warnings)
	}
	// The same for one worker and for four, and in Markdown the notes
	// are written where they stand.
	four := xpsExtract(t, &gofastcore.Options{Images: gofastcore.ImagesNone, Workers: 4}, build())
	if a, b := none.Markdown(), four.Markdown(); a != b {
		t.Errorf("1 worker and 4 workers differ:\n%s\n%s", a, b)
	}
	if md := none.Markdown(); strings.Count(md, "Sales by region") != 2 || strings.Count(md, "A map") != 1 {
		t.Errorf("markdown %q", md)
	}
}
