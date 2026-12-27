// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// TestXPSImageDisplay: an image that the file declares drawn with an
// opacity of 0 has the reason text drawn so has, DisplayNoInk: by the
// opacity of its path, of the canvases around it, of the path whose
// visual brush holds it, or of its own brush. Any other image has none.
// With no image blocks (ImagesNone) the note that keeps what the file
// says the image shows has the same reason.
func TestXPSImageDisplay(t *testing.T) {
	g := xpstest.Glyphs
	img := func(y float64, attrs, brush string) string {
		return fmt.Sprintf(`<Path Data="M 96,%g L 296,%g L 296,%g L 96,%g Z" AutomationProperties.HelpText="A chart" %s><Path.Fill><ImageBrush ImageSource="/Resources/a.png" Viewbox="0,0,1,1" Viewport="0,0,1,1" %s/></Path.Fill></Path>`, y, y, y+100, y+100, attrs, brush)
	}
	text := g(96, 60, 16, "A page with a picture.", "")
	for _, c := range []struct {
		name, body string
		want       gofastcore.Display
	}{
		{"an image", img(100, "", ""), 0},
		{"a path of opacity 0", img(100, `Opacity="0"`, ""), gofastcore.DisplayNoInk},
		{"a canvas of opacity 0", `<Canvas Opacity="0"><Canvas>` + img(100, "", "") + `</Canvas></Canvas>`, gofastcore.DisplayNoInk},
		{"a brush of opacity 0", img(100, "", `Opacity="0"`), gofastcore.DisplayNoInk},
		{"in the visual brush of a path of opacity 0", `<Path Data="M 0,0 L 800,0 L 800,1000 L 0,1000 Z" Opacity="0"><Path.Fill><VisualBrush Viewbox="0,0,800,1000" Viewport="0,0,800,1000" ViewboxUnits="Absolute" ViewportUnits="Absolute"><VisualBrush.Visual><Canvas>` +
			img(100, "", "") + `</Canvas></VisualBrush.Visual></VisualBrush></Path.Fill></Path>`, gofastcore.DisplayNoInk},
		{"half transparent", `<Canvas Opacity="0.5">` + img(100, `Opacity="0.5"`, `Opacity="0.5"`) + `</Canvas>`, 0},
		{"a canvas of opacity 0 that has ended", `<Canvas Opacity="0"></Canvas>` + img(100, "", ""), 0},
		{"a stroke that is fully transparent", img(100, `Stroke="#00000000" StrokeThickness="2"`, ""), 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			build := func() []byte {
				pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, text+c.body))
				pkg.Types["png"] = "image/png"
				pkg.Add("Resources/a.png", xpsPNG(t, 4, 4))
				return pkg.Bytes()
			}
			var image, note *gofastcore.Block
			with := xpsExtract(t, &gofastcore.Options{Workers: 1}, build())
			for i, b := range with.Parts[0].Blocks {
				switch b.Kind {
				case gofastcore.KindImage:
					if image != nil {
						t.Fatalf("two image blocks: %q", xpsBlocks(&with.Parts[0]))
					}
					image = &with.Parts[0].Blocks[i]
				case gofastcore.KindParagraph:
					if b.Display != 0 || b.Text != "A page with a picture." {
						t.Errorf("text %q with reasons %q", b.Text, b.Display)
					}
				}
			}
			none := xpsExtract(t, &gofastcore.Options{Images: gofastcore.ImagesNone, Workers: 4}, build())
			for i, b := range none.Parts[0].Blocks {
				if b.Kind == gofastcore.KindNote {
					note = &none.Parts[0].Blocks[i]
				}
			}
			if image == nil || note == nil {
				t.Fatalf("image block %v, note %v: %q", image != nil, note != nil, xpsBlocks(&with.Parts[0]))
			}
			if image.Text != "A chart" || image.Display != c.want {
				t.Errorf("image %q with reasons %q, want %q", image.Text, image.Display, c.want)
			}
			if note.Text != "A chart" || note.Display != c.want || note.Loc != image.Loc || len(note.Attrs) != 2 ||
				note.Attrs["attribute"] != "AutomationProperties.HelpText" {
				t.Errorf("note %q with reasons %q at %+v, attrs %v; the image is at %+v", note.Text, note.Display, note.Loc, note.Attrs, image.Loc)
			}
		})
	}
}
