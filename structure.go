// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"math"
	"strings"
	"sync"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// The structure tree of a tagged PDF.
//
// A tagged PDF says what its content is: a structure element of type H1
// is a heading of level 1, one of type Figure an illustration with, in
// /Alt, a description of it in words. The content of a page refers to
// its elements by marked-content identifiers (MCID): the page's
// /StructParents is a key of the tree's /ParentTree, a number tree whose
// value for the page is an array with, at the index of each MCID, the
// element it belongs to. Each element has its parent in /P, and a type
// in /S, which /RoleMap may map to a standard type.
//
// Of all this, nine things are read, for the content of each page as
// it is read: the headings, H1 to H6 and H (whose level is the number of
// sections, Sect, around it), the alternative description of a figure
// or a formula,
// the cells of tables (tables.go), the items of lists (lists.go), the
// paragraphs, P, where they end (layout.Options.ParaBreaksOnly), the
// identifiers of elements, /ID, the order of the content in the tree
// (treeorder.go), the link annotations that a Link element holds with a
// figure (linkAnnots), and the files associated with the elements
// reached (/AF). A block of text whose every run
// is under one heading is that heading, with OriginNative; an image
// drawn under a figure has its description as its text; a figure without an
// image has it as a note, and the text of a
// formula is followed by its description (described.go). A page that has
// a heading of the tree has none by type. An element with an identifier
// gives it to the block that its content begins, as Loc.Anchor: the
// block whose first run is the first item of the element, or of the
// first of its kids, and so on down (anchors.go). Identifiers are looked
// for only in a tree that lists them, in /IDTree, as the format requires
// of a tree that has them.

// structure is what is read of a document's structure tree once. A page
// reads the tree through its view of the file (on).
type structure struct {
	f     *file.File
	roles map[string]string
	// ids is set when the tree lists identifiers of elements.
	ids bool
	// root is the object number of the tree's root.
	root int64
	*structMemo
}

// structMemo is what is read of the tree once, for all its pages, each
// with what reading it read (file.File.Record), which each page that
// uses it notes.
type structMemo struct {
	parentTree file.NumberTree
	// The grids of the tables, read once each (tables.go).
	mu    sync.Mutex
	grids map[int64]gridMemo
	// kidAt gives, for an element, where each of its kids that is an
	// element stands in its /K, and contentAt where each of its marked
	// contents stands, by page: read once for each element with many
	// kids (treeorder.go).
	om        sync.Mutex
	kidAt     map[int64]map[int64]int32
	contentAt map[int64]contentMemo
}

// on returns the structure tree as read through f, a page's view of the
// file.
func (s *structure) on(f *file.File) *structure {
	if s == nil {
		return nil
	}
	c := *s
	c.f = f
	return &c
}

// maxStructHops bounds the parents followed up from an element, and
// maxPageMCIDs the identifiers of a page that are looked at.
const (
	maxStructHops = 64
	maxPageMCIDs  = 1 << 16
	maxAltBytes   = 64 << 10
	// maxPageAltBytes bounds the descriptions read of one page: an /Alt can
	// be one string that all its figures refer to.
	maxPageAltBytes = 16 << 20
)

// newStructure reads the structure tree of a catalog: nil when there is
// none, or no parent tree to find its elements by.
func newStructure(f *file.File, catalog syntax.Value) *structure {
	root := f.Resolve(catalog.Get("StructTreeRoot"))
	if !root.IsDict() {
		return nil
	}
	// One allocation for both.
	both := &struct {
		s structure
		m structMemo
	}{s: structure{f: f, root: file.RefNumber(catalog.Get("StructTreeRoot"))}}
	s := &both.s
	s.structMemo = &both.m
	s.parentTree.Root = root.Get("ParentTree")
	if !f.Resolve(s.parentTree.Root).IsDict() {
		return nil
	}
	s.ids = !f.Resolve(root.Get("IDTree")).IsNull()
	if rm := f.Resolve(root.Get("RoleMap")); rm.IsDict() {
		s.roles = map[string]string{}
		for i := 0; i < rm.Entries() && i < 4096; i++ {
			k, v := rm.Entry(i)
			if v := f.Resolve(v); v.Kind == syntax.Name {
				s.roles[string(k)] = string(v.Data)
			}
		}
	}
	return s
}

// role returns the standard type of a structure type, through the role
// map.
func (s *structure) role(t string) string {
	for range 8 {
		if standardType(t) {
			return t
		}
		next, ok := s.roles[t]
		if !ok || next == t {
			return t
		}
		t = next
	}
	return t
}

func standardType(t string) bool {
	switch t {
	case "H", "H1", "H2", "H3", "H4", "H5", "H6", "Figure", "Sect", "P", "Span", "Document", "Part", "Div", "L", "LI", "Lbl", "LBody", "Table", "TR", "TH", "TD", "Caption", "Link", "Note", "Formula", "Form", "Art", "BlockQuote", "TOC", "TOCI", "Index", "Quote", "Reference", "BibEntry", "Code", "Annot", "Ruby", "Warichu", "THead", "TBody", "TFoot", "NonStruct", "Private":
		return true
	}
	return false
}

// tag is what the structure tree says of the content under one MCID.
type tag struct {
	// heading is the level of the heading the content is part of, 0 for
	// none.
	heading uint8
	// alt is the description of the figure or the formula the content is
	// part of, and figure the object number of that element, 0 for one
	// that is not an object of its own; formula is set for a formula.
	alt     string
	figure  int64
	formula bool
	// id is the identifier of the innermost element that the content
	// begins.
	id string
	// altControls and idControls are the numbers of control characters
	// removed from alt and id, counted where they are used.
	altControls, idControls int64
	// cell and table are the object numbers of the cell of a table the
	// content is in, TD or TH, and of the table; 0 for none.
	cell, table int64
	// item is the object number of the list item, LI, the content is
	// in, 0 for none; label is set when the content is the item's label,
	// Lbl, and numbering is what the list's attributes say of its
	// numbering (lists.go).
	item      int64
	label     bool
	numbering numbering
	// rank is one more than the place of the content in the order of the
	// tree among the content of the page, 0 when the tree does not place
	// it (treeorder.go).
	rank int32
	// para is the object number of the paragraph, P, the content is in,
	// 0 for none, for one that is not an object of its own or past the
	// range of an int32, and for one in a cell of a table or in a list
	// item, which are read as such (layout.Options.Para).
	para int32
}

// pageTags returns, by MCID, what the structure tree says of the content
// of a page, and the page as the tree orders it, whose ranks are found
// when first asked for (treeorder.go); nil when the tree says nothing.
func (s *structure) pageTags(p *file.Page, limits *file.Cuts) ([]tag, *treePage) {
	if s == nil {
		return nil, nil
	}
	f := s.f
	key, ok := f.Resolve(p.Dict(f).Get("StructParents")).Integer()
	if !ok {
		return nil, nil
	}
	elems := f.Resolve(s.parentTree.Find(f, key)).Elems()
	if len(elems) == 0 {
		return nil, nil
	}
	if len(elems) > maxPageMCIDs {
		limits.Add(boundMCIDs, int64(len(elems)-maxPageMCIDs), 0)
		elems = elems[:maxPageMCIDs]
	}
	w := &walker{s: s, memo: map[int64]reach{}, limits: limits}
	var out []tag
	for mcid, ref := range elems {
		r := w.reach(ref, 0)
		t := tag{alt: r.alt, figure: r.figure, formula: r.formula, altControls: r.altControls}
		if r.cell != 0 && r.table != 0 {
			t.cell, t.table = r.cell, r.table
		}
		if s.ids {
			t.id, t.idControls = w.firstID(ref, mcid, p.Obj)
		}
		switch {
		case r.heading > 0:
			t.heading = r.heading
		case r.h:
			// No deeper than the parents followed: maxStructHops.
			t.heading = uint8(max(r.hSections, 1))
		}
		if r.item != 0 {
			t.item, t.label, t.numbering = r.item, r.label, r.numbering
		}
		if r.para > 0 && r.para <= math.MaxInt32 && r.cell == 0 && r.item == 0 {
			t.para = int32(r.para)
		}
		if t != (tag{}) {
			if out == nil {
				out = make([]tag, len(elems))
			}
			out[mcid] = t
		}
	}
	if out == nil {
		out = make([]tag, len(elems))
	}
	return out, &treePage{w: w, elems: elems, page: p.Obj, tags: out}
}

// reach is what an element and the elements above it say.
type reach struct {
	// heading is the level of the nearest numbered heading, H1 to H6; h
	// is set when the nearest heading is H, and hSections is then the
	// number of sections around it.
	heading   uint8
	h         bool
	hSections int
	// sections is the number of sections, the element included.
	sections int
	// alt is the description of the nearest figure or formula that has
	// one, figure that element by its object number, formula is set when
	// it is a formula, and altControls is the number of control
	// characters removed from alt.
	alt         string
	figure      int64
	formula     bool
	altControls int64
	// cell is the nearest cell of a table, TD or TH, inside the nearest
	// table, and table that table, by their object numbers.
	cell, table int64
	// item is the nearest list item, LI, not inside a table nearer than
	// it; label is set inside the label, Lbl, of the nearest item;
	// numbering is what the nearest list says of its numbering.
	item      int64
	label     bool
	numbering numbering
	// para is the nearest paragraph, P, by its object number.
	para int64
	// pathed is set once the element's path is looked for (walker.path),
	// and placed when its way up reaches the root through elements that
	// are objects and kids of their parents; the path is then
	// walker.paths[at:at+n]: where each element from the root's kid down
	// to it stands among the kids of its parent (treeorder.go).
	pathed, placed bool
	at, n          int32
}

// walker follows elements up to the root, each once on a page.
type walker struct {
	s      *structure
	limits *file.Cuts
	memo   map[int64]reach
	paths  []int32
	// associated are the files that the elements reached name as
	// associated with them (/AF), each element's once; associatedCut
	// counts those past maxAttachments, which are not given.
	associated    []syntax.Value
	associatedCut int
	// altBytes is the length of the descriptions read (maxPageAltBytes).
	altBytes int
}

func (w *walker) reach(ref syntax.Value, depth int) reach {
	n := file.RefNumber(ref)
	if r, ok := w.memo[n]; ok && n != 0 {
		return r
	}
	if n != 0 {
		w.memo[n] = reach{} // a parent that leads back here ends the walk
	}
	f := w.s.f
	el := f.Resolve(ref)
	if !el.IsDict() || depth >= maxStructHops {
		return reach{}
	}
	if f.Resolve(el.Get("Type")).IsName("StructTreeRoot") {
		return reach{}
	}
	r := w.reach(el.Get("P"), depth+1)
	r.pathed, r.placed, r.at, r.n = false, false, 0, 0 // found by path, when asked for
	if el.Has("AF") && n != 0 {
		files := f.Resolve(el.Get("AF")).Elems()
		room := max(maxAttachments-len(w.associated), 0)
		if len(files) > room {
			w.associatedCut += len(files) - room
			files = files[:room]
		}
		w.associated = append(w.associated, files...)
	}
	switch t := w.s.role(f.Resolve(el.Get("S")).NameString()); {
	case len(t) == 2 && t[0] == 'H' && t[1] >= '1' && t[1] <= '6':
		r.heading, r.h = t[1]-'0', false
	case t == "H":
		r.heading, r.h, r.hSections = 0, true, r.sections
	case t == "Sect":
		r.sections++
	case t == "TD" || t == "TH":
		r.cell = n
	case t == "Table":
		r.table, r.cell = n, 0 // a table in a cell has cells of its own
		r.item, r.label = 0, false
	case t == "L":
		r.numbering = w.s.listNumbering(el)
	case t == "LI":
		r.item, r.label = n, false
	case t == "P":
		r.para = n
	case t == "Lbl":
		r.label = r.item != 0
	case (t == "Figure" || t == "Formula") && el.Has("Alt"):
		if w.altBytes >= maxPageAltBytes {
			w.limits.Add(boundPageAlt, 1, 0)
			break
		}
		var rm removed
		if alt := strings.TrimSpace(text(f, el.Get("Alt"), &rm)); alt != "" {
			r.alt, r.figure, r.formula, r.altControls = clipText(alt, maxAltBytes), n, t == "Formula", rm.count()
			w.altBytes += len(alt)
			if len(alt) > len(r.alt) {
				w.limits.Add(boundAlt, 1, int64(len(alt)-len(r.alt)))
			}
		}
	}
	if n != 0 {
		w.memo[n] = r
	}
	return r
}

// firstID returns the identifier of the innermost element that the
// content with an MCID on a page begins, from ref, the element the
// content is in: that element if the content is its first item, the
// element above it if that one is its first kid as well, and so on up.
// "" for none. controls is the number of control characters removed from
// the identifier.
func (w *walker) firstID(ref syntax.Value, mcid int, page int64) (id string, controls int64) {
	f := w.s.f
	var child int64 // the element below, 0 at the content
	for range maxStructHops {
		el := f.Resolve(ref)
		if !el.IsDict() || f.Resolve(el.Get("Type")).IsName("StructTreeRoot") || !w.begins(el, child, mcid, page) {
			return "", 0
		}
		var rm removed
		if id := text(f, el.Get("ID"), &rm); len(id) > maxAnchorBytes {
			w.limits.AddOnce(boundAnchors, id, 1, int64(len(id)))
		} else if id != "" {
			return id, rm.count()
		}
		if child = file.RefNumber(ref); child == 0 {
			return "", 0 // an element that is not an object is no parent's kid by number
		}
		ref = el.Get("P")
	}
	return "", 0
}

// begins reports whether the first item of an element is the element
// numbered child, or, for child 0, the content with an MCID on a page.
func (w *walker) begins(el syntax.Value, child int64, mcid int, page int64) bool {
	f := w.s.f
	k := el.Get("K")
	if list := f.Resolve(k); list.Kind == syntax.Array {
		if len(list.List) == 0 {
			return false
		}
		k = list.List[0]
	}
	if child != 0 {
		return file.RefNumber(k) == child
	}
	item, pg := f.Resolve(k), el.Get("Pg")
	if item.IsDict() {
		// A marked-content reference, which can name a page of its own.
		if !f.Resolve(item.Get("Type")).IsName("MCR") {
			return false
		}
		if p := item.Get("Pg"); !p.IsNull() {
			pg = p
		}
		item = f.Resolve(item.Get("MCID"))
	}
	n, ok := item.Integer()
	return ok && n == int64(mcid) && page != 0 && file.RefNumber(pg) == page
}

// clipText cuts text at a character boundary to at most n bytes.
func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// linkAnnots returns the annotations that the nearest Link element above
// el (el included) refers to, by their object numbers (its kids that are
// object references, OBJR): the links that the content of el is the
// text or the picture of. None when no Link element is above it.
func (s *structure) linkAnnots(el syntax.Value) []int64 {
	if s == nil {
		return nil
	}
	f := s.f
	for range maxStructHops {
		e := f.Resolve(el)
		if !e.IsDict() || f.Resolve(e.Get("Type")).IsName("StructTreeRoot") {
			return nil
		}
		if s.role(f.Resolve(e.Get("S")).NameString()) == "Link" {
			var objs []int64
			var one [1]syntax.Value
			for _, k := range s.kList(e, &one) {
				if kid := f.Resolve(k); kid.IsDict() && f.Resolve(kid.Get("Type")).IsName("OBJR") {
					if n := file.RefNumber(kid.Get("Obj")); n != 0 {
						objs = append(objs, n)
					}
				}
			}
			return objs
		}
		el = e.Get("P")
	}
	return nil
}
