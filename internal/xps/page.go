package xps

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/opc"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/font"
)

// WarnFontUnreadable: text of the page is set in a font whose program
// is missing from the package or cannot be read. The text is what the
// page says it is; where it stands is known only as far as the page
// states the advance of each glyph.
const WarnFontUnreadable = "xps.font_unreadable"

// Bounds on what one page may hold.
const (
	// maxCanvasDepth bounds the nesting of Canvas elements, and of the
	// visuals of brushes, read as such: what is nested deeper is read
	// without them (flat).
	maxCanvasDepth = 256
	// maxAltDepth bounds the nesting of alternate content read as such:
	// what is nested deeper is read without it (flat). Each is two
	// elements, so that a page nested no deeper than the scanner's bound
	// reads as it did before the bound.
	maxAltDepth = xmlscan.DefaultMaxDepth / 2
	// unit takes the units of a page, 1/96 inch, to points.
	unit = 72.0 / 96.0
	// maxCoord bounds the numbers of a page: no page is a billion units
	// across, and sizes made from larger numbers would not be numbers.
	maxCoord = 1e9
)

// The size, in units of 1/96 inch, a page is read as when it does not
// state its own: US Letter.
const (
	DefaultWidth  = 816
	DefaultHeight = 1056
)

type matrix [6]float64

// mul returns the transformation that applies a and then b.
func (a matrix) mul(b matrix) matrix {
	return matrix{
		a[0]*b[0] + a[1]*b[2],
		a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2],
		a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4],
		a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

// PageInfo is what a page says of itself.
type PageInfo struct {
	// Width and Height are the size of the page in points.
	Width, Height float64
	// Decoded is the number of bytes decompressed for the page: its
	// markup, its story fragments and the resource dictionaries it draws
	// on. It depends on the page alone.
	Decoded int64
	// Fonts are the font programs the page uses, each once, with the
	// number of bytes read of it: a document counts each once, with the
	// first of its pages that uses it.
	Fonts []FontUse
	// Asks are the fonts the page names, each once, in the order it
	// first names them, with what it was given: what Document.Settle
	// checks in the order of the pages.
	Asks []FontAsk
	// FontsCut is the number of fonts that the page names that the
	// bounds on the fonts of a document left out (fonts.go), and
	// PageFontsCut the number of its elements whose text is set in fonts
	// past the maxPageFonts the page may name: the text set in them is
	// placed by the advances the page states.
	FontsCut, PageFontsCut int
	// CmapsCut is the number of the fonts the page uses whose cmap says
	// it has more groups of characters than one can have: those past
	// font.MaxCmapGroups are not read (font.Face.CmapCut).
	CmapsCut int
	// Answers, when the caller sets them, are the fonts the page is
	// given (Document.Settle), in place of those the document has read
	// so far.
	Answers *Answers
	// CharRefs is the number of character references to no character
	// XML allows (&#0;, a surrogate, a number past U+10FFFF) in the
	// parts read for the page, and InvalidUTF8 the number of their bytes
	// that are part of no character; each is read as U+FFFD.
	CharRefs, InvalidUTF8 int
	// XMLCuts are what the bounds of the XML scanner cut of the parts
	// read for the page (xmlscan.Stats.Cuts), and what it read past in
	// them that breaks a rule of XML (its Malformed).
	XMLCuts xmlscan.Stats
	// Spent is set when the limit on decompressed bytes was reached
	// while the page was read.
	Spent bool
	// External are the elements of the page that name a resource
	// outside the package, a resource dictionary or an image, each once.
	// Nothing is fetched.
	External []Place
	// Doctypes are the document type declarations with an internal
	// subset passed over in the parts read for the page (doctype.go), by
	// their places.
	Doctypes []Place
	// Links are the links of the page and Anchors the places on it that
	// the document lists as addressable, when they are asked for.
	Links   []Link
	Anchors []Anchor
	// HrefsCut counts the elements whose address, their own or their
	// Canvas's, was longer than MaxHref and was not kept; LinksCut the
	// links past MaxLinks and AnchorsCut the addressable names past
	// MaxAnchors, which were not kept.
	HrefsCut, LinksCut, AnchorsCut int
	// MarksCut counts the named elements of the page's story fragments
	// past MaxMarks, or with a name longer than MaxName, each name once,
	// and CellsCut the cells of its tables past MaxCells: what the
	// fragments declare of them was not read.
	MarksCut, CellsCut int
	// Marks is what the story fragments of the page say of its named
	// elements, nil when it has none. The strings of a named element
	// have its mark as their identifier (extract.Run.MCID).
	Marks *Marks

	// WidthMade and HeightMade are set when the page states no width,
	// or no height, that is a number above 0: it is read as 816 units
	// wide (DefaultWidth) or 1056 high (DefaultHeight).
	WidthMade, HeightMade bool
	// Unresolved counts the references to a resource ({StaticResource
	// name}) that name none defined where they are used: each is read as
	// if it were not there, but text whose fill one names is read as
	// painted. DictsMissing counts the resource dictionaries of other
	// parts that the page draws on and the package does not have.
	Unresolved, DictsMissing int
	// FontSizes counts the Glyphs elements with text that state no font
	// size, or one that is not a number of 0 or more: their text is read
	// at size 0. Far counts those drawn through a transformation with a
	// number past 1e9 or that is not a number: their text is read, its
	// boxes bounded by the layout.
	FontSizes, Far int
	// ImagesMissing counts the images of the page in parts that the
	// package does not have: each is an image block without a part.
	ImagesMissing int

	// limit is the most that may be decompressed for the page: the
	// document's limit, or what ReadPage was given (extract.Options.
	// MaxDecodedBytes).
	limit int64
}

// FontUse is a font program that a page uses.
type FontUse struct {
	Part  string
	Bytes int64
}

// Link is a link of a page: an element that names an address.
type Link struct {
	// Box is where the element is, as [x0 y0 x1 y1] in points from the
	// bottom left of the page.
	Box [4]float64
	// Href is the address: as written when it is outside the document,
	// "#page=N" when it is a page of it.
	Href string
}

// Anchor is a named element of a page that the document lists as
// addressable.
type Anchor struct {
	Name string
	// X and Y are the left and the top of the element, in points from
	// the bottom left of the page.
	X, Y float64
}

// Bounds on the links and the names of one page: the links and the
// addressable names kept, and the longest address kept.
const (
	MaxLinks   = 1 << 14
	MaxAnchors = 1 << 14
	MaxHref    = 4096
)

// canvas is what an open Canvas gives the elements in it.
type canvas struct {
	m       matrix  // to the page, in points with y upwards
	opacity float64 // the opacities declared around the element, multiplied
	mark    int     // the resources that were there when it was opened
	href    string  // the address the elements in it link to, "" for none
	// hrefCut is set when it, or a Canvas around it after the one that
	// gave href, names an address longer than MaxHref: the address of
	// the elements in it that name none of their own was not kept.
	hrefCut bool
	id      int32 // the mark of the named element it is, or is in; -1 for none
	// decls are the namespace declarations of the element itself, a
	// Canvas or the FixedPage, looked up by alternate content in it.
	decls []decl
}

// glyphs is a Glyphs element as it is being read.
type glyphs struct {
	uni, indices, fontURI []byte
	x, y, size            float64
	sized                 bool // the size is stated, as a number of 0 or more
	m                     matrix
	transformed           bool
	opacity               float64
	bidi                  int
	sideways              bool
	bold, italic          bool
	fill                  bool // a Fill is stated, as an attribute or an element
	clear                 bool // the Fill is a colour that is fully transparent
	// The names of the resources that its transformation and its fill
	// are, when they are written as such, in key.
	key, transformKey, fillKey []byte
	// Its name and the address it links to, when links are asked for;
	// hrefCut is set when the address is longer than MaxHref and was not
	// kept.
	name, href []byte
	hrefCut    bool
}

// item is one cluster of a Glyphs element: the text of some of its
// characters, and the glyphs that show them.
type item struct {
	lo, hi   int32 // its text in Worker.text
	adv, nat float64
	glyphs   int32
	unmapped int32
	space    bool
}

// Worker keeps, for one goroutine that reads the pages of a document,
// the scanner and the buffers one page leaves for the next. The zero
// Worker is ready.
type Worker struct {
	s      xmlscan.Scanner
	stack  []canvas
	g      glyphs
	text   []byte
	str    []byte // the string being shown
	items  []item
	spaces []extract.Space
	clus   []extract.Cluster
	res    resources
	links  bool // the links and the names of the page are asked for
	// The font looked up last: the address that named it, in which part,
	// and the font.
	faceURI    []byte
	faceSource string
	face       *font.Face
	faceKnown  bool
	// fonts are the fonts the page names (fonts.go).
	fonts pageFonts
	marks *Marks             // what the fragments of the page say, nil for none
	paths []*pathState       // one for each Path that is open
	scans []*xmlscan.Scanner // for the resource dictionaries of other parts
}

// reader reads one page: the part being scanned, which is the page or a
// resource dictionary it draws on, and what the page has shown so far.
type reader struct {
	d    *Document
	w    *Worker
	fx   *extract.Fixed
	s    *xmlscan.Scanner
	name string // the part being scanned: what its addresses are relative to
	info *PageInfo
	page int // the index of the page
	// remote counts the resource dictionaries of other parts read for
	// the page, and open is how many of them are being read now.
	remote, open int
	// ops counts the segments of the paths looked at for rules.
	ops int

	// pathLevel is how many Path elements are open: one inside the
	// visual of the brush of another.
	pathLevel int

	fontMissing, resourcesCut, damaged bool

	// alts is how many AlternateContent elements are open; deep counts
	// the elements nested past the bounds, read by flat.
	alts, deep int

	// external is what goes to PageInfo.External, and seen its places.
	external []Place
	seen     map[Place]bool
}

// Place is an element of a part of the package, or a document type
// declaration in one: the part's name and an offset in it that is the
// element's or the declaration's own, the offset just past the
// element's start tag (Scanner.Offset at its Start token) or where the
// declaration starts. An element read for several pages, in a part they
// share, is one place.
type Place struct {
	Part   string
	Offset int64
}

// outside notes the element known by offset at in the part being read
// (Place), which names a resource outside the package.
func (r *reader) outside(at int64) {
	p := Place{Part: r.name, Offset: at}
	if r.seen[p] {
		return
	}
	if r.seen == nil {
		r.seen = map[Place]bool{}
	}
	r.seen[p] = true
	r.external = append(r.external, p)
}

// ReadPage reads page i of the document into a page of positioned
// strings, begun here with opts and ended before it returns. A page
// whose markup is damaged yields what was read before the damage, with
// a warning in res. The error is not nil when nothing of the page could
// be read. info is filled as the page is read: its size is there when
// opts.Use is called.
//
// With links, the links of the page and its addressable names are put
// in info.
//
// opts.MaxDecodedBytes, when it is not zero, is the most that may be
// decompressed for the page in place of the document's limit; when it is
// negative, nothing may be.
func (d *Document) ReadPage(i int, opts extract.Options, res *extract.Result, w *Worker, info *PageInfo, links bool) error {
	name := d.Pages[i].Part
	info.limit = d.limit
	if opts.MaxDecodedBytes != 0 {
		info.limit = max(opts.MaxDecodedBytes, -1)
	}
	// What the page declares of its elements, before they are read.
	marks, marksDamaged, relsDamaged := d.marks(name, &w.s, info)
	info.Marks, w.marks = marks, marks
	closer, err := d.scan(name, &w.s, &pageOptions, info)
	if err != nil {
		if errors.Is(err, opc.ErrNotFound) {
			return fmt.Errorf("%w: the document names a page %q that the package does not have", gofastcore.ErrMalformed, d.pkg.Label(name))
		}
		return fmt.Errorf("%w: %v", gofastcore.ErrMalformed, err)
	}
	defer closer.Close()
	fx := extract.NewFixed(opts, res)
	defer fx.Finish()
	r := &reader{d: d, w: w, fx: fx, s: &w.s, name: name, info: info, page: i}
	w.links = links
	w.face, w.faceKnown = nil, false
	w.fonts.reset()
	s := r.s
	w.stack = w.stack[:0]
	w.res.reset()
	// The root says how large the page is.
	for {
		inv := r.s.Stats.InvalidUTF8
		k := r.s.Next()
		if k > xmlscan.Text {
			k = r.markup(inv)
		}
		if k == xmlscan.EOF {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		if !s.Is(spFixed, "FixedPage") {
			return fmt.Errorf("%w: the page %q is not a FixedPage", gofastcore.ErrMalformed, d.pkg.Label(name))
		}
		width, height := attrNumber(s, "Width"), attrNumber(s, "Height")
		// The size is required. What a page does not state is read as
		// that of most pages, so that its text has places, and said.
		if !(width > 0) {
			width, info.WidthMade = DefaultWidth, true
		}
		if !(height > 0) {
			height, info.HeightMade = DefaultHeight, true
		}
		info.Width, info.Height = width*unit, height*unit
		w.stack = append(w.stack, canvas{m: matrix{unit, 0, 0, -unit, 0, height * unit}, opacity: 1, id: -1, decls: declarations(s, nil)})
		r.content()
		break
	}
	if relsDamaged {
		fx.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			"the relationships of the page cannot be read to their end; story fragments named after the damage are not read")
	}
	if marksDamaged {
		fx.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			"the part that says what the elements of the page are (its story fragments) is damaged; what stands after the damage is not read")
	}
	if err := s.Err(); err != nil {
		if errors.Is(err, opc.ErrBudget) || errors.Is(err, errSpent) {
			info.Spent = true
		}
		if len(w.stack) == 0 {
			return fmt.Errorf("%w: the page %q: %v", gofastcore.ErrMalformed, d.pkg.Label(name), err)
		}
		fx.Warn(gofastcore.SeverityError, gofastcore.WarnInputStreamDamaged,
			fmt.Sprintf("the markup of the page is damaged at byte %d; what follows it is not read", s.Offset()))
	}
	info.External = r.external
	if r.deep > 0 {
		fx.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the page nests Canvas elements and visuals of brushes more than %d deep, or alternate content more than %d: %d elements nested deeper were each read, with all they hold, "+
				"as the text of their Glyphs, placed as the element around them places what it holds; the transforms, clips, opacity, names and links of the elements in them were not applied, "+
				"their paths and resources not read, their alternate content read by its fallback", maxCanvasDepth-1, maxAltDepth, r.deep))
	}
	if r.resourcesCut {
		fx.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the page has more than %d resources, or draws on more than %d resource dictionaries of other parts; the rest are not read", maxResources, maxRemote))
	}
	if r.damaged {
		fx.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			"the markup of a resource dictionary that the page draws on is damaged; the resources after the damage are not read")
	}
	if r.fontMissing {
		fx.Warn(gofastcore.SeverityWarning, WarnFontUnreadable,
			"text on the page is set in a font that the package does not have or that cannot be read; the text is what the page says it is, placed by the advances the page states")
	}
	return nil
}

// content reads what is in the element whose start tag was read last: a
// FixedPage, a Canvas or the visual of a brush. It returns at the end of
// that element.
func (r *reader) content() {
	s := r.s
	for !r.fx.Full() {
		switch r.next() {
		case xmlscan.EOF, xmlscan.End:
			return
		case xmlscan.Start:
		default:
			continue
		}
		if s.Space() == spCompat {
			// Markup of another version of the format, with what a reader
			// that does not know it is to read in its place.
			switch string(s.Local()) {
			case "AlternateContent":
				r.alternate()
			default:
				skip(s)
			}
			continue
		}
		if s.Space() != spFixed {
			skip(s)
			continue
		}
		switch string(s.Local()) {
		case "Canvas":
			r.canvas()
		case "Glyphs":
			r.glyphs()
		case "Path":
			r.path()
		case "Canvas.RenderTransform":
			// Of the Canvas that was opened last, over what is around it.
			if m, ok := r.transform(); ok {
				if n := len(r.w.stack); n >= 2 {
					r.w.stack[n-1].m = m.mul(r.w.stack[n-2].m)
				}
			}
		case "FixedPage.Resources", "Canvas.Resources":
			r.resources()
		default:
			// What else an element holds: its clip, its opacity mask.
			skip(s)
		}
	}
	// The page takes no more: what is left of the element is passed over.
	for d := s.Depth(); s.Depth() >= d; {
		if r.next() == xmlscan.EOF {
			return
		}
	}
}

// alternate reads an AlternateContent element, whose start tag is
// current, where the page goes on: the content of the first Choice whose
// Requires names only namespaces this reader understands, those of XPS
// and OpenXPS, else that of its Fallback (ECMA-376 Part 3, 10.2). Each
// prefix is looked up in the declarations of the Choice, of the
// AlternateContent, and of the Canvas elements and the FixedPage around
// them (canvas.decls); one declared on no such element names nothing
// understood.
func (r *reader) alternate() {
	if r.alts >= maxAltDepth {
		r.flat()
		return
	}
	r.alts++
	defer func() { r.alts-- }()
	s := r.s
	outer := declarations(s, nil)
	done := false
	for d := s.Depth(); ; {
		inv := r.s.Stats.InvalidUTF8
		k := r.s.Next()
		if k > xmlscan.Text {
			k = r.markup(inv)
		}
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < d {
			return
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case done:
			skip(s)
		case s.Is(spCompat, "Choice"):
			requires, _ := s.Attr(xmlscan.NoSpace, "Requires")
			if done = r.understood(requires, declarations(s, nil), outer); done {
				r.content()
			} else {
				skip(s)
			}
		case s.Is(spCompat, "Fallback"):
			done = true
			r.content()
		default:
			skip(s)
		}
	}
}

// decl is a namespace declaration: whether the URI it binds its prefix
// to is one this reader understands.
type decl struct {
	prefix     string
	understood bool
}

// declarations appends the namespace declarations of the current
// element to dst.
func declarations(s *xmlscan.Scanner, dst []decl) []decl {
	for i := 0; i < s.NumAttr(); i++ {
		uri, local, v := s.AttrURIAt(i)
		if string(uri) != xmlscan.XMLNSNamespace {
			continue
		}
		prefix := string(local)
		if string(s.AttrNameAt(i)) == "xmlns" {
			prefix = "" // the default namespace
		}
		dst = append(dst, decl{prefix: prefix, understood: string(v) == nsXPS || string(v) == nsOpenXPS})
	}
	return dst
}

// understood reports whether every prefix of requires, a list of them
// separated by white space, names a namespace this reader understands,
// looked up in own, then outer, then the canvases open from the
// innermost out. An empty list requires nothing that can be checked,
// and is not taken.
func (r *reader) understood(requires []byte, own, outer []decl) bool {
	prefixes := strings.Fields(string(requires))
	if len(prefixes) == 0 {
		return false
	}
	find := func(prefix string, ds []decl) (understood, found bool) {
		for i := len(ds) - 1; i >= 0; i-- {
			if ds[i].prefix == prefix {
				return ds[i].understood, true
			}
		}
		return false, false
	}
	for _, p := range prefixes {
		ok, found := find(p, own)
		if !found {
			ok, found = find(p, outer)
		}
		for k := len(r.w.stack) - 1; !found && k >= 0; k-- {
			ok, found = find(p, r.w.stack[k].decls)
		}
		if !ok {
			return false
		}
	}
	return true
}

// canvas reads a Canvas element, whose start tag is current.
func (r *reader) canvas() {
	s, w := r.s, r.w
	if len(w.stack) >= maxCanvasDepth {
		r.flat()
		return
	}
	top := w.stack[len(w.stack)-1]
	top.decls = declarations(s, nil)
	if v, ok := s.Attr(xmlscan.NoSpace, "RenderTransform"); ok {
		if m, ok := r.matrixValue(v); ok {
			top.m = m.mul(top.m)
		}
	}
	top.opacity *= attrOpacity(s)
	top.mark = w.res.mark()
	if w.marks != nil {
		// A Canvas that the fragments name gives its place in them to
		// what is in it.
		if v, ok := s.Attr(xmlscan.NoSpace, "Name"); ok {
			if id, ok := w.marks.Names[string(v)]; ok {
				top.id = id
			}
		}
	}
	if w.links {
		// A Canvas that names an address gives it to what is in it.
		if v, ok := s.Attr(xmlscan.NoSpace, "FixedPage.NavigateUri"); ok {
			if len(v) > MaxHref {
				top.hrefCut = true
			} else if href := r.href(v); href != "" {
				top.href, top.hrefCut = href, false
			}
		}
	}
	w.stack = append(w.stack, top)
	r.content()
	if n := len(w.stack); n > 1 {
		w.res.release(w.stack[n-1].mark)
		w.stack = w.stack[:n-1]
	}
}

// transform reads an element that holds a transformation, such as
// Canvas.RenderTransform, whose start tag is current, to its end: the
// matrix of the MatrixTransform in it.
func (r *reader) transform() (m matrix, ok bool) {
	s := r.s
	for d := s.Depth(); ; {
		inv := r.s.Stats.InvalidUTF8
		k := r.s.Next()
		if k > xmlscan.Text {
			k = r.markup(inv)
		}
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < d {
			return m, ok
		}
		if k == xmlscan.Start && s.Is(spFixed, "MatrixTransform") {
			if v, has := s.Attr(xmlscan.NoSpace, "Matrix"); has {
				if mm, good := parseMatrix(v); good {
					m, ok = mm, true
				}
			}
		}
	}
}

// matrixValue reads a transformation written as an attribute: its six
// numbers, or the name of a resource that is one.
func (r *reader) matrixValue(v []byte) (matrix, bool) {
	if key, ok := staticResource(v); ok {
		if res := r.w.res.find(key); res != nil && res.kind == resMatrix {
			return res.m, true
		}
		r.info.Unresolved++
		return matrix{}, false
	}
	return parseMatrix(v)
}

// glyphs reads a Glyphs element, whose start tag is current, and shows
// its text.
func (r *reader) glyphs() {
	s, w := r.s, r.w
	g := w.readGlyphs(s)
	if g.transformKey != nil {
		if res := w.res.find(g.transformKey); res != nil && res.kind == resMatrix {
			g.m, g.transformed = res.m, true
		} else {
			r.info.Unresolved++
		}
	}
	if g.fillKey != nil {
		// The element states a fill: one whose brush is not known is
		// not one declared to paint nothing.
		g.fill = true
		if res := w.res.find(g.fillKey); res != nil && res.kind == resBrush {
			g.clear = res.brush.clear()
		} else {
			r.info.Unresolved++
		}
	}
	for d := s.Depth(); ; {
		inv := r.s.Stats.InvalidUTF8
		k := r.s.Next()
		if k > xmlscan.Text {
			k = r.markup(inv)
		}
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < d {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(spFixed, "Glyphs.RenderTransform"):
			if m, ok := r.transform(); ok {
				g.m, g.transformed = m, true
			}
		case s.Is(spFixed, "Glyphs.Fill"):
			// What the text is painted with. The visual of a brush is
			// what it is drawn with, not text of the page.
			if b, ok := r.brushIn(nil); ok {
				g.fill, g.clear = true, b.clear()
			}
		default:
			skip(s)
		}
	}
	if !r.show() {
		r.fontMissing = true
	}
}

// href returns the address a NavigateUri names: as written when it is
// outside the document, "#page=N" when it is a page of it or a name the
// document lists on one, and "" for an address inside the document that
// names nothing known, or one longer than is kept.
func (r *reader) href(v []byte) string {
	if len(v) > MaxHref {
		return ""
	}
	address := strings.TrimSpace(string(v))
	if address == "" {
		return ""
	}
	if !outside(address) && strings.Contains(address, "#") {
		if p := r.d.pageOf(address, r.name, r.d.Pages[r.page].Doc); p >= 0 {
			return "#page=" + strconv.Itoa(p+1)
		}
		if i := strings.IndexByte(address, '#'); i == 0 || r.d.pkg.Has(opc.Resolve(r.name, address[:i])) {
			return "" // a place of this document that it does not have
		}
	}
	return address
}

// element notes an element of the page that names an address or has a
// name: href is its address, hrefCut is set when the address it names
// was longer than MaxHref, and in is the Canvas it is in. box is where
// it is, as [x0 y0 x1 y1] in the space that m takes to the page, with y
// downwards. What the bounds on the links of a page leave out is counted
// in r.info.
func (r *reader) element(name, href []byte, hrefCut bool, in *canvas, m matrix, box [4]float64) {
	link := ""
	if len(href) > 0 {
		link = r.href(href)
	}
	// An address too long to keep: the element's own, or the Canvas's
	// that it would take.
	cut := hrefCut || link == "" && in.hrefCut
	if link == "" {
		link = in.href
	}
	named := len(name) > 0 && r.d.Target(r.d.Pages[r.page].Doc, name, r.page)
	if link == "" && !named && !cut {
		return
	}
	// The box on the page, whatever the transformation turns it into.
	var out [4]float64
	for k, c := range [4][2]float64{{box[0], box[1]}, {box[2], box[1]}, {box[2], box[3]}, {box[0], box[3]}} {
		x, y := c[0]*m[0]+c[1]*m[2]+m[4], c[0]*m[1]+c[1]*m[3]+m[5]
		if x != x || y != y {
			return
		}
		if k == 0 {
			out = [4]float64{x, y, x, y}
		}
		out[0], out[1], out[2], out[3] = min(out[0], x), min(out[1], y), max(out[2], x), max(out[3], y)
	}
	if cut {
		r.info.HrefsCut++
	}
	switch {
	case link == "":
	case len(r.info.Links) < MaxLinks:
		r.info.Links = append(r.info.Links, Link{Box: out, Href: link})
	default:
		r.info.LinksCut++
	}
	switch {
	case !named:
	case len(r.info.Anchors) < MaxAnchors:
		r.info.Anchors = append(r.info.Anchors, Anchor{Name: string(name), X: out[0], Y: out[3]})
	default:
		r.info.AnchorsCut++
	}
}

// readGlyphs takes the attributes of a Glyphs element. They are copied:
// what the scanner hands out lasts until its next token, and the element
// is shown when it ends, after the elements in it.
func (w *Worker) readGlyphs(s *xmlscan.Scanner) *glyphs {
	g := &w.g
	*g = glyphs{uni: g.uni[:0], indices: g.indices[:0], fontURI: g.fontURI[:0], key: g.key[:0], name: g.name[:0], href: g.href[:0], opacity: 1}
	for i := 0; i < s.NumAttr(); i++ {
		space, local, v := s.AttrAt(i)
		if space != xmlscan.NoSpace {
			continue
		}
		switch string(local) {
		case "UnicodeString":
			// A string that begins with a brace is written with an
			// empty pair of them before it.
			if len(v) >= 2 && v[0] == '{' && v[1] == '}' {
				v = v[2:]
			}
			// The scanner hands out valid UTF-8, which the text needs: it
			// is taken apart by its characters.
			g.uni = append(g.uni, v...)
		case "Indices":
			g.indices = append(g.indices, v...)
		case "Name":
			if (w.links || w.marks != nil) && len(v) <= MaxName {
				g.name = append(g.name, v...)
			}
		case "FixedPage.NavigateUri":
			if w.links && len(v) <= MaxHref {
				g.href = append(g.href, v...)
			} else if w.links {
				g.hrefCut = true
			}
		case "FontUri":
			g.fontURI = append(g.fontURI, v...)
		case "OriginX":
			g.x = number(v)
		case "OriginY":
			g.y = number(v)
		case "FontRenderingEmSize":
			if n, ok := parseNumber(v); ok && n >= 0 {
				g.size, g.sized = n, true
			}
		case "BidiLevel":
			g.bidi = int(number(v))
		case "IsSideways":
			g.sideways = string(v) == "true"
		case "StyleSimulations":
			switch string(v) {
			case "BoldSimulation":
				g.bold = true
			case "ItalicSimulation":
				g.italic = true
			case "BoldItalicSimulation":
				g.bold, g.italic = true, true
			}
		case "RenderTransform":
			if key, ok := staticResource(v); ok {
				n := len(g.key)
				g.key = append(g.key, key...)
				g.transformKey = g.key[n:len(g.key):len(g.key)]
			} else if m, ok := parseMatrix(v); ok {
				g.m, g.transformed = m, true
			}
		case "Opacity":
			g.opacity = opacity(v)
		case "Fill":
			if key, ok := staticResource(v); ok {
				n := len(g.key)
				g.key = append(g.key, key...)
				g.fillKey = g.key[n:len(g.key):len(g.key)]
			} else {
				g.fill = true
				g.clear = transparent(v)
			}
		}
	}
	return g
}

// show hands the Glyphs element read last to the page. It reports false
// when the font of the element could not be read.
func (r *reader) show() bool {
	fx, source, w := r.fx, r.name, r.w
	g := &w.g
	if len(g.uni) == 0 && len(g.indices) == 0 || len(w.stack) == 0 {
		return true
	}
	if !g.sized {
		// Text of no stated size is read at size 0, at its origin, as
		// text of size 0 is, and said.
		r.info.FontSizes++
	}
	top := &w.stack[len(w.stack)-1]
	m := top.m
	if g.transformed {
		m = g.m.mul(m)
	}
	// Text that a transformation places further than a page can be, or
	// nowhere, is read where it is; the layout bounds its boxes.
	far := false
	for _, v := range m {
		if v != v || v > maxCoord || v < -maxCoord {
			far = true
		}
	}
	if far {
		r.info.Far++
	}
	// The font of the element before this one is most often its font.
	var face *font.Face
	if w.faceKnown && w.faceSource == source && bytes.Equal(w.faceURI, g.fontURI) {
		face = w.face
	} else {
		face = r.face(source, g.fontURI)
		w.face, w.faceSource, w.faceKnown = face, source, true
		w.faceURI = append(w.faceURI[:0], g.fontURI...)
	}
	var f *font.Font
	space := 0.25
	if face != nil {
		f = face.Font(g.bold, g.italic)
		space = f.SpaceWidth
	} else {
		f = r.unknownFont(g.fontURI)
	}
	// What the file declares of how the text is drawn: an element with
	// no fill has no visible effect, and neither has one whose fill or
	// opacity is fully transparent. Nothing else is looked at.
	mode, alpha := uint8(0), float32(top.opacity*g.opacity)
	if !g.fill {
		mode = 3
	}
	if g.clear {
		alpha = 0
	}
	fx.Font(f, g.size, m, mode, alpha)
	if w.marks != nil {
		id := top.id
		if len(g.name) > 0 {
			if i, ok := w.marks.Names[string(g.name)]; ok {
				id = i
			}
		}
		fx.Mark(id)
	}
	w.clusters(face)
	if w.links && !far && (len(g.href) > 0 || len(g.name) > 0 || g.hrefCut || top.href != "" || top.hrefCut) {
		// Where the element is: as far as its glyphs advance, and as high
		// as a line of its size.
		total := 0.0
		for i := range w.items {
			total += w.items[i].adv
		}
		x0, x1 := g.x, g.x+total
		if g.bidi&1 == 1 {
			x0, x1 = g.x-total, g.x
		}
		r.element(g.name, g.href, g.hrefCut, top, m, [4]float64{x0, g.y - 0.8*g.size, x1, g.y + 0.2*g.size})
	}

	size := g.size
	gap := min(max(0.5*space*size, 0.08*size), 0.30*size)
	back := 0.30 * size
	if g.bidi&1 == 1 {
		w.showLeftward(fx)
		return face != nil
	}
	str := w.str[:0]
	pen, from, ink, spaceRun := 0.0, 0.0, 0.0, 0.0
	// Where the spaces that end the string so far begin: in its text,
	// on the line, and among its spaces.
	spaceAt, spacePen, spaceMarks := 0, 0.0, 0
	glyphCount, unmapped := 0, 0
	w.spaces = w.spaces[:0]
	flush := func() {
		fx.Show(str, glyphCount, unmapped, g.x+from, g.y, ink-from, w.spaces)
		str, glyphCount, unmapped, from = str[:0], 0, 0, pen
		w.spaces = w.spaces[:0]
	}
	for i := range w.items {
		it := &w.items[i]
		if it.space {
			if spaceRun == 0 {
				spaceAt, spacePen, spaceMarks = len(str), pen, len(w.spaces)
			}
			w.spaces = append(w.spaces, extract.Space{Off: int32(len(str)), Before: pen - from, After: pen + it.adv - from})
		}
		str = append(str, w.text[it.lo:it.hi]...)
		glyphCount += int(it.glyphs)
		unmapped += int(it.unmapped)
		pen += it.adv
		ink = pen
		if it.space {
			// Spaces set wider than the font size are the way to the
			// next entry of a row, as a move between two strings of a PDF
			// is: the string ends before them, and what follows is a
			// string of its own, that far away.
			spaceRun += it.adv
			if spaceRun > size && (i+1 == len(w.items) || !w.items[i+1].space) {
				str, w.spaces, ink = str[:spaceAt], w.spaces[:spaceMarks], spacePen
				flush()
			}
			continue
		}
		spaceRun = 0
		// A glyph that advances further than it is wide leaves a gap, as
		// a move between two strings of a PDF does; one that advances far
		// less steps back. What follows either is a string of its own.
		if d := it.adv - it.nat; d > gap || d < -back {
			ink = pen - it.adv + it.nat
			flush()
		}
	}
	if len(str) > 0 {
		flush()
	}
	w.str = str
	return face != nil
}

// showLeftward shows the element read last when it is written from
// right to left: its glyphs advance leftwards from its origin, and its
// text is in the order of reading.
func (w *Worker) showLeftward(fx *extract.Fixed) {
	g := &w.g
	str := w.str[:0]
	glyphCount, unmapped := 0, 0
	w.spaces, w.clus = w.spaces[:0], w.clus[:0]
	pen := 0.0
	for i := range w.items {
		it := &w.items[i]
		off := int32(len(str))
		if it.space {
			w.spaces = append(w.spaces, extract.Space{Off: off, Before: pen, After: pen + it.adv})
		}
		t := w.text[it.lo:it.hi]
		if utf8.RuneCount(t) > 1 {
			w.clus = append(w.clus, extract.Cluster{Off: off, Len: int32(len(t))})
		}
		str = append(str, t...)
		glyphCount += int(it.glyphs)
		unmapped += int(it.unmapped)
		pen += it.adv
	}
	fx.ShowBack(str, glyphCount, unmapped, g.x, g.y, pen, w.spaces, w.clus)
	w.str = str
}

// clusters reads the text and the indices of the element read last into
// its clusters, in the order they are written.
func (w *Worker) clusters(face *font.Face) {
	g := &w.g
	uni, ind, size := g.uni, g.indices, g.size
	w.items, w.text = w.items[:0], w.text[:0]
	pos, ip := 0, 0
	for pos < len(uni) || ip < len(ind) {
		e := parseEntry(ind, &ip)
		it := item{lo: int32(len(w.text))}
		// The characters of the cluster, counted in units of UTF-16 as
		// the indices count them.
		first, lo := rune(-1), pos
		if e.units == 1 && pos < len(uni) && uni[pos] < 0x80 {
			// Most text is this: one character of ASCII.
			first = rune(uni[pos])
			pos++
			w.text = append(w.text, uni[lo])
		} else {
			for units := 0; units < e.units && pos < len(uni); {
				r, n := utf8.DecodeRune(uni[pos:])
				if first < 0 {
					first = r
				}
				pos += n
				units++
				if r >= 0x10000 {
					units++
				}
			}
			w.text = append(w.text, uni[lo:pos]...)
		}
		// Its glyphs: this entry, and those after it that it counts in.
		for k := 0; ; k++ {
			gid := e.glyph
			if gid < 0 && face != nil && first >= 0 && k == 0 {
				gid = face.Glyph(first)
			}
			nat := math.NaN()
			if face != nil && gid >= 0 {
				if g.sideways {
					nat = face.Height(gid) * size
				} else {
					nat = face.Advance(gid) * size
				}
			}
			adv := nat
			if e.advance == e.advance {
				adv = e.advance * size / 100
			}
			if adv != adv {
				adv = 0.5 * size // nothing says how wide the glyph is
			}
			if nat != nat {
				nat = adv
			}
			adv = min(max(adv, -maxCoord), maxCoord)
			it.adv += adv
			it.nat += nat
			it.glyphs++
			if lo == pos && len(uni) == 0 {
				// The element has no text of its own: the glyph is read
				// by the font's table of characters, turned round.
				var r rune
				if face != nil && gid > 0 {
					r = face.Rune(gid)
				}
				if r == 0 {
					r = utf8.RuneError
					it.unmapped++
				}
				w.text = utf8.AppendRune(w.text, r)
			}
			if k+1 >= e.glyphs || ip >= len(ind) {
				break
			}
			e2 := parseEntry(ind, &ip)
			e.glyph, e.advance = e2.glyph, e2.advance
		}
		// Ligatures and presentation forms are written as their letters,
		// as the text of a PDF font is. All begin with the same byte, and
		// none is one byte long.
		if t := w.text[it.lo:]; len(t) == 1 {
			it.space = t[0] == ' '
		} else {
			if bytes.IndexByte(t, 0xEF) >= 0 {
				w.text = charset.LettersIn(w.text, int(it.lo))
			}
			t = w.text[it.lo:]
			it.space = len(t) > 0 && len(bytes.TrimLeft(t, " ")) == 0
		}
		it.hi = int32(len(w.text))
		w.items = append(w.items, it)
	}
}

// entry is one entry of an Indices attribute.
type entry struct {
	units, glyphs int     // the cluster it begins: characters and glyphs
	glyph         int     // the glyph, -1 when it is not stated
	advance       float64 // in hundredths of the font size, NaN when not stated
}

// maxCluster bounds the characters and the glyphs of one cluster.
const maxCluster = 1 << 12

// parseEntry reads the entry of ind at *ip and moves *ip past it and the
// semicolon after it. An entry that is not there is one character with
// one glyph, neither stated.
func parseEntry(ind []byte, ip *int) entry {
	e := entry{units: 1, glyphs: 1, glyph: -1, advance: math.NaN()}
	i := *ip
	if i >= len(ind) {
		return e
	}
	digits := func() (int, bool) {
		v, any := 0, false
		for i < len(ind) && ind[i] >= '0' && ind[i] <= '9' {
			if v < 1<<24 {
				v = v*10 + int(ind[i]-'0')
			}
			i++
			any = true
		}
		return v, any
	}
	skipSpace := func() {
		for i < len(ind) && (ind[i] == ' ' || ind[i] == '\t' || ind[i] == '\n' || ind[i] == '\r') {
			i++
		}
	}
	skipSpace()
	if i < len(ind) && ind[i] == '(' {
		i++
		if v, ok := digits(); ok {
			e.units = min(v, maxCluster)
		}
		if i < len(ind) && ind[i] == ':' {
			i++
			if v, ok := digits(); ok {
				e.glyphs = min(max(v, 1), maxCluster)
			}
		}
		if i < len(ind) && ind[i] == ')' {
			i++
		}
	}
	if v, ok := digits(); ok {
		e.glyph = min(v, 0xFFFF)
	}
	skipSpace()
	if i < len(ind) && ind[i] == ',' {
		i++
		j := i
		for j < len(ind) && ind[j] != ',' && ind[j] != ';' {
			j++
		}
		if v, ok := parseNumber(ind[i:j]); ok {
			e.advance = v
		}
		i = j
	}
	// The offsets of the glyph, and anything that is not an entry.
	for i < len(ind) && ind[i] != ';' {
		i++
	}
	if i < len(ind) {
		i++
	}
	*ip = i
	return e
}

// attrNumber returns the number an attribute of the current element
// states, NaN for none.
func attrNumber(s *xmlscan.Scanner, name string) float64 {
	v, ok := s.Attr(xmlscan.NoSpace, name)
	if !ok {
		return math.NaN()
	}
	n, ok := parseNumber(v)
	if !ok {
		return math.NaN()
	}
	return n
}

// attrOpacity returns the Opacity of the current element, 1 for none.
func attrOpacity(s *xmlscan.Scanner) float64 {
	v, ok := s.Attr(xmlscan.NoSpace, "Opacity")
	if !ok {
		return 1
	}
	return opacity(v)
}

func opacity(v []byte) float64 {
	n, ok := parseNumber(v)
	if !ok {
		return 1
	}
	return min(max(n, 0), 1)
}

// number returns the number b states, 0 for none.
func number(b []byte) float64 {
	n, _ := parseNumber(b)
	return n
}

// parseNumber reads a number as XPS writes them: a sign, digits, a
// fraction, an exponent. White space around it is passed over. The
// number is bounded (maxCoord).
func parseNumber(b []byte) (float64, bool) {
	// Most numbers are a few digits, with a fraction or without.
	if n := len(b); n > 0 && n <= 15 {
		whole, frac, scale, i := 0.0, 0.0, 1.0, 0
		for ; i < n && b[i] >= '0' && b[i] <= '9'; i++ {
			whole = whole*10 + float64(b[i]-'0')
		}
		if i < n && b[i] == '.' {
			for i++; i < n && b[i] >= '0' && b[i] <= '9'; i++ {
				frac = frac*10 + float64(b[i]-'0')
				scale *= 10
			}
			if i == n && n > 1 {
				// The digits are an integer that a float64 holds, and the
				// scale a power of ten that it holds: the quotient is the
				// number nearest to what is written.
				return min((whole*scale+frac)/scale, maxCoord), true
			}
		} else if i == n {
			return min(whole, maxCoord), true
		}
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || len(b) > 64 {
		return 0, false
	}
	i, neg := 0, false
	if b[0] == '+' || b[0] == '-' {
		neg = b[0] == '-'
		i++
	}
	mant, exp, any := 0.0, 0, false
	for ; i < len(b) && b[i] >= '0' && b[i] <= '9'; i++ {
		mant = mant*10 + float64(b[i]-'0')
		any = true
	}
	if i < len(b) && b[i] == '.' {
		for i++; i < len(b) && b[i] >= '0' && b[i] <= '9'; i++ {
			mant = mant*10 + float64(b[i]-'0')
			exp--
			any = true
		}
	}
	if !any {
		return 0, false
	}
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		eneg := false
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			eneg = b[i] == '-'
			i++
		}
		e, anyE := 0, false
		for ; i < len(b) && b[i] >= '0' && b[i] <= '9'; i++ {
			if e < 10000 {
				e = e*10 + int(b[i]-'0')
			}
			anyE = true
		}
		if !anyE {
			return 0, false
		}
		if eneg {
			e = -e
		}
		exp += e
	}
	if i != len(b) {
		return 0, false
	}
	// Divided, not multiplied by a negative power: 48.913 is then the
	// number nearest to it, as it is for any reader of decimals.
	v := mant
	if exp < 0 {
		v = mant / math.Pow(10, float64(-exp))
	} else if exp > 0 {
		v = mant * math.Pow(10, float64(exp))
	}
	if v != v {
		return 0, false
	}
	v = min(v, maxCoord)
	if neg {
		v = -v
	}
	return v, true
}

// parseMatrix reads the six numbers of a transformation, separated by
// commas or white space.
func parseMatrix(v []byte) (matrix, bool) {
	var m matrix
	n := 0
	for len(v) > 0 {
		j := 0
		for j < len(v) && v[j] != ',' && v[j] != ' ' && v[j] != '\t' && v[j] != '\n' && v[j] != '\r' {
			j++
		}
		if j > 0 {
			if n >= 6 {
				return m, false
			}
			f, ok := parseNumber(v[:j])
			if !ok {
				return m, false
			}
			m[n] = f
			n++
		}
		if j < len(v) {
			j++
		}
		v = v[j:]
	}
	return m, n == 6
}

// transparent reports whether a Fill written as an attribute is a colour
// that is fully transparent: "#00rrggbb", "sc#a,r,g,b" with an alpha
// of 0, or "ContextColor profile a,c1,c2,..." (a colour in a colour
// profile) with an alpha of 0. Any other fill is one that draws, as far
// as the file declares.
func transparent(v []byte) bool {
	v = bytes.TrimSpace(v)
	if len(v) == 9 && v[0] == '#' {
		return v[1] == '0' && v[2] == '0'
	}
	if rest, ok := bytes.CutPrefix(v, []byte("ContextColor")); ok && len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
		// The profile, then the alpha and the channels.
		f := bytes.Fields(rest)
		if len(f) < 2 {
			return false
		}
		values := bytes.Join(f[1:], nil)
		alpha, _, _ := bytes.Cut(values, []byte{','})
		a, ok := parseNumber(alpha)
		return ok && a == 0
	}
	if len(v) > 3 && string(v[:3]) == "sc#" {
		parts := bytes.Split(v[3:], []byte{','})
		if len(parts) == 4 {
			a, ok := parseNumber(parts[0])
			return ok && a == 0
		}
	}
	return false
}

// flat reads the element whose start tag is current, nested past
// maxCanvasDepth or maxAltDepth, to its end without recursion: the text
// of each Glyphs element in it, at any depth, is read as any is, placed
// as the Canvas around the bound places what it holds. What is in it is
// not read as such: the transforms, clips, opacity, names and links of
// its canvases and brushes are not applied, its paths draw nothing and
// its resources are not read; of its alternate content the choices are
// passed over and the fallbacks read.
func (r *reader) flat() {
	s := r.s
	r.deep++
	d := s.Depth()
	for !r.fx.Full() {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < d {
			return
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(spFixed, "Glyphs"):
			r.glyphs()
		case s.Is(spCompat, "AlternateContent"), s.Is(spCompat, "Fallback"):
		case s.Space() == spCompat:
			skip(s)
		case s.Space() != spFixed:
			skip(s)
		default:
			// A property element that holds no text: a resource
			// dictionary, a transform, a clip, an opacity mask, a
			// path's geometry. Every other is read through: a brush's
			// visual holds Glyphs.
			if i := bytes.IndexByte(s.Local(), '.'); i >= 0 {
				switch string(s.Local()[i+1:]) {
				case "Resources", "RenderTransform", "Clip", "OpacityMask", "Data", "Transform":
					skip(s)
				}
			}
		}
	}
	// The page takes no more: what is left of the element is passed over.
	for s.Depth() >= d {
		if r.next() == xmlscan.EOF {
			return
		}
	}
}
