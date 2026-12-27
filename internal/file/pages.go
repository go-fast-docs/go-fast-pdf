// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Page is one leaf of the page tree, with the attributes it inherits
// from its ancestors already applied.
//
// A page holds numbers only, not its dictionary: a file of a hundred
// thousand pages has that many of these for as long as it is open. The
// dictionary and the resources are read when they are asked for.
type Page struct {
	// Number is the 1-based position of the page in the document.
	Number int
	// Obj is the object number of the page dictionary, 0 if it is direct.
	Obj int64
	f   *File
	// dict is the dictionary of a page that is not an object of its own.
	dict *syntax.Value
	// Where the page's resources are: in the object resNode, or, when
	// they are given by a reference or in a node that is no object, res.
	resNode int64
	res     *syntax.Value
	// MediaBox and CropBox are [llx lly urx ury], normalised. HasMediaBox
	// is false when no box is given anywhere up the tree.
	MediaBox, CropBox [4]float64
	HasMediaBox       bool
	// Rotate is the page rotation in degrees: 0, 90, 180 or 270.
	Rotate int
	// UserUnit is the size of one unit of the page's coordinates in
	// points; 1 unless the page says otherwise.
	UserUnit float64
	// Err is set when the entry in the page tree is not a readable page.
	// The page still counts, so that page numbers stay true.
	Err error
}

// Pages returns the pages of the document in order. The slice is shared
// and must not be modified.
func (f *File) Pages() []Page { return f.pages }

// Dict returns the page dictionary as read through f, the file of the
// page or a view of it (View), or null for an entry of the page tree
// that is not a page.
func (p *Page) Dict(f *File) syntax.Value {
	switch {
	case p.dict != nil:
		return *p.dict
	case p.Obj != 0 && p.f != nil && p.Err == nil:
		return f.Object(p.Obj)
	}
	return syntax.Value{}
}

// Resources returns the resource dictionary of the page, its own or the
// one it inherits, as read through f, the file of the page or a view of
// it (View), or null.
func (p *Page) Resources(f *File) syntax.Value {
	var res syntax.Value
	switch {
	case p.f == nil:
	case p.res != nil:
		res = f.Resolve(*p.res)
	case p.resNode != 0:
		res = f.Resolve(f.Object(p.resNode).Get("Resources"))
	}
	if !res.IsDict() {
		return syntax.Value{}
	}
	return res
}

// inherited holds the attributes a page tree node passes down.
type inherited struct {
	// The resources: the node that has them when it is an object, and
	// otherwise the value, which is kept once for all pages under it.
	resNode  int64
	res      *syntax.Value
	mediaBox syntax.Value
	cropBox  syntax.Value
	rotate   syntax.Value
}

// PageCost is what one page of the page tree is counted as against
// Limits.MaxDecodedBytes: its Page, and BlockCost for the part of the
// document that is made of it. A page tree can name a page millions of
// times in a few megabytes of an object stream.
const PageCost = int64(unsafe.Sizeof(Page{})) + gofastcore.BlockCost

// flattenPages walks the page tree once. /Count is not trusted. A tree
// that is not as the format has it is read as it is, and the file says
// so (input.repaired): a node reached again, which would make a cycle, is
// not read again; a page listed more than once is a page each time, as
// other readers have it; a /Count of the root that is not the number of
// its pages is not used.
//
// The walk holds, of each node it is in, the node's /Kids and how far it
// has gone through them: what it holds besides the pages grows with the
// depth of the tree, not with the number of its nodes.
func (f *File) flattenPages(root syntax.Value) []Page {
	// A frame is a node's /Kids, or for the root, the root alone (kids
	// nil, the root in one).
	type frame struct {
		kids []syntax.Value
		one  syntax.Value
		next int
		inh  inherited
	}
	var pages []Page
	seen := map[int64]bool{}
	// What is not as the format has it: nodes reached again, pages listed
	// again (listed, by their objects), and whether the walk was cut.
	again, twice, cut := 0, 0, false
	listed := map[int64]bool{}
	// Most trees are a few levels deep: their walk needs no allocation.
	var buf [8]frame
	stack := append(buf[:0], frame{one: root})
	for len(stack) > 0 {
		fr := &stack[len(stack)-1]
		n := len(fr.kids)
		if fr.kids == nil {
			n = 1
		}
		if fr.next >= n {
			stack = stack[:len(stack)-1]
			continue
		}
		ref, inh := fr.one, fr.inh
		if fr.kids != nil {
			ref = fr.kids[fr.next]
		}
		fr.next++

		num := RefNumber(ref)
		if len(pages) >= f.limits.MaxPages {
			f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("the page tree has more than %d pages", f.limits.MaxPages))
			cut = true
			break
		}
		node := f.Resolve(ref)
		if node.Kind != syntax.Dict {
			if !f.chargePage(len(pages)) {
				cut = true
				break
			}
			pages = append(pages, Page{Number: len(pages) + 1, Obj: num, f: f,
				Err: fmt.Errorf("%w: page tree entry is a %s", gofastcore.ErrMalformed, node.Kind)})
			continue
		}
		if v := node.Get("Resources"); !v.IsNull() {
			// A reference says where the resources are and holds nothing.
			// A dictionary written into the node is found again through
			// the node, if the node is an object.
			if inh.resNode, inh.res = num, nil; v.Kind == syntax.Ref || num == 0 {
				inh.resNode, inh.res = 0, &v
			}
		}
		for _, a := range []struct {
			key string
			dst *syntax.Value
		}{{"MediaBox", &inh.mediaBox}, {"CropBox", &inh.cropBox}, {"Rotate", &inh.rotate}} {
			if v := node.Get(a.key); !v.IsNull() {
				*a.dst = v
			}
		}

		// A node with /Kids is an intermediate node, whatever its /Type
		// says or does not say.
		kids := f.Resolve(node.Get("Kids"))
		if kids.Kind == syntax.Array && !node.Get("Type").IsName("Page") {
			// An intermediate node reached a second time is skipped, which
			// ends any cycle. A page may be listed more than once and is
			// then a page each time, as other readers treat it.
			if num != 0 {
				if seen[num] {
					again++
					continue
				}
				seen[num] = true
			}
			if len(kids.List) > 0 {
				stack = append(stack, frame{kids: kids.List, inh: inh})
			}
			continue
		}
		if node.Has("Kids") && !node.Get("Type").IsName("Page") {
			// /Kids is present but is not an array: nothing to walk.
			f.Warn(gofastcore.SeverityWarning, "pdf.page_tree_damaged", "a page tree node has a /Kids that is not an array")
			continue
		}

		if !f.chargePage(len(pages)) {
			cut = true
			break
		}
		if num != 0 {
			if listed[num] {
				twice++
			}
			listed[num] = true
		}
		p := Page{Number: len(pages) + 1, Obj: num, f: f, resNode: inh.resNode, res: inh.res}
		if num == 0 {
			p.dict = &node
		}
		if box, ok := f.rect(inh.mediaBox); ok {
			p.MediaBox, p.HasMediaBox = box, true
			p.CropBox = box
		}
		if box, ok := f.rect(inh.cropBox); ok {
			p.CropBox = box
		}
		if r, ok := f.Resolve(inh.rotate).Float(); ok && r > -1e9 && r < 1e9 {
			// A multiple of 90; anything else is taken to the nearest.
			q := int64(math.Round(r / 90))
			p.Rotate = int(((q%4)+4)%4) * 90
		}
		p.UserUnit = 1
		if u, ok := f.Resolve(node.Get("UserUnit")).Float(); ok && u >= 0.01 && u <= 1e4 {
			p.UserUnit = u
		}
		pages = append(pages, p)
	}
	if again > 0 {
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			fmt.Sprintf("the page tree leads back to a node read before (%d times); each node is read once", again))
	}
	if twice > 0 {
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			fmt.Sprintf("the page tree lists pages again that it lists before (%d times); each is a page each time it is listed", twice))
	}
	if count, ok := f.Resolve(f.Resolve(root).Get("Count")).Integer(); ok && !cut && count != int64(len(pages)) {
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			fmt.Sprintf("the page tree says it has %d pages (/Count) and has %d; the pages are read as the tree lists them", count, len(pages)))
	}
	return pages
}

// PagesCut reports whether Limits.MaxDecodedBytes ended the page tree
// before its last page: the pages after those of Pages are not read, and
// the file has a limit.exceeded warning that says so.
func (f *File) PagesCut() bool { return f.pagesCut }

// chargePage takes PageCost from what is left of Limits.MaxDecodedBytes
// for the page after the n read, and reports whether it was there.
// The first page is read whatever is left, so that a document whose
// limit is spent before it, by the object streams its page tree is in,
// still has the page at which it ends.
func (f *File) chargePage(n int) bool {
	ok := f.charge(PageCost, func() string {
		return fmt.Sprintf("the page tree is read to page %d; the pages after it are not read", max(n, 1))
	})
	if !ok && n > 0 {
		f.pagesCut = true
		return false
	}
	return true
}

// defaultBox is the page size used when a page has no /MediaBox: US
// Letter, as other readers assume.
var defaultBox = [4]float64{0, 0, 612, 792}

// VisibleBox returns the part of the page that is displayed: the
// /CropBox where it lies inside the /MediaBox.
func (p *Page) VisibleBox() [4]float64 {
	media := p.MediaBox
	if !p.HasMediaBox || media[2] <= media[0] || media[3] <= media[1] {
		media = defaultBox
		if !p.HasMediaBox {
			return media
		}
	}
	box := [4]float64{max(p.CropBox[0], media[0]), max(p.CropBox[1], media[1]), min(p.CropBox[2], media[2]), min(p.CropBox[3], media[3])}
	if box[2] <= box[0] || box[3] <= box[1] {
		return media
	}
	return box
}

// Display returns the transformation [a b c d e f] from the page's
// coordinates to the page as it is displayed, and the displayed size.
// Displayed space is the visible box after /Rotate and /UserUnit, in
// points, with its origin at the top left and y growing downwards.
func (p *Page) Display() (m [6]float64, width, height float64) {
	box := p.VisibleBox()
	u := p.UserUnit
	if u <= 0 {
		u = 1
	}
	w, h := (box[2]-box[0])*u, (box[3]-box[1])*u
	switch p.Rotate {
	case 90:
		return [6]float64{0, u, u, 0, -box[1] * u, -box[0] * u}, h, w
	case 180:
		return [6]float64{-u, 0, 0, u, box[2] * u, -box[1] * u}, w, h
	case 270:
		return [6]float64{0, -u, -u, 0, box[3] * u, box[2] * u}, h, w
	}
	return [6]float64{u, 0, 0, -u, -box[0] * u, box[3] * u}, w, h
}

// Rect reads a rectangle of four numbers, such as a /BBox, and puts its
// corners in order: [llx lly urx ury].
func (f *File) Rect(v syntax.Value) ([4]float64, bool) { return f.rect(v) }

// rect reads a rectangle of four numbers and puts its corners in order.
func (f *File) rect(v syntax.Value) ([4]float64, bool) {
	elems := f.Resolve(v).Elems()
	if len(elems) < 4 {
		return [4]float64{}, false
	}
	var r [4]float64
	for i := range r {
		n, ok := f.Resolve(elems[i]).Float()
		if !ok || n != n {
			return [4]float64{}, false
		}
		// A file can state any number. No page or form is a billion
		// points across, and sizes computed from larger numbers would
		// not be numbers any more.
		r[i] = min(max(n, -1e9), 1e9)
	}
	if r[0] > r[2] {
		r[0], r[2] = r[2], r[0]
	}
	if r[1] > r[3] {
		r[1], r[3] = r[3], r[1]
	}
	return r, true
}

// ErrNoPages is returned by callers that need at least one page.
var ErrNoPages = errors.New("the document has no pages")
