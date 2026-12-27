// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"slices"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
)

// The descriptions of figures and formulas that no image stands for.
//
// A tagged PDF can say in words what a figure shows, or in words or the
// notation it was written in what a formula is: the /Alt of its element.
// The first image drawn under the element has it as its text
// (figureImages). Without one it is a note of type attribute, as other
// text a file keeps for a reader who cannot see the page:
//
//   - Of a formula, the signs drawn are text, without their arrangement (a
//     fraction, an exponent). That text stays as it is, and the note
//     follows the block that the formula is in.
//   - Of a figure drawn with lines and areas, a chart or a logo, the note
//     stands where an image in its place would: before the text set over
//     it, its labels, or else where it lies on the page. So does that of a
//     formula drawn without text.

// describedKey tells the figure or formula that the content under an MCID
// is part of from the others of the page: by its object number, or, for one
// that is no object of its own, by its content.
func describedKey(tags []tag, mcid int32) int64 {
	if n := tags[mcid].figure; n != 0 {
		return n
	}
	return -1 - int64(mcid)
}

// attributeAlt is what a note with a description has as its attributes.
func attributeAlt() map[string]string {
	return map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute, attrAttribute: "Alt"}
}

// descriptions are the descriptions of a page that no image has: formulas are
// the notes of those drawn as text, figures the boxes of the others, and
// mcids an identifier of each of those. One that the page draws nothing
// of is in none.
type descriptions struct {
	formulas []extra
	figures  []layout.Figure
	mcids    []int32
}

// describedNotes finds them: each once, in the order they are drawn in.
// gives are the images that give a description. Each has the reasons that
// hold for all that is drawn of it.
func describedNotes(page layout.Page, c *extract.Content, tags []tag, gives []bool) (out descriptions) {
	if !slices.ContainsFunc(tags, func(t tag) bool { return t.alt != "" }) {
		return out
	}
	type part struct {
		mcid    int32
		image   bool
		text    bool
		drawn   bool
		boxed   bool
		display gofastcore.Display
		box     gofastcore.Rect
		marks   []gofastcore.Rect // of a formula, the boxes of its text
	}
	var parts []part
	at := map[int64]int{}
	of := func(mcid int32) *part {
		if mcid < 0 || int(mcid) >= len(tags) || tags[mcid].alt == "" {
			return nil
		}
		key := describedKey(tags, mcid)
		k, ok := at[key]
		if !ok {
			k = len(parts)
			at[key] = k
			parts = append(parts, part{mcid: mcid})
		} else if tags[mcid].id != "" && tags[parts[k].mcid].id == "" {
			parts[k].mcid = mcid // the content that the element begins with
		}
		return &parts[k]
	}
	draw := func(p *part, box gofastcore.Rect, boxed bool, display gofastcore.Display) {
		if !p.drawn {
			p.drawn, p.display = true, display
		}
		p.display &= display
		switch {
		case !boxed:
		case !p.boxed:
			p.box, p.boxed = box, true
		default:
			b := p.box
			p.box = gofastcore.Rect{X0: min(b.X0, box.X0), Y0: min(b.Y0, box.Y0), X1: max(b.X1, box.X1), Y1: max(b.Y1, box.Y1)}
		}
	}
	for i := range gives {
		if gives[i] {
			of(c.Images[i].MCID).image = true
		}
	}
	for i := range c.Runs {
		r := &c.Runs[i]
		p := of(r.MCID)
		if p == nil || p.image || strings.TrimSpace(string(c.Text[r.Off:r.Off+r.Len])) == "" {
			continue
		}
		box, display := layout.RunBox(page, r)
		if p.text = true; tags[r.MCID].formula {
			p.marks = append(p.marks, box)
		}
		draw(p, box, true, display)
	}
	for i := range c.Drawn {
		d := &c.Drawn[i]
		p := of(d.MCID)
		if p == nil || p.image || p.text && tags[d.MCID].formula {
			continue // the box of a formula is that of its text
		}
		var display gofastcore.Display
		if d.OptionalOff {
			display |= gofastcore.DisplayHidden
		}
		if d.NoPaint {
			display |= gofastcore.DisplayNoInk
		}
		draw(p, layout.PageBox(page, d.Box), d.Boxed, display)
	}
	for i := range parts {
		switch p := &parts[i]; {
		case p.image:
		case len(p.marks) > 0:
			t := &tags[p.mcid]
			out.formulas = append(out.formulas, extra{formula: true, marking: true, structParent: -1, marks: p.marks, controls: t.altControls,
				block: gofastcore.Block{Kind: gofastcore.KindNote, Text: t.alt, Origin: gofastcore.OriginNative, Display: p.display, Loc: gofastcore.Location{BBox: p.box}, Attrs: attributeAlt()}})
		case p.boxed:
			out.figures = append(out.figures, layout.Figure{Box: p.box, Display: p.display})
			out.mcids = append(out.mcids, p.mcid)
		}
	}
	return out
}
