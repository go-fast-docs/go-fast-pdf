// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Text that a page holds outside its content: what its annotations say,
// and the values of its form fields.
//
// Neither is in the content stream. A comment is shown in a pop-up or a
// list beside the page, if the viewer shows it at all; the value of a
// field is shown by the field's own appearance, which is not read here.
// Both are text of the file that a consumer of the page gets or does not
// get, so both are extracted, and flagged where the file keeps them
// from being shown.

const (
	// maxPageNoteBytes bounds the text of the annotations and fields of
	// one page, as the text of its content is bounded. A file can give
	// every one of sixteen thousand annotations one long string.
	maxPageNoteBytes = 16 << 20
	// maxFieldDepth bounds the fields above a field that are looked at.
	maxFieldDepth = 32
)

// Annotation flags (ISO 32000-1, table 165), and field flags (tables
// 226 and 228).
const (
	annotHidden = 1 << 1
	annotNoView = 1 << 5

	fieldPassword   = 1 << 13
	fieldRadio      = 1 << 15
	fieldPushbutton = 1 << 16
)

// extra is a block that does not come from the content of the page,
// with what is needed to put it among those that do.
type extra struct {
	block gofastcore.Block
	// field is set for what is put where its annotation is: the value
	// of a form field, where its widget is, and text an annotation keeps
	// for assistive technology (an attribute note). A comment goes after
	// everything else.
	field bool
	// marks are the boxes on the page of the text that a highlight, an
	// underline, a strikeout or a squiggly line marks (its QuadPoints),
	// and structParent its key in the structure tree's parent tree, -1
	// for none: its note goes after the text it marks (addNotes).
	marking      bool
	marks        []gofastcore.Rect
	structParent int64
	// formula is set for the description of a formula (described.go), whose
	// text its marks are: more than one after a block are in the order of
	// the formulas.
	formula bool
	// placed is set once addNotes has put it among the page's blocks.
	placed bool
	// controls is the number of control characters removed from the
	// names of the block, counted when it is kept. Those of its text are
	// counted as it is read (reader.text).
	controls int64
}

// pageAnnots takes from the annotations of a page what the page has of
// them besides their appearances: the text of notes and the values of
// form fields, the links (for spans), the files attached and the
// actions. The reading of the page's appearances hands each annotation
// over once it is drawn (extract.Options.Annot), and each is read once:
// a page can have tens of thousands of annotations, each parsed to
// kilobytes, too many to keep, and too many to read again for each of
// these.
type pageAnnots struct {
	f *file.File
	m [6]float64
	// page is the number of the page, from 1.
	page int
	// The notes: they take text from notes, until it has no room left;
	// what is left of its room goes back to the page (merge).
	notes     reader
	choicesOf map[string]bool
	tipOf     map[string]bool // the fields whose alternate name was taken
	extras    []extra
	notesCut  bool
	// The links, for spans, or for images that are links (readLinks:
	// annots is the page's list, and linksRead says it was read), and
	// what bounds cut of them.
	spans     bool
	annots    []syntax.Value
	linksRead bool
	dests     *destinations
	cuts      file.Cuts
	links     []layout.Link
	// linkObjs is the object number of each link's annotation, 0 for one
	// written in the page's list.
	linkObjs []int64
	// The files attached to the page and the actions of its annotations,
	// which the page takes after its own (merge).
	acts pageOut
}

// newPageAnnots is the pageAnnots of page p, or nil when p has no
// annotations: a page without them pays nothing for them.
func newPageAnnots(f *file.File, p *file.Page, m [6]float64, notes reader, spans bool, dests *destinations) *pageAnnots {
	annots := f.Resolve(p.Dict(f).Get("Annots")).Elems()
	if len(annots) == 0 {
		return nil
	}
	return &pageAnnots{f: f, m: m, page: p.Number, notes: notes, spans: spans, dests: dests, annots: annots}
}

// merge gives the page what was taken from its annotations: their
// files, their actions, what bounds cut of their links, and the room for
// text that their notes left.
func (pa *pageAnnots) merge(out *pageOut, limits *file.Cuts, notes *reader) {
	if pa == nil {
		return
	}
	notes.room = pa.notes.room
	out.attachments = append(out.attachments, pa.acts.attachments...)
	out.scripts = append(out.scripts, pa.acts.scripts...)
	out.active.addAll(pa.acts.active)
	out.external.addAll(pa.acts.external)
	out.unread.addAll(pa.acts.unread)
	limits.AddAll(&pa.cuts)
}

// linksOf, extrasOf: what pa took, none when there is no pa.
// link takes the link of annotation a, object number obj, if it is one.
func (pa *pageAnnots) link(obj int64, a syntax.Value) {
	if l, ok := pageLink(pa.f, a, pa.m, pa.dests, &pa.cuts, pa.notes.rm); ok {
		pa.links = append(pa.links, l)
		pa.linkObjs = append(pa.linkObjs, obj)
	}
}

// readLinks takes the links of the page's annotations, in the order of
// its list and as far as annot is given them, when that did not: for an
// image, without spans.
func (pa *pageAnnots) readLinks() {
	if pa.spans || pa.linksRead {
		return
	}
	pa.linksRead = true
	for _, ref := range pa.annots[:min(len(pa.annots), extract.MaxAnnotations)] {
		pa.link(file.RefNumber(ref), pa.f.Resolve(ref))
	}
}

// imageHref returns where an image at box links to: the link annotation
// that a tagged PDF's Link element holds with the image's figure (objs,
// the annotations the element refers to), else a link whose box covers
// the image by the rule that makes a word the text of a link (the most
// of it, of several); "" for none.
func (pa *pageAnnots) imageHref(box gofastcore.Rect, objs []int64, stop *atomic.Bool) string {
	if pa == nil {
		return ""
	}
	pa.readLinks()
	for _, obj := range objs {
		if panicHook != nil {
			panicHook("link")
		}
		if stopped(stop) {
			return "" // the page is thrown away
		}
		for i, o := range pa.linkObjs {
			if o == obj && obj != 0 {
				return pa.links[i].Href
			}
		}
	}
	return imageLink(box, pa.links)
}

// imageLink returns the address of the link whose box covers an image at
// box by the rule that makes a word the text of a link, the one that
// covers the most of it of several; "" for none.
func imageLink(box gofastcore.Rect, links []layout.Link) string {
	href, most := "", 0.0
	for _, l := range links {
		for _, r := range l.Boxes {
			if !layout.Linked(box, r) {
				continue
			}
			if area := (min(box.X1, r.X1) - max(box.X0, r.X0)) * (min(box.Y1, r.Y1) - max(box.Y0, r.Y0)); area > most {
				href, most = l.Href, area
			}
		}
	}
	return href
}

func (pa *pageAnnots) linksOf() []layout.Link {
	if pa == nil {
		return nil
	}
	return pa.links
}

func (pa *pageAnnots) extrasOf() ([]extra, bool) {
	if pa == nil {
		return nil, false
	}
	return pa.extras, pa.notesCut
}

// annot takes what the page has of annotation i, a, object number obj
// (0 for one written in the page's list), whose appearance showed text
// when shown is set.
func (pa *pageAnnots) annot(i int, obj int64, a syntax.Value, shown bool) {
	// The links, for spans. Without spans they are read only for a page
	// that has an image, which can be a link (imageHref).
	if pa.spans {
		pa.link(obj, a)
	}
	if !pa.notesCut {
		pa.note(a, shown)
	}
	at := &actionHost{host: obj}
	self := place{obj: obj}
	if obj == 0 {
		at.host, at.at = hostAnnotation, int64(pa.page)<<32|int64(i)
		self = place{host: at.host, at: at.at}
	}
	unreadAnnot(pa.f, a, self, &pa.acts.unread)
	n0 := len(pa.acts.attachments)
	annotActions(pa.f, a, &pa.acts, at)
	if len(pa.acts.attachments) > n0 {
		// The files it attaches stand where it does on the page.
		box := rectOnPage(pa.f, a.Get("Rect"), pa.m)
		for i := n0; i < len(pa.acts.attachments); i++ {
			pa.acts.attachments[i].page, pa.acts.attachments[i].box = pa.page, box
		}
	}
}

// note takes the text of a note, or the value and the options of a form
// field, from annotation a. What its appearance shows is there already
// and is not said twice: the value of a field becomes a block only when
// the field's appearance shows nothing, and so does what is written in a
// note that is itself written on the page.
func (pa *pageAnnots) note(a syntax.Value, shown bool) {
	f := pa.f
	if !a.IsDict() {
		return
	}
	visible := shown
	found := make([]extra, 1, 2)
	ok := true
	switch sub := f.Resolve(a.Get("Subtype")); {
	case sub.IsName("Popup"):
		return // the window of another annotation, whose text is that one's
	case sub.IsName("Widget"):
		// What the widget's field says of itself, read once here.
		ff := fieldOf(f, a)
		if !visible {
			found[0], ok = fieldValueOf(f, a, ff, pa.notes.text)
		}
		// The options of a choice field, once for the field,
		// however many widgets show it.
		if ok {
			if name := ff.name; !pa.choicesOf[name] {
				var x extra
				x, ok = fieldChoicesOf(f, ff, pa.notes.text)
				found = append(found, x)
				if x.block.Text != "" && name != "" {
					if pa.choicesOf == nil {
						pa.choicesOf = map[string]bool{}
					}
					pa.choicesOf[name] = true
				}
			}
		}
		// What a signature says of itself, at its field.
		if ok {
			found, ok = signatureNotes(ff, found, pa.notes.text)
		}
		// The field's alternate name (TU), which a reader who cannot see
		// it hears for it, often its label: before its value, once for
		// the field however many widgets show it (a widget of a group of
		// radio buttons can have one of its own: each is said once).
		if tip := f.Resolve(ff.tip); ok && tip.Kind == syntax.String && !pa.tipOf[ff.name+"\x00"+string(tip.Data)] {
			if pa.tipOf == nil {
				pa.tipOf = map[string]bool{}
			}
			pa.tipOf[ff.name+"\x00"+string(tip.Data)] = true
			var x extra
			if x, ok = attributeNote(tip, "TU", pa.notes.text); ok && x.block.Text != "" {
				x.block.Attrs[gofastcore.AttrField] = ff.name
				found = append([]extra{x}, found...)
			}
		}
	case sub.IsName("FreeText") && visible:
		return // its text is what it shows
	case nonMarkup[sub.NameString()]:
		found[0], ok = attributeNote(a.Get("Contents"), "Contents", pa.notes.text)
	default:
		found[0], ok = note(f, a, pa.notes.text)
	}
	if !ok {
		pa.notesCut = true
		return
	}
	if marking[f.Resolve(a.Get("Subtype")).NameString()] && found[0].block.Text != "" {
		found[0].marking = true
		found[0].marks = quadBoxes(f, a.Get("QuadPoints"), pa.m)
		found[0].structParent = -1
		if k, ok := f.Resolve(a.Get("StructParent")).Integer(); ok {
			found[0].structParent = k
		}
	}
	for _, x := range found {
		if x.block.Text == "" {
			continue
		}
		b := &x.block
		b.Origin = gofastcore.OriginNative
		b.Loc.BBox = rectOnPage(f, a.Get("Rect"), pa.m)
		// The annotation's flags say it is not shown (Hidden,
		// NoView), or it is in optional content that is off.
		if flags, _ := f.Resolve(a.Get("F")).Integer(); flags&(annotHidden|annotNoView) != 0 || extract.ContentOff(f, a.Get("OC")) {
			b.Display |= gofastcore.DisplayHidden
		}
		pa.extras = append(pa.extras, x)
		pa.notes.rm.add(int(x.controls))
	}
}

// signatureKeys are the entries of a signature that say, in words, who
// signed, why, where and how to reach them (ISO 32000-1, table 252).
var signatureKeys = []string{"Name", "Reason", "Location", "ContactInfo"}

// signatureNotes appends to found what the signature that a signature
// field's widget holds says of itself: an attribute note for each of
// signatureKeys it has, named by the entry. The signature itself (its
// bytes, its certificates) is not read.
func signatureNotes(ff formField, found []extra, text func(syntax.Value) (string, bool)) ([]extra, bool) {
	if !ff.kind.IsName("Sig") || !ff.value.IsDict() {
		return found, true
	}
	controls := ff.controls // of the field's name, counted once
	for _, key := range signatureKeys {
		x, ok := attributeNote(ff.value.Get(key), key, text)
		if !ok {
			return found, false
		}
		if x.block.Text != "" {
			x.block.Attrs[gofastcore.AttrField] = ff.name
			x.controls, controls = controls, 0
			found = append(found, x)
		}
	}
	return found, true
}

// marking are the markup annotations that mark text of the page: their
// note goes after the text they mark, as a comment on a passage of a
// word processor does, not at the end of the page with the notes that
// stand at a point of it (sticky notes, stamps).
var marking = map[string]bool{"Highlight": true, "Underline": true, "StrikeOut": true, "Squiggly": true}

// maxQuads bounds the quadrilaterals of one annotation that are looked
// at to place its note, and maxMarkWork the blocks times boxes looked
// at to place those of one page: the notes past it go at the end.
const (
	maxQuads    = 1024
	maxMarkWork = 1 << 24
)

// quadBoxes are the boxes on the page of the quadrilaterals of
// QuadPoints, eight numbers to each.
func quadBoxes(f *file.File, v syntax.Value, m [6]float64) []gofastcore.Rect {
	q := f.Resolve(v).Elems()
	var out []gofastcore.Rect
	for i := 0; i+8 <= len(q) && len(out) < maxQuads; i += 8 {
		x0, y0, x1, y1 := 1e9, 1e9, -1e9, -1e9
		for k := 0; k < 8; k += 2 {
			x, y := f.Resolve(q[i+k]).Number(), f.Resolve(q[i+k+1]).Number()
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
		box := rectOnPage(f, syntax.Value{Kind: syntax.Array, List: []syntax.Value{num(x0), num(y0), num(x1), num(y1)}}, m)
		if box.X1 > box.X0 && box.Y1 > box.Y0 {
			out = append(out, box)
		}
	}
	return out
}

// markedBlock returns the block of the page that the note x of an
// annotation that marks text goes after: by the order of the structure
// tree where it places the annotation, else the block that its boxes
// cover most. ok is false when there is none, or x marks no text.
func markedBlock(blocks []gofastcore.Block, x *extra, tagged func(int64) int) (at int, ok bool) {
	if !x.marking {
		return 0, false
	}
	if tagged != nil && x.structParent >= 0 {
		if k := tagged(x.structParent); k >= 0 && k < len(blocks) {
			return k, true
		}
	}
	best, most := -1, 0.0
	for k := range blocks {
		b := blocks[k].Loc.BBox
		area := 0.0
		for _, q := range x.marks {
			w, h := min(b.X1, q.X1)-max(b.X0, q.X0), min(b.Y1, q.Y1)-max(b.Y0, q.Y0)
			if w > 0 && h > 0 {
				area += w * h
			}
		}
		if area > most {
			best, most = k, area
		}
	}
	return best, best >= 0
}

// num is a number as a value of the file.
func num(x float64) syntax.Value {
	return syntax.Value{Kind: syntax.Real, N: int64(math.Float64bits(x))}
}

// nonMarkup are the kinds of annotation that are not markup (ISO
// 32000-1, 12.5.6.2): what one writes in its Contents is not a comment of
// a reviewer but a description of it, for a reader who cannot see it
// (as a link's, which Word's accessible exports write). A Popup is the
// window of another annotation and a Widget a field: neither comes here.
var nonMarkup = map[string]bool{
	"Link": true, "Screen": true, "Movie": true, "3D": true, "RichMedia": true,
	"PrinterMark": true, "TrapNet": true, "Watermark": true,
}

// attrAttribute names the attribute that an attribute note is the text
// of (core's NoteAttribute).
const attrAttribute = "attribute"

// attributeNote is the text that an annotation or a field keeps in its
// entry key for a reader who cannot see it, as a note of type attribute
// put where the annotation is.
func attributeNote(v syntax.Value, key string, text func(syntax.Value) (string, bool)) (extra, bool) {
	s, ok := text(v)
	if !ok || strings.TrimSpace(s) == "" {
		return extra{}, ok
	}
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: s}
	b.Attrs = map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute, attrAttribute: key}
	return extra{block: b, field: true}, true
}

// note is the text of an annotation: what its author wrote in it.
func note(f *file.File, a syntax.Value, text func(syntax.Value) (string, bool)) (extra, bool) {
	contents, ok := text(a.Get("Contents"))
	if !ok || contents == "" {
		return extra{}, ok
	}
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: contents}
	b.Attrs = map[string]string{gofastcore.AttrNoteType: gofastcore.NoteComment}
	if author, _ := text(a.Get("T")); author != "" {
		b.Attrs[gofastcore.AttrAuthor] = clipName(f, author)
	}
	// The date of the note, written in RFC 3339; one that is not a date
	// that can be read is given as written, and the file says so.
	m := f.Resolve(a.Get("M"))
	if when := parseDate(m); !when.IsZero() {
		b.Attrs[gofastcore.AttrDate] = when.Format(time.RFC3339)
	} else if when, ok := text(m); !ok {
		return extra{}, false
	} else if when = strings.TrimSpace(when); when != "" {
		b.Attrs[gofastcore.AttrDate] = clipName(f, when)
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			"the date (/M) of an annotation is not a date that can be read; it is given as written in the date of its note")
	}
	return extra{block: b}, true
}

// fieldValue is the value of the form field that a widget shows.
//
// A field's type, flags and value can stand in the widget's own
// dictionary or in a field above it, and its name is the names from the
// top down. A text field's value is its text; a choice field's the
// option chosen, or the options, as they are displayed; a check box or
// radio button that is on
// gives the name of its state, once, at the widget that shows it. A
// push button has no value, the value of a password field is not read,
// and a signature is not text.
// formField is what a field of the form says of itself, in its own
// dictionary or in a field above it.
type formField struct {
	name                 string // the full name, the names from the top joined by full stops
	kind, value, options syntax.Value
	tip                  syntax.Value // its alternate name (TU), what a screen reader says of it
	flags                int64
	controls             int64 // control characters removed from name
}

// fieldOf walks from a widget, or a field, up to the top of the form.
func fieldOf(f *file.File, widget syntax.Value) formField {
	var ff formField
	var names []string
	haveFlags := false
	node := widget
	seen := map[int64]bool{}
	depth := 0
	for ; depth < maxFieldDepth && node.IsDict(); depth++ {
		if t := f.Resolve(node.Get("T")); t.Kind == syntax.String {
			name, n := cleanCounted(charset.Text(t.Data))
			names = append(names, clipName(f, strings.TrimSpace(name)))
			ff.controls += n
		}
		if ff.kind.IsNull() {
			ff.kind = f.Resolve(node.Get("FT"))
		}
		if ff.value.IsNull() {
			ff.value = f.Resolve(node.Get("V"))
		}
		if ff.options.IsNull() {
			ff.options = f.Resolve(node.Get("Opt"))
		}
		if ff.tip.IsNull() {
			ff.tip = node.Get("TU")
		}
		if !haveFlags {
			if v := f.Resolve(node.Get("Ff")); !v.IsNull() {
				ff.flags, _ = v.Integer()
				haveFlags = true
			}
		}
		parent := node.Get("Parent")
		if n := file.RefNumber(parent); n != 0 {
			if seen[n] {
				break // the fields lead back into themselves
			}
			seen[n] = true
		}
		node = f.Resolve(parent)
	}
	if depth == maxFieldDepth && node.IsDict() {
		cutOnce(f, boundFieldDepth, nameID(ff.name, ff.name), 1, 0)
	}
	slices.Reverse(names)
	ff.name = clipName(f, strings.Trim(strings.Join(names, "."), "."))
	return ff
}

// maxChoices is the number of options of a choice field that are read.
const maxChoices = 4096

// fieldChoices is the note of the options a choice field offers (a list
// box or a combo box), one per line in the order of the file, as they are
// displayed. A reader who opens the list sees them, so the note is not
// flagged for that.
func fieldChoices(f *file.File, widget syntax.Value, text func(syntax.Value) (string, bool)) (extra, bool) {
	return fieldChoicesOf(f, fieldOf(f, widget), text)
}

// fieldChoicesOf is fieldChoices of the field ff, read already.
func fieldChoicesOf(f *file.File, ff formField, text func(syntax.Value) (string, bool)) (extra, bool) {
	if !ff.kind.IsName("Ch") {
		return extra{}, true
	}
	var lines []string
	for i, o := range ff.options.Elems() {
		if i >= maxChoices {
			cutOnce(f, boundChoices, nameID(ff.name, ff.name), int64(len(ff.options.Elems())-maxChoices), 0)
			break
		}
		// An option is its text, or a pair of the value that is stored
		// and the text that is displayed.
		o = f.Resolve(o)
		if pair := o.Elems(); len(pair) == 2 {
			o = pair[1]
		}
		s, ok := text(o)
		if !ok {
			return extra{}, false
		}
		if s = strings.ReplaceAll(s, "\n", " "); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) == 0 {
		return extra{}, true
	}
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: charset.Letters(strings.Join(lines, "\n"))}
	b.Attrs = map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices, gofastcore.AttrField: ff.name}
	return extra{block: b, field: true, controls: ff.controls}, true
}

func fieldValue(f *file.File, widget syntax.Value, text func(syntax.Value) (string, bool)) (extra, bool) {
	return fieldValueOf(f, widget, fieldOf(f, widget), text)
}

// fieldValueOf is fieldValue of a widget whose field ff is read already.
func fieldValueOf(f *file.File, widget syntax.Value, ff formField, text func(syntax.Value) (string, bool)) (extra, bool) {
	kind, value, options, flags := ff.kind, ff.value, ff.options, ff.flags

	var out string
	ok := true
	switch {
	case kind.IsName("Tx"):
		if flags&fieldPassword != 0 {
			return extra{}, true
		}
		out, ok = text(value)
	case kind.IsName("Ch"):
		// An option can have two texts, the value that is stored and
		// the one that is displayed. The second is what a reader sees.
		displayed := func(v syntax.Value) syntax.Value {
			v = f.Resolve(v)
			for _, o := range options.Elems() {
				if pair := f.Resolve(o).Elems(); len(pair) == 2 {
					if stored := f.Resolve(pair[0]); stored.Kind == syntax.String && v.Kind == syntax.String && string(stored.Data) == string(v.Data) {
						return pair[1]
					}
				}
			}
			return v
		}
		if value.Kind == syntax.Array {
			var chosen []string
			for _, v := range value.Elems() {
				s, fits := text(displayed(v))
				if !fits {
					return extra{}, false
				}
				if s != "" {
					chosen = append(chosen, s)
				}
			}
			out = strings.Join(chosen, "\n")
		} else {
			out, ok = text(displayed(value))
		}
	case kind.IsName("Btn"):
		// On, and this widget is the one that shows it.
		if flags&fieldPushbutton != 0 || value.Kind != syntax.Name || value.IsName("Off") {
			return extra{}, true
		}
		if state := f.Resolve(widget.Get("AS")); state.Kind == syntax.Name && state.NameString() != value.NameString() {
			return extra{}, true
		}
		var n int64
		out, n = cleanCounted(strings.ToValidUTF8(value.NameString(), "\uFFFD"))
		out = clipName(f, charset.Letters(strings.TrimSpace(out)))
		ff.controls += n
	}
	if !ok || out == "" {
		return extra{}, ok
	}
	b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: out}
	b.Attrs = map[string]string{gofastcore.AttrField: ff.name}
	return extra{block: b, field: true, controls: ff.controls}, true
}

// rectOnPage is a rectangle of the page's own coordinates as the box it
// has on the page as it is displayed.
func rectOnPage(f *file.File, v syntax.Value, m [6]float64) (r gofastcore.Rect) {
	elems := f.Resolve(v).Elems()
	if len(elems) != 4 {
		return r
	}
	var c [4]float64
	for i := range c {
		c[i] = f.Resolve(elems[i]).Number()
		if c[i] != c[i] || c[i] > 1e9 || c[i] < -1e9 {
			return gofastcore.Rect{}
		}
	}
	x0, y0 := m[0]*c[0]+m[2]*c[1]+m[4], m[1]*c[0]+m[3]*c[1]+m[5]
	x1, y1 := m[0]*c[2]+m[2]*c[3]+m[4], m[1]*c[2]+m[3]*c[3]+m[5]
	// The page's matrix can take a rectangle that is within the range
	// out of it (a page turned, or its box moved): such a box is none,
	// as one that is out of range in the file.
	for _, v := range [...]float64{x0, y0, x1, y1} {
		if v != v || v > 1e9 || v < -1e9 {
			return gofastcore.Rect{}
		}
	}
	return gofastcore.Rect{X0: min(x0, x1), Y0: min(y0, y1), X1: max(x0, x1), Y1: max(y0, y1)}
}

// addNotes puts the blocks that do not come from the page's content
// among those that do: the value of a field after the last block that
// starts above the middle of its widget, which for a form is the label
// before it; the note of an annotation that marks text after the block
// it marks (tagged gives, for one the structure tree places, the block
// before it in the tree's order, -1 for none; otherwise the block its
// boxes cover most), as that of a formula after the block it is in; the other notes after everything, in the order of
// the file. It keeps what refers to blocks by their place pointing at
// the same blocks.
func (out *pageOut) addNotes(extras []extra, tagged func(structParent int64) int) {
	if len(extras) == 0 {
		return
	}
	blocks := out.part.Blocks
	n := len(blocks)
	type placed struct {
		at    int // before the block blocks[at], or after all of them
		y, x  float64
		block *gofastcore.Block
	}
	var fields []placed
	// The blocks by the tops of their boxes, and of the first i of them
	// the last in the page's order, last[i-1]: the value of a field goes
	// after the last block that starts above its middle, found by a
	// search, not by looking at every block for every field (a page can
	// have 65,536 fields).
	var byTop, last []int32
	// work bounds what placing the notes of annotations that mark text
	// looks at, blocks times boxes; past it they go at the end.
	work := 0
	for i := range extras {
		x := &extras[i]
		if !x.field {
			if work += len(blocks) * max(len(x.marks), 1); work <= maxMarkWork {
				if at, ok := markedBlock(blocks, x, tagged); ok {
					r := x.block.Loc.BBox
					p := placed{at: at + 1, y: r.Y0, x: r.X0, block: &x.block}
					if x.formula {
						p.y, p.x = math.Inf(-1), float64(i)
					}
					fields = append(fields, p)
					x.placed = true
				}
			}
			continue
		}
		if byTop == nil {
			byTop = make([]int32, 0, n)
			for k := range blocks {
				if y := blocks[k].Loc.BBox.Y0; y == y { // a top that is not a number is above nothing
					byTop = append(byTop, int32(k))
				}
			}
			slices.SortStableFunc(byTop, func(a, b int32) int { return cmp.Compare(blocks[a].Loc.BBox.Y0, blocks[b].Loc.BBox.Y0) })
			last = make([]int32, len(byTop))
			for i, k := range byTop {
				last[i] = k
				if i > 0 {
					last[i] = max(last[i-1], k)
				}
			}
		}
		r := x.block.Loc.BBox
		middle := (r.Y0 + r.Y1) / 2
		at := 0
		if j := sort.Search(len(byTop), func(i int) bool { return !(blocks[byTop[i]].Loc.BBox.Y0 <= middle) }); j > 0 {
			at = int(last[j-1]) + 1
		}
		fields = append(fields, placed{at: at, y: middle, x: r.X0, block: &x.block})
	}
	slices.SortStableFunc(fields, func(a, b placed) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x))
	})

	merged := make([]gofastcore.Block, 0, n+len(extras))
	var styles []layout.Style
	if len(out.styles) == n {
		styles = make([]layout.Style, n+len(extras))
	}
	moved := make([]int32, n) // where each block of the content is now
	next := 0
	for k := 0; k <= n; k++ {
		for next < len(fields) && fields[next].at == k {
			merged = append(merged, *fields[next].block)
			next++
		}
		if k < n {
			moved[k] = int32(len(merged))
			merged = append(merged, blocks[k])
		}
	}
	for i := range extras {
		if !extras[i].field && !extras[i].placed {
			merged = append(merged, extras[i].block)
		}
	}
	out.part.Blocks = merged
	if styles != nil {
		for k := range n {
			styles[moved[k]] = out.styles[k]
		}
		out.styles = styles
	}
	for i := range out.images {
		out.images[i].block = moved[out.images[i].block]
	}
	for i := range out.lines {
		if b := out.lines[i].Block; b >= 0 && b < n {
			out.lines[i].Block = int(moved[b])
		}
	}
}

// noteWarning is the warning of a page that has more text in its
// annotations and fields than is kept.
func noteWarning(part *gofastcore.Part) {
	part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
		fmt.Sprintf("the annotations, form fields and scripts of the page have more than %d bytes of text; the rest is not read", maxPageNoteBytes))
}
