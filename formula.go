package gofastpdf

import (
	"slices"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
)

// The descriptions of formulas.
//
// A tagged PDF can say in words, or in the notation it was written in,
// what a formula is: the /Alt of its Formula element ("cap S equals square
// root of ...", from Word; the LaTeX source, from LaTeX). What is drawn of
// a formula is its signs, whose arrangement (a fraction, an exponent) the
// text of the page does not have. That text stays as it is, and the
// description follows it: a note of type attribute, as other text a file
// keeps for a reader who cannot see the page, after the block that the
// formula is in. A formula drawn as a picture gives its description to the
// image, as a figure does.

// describedKey tells the figure or formula that the content under an MCID
// is part of from the others of the page: by its object number, or, for one
// that is no object of its own, by its content.
func describedKey(tags []tag, mcid int32) int64 {
	if n := tags[mcid].figure; n != 0 {
		return n
	}
	return -1 - int64(mcid)
}

// formulaNotes returns the descriptions of the formulas of a page that are
// drawn as text, once each, in the order they are drawn in, with the boxes
// of their text; gives are the images that give a description. A note has
// the reasons that all of its formula's text has.
func formulaNotes(page *layout.Page, c *extract.Content, tags []tag, gives []bool) []extra {
	if !slices.ContainsFunc(tags, func(t tag) bool { return t.formula }) {
		return nil
	}
	// at is where the note of each formula is in out; -1 for one whose
	// image has the description.
	at := map[int64]int{}
	for i := range gives {
		if gives[i] {
			at[describedKey(tags, c.Images[i].MCID)] = -1
		}
	}
	var out []extra
	for i := range c.Runs {
		r := &c.Runs[i]
		mc := r.MCID
		if mc < 0 || int(mc) >= len(tags) || !tags[mc].formula || strings.TrimSpace(string(c.Text[r.Off:r.Off+r.Len])) == "" {
			continue
		}
		box, display := layout.RunBox(*page, r)
		key := describedKey(tags, mc)
		k, ok := at[key]
		if k < 0 {
			continue
		}
		if !ok {
			at[key] = len(out)
			out = append(out, extra{formula: true, marking: true, structParent: -1, marks: []gofastcore.Rect{box}, controls: tags[mc].altControls,
				block: gofastcore.Block{Kind: gofastcore.KindNote, Text: tags[mc].alt, Origin: gofastcore.OriginNative, Display: display, Loc: gofastcore.Location{BBox: box},
					Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute, attrAttribute: "Alt"}}})
			continue
		}
		x := &out[k]
		x.marks = append(x.marks, box)
		x.block.Display &= display
		b := &x.block.Loc.BBox
		*b = gofastcore.Rect{X0: min(b.X0, box.X0), Y0: min(b.Y0, box.Y0), X1: max(b.X1, box.X1), Y1: max(b.Y1, box.Y1)}
	}
	return out
}
