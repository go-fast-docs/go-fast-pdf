// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package extract interprets a page's content streams and produces its
// text and image list.
//
// The text comes out as runs: stretches set in one font and size, drawn
// the same way, on one line. Each run carries where it is on the page and
// what the file declares of how it is drawn (render mode, clipping,
// opacity, optional content). Result.Text joins the runs in the order the page draws them,
// with a space or a line break where their positions call for one.
// Arranging runs into reading order and blocks is the job of the layout
// step that follows this package.
package extract

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/content"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/font"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Image is one image drawn on a page.
type Image struct {
	// Inline is true for an image whose data is in the content stream.
	Inline bool
	// Name is the resource name of an image XObject, with its slash.
	Name string
	// Obj is the object number of an image XObject, 0 for an inline
	// image or a direct object.
	Obj int64
	// Rect is [x, y, width, height] in the page's coordinate space.
	Rect [4]float64
	// Quad is the image's four corners on the page.
	Quad Quad
	// Axes says which way up the image is drawn: where its rows run to,
	// from their first pixel to their last, and then where its columns
	// run to, from its top row down, as two vectors (x, y) in the page's
	// coordinate space. An image of a pattern's cell has those of the
	// cell in the area at Rect.
	Axes [4]float64
	// Width and Height are the image's size in pixels.
	Width, Height float64
	// ColorSpace is the name of the color space, with its slash, when it
	// is a name.
	ColorSpace string
	// MCID is the marked-content identifier the image is drawn under, as
	// for a run; -1 for none.
	MCID int32
	// OptionalOff is set when the image belongs to optional content that
	// is switched off, as Run.OptionalOff is for a run: it is drawn in a
	// marked sequence, a form or the appearance of an annotation that is
	// off, or is an image XObject whose own /OC is. NoPaint is set when
	// the opacity it is painted with is 0 (Unpainted), which for an
	// image is the fill's (/ca), as for the fill of a run. An image of a
	// pattern's cell, listed once for all the areas the pattern fills,
	// has each only when it holds for every one of them.
	OptionalOff, NoPaint bool
	// After is how much of Content.Text was drawn before the image: a run
	// that ends there or before it is under it. SeeThrough is set when
	// what is under the image can show through it: a stencil mask, an
	// image with a mask, one painted with an opacity below 1, a blend
	// mode or a soft mask, and one of a pattern's cell, which may leave
	// gaps.
	After      int32
	SeeThrough bool
	// Fill is the colour that fills where the image is drawn, as red,
	// green and blue, which a stencil mask is painted with, unless
	// FillUnknown is set: for a pattern, and for a colour space whose
	// colours are not read (colour.go).
	Fill        [3]uint8
	FillUnknown bool
	// Paints is how many paths and shadings were painted before the
	// image, whatever they look like: two images with the same number
	// have none between them.
	Paints int32
	// Clip is the box, on the page, that the clip in force where the image
	// is drawn lets show (W, W*, the /BBox of a form), when Clipped is
	// set. ClipShape is set when not all of that box may show: the clip is
	// no rectangle along the axes of the page, or is text. An image of a
	// pattern's cell has the clip of what the pattern fills.
	Clip               [4]float64
	Clipped, ClipShape bool
	// Tiled is set for an image of a pattern's cell, which is shown many
	// times: the clip in force is of the area the pattern fills, and not of
	// the cell, so the image is not said to be cropped.
	Tiled bool
	// innerOff and innerNoPaint are set when the image of a pattern's
	// cell is off or not painted by what the cell itself says, whatever
	// holds where the pattern fills (fillPattern).
	innerOff, innerNoPaint bool
	// inner are the Axes of the image of a pattern's cell in the space of
	// the pattern, which the area it fills places on the page.
	inner [4]float64
	// Alt is the description the file gives of the image where it is
	// drawn, for a page that is not a content stream (fixed.go); a PDF
	// gives one in its structure tree, by MCID. AltName is the name the
	// file's format gives the description: of the attribute it was read
	// from.
	Alt     string
	AltName string
	// Dict is the dictionary of an inline image, its entries written out
	// (inline.go), and Data its data as the content stream has it, when
	// Options.InlineData is set.
	Dict syntax.Value
	Data []byte
}

// Content is what a page's content streams draw, as the interpreter
// holds it. It is valid only inside Options.Use.
type Content struct {
	// Runs are the page's text runs in the order they are drawn, and
	// Text holds their text: run r's is Text[r.Off : r.Off+r.Len].
	Runs []Run
	Text []byte
	// Gaps are the spaces in Text that are not in the file, by position.
	Gaps []Gap
	// Images are the images drawn, in order.
	Images []Image
	// Breaks are the places of the spaces in Text, in the order of the
	// text, when Options.Words is set: where each begins and ends on the
	// page. A space that has none is one of text that replaces glyphs.
	Breaks []Break
	// Rules are the thin lines and bars painted along the page's axes,
	// when Options.Rules is set (rules.go).
	Rules []Rule
	// Fills are the boxes along the page's axes that are painted with a
	// fill and are too thick to be rules, when Options.Rules is set: the
	// grounds of the cells of a table drawn with shades, among others.
	Fills []Rule
	// Joins are the places where a run goes on with a string that stands
	// apart from the one before it, by a space or more, in the order of
	// the text, when Options.Rules is set.
	Joins []Join
	// Clusters are the stretches of Text that one glyph of text written
	// from right to left stands for, where that is more than one
	// character (a ligature of lam and alef), in the order of the text.
	// Put in the order of reading, such a stretch moves whole.
	Clusters []Cluster
	// Drawn is what is painted with paths and shadings under the
	// identifiers that Options.Drawn asks for, in the order of drawing;
	// one that is left and taken up again is there again.
	Drawn []Drawn
	// Inked is set when no run is without ink (Run.NoInk), so that none has
	// to be looked at for it.
	Inked bool
}

// MaxPageDecoded is the most that the content of one page may decode to,
// unless the limit on decoded bytes is lower (Options.MaxDecodedBytes).
const MaxPageDecoded = 512 << 20

// Options says what to extract besides text.
type Options struct {
	// Images returns the images on the page in Result.Images.
	Images bool
	// InlineDicts reads the dictionary of each inline image into
	// Image.Dict, and InlineData keeps its data in Image.Data.
	InlineDicts, InlineData bool
	// Runs returns the page's runs in Result.Runs.
	Runs bool
	// Words records where the spaces of the text are on the page, in
	// Content.Breaks, so that a reader can place every word.
	Words bool
	// Rules records the rules the page paints, in Content.Rules: the
	// borders of tables (rules.go).
	Rules bool
	// Drawn, when set, says of a marked-content identifier whether what is
	// painted under it with paths is recorded, in Content.Drawn: that of a
	// figure the structure tree describes.
	Drawn func(mcid int32) bool
	// Stop, when set, is looked at as the content is read. Once it holds
	// true the page is abandoned and its result has ErrStopped.
	Stop *atomic.Bool
	// Use, when set, is called with the page's content once it is read,
	// before the buffers that hold it are reused. Result.Text is then
	// not made.
	Use func(*Content)
	// Worker, if set, keeps the state of the reading for the next page of
	// the same goroutine (Worker).
	Worker *Worker

	// Annot, if set, is given each annotation of the page that is looked
	// at (MaxAnnotations), in the order of the page's list, once its
	// appearance is drawn: i its place, obj its object number (0 for an
	// annotation written in the list), a the annotation as resolved, and
	// shown whether its appearance showed text (Result.Shown). A page can
	// have tens of thousands of annotations, each parsed to kilobytes:
	// what else is taken from one is taken here rather than by reading
	// them all again.
	Annot func(i int, obj int64, a syntax.Value, shown bool)

	// MaxFormDepth bounds the nesting of Form XObjects; 0 means 16.
	MaxFormDepth int
	// MaxDecodedBytes bounds the content decoded for one page and what
	// the fonts it uses decoded to; 0 means MaxPageDecoded, and a negative
	// number that none is. Once it is reached, nothing more of the page
	// is read.
	MaxDecodedBytes int64
	// Ticket, if set, is the page's share of the Pool of the pages read
	// side by side: what the page decodes is taken from it, and given
	// back when the page is done.
	Ticket *Ticket
	// MaxTextBytes, when it is more than 0, bounds the text the page
	// collects before it is laid out, with gofastcore.BlockCost for each
	// piece of it (Run), as the limit on text counts a block: the limit
	// on the text of a document (gofastcore.Limits.MaxTextBytes) bounds
	// what any page of it holds before it is cut to what is left.
	MaxTextBytes int64
	// TextTicket, if set, is the page's share of a Pool of text: the
	// text the page collects, counted as for MaxTextBytes, is taken from
	// it as it grows, so that the pages read side by side hold no more
	// than the pool together. It is given back by whoever holds the page
	// once its text is counted (Ticket.Done), not when the page is done.
	TextTicket *Ticket
	// TextEnd, if set, holds the number of the first page that the
	// limit on text is known to end the document at, 0 while there is
	// none: a page that MaxTextBytes cuts (Result.TextCut) ends it there,
	// whatever is read before it. No text of a page after it is wanted.
	// Such a page collects none from then on, says nothing of it, and
	// gives none of what it collected before; one that waits for its
	// TextTicket stops waiting. A page that MaxTextBytes cuts sets it
	// (EndText).
	TextEnd *atomic.Int64
}

// EndText says that the limit on text ends the document at page number
// page, unless it ends it before (Options.TextEnd).
func EndText(end *atomic.Int64, page int) {
	if end == nil {
		return
	}
	for {
		n := end.Load()
		if n > 0 && n <= int64(page) || end.CompareAndSwap(n, int64(page)) {
			return
		}
	}
}

// textEnded reports whether no text of the page is wanted: the limit on
// text ends the document at an earlier page (Options.TextEnd).
func (in *interp) textEnded() bool {
	if e := in.opts.TextEnd; e != nil {
		n := e.Load()
		return n > 0 && n < int64(in.pageNumber)
	}
	return false
}

// Result is what one page yields.
type Result struct {
	Text string
	// Runs is nil unless Options.Runs is set. RunText holds their text:
	// run r's is RunText[r.Off : r.Off+r.Len].
	Runs    []Run
	RunText []byte
	// Images is nil unless Options.Images is set.
	Images []Image
	// Warnings are the problems met on this page.
	Warnings []gofastcore.Warning
	// Shown says of each annotation of the page, in the order of the
	// page's list and up to MaxAnnotations, whether its appearance
	// showed text. It is nil for a page without annotations.
	Shown []bool
	// Decoded is the number of bytes of content decoded for the page, of
	// a stream of several filters by each (file.File.DecodeCounted).
	Decoded int64
	// TextCut is set when the text of the page reached
	// Options.MaxTextBytes, and the rest of it was not read.
	TextCut bool
	// DecodeCut is set when a limit on decoded bytes left some of the
	// page's content unread: a content stream cut, or not read, or a
	// font not loaded (Options.MaxDecodedBytes, or the limit on one
	// stream). What was read before it is kept, and limit.exceeded says
	// what was not; whether the page has text or images is then not
	// known.
	DecodeCut bool
	// Fonts are the fonts the page uses whose streams decoded to
	// anything, each once, with what they decoded to: a document counts
	// each font once, with the first of its pages that uses it, and so
	// the same whichever page read it first.
	Fonts []FontUse
	// External are the streams through which the page draws from
	// outside the file, each once: a content stream or an XObject whose
	// data is in another file, or a reference XObject.
	External []ExternalStream
	// Associated are the files that the XObjects the page draws name as
	// associated with them (/AF, ISO 32000-2, 14.13): the file
	// specifications, each XObject's once. AssociatedCut counts those
	// past MaxAssociated, which are not given.
	Associated    []syntax.Value
	AssociatedCut int
	// Err is set when the page could not be read at all.
	Err error
}

// Limits on what one page may produce. A content stream can show the
// same string millions of times.
const (
	maxStateDepth   = 4096
	maxMarkedDepth  = 4096
	maxFormsPerPage = 10000
)

// Variables so that a test can reach them with a small page.
var (
	maxRunsPerPage = 1 << 19
	maxTextPerPage = 16 << 20
)

// resources is one resource dictionary with the parts of it that have
// been looked up.
type resources struct {
	dict                                     syntax.Value
	fonts, xobjs, gstates, spaces, props     syntax.Value
	hasFonts, hasXObjs, hasGS, hasCS, hasPrs bool
	fontCache                                map[string]*font.Font
	// index is where each name of a large dictionary is, by the kind of
	// resource. It is made the first time such a dictionary is searched.
	index [resKinds]map[string]int
}

// The kinds of resource that are looked up by name.
const (
	resFont = iota
	resXObject
	resGState
	resSpace
	resProps
	resKinds
)

// indexedFrom is the number of entries from which a dictionary of
// resources is indexed. A shorter one is searched from its start, which
// is faster than making the index.
const indexedFrom = 24

func (r *resources) reset(dict syntax.Value) {
	*r = resources{dict: dict, fontCache: r.fontCache}
	if r.fontCache == nil {
		r.fontCache = map[string]*font.Font{}
	}
	clear(r.fontCache)
}

// marked is one open marked-content sequence.
type marked struct {
	// off is set when the sequence belongs to optional content that is
	// switched off.
	off bool
	// actual is set when the sequence has /ActualText: what it draws is
	// replaced by that text, at the first glyph drawn.
	actual  bool
	emitted bool
	// The text is in interp.actual[lo:hi].
	lo, hi int32
	// mcid is the marked-content identifier of a sequence of the page's
	// own content, -1 for none.
	mcid int32
	// pagination is set for an artifact of pagination (Run.Pagination).
	pagination bool
}

// ExternalStream is a stream through which a page draws from outside the
// file: its object number (0 for one that is no object of its own), and
// whether it is a reference XObject, a page of another document, rather
// than data kept in another file.
type ExternalStream struct {
	Obj int64
	Ref bool
}

// interp holds the state of one page's interpretation. Its buffers are
// reused from page to page through a pool.
type interp struct {
	// What fills with a tiling pattern (pattern.go): the box of the path
	// being built while a pattern is the colour of a fill, the box an
	// image of a cell being read is placed at, and where the images of
	// each cell read are in images, by the pattern's object number.
	pathBox     [4]float64
	pathHave    bool
	patternFill *matrix
	// base is the matrix at the start of the content stream being read,
	// which the matrix of a pattern it uses goes on from (ISO 32000-1,
	// 8.7.3.1), whatever cm did since.
	base matrix
	// patternOffDepth and patternNoPaint are what holds where the
	// pattern whose cell is being read fills: offDepth there, and
	// whether the fill is painted with an opacity of 0.
	patternOffDepth int
	patternNoPaint  bool
	patternAt       map[uint32][2]int
	// patternImage is where each image object listed for a pattern is in
	// images: listed once on a page, whatever pattern tiles it.
	patternImage map[int64]int
	// noImage are the tiling patterns of noImageFile whose cell can draw
	// no image, kept from page to page of the file (pattern.go).
	noImage     map[uint32]bool
	noImageFile *file.File
	cellBuf     []byte    // the content of a cell or form looked through
	nums        []float64 // the numbers of the array of a TJ
	lastPattern lastPattern
	// imageOf is what the images drawn so far say of themselves, by the
	// number that the page's resources name them with: a dictionary can be
	// of any size, and an image be drawn any number of times.
	imageOf map[int64]imageDict
	// withAF are the XObjects whose associated files were noted.
	withAF map[uint32]bool
	// path is the path being built, and pathScan reads it again when it
	// clips (clip.go).
	path   clipPath
	unseen bool // a run may have no ink: not Content.Inked
	// held are the clips held back (clip.go), heldUsed the most of them
	// that the page had at a time.
	held     []heldClip
	heldUsed int
	pathScan content.Scanner
	// patternsCut are the tiling patterns past maxPatternCells whose
	// cells were not read, each counted once.
	patternsCut map[uint32]bool

	f    *file.File
	opts Options
	res  *Result
	// own is the Result of a page read by Page, which res points to: held
	// here, the Result of each page takes no allocation of its own.
	own Result
	// external is the object numbers in Result.External, to give each
	// once however often it is drawn.
	external map[int64]bool
	// qOver and mcOver count the q and the marked-content sequences
	// opened past their bounds and not kept: the Q or EMC that closes
	// one of them closes nothing that is kept. A form has counts of its
	// own.
	qOver, mcOver int
	// cuts counts what the bounds of the page left out (cuts.go), and
	// cutFonts the fonts whose cuts are counted.
	cuts     file.Cuts
	cutFonts map[*font.Font]bool
	// fontUsed says of each font the page uses whether it is in
	// res.Fonts (fontLoaded) and whether its program is (fontProgram);
	// fontBytes is what those fonts decoded to. spent is set when a font
	// is not loaded because the page has used Options.MaxDecodedBytes: no
	// text after it is read.
	fontUsed  map[fontKey]uint8
	fontBytes int64
	spent     bool
	// textHeld is what the page has taken of Options.TextTicket.
	textHeld int64
	// pageNumber is the number of the page, for Options.TextEnd; 0 for
	// a page of no PDF.
	pageNumber int
	// lastFontNum and lastFont are the font object last loaded (loadFont).
	lastFontNum int64
	lastFont    *font.Font
	// programOf is the font whose program the page was last seen to use
	// (programUsed): the same font, string after string, is looked up in
	// fontUsed once.
	programOf *font.Font

	scans    []*content.Scanner // one per nesting level of forms
	pageBufs [][]byte           // the page's content streams, decoded
	formBufs [][]byte           // decoded form content, one per level
	rs       []resources        // one per level
	level    int
	// What the content of each level may not undo: the depth of the
	// state stack and of the marked content when it began.
	stackFloor, mcFloor []int

	gs    gstate
	stack []gstate
	// geom is derived from the state; geomValid is cleared by whatever
	// changes what it is derived from.
	geom      geometry
	geomValid bool
	// Text object state: not part of the graphics state.
	tm, tlm matrix

	mc   []marked
	mcid int32 // that of the innermost sequence that has one, -1 for none
	// pagination counts the open artifacts of pagination (Run.Pagination).
	pagination int32
	drawn      []Drawn
	outline    outline
	offDepth   int    // marked sequences and forms that are switched off
	actual     []byte // the /ActualText of the open sequences
	inActual   int    // open sequences with /ActualText

	// rtlLine is set once letters written from right to left are shown
	// on the line being drawn (text.go).
	rtlLine bool
	joints  []joint
	text    []byte // the text of all runs
	runs    []Run
	gaps    []Gap
	joins   []Join
	// pending are the places in text of dots of known fonts that no
	// letter has taken yet (marks.go).
	pending  []int32
	clusters []Cluster
	images   []Image
	// Where the spaces are, when words are asked for: marks are those of
	// the string being shown, by their place in its text.
	breaks []Break
	marks  []mark
	// stopped is set once Options.Stop was found set.
	stopped bool
	prev    lineEnd
	full    bool // a limit was reached: no more text is taken
	// sealed is set when the run made last takes no further string: one
	// given whole, in the order it is read (Fixed.ShowBack).
	sealed bool
	str    []byte
	name   []byte
	silent []byte

	unmapped    int
	assumed     int
	byOutline   int
	fontMissing bool

	formActive []uint32
	formCalls  int

	// Text shown in a clipping render mode. clips counts the text
	// objects that have such text, textClip is the number of the one
	// being drawn (0 if it has none yet), and clipPainted says of each
	// whether anything was painted while its text clipped.
	clips       int32
	textClip    int32
	clipPainted []bool
	// paints counts the paths and shadings painted so far (Image.Paints).
	paints int32

	// The path being built and the rules painted, with Options.Rules,
	// and the segments along an axis converted on the page.
	rp       rulePath
	rules    []Rule
	fills    []Rule
	ruleSegs int
	ruleOps  int
	// tabSpaces is set while the strings of an array are shown that takes
	// the word spacing back after some of its spaces (TJ).
	tabSpaces bool
	// filled is set while a string is shown whose character spacing fills a
	// line (show): the spacing after its last letter is part of it.
	filled bool
	// parted is set while the strings of an array are shown that has more
	// than one: letters are set apart by its numbers too.
	parted bool
	// followPaths is Options.Rules until a page is found to be a drawing.
	followPaths bool
}

var interps = sync.Pool{New: func() any { return new(interp) }}

// A Worker keeps, for one goroutine that reads the pages of a document,
// the state that one page leaves for the next to reuse: its buffers and
// lists, grown to the size of the pages. A sync.Pool lets go of all it
// holds at each collection, and the lists then grow again, which brings
// the next collection sooner; a Worker keeps them for as long as the
// document is read. Nothing of the document is kept from one page to the
// next (interp.trim). The zero Worker is ready; Release gives the state
// to the pool when the document is read. A Worker is not for two
// goroutines at once.
type Worker struct{ in *interp }

// Release gives the state the Worker holds to the pool.
func (w *Worker) Release() {
	if w.in != nil {
		w.in.forgetFile()
		interps.Put(w.in)
		w.in = nil
	}
}

// forgetFile lets go of what the interpreter keeps of a file from page to
// page, as it goes back to the pool.
func (in *interp) forgetFile() {
	clear(in.noImage)
	in.noImageFile, in.cellBuf = nil, nil
}

// Page extracts one page. It never panics: a failure inside the
// interpreter is returned in Result.Err, with whatever text was produced
// before it.
func Page(f *file.File, p *file.Page, opts Options) (res Result) {
	if p.Err != nil {
		return Result{Err: p.Err}
	}
	if opts.MaxFormDepth <= 0 {
		opts.MaxFormDepth = 16
	}
	if opts.MaxDecodedBytes == 0 {
		opts.MaxDecodedBytes = MaxPageDecoded
	}
	worker := opts.Worker
	var in *interp
	if worker != nil && worker.in != nil {
		in, worker.in = worker.in, nil
	} else {
		in = interps.Get().(*interp)
	}
	defer func() {
		if r := recover(); r != nil {
			// A last line of defence. Fuzzing treats reaching it as a
			// failure, so it does not hide defects.
			res = in.own // what was read
			res.Err = fmt.Errorf("%w: internal error on page %d: %v", gofastcore.ErrMalformed, p.Number, r)
			res.Text = string(bytes.ToValidUTF8(assemble(nil, in.runs, in.text), []byte("�")))
			return // a state that failed is not reused
		}
		// The options hold the caller's functions (Use, Annot, Stop),
		// which can hold all of the document.
		in.f, in.res, in.opts = nil, nil, Options{}
		in.trim()
		if worker != nil {
			worker.in = in // the file's next page: what it knows of the file stays
		} else {
			in.forgetFile()
			interps.Put(in)
		}
	}()
	defer opts.Ticket.Done()
	in.reset(f, p, opts, &in.own)
	in.run(p)
	in.appearances(p)
	in.finish()
	in.cutWarnings()
	// The interpreter is used again: it keeps nothing of the result.
	res, in.own = in.own, Result{}
	return res
}

// FontUse is a font that a page uses: Obj is the object number of its
// dictionary (0 for one that is no object of its own, which each page
// that uses it reads again), and Bytes what its streams decoded to when
// it was loaded (font.Font.Decoded), or, with Program, what its program
// decoded to when its text was first asked of it (font.Font.ProgramBytes).
type FontUse struct {
	Obj     int64
	Program bool
	Bytes   int64
}

// ErrStopped is the error of a page that was abandoned because
// Options.Stop was set.
var ErrStopped = errors.New("the page was abandoned")

// finish turns what the interpreter collected into the result.
func (in *interp) finish() {
	res := in.res
	if in.stopped {
		res.Err = ErrStopped
		return
	}
	if in.clips > 0 {
		for i := range in.runs {
			if r := &in.runs[i]; r.Clip != 0 && int(r.Clip) < len(in.clipPainted) && in.clipPainted[r.Clip] {
				r.ClipPainted = true
			}
		}
	}
	in.endLine()
	in.settleMarks()
	if in.textEnded() {
		// The limit on text ended the document while the page was read:
		// what it collected before is not wanted either.
		in.text, in.runs = in.text[:0], in.runs[:0]
		in.gaps, in.joins, in.breaks, in.clusters = in.gaps[:0], in.joins[:0], in.breaks[:0], in.clusters[:0]
	}
	if in.opts.Use != nil {
		if !utf8.Valid(in.text) {
			// Every text the fonts hand out is valid by construction;
			// this is the final check that no caller ever receives text
			// that is not UTF-8. Nothing may move: runs and gaps point
			// into the text by position.
			for i, c := range in.text {
				if c >= 0x80 {
					in.text[i] = '?'
				}
			}
			in.unmapped++
		}
		in.opts.Use(&Content{Runs: in.runs, Text: in.text, Gaps: in.gaps, Joins: in.joins, Images: in.images, Breaks: in.breaks, Rules: in.rules, Fills: in.fills, Clusters: in.clusters, Drawn: in.drawn, Inked: !in.unseen})
		if in.opts.Stop != nil && in.opts.Stop.Load() {
			// Use looks at Stop too: what it made may not be whole.
			res.Err = ErrStopped
			return
		}
	} else {
		out := assemble(in.str[:0], in.runs, in.text)
		in.str = out
		if !utf8.Valid(out) {
			out = bytes.ToValidUTF8(out, []byte("�"))
			in.unmapped++
		}
		res.Text = string(out)
	}
	if in.opts.Images {
		res.Images = append([]Image{}, in.images...)
	}
	if in.unmapped > 0 {
		in.warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			fmt.Sprintf("%d character codes on the page have no mapping to text and appear as U+FFFD", in.unmapped))
	}
	if in.assumed > 0 {
		in.warn(gofastcore.SeverityInfo, "pdf.glyph_text_assumed",
			fmt.Sprintf("%d characters on the page are set in fonts that do not say which characters their glyphs are; they were read as the characters their codes stand for", in.assumed))
	}
	if in.byOutline > 0 {
		in.warn(gofastcore.SeverityInfo, "pdf.glyph_text_by_outline",
			fmt.Sprintf("%d characters on the page are set in glyphs that the file gives no text; they were read by their outlines, which are those of glyphs of Noto Sans, Naskh or Kufi Arabic (Regular or Bold, versions 2.013, 2.021 and 2.110)", in.byOutline))
	}
	if in.fontMissing {
		in.warn(gofastcore.SeverityWarning, "pdf.font_missing",
			"text on the page is set in a font that its resources do not define; it was read with the standard encoding")
	}
	if in.opts.Runs {
		res.Runs = append([]Run{}, in.runs...)
		res.RunText = append([]byte{}, in.text...)
	}
}

// trim drops buffers that one unusually large page grew, so that the
// pool does not hold on to them.
func (in *interp) trim() {
	in.lastPattern = lastPattern{} // of the document's resources
	const keep = 4 << 20
	for _, bufs := range [][][]byte{in.pageBufs, in.formBufs} {
		for i := range bufs {
			if cap(bufs[i]) > keep {
				bufs[i] = nil
			}
		}
	}
	if cap(in.text) > keep {
		in.text = nil
	}
	if cap(in.nums) > keep/8 {
		in.nums = nil
	}
	if len(in.external) > 1024 {
		in.external = nil // a map keeps its room when cleared
	}
	if cap(in.str) > keep {
		in.str = nil
	}
	if cap(in.silent) > keep {
		in.silent = nil
	}
	if cap(in.actual) > keep {
		in.actual = nil
	}
	if cap(in.runs) > keep/64 {
		in.runs = nil
	}
	if cap(in.gaps) > keep/8 {
		in.gaps = nil
	}
	if cap(in.joins) > keep/8 {
		in.joins = nil
	}
	if cap(in.clusters) > keep/8 {
		in.clusters = nil
	}
	if cap(in.drawn) > 4096 {
		in.drawn = nil
	}
	if cap(in.images) > 4096 {
		in.images = nil
	}
	if cap(in.rules) > 4096 || cap(in.rp.segs) > 4096 || cap(in.rp.rects) > 4096 || cap(in.rp.polys) > 4096 {
		in.rules, in.rp = nil, rulePath{}
	}
	if cap(in.fills) > 4096 {
		in.fills = nil
	}
	if cap(in.breaks) > keep/16 {
		in.breaks = nil
	}
	if cap(in.stack) > 256 {
		in.stack = nil
	}
	// Nothing of the document is kept by an interpreter that waits in
	// the pool: a font, a dictionary or a slice of the file's data would
	// keep all of the document until the pool lets the interpreter go,
	// which can be two collections later. The runs and the images only
	// grow during a page, and each page clears what it used; the saved
	// states also shrink, and are cleared to their capacity, which is
	// small.
	for i := range in.rs {
		fc, idx := in.rs[i].fontCache, in.rs[i].index
		clear(fc)
		for k := range idx {
			clear(idx[k])
		}
		in.rs[i] = resources{fontCache: fc, index: idx}
	}
	for _, s := range in.scans {
		s.Release()
	}
	in.pathScan.Release()
	in.gs = gstate{}
	clear(in.stack[:cap(in.stack)])
	in.stack = in.stack[:0]
	clear(in.runs)
	in.runs, in.unseen = in.runs[:0], false
	clear(in.images)
	in.images = in.images[:0]
	clear(in.held[:in.heldUsed]) // they hold the content
	in.held, in.heldUsed = in.held[:0], 0
	clear(in.cutFonts)
}

func (in *interp) reset(f *file.File, p *file.Page, opts Options, res *Result) {
	in.f, in.opts, in.res = f, opts, res
	in.qOver, in.mcOver = 0, 0
	in.pathHave, in.patternFill, in.lastPattern = false, nil, lastPattern{}
	in.base = identity
	if in.noImageFile != f {
		clear(in.noImage)
		in.noImageFile = f
	}
	clear(in.imageOf)
	clear(in.withAF)
	in.path, in.held, in.unseen = clipPath{}, in.held[:0], false
	clear(in.patternAt)
	clear(in.patternImage)
	clear(in.patternsCut)
	in.cuts.Reset()
	clear(in.cutFonts)
	clear(in.fontUsed)
	in.fontBytes, in.spent, in.programOf = 0, false, nil
	in.lastFontNum, in.lastFont = 0, nil
	in.textHeld = math.MaxInt64 // nothing to take
	if opts.TextTicket != nil {
		in.textHeld = 0
	}
	clear(in.external)
	in.level = 0
	if p != nil {
		in.resourcesAt(0).reset(p.Resources(f))
	}
	in.stackFloor, in.mcFloor = append(in.stackFloor[:0], 0), append(in.mcFloor[:0], 0)
	in.gs = initialState()
	in.geomValid = false
	in.stack = in.stack[:0]
	in.tm, in.tlm = identity, identity
	in.mc, in.offDepth, in.actual, in.inActual, in.mcid, in.pagination = in.mc[:0], 0, in.actual[:0], 0, -1, 0
	in.text, in.runs = in.text[:0], in.runs[:0]
	clear(in.images) // the dictionaries and data of inline images
	in.gaps, in.joins, in.images, in.clusters = in.gaps[:0], in.joins[:0], in.images[:0], in.clusters[:0]
	in.pending = in.pending[:0]
	in.pageNumber = 0
	if p != nil {
		in.pageNumber = p.Number
	}
	// A page read after the limit on text has ended the document collects
	// no text (Options.TextEnd).
	in.prev, in.full, in.rtlLine, in.joints = lineEnd{}, in.textEnded(), false, in.joints[:0]
	in.sealed = false
	in.unmapped, in.assumed, in.byOutline, in.fontMissing = 0, 0, 0, false
	in.formActive, in.formCalls = in.formActive[:0], 0
	in.clips, in.textClip, in.clipPainted = 0, 0, in.clipPainted[:0]
	in.paints = 0
	in.drawn, in.outline = in.drawn[:0], outline{}
	in.breaks, in.marks, in.stopped = in.breaks[:0], in.marks[:0], false
	in.rp.reset()
	in.rules, in.ruleSegs, in.ruleOps, in.followPaths = in.rules[:0], 0, 0, opts.Rules
	in.fills = in.fills[:0]
}

func (in *interp) resourcesAt(level int) *resources {
	for len(in.rs) <= level {
		in.rs = append(in.rs, resources{})
	}
	return &in.rs[level]
}

func (in *interp) scannerAt(level int) *content.Scanner {
	for len(in.scans) <= level {
		in.scans = append(in.scans, new(content.Scanner))
	}
	return in.scans[level]
}

func (in *interp) warn(severity gofastcore.Severity, code, message string) {
	// One warning per code is enough for a page; of limit.exceeded, one
	// per bound, which its message names.
	for _, w := range in.res.Warnings {
		if w.Code == code && (code != gofastcore.WarnLimitExceeded || w.Message == message) {
			return
		}
	}
	in.res.Warnings = append(in.res.Warnings, gofastcore.Warning{Code: code, Severity: severity, Message: message})
}

// decodeContent decodes one content stream into the buffer slot i and
// returns the data, or nil if nothing usable came out.
func (in *interp) decodeContent(bufs *[][]byte, i int, stm syntax.Value) []byte {
	if stm.Kind != syntax.Stream {
		return nil
	}
	// A page can have any number of content streams, and a form is a
	// stream: the reading is given up between them too, not only
	// between the operators of one (exec).
	if in.stopped || in.opts.Stop != nil && in.opts.Stop.Load() {
		in.stopped = true
		return nil
	}
	if stm.Has("F") {
		// The data is in another file. It is not fetched.
		in.outside(stm, false)
	}
	for len(*bufs) <= i {
		*bufs = append(*bufs, nil)
	}
	if (*bufs)[i] == nil {
		// Never nil: Decode returns the file's own bytes for a nil
		// buffer, and those must not be reused as scratch space.
		(*bufs)[i] = make([]byte, 0, 4096)
	}
	room := in.room()
	if room <= 0 {
		in.res.DecodeCut = true
		in.warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf(
			"a content stream of the page is not read: %s", in.usedUp()))
		return nil
	}
	// What the stream may decode to is taken from the pool before it is
	// decoded, and what it did not is given back.
	most := min(room, in.f.Limits().MaxStreamBytes)
	if !in.opts.Ticket.take(most, nil) {
		in.stopped = true
		return nil
	}
	data, took, err := in.f.DecodeCounted(stm, (*bufs)[i][:0], most)
	in.opts.Ticket.give(most - int64(len(data)))
	(*bufs)[i] = data
	// The buffer is kept for the next stream, of this document or of
	// another, and the room past what was decoded holds what was decoded
	// into it before. The content is read through a slice that ends
	// where the decoded bytes end: nothing can be read past them, and
	// an index past them fails as one past the end of any slice does.
	data = data[:len(data):len(data)]
	in.res.Decoded += took
	if err != nil {
		switch {
		case err == file.ErrTruncated:
			in.res.DecodeCut = true
			limit := fmt.Sprintf("the %d bytes left of the page's limit on decoded bytes%s", room, in.limitField())
			if most < room {
				limit = fmt.Sprintf("the limit of %d bytes on one stream", most)
			}
			in.warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf(
				"a content stream decodes to more than %s; it was cut there, its first %d bytes are read and the rest is not", limit, len(data)))
		case len(data) > 0:
			in.warn(gofastcore.SeverityWarning, "pdf.content_stream_damaged", "a content stream is damaged; what could be decoded before the damage was read")
		default:
			in.warn(gofastcore.SeverityWarning, "pdf.content_stream_unreadable", err.Error())
			return nil
		}
	}
	return data
}

// room is what the page may still decode (Options.MaxDecodedBytes).
func (in *interp) room() int64 {
	return in.opts.MaxDecodedBytes - in.res.Decoded - in.fontBytes
}

// The bits of interp.fontUsed.
const (
	fontLoaded = 1 << iota
	fontProgram
)

// loadFont returns the font that ref refers to, as font.Load does, and
// counts it to the page (Result.Fonts). A font that no page has loaded
// yet is loaded under the page's share of the pool, which keeps what it
// decoded to until the page is done. A font that the page has not used
// yet, and that decodes anything, is not loaded once the page has used
// its limit: neither is the text set in it, nor any text after it. A
// font that decodes nothing when it is loaded (one of the standard 14
// with no program, or one whose program is read only if its text needs
// it) takes no room, and is loaded whatever is left: the text read up
// to a content stream cut at the limit is kept.
//
// The font object last loaded is kept for the page: a page sets the same
// font again and again, as often as for every line.
func (in *interp) loadFont(ref syntax.Value) *font.Font {
	num := file.RefNumber(ref)
	if num != 0 && num == in.lastFontNum {
		return in.lastFont
	}
	f := in.loadNewFont(ref)
	if num != 0 && !in.spent && !in.stopped {
		in.lastFontNum, in.lastFont = num, f
	}
	return f
}

// loadNewFont is loadFont for a font other than the last.
func (in *interp) loadNewFont(ref syntax.Value) *font.Font {
	if in.spent {
		return nil // nothing more of the page is read
	}
	f, ok := font.Lookup(in.f, ref)
	if ok && (f == nil || in.fontUsed[usedKey(f)]&fontLoaded != 0) {
		return f
	}
	if ok && f.Decoded() > 0 && in.room() <= 0 {
		return in.overFont(f)
	}
	if !ok {
		most := in.f.Limits().MaxStreamBytes
		if !in.opts.Ticket.take(most, nil) {
			in.stopped = true
			return nil
		}
		var parsed bool
		f, parsed = font.LoadParsed(in.f, ref)
		in.opts.Ticket.give(most)
		if parsed && f != nil {
			in.opts.Ticket.take(f.Decoded(), nil)
		}
	}
	if f != nil && f.Decoded() > 0 && in.room() <= 0 && in.fontUsed[usedKey(f)]&fontLoaded == 0 {
		return in.overFont(f)
	}
	if f == nil || !in.useFont(f, fontLoaded) || f.Decoded() == 0 {
		return f
	}
	in.fontBytes += f.Decoded()
	in.res.Fonts = append(in.res.Fonts, FontUse{Obj: f.Obj, Bytes: f.Decoded()})
	return f
}

// overFont refuses font f, which decodes to more than is left of the
// page's limit: the text that it would show is not read, nor any after
// it.
func (in *interp) overFont(f *font.Font) *font.Font {
	in.spent = true
	in.res.DecodeCut = true
	in.warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf(
		"a font that decodes to %d bytes is not loaded: %s; the text set in it, and all text after it, is not read", f.Decoded(), in.usedUp()))
	return nil
}

// usedUp says in a warning that the page has used its limit on decoded
// bytes.
func (in *interp) usedUp() string {
	if in.opts.MaxDecodedBytes < 0 {
		return "nothing is left of the limit on decoded bytes" + in.limitField()
	}
	return fmt.Sprintf("the page has used the %d bytes of its limit on decoded bytes%s", in.opts.MaxDecodedBytes, in.limitField())
}

// limitField names the field that sets the page's limit on decoded bytes,
// for a warning, from which a command finds the option that raises it
// (gofastcore.Document.Remarks). It is empty where the limit is the one
// that every page has, which no field sets.
func (in *interp) limitField() string {
	if in.opts.MaxDecodedBytes >= MaxPageDecoded {
		return ""
	}
	return " (Limits.MaxDecodedBytes)"
}

// fontKey names a font the page uses: by its object number, which is the
// same font however often it is loaded, or else by itself.
type fontKey struct {
	obj int64
	f   *font.Font
}

func usedKey(f *font.Font) fontKey {
	if f.Obj != 0 {
		return fontKey{obj: f.Obj}
	}
	return fontKey{f: f}
}

// useFont marks the font used as bit says, and reports whether it was
// not before.
func (in *interp) useFont(f *font.Font, bit uint8) bool {
	k := usedKey(f)
	if in.fontUsed[k]&bit != 0 {
		return false
	}
	if in.fontUsed == nil {
		in.fontUsed = map[fontKey]uint8{}
	}
	in.fontUsed[k] |= bit
	return true
}

// programTake takes, from the page's share of the pool, what a font
// program read the first time its text is asked of it may decode, and
// returns it, for programUsed to give back.
func (in *interp) programTake() int64 {
	most := in.f.Limits().MaxStreamBytes
	if !in.opts.Ticket.take(most, nil) {
		in.stopped = true
		return 0
	}
	return most
}

// programUsed gives back what programTake took, and counts the program
// of f to the page once, if its text was asked of it (Result.Fonts).
func (in *interp) programUsed(f *font.Font, used bool, most int64) {
	if most != 0 {
		in.opts.Ticket.give(most)
	}
	if used && f != in.programOf {
		in.programOf = f
		// What reading the program read, whichever page read it.
		in.f.Use(f.ProgramRecord())
		if in.useFont(f, fontProgram) {
			in.res.Fonts = append(in.res.Fonts, FontUse{Obj: f.Obj, Program: true, Bytes: f.ProgramBytes()})
		}
	}
}

func (in *interp) run(p *file.Page) {
	// /Contents is one stream or an array of them.
	named := p.Dict(in.f).Get("Contents")
	contents := in.f.Resolve(named)
	streams := []syntax.Value{named}
	if contents.Kind == syntax.Array {
		streams = contents.List
	}
	scan := in.scannerAt(0)
	// The scanner comes from the last page this interpreter read. If no
	// stream of this page can be decoded, it is never given new data,
	// and what it counted on that page must not be reported for this one.
	scan.Reset(nil)
	first := true
	noStream, unread := 0, "" // how many are no stream, and what is said of the first
	for i, ref := range streams {
		stm := in.f.Resolve(ref)
		if ref.Kind == syntax.Ref && stm.Kind != syntax.Stream && !stm.WrittenNull() {
			// The page names a content stream that the file does not
			// give: what the page shows there is not read, and that is
			// said at the level of a stream that cannot be decoded. An
			// object that the file has as null is no content, which is
			// nothing to warn of (ISO 32000-1, 7.3.10).
			if noStream++; noStream == 1 {
				why := fmt.Sprintf("the object is not a stream (%s)", stm.Kind)
				if stm.IsNull() {
					why = "the file does not have the object, or it cannot be read"
					if in.f.Empty(ref.N) {
						why = "the object is empty"
					}
				}
				unread = fmt.Sprintf("a content stream of the page, object %d, could not be read: %s", ref.N, why)
			}
			continue
		}
		// Each stream gets a buffer of its own: operands read from one
		// stream may still be in use when the next is decoded.
		data := in.decodeContent(&in.pageBufs, i, stm)
		if data == nil {
			continue
		}
		if first {
			scan.Reset(data)
			first = false
		} else {
			scan.Feed(data)
		}
		in.exec(scan)
		in.splitPath(scan)
	}
	if noStream > 1 {
		unread += fmt.Sprintf(" (the first of %d such, of the %d that the page names)", noStream, len(streams))
	}
	if noStream > 0 {
		in.warn(gofastcore.SeverityWarning, "pdf.content_stream_unreadable", unread)
	}
	if scan.Skipped > 0 {
		in.warn(gofastcore.SeverityInfo, "pdf.content_bytes_skipped",
			fmt.Sprintf("%d bytes of the content stream are not valid syntax and were skipped", scan.Skipped))
	}
	in.elemsCut(scan)
}

// elemsCut reports the elements of arrays that a scanner left out, past
// the most it keeps for one operator.
func (in *interp) elemsCut(scan *content.Scanner) {
	if scan.ElemsCut > 0 {
		in.cut(boundElems, int64(scan.ElemsCut), 0)
	}
}

// exec runs the operators of a scanner to its end.
func (in *interp) exec(scan *content.Scanner) {
	if in.stopped {
		return
	}
	// A page can have millions of operators: whoever waits for it can
	// call it off. That is looked at every so many operators, counted
	// here and not in the interpreter, so that it costs next to nothing.
	const every = 1024
	left := every
	for {
		op, args, ok := scan.Next()
		if !ok {
			return
		}
		in.operator(scan, op, args)
		if left--; left == 0 {
			left = every
			if in.stopped || in.opts.Stop != nil && in.opts.Stop.Load() {
				in.stopped = true
				return
			}
		}
	}
}

// last returns the final n operands, or nil if there are fewer. Operands
// before them are leftovers of damage and are ignored.
func last(args []content.Operand, n int) []content.Operand {
	if len(args) < n {
		return nil
	}
	return args[len(args)-n:]
}

func toMatrix(scan *content.Scanner, a []content.Operand) matrix {
	return matrix{finite(scan.Float(a[0])), finite(scan.Float(a[1])), finite(scan.Float(a[2])), finite(scan.Float(a[3])), finite(scan.Float(a[4])), finite(scan.Float(a[5]))}
}

func (in *interp) operator(scan *content.Scanner, op []byte, args []content.Operand) {
	g := &in.gs
	switch string(op) {
	// --- graphics state ---
	case "q":
		// Deeper states are not kept. They place text and are not in
		// it: no warning.
		if len(in.stack) < maxStateDepth {
			in.stack = append(in.stack, in.gs)
		} else {
			in.qOver++
		}
	case "Q":
		if in.qOver > 0 {
			in.qOver-- // it closes a q that was not kept
			break
		}
		if n := len(in.stack); n > in.stackFloor[in.level] {
			in.gs = in.stack[n-1]
			in.stack = in.stack[:n-1]
			in.dropClips()
			in.geomValid = false
		}
	case "cm":
		if a := last(args, 6); a != nil {
			g.ctm = toMatrix(scan, a).mul(g.ctm)
			in.geomValid = false
		}
	case "gs":
		if a := last(args, 1); a != nil && a[0].Kind == content.Name {
			in.extGState(scan.Raw(a[0]))
			in.geomValid = false
		}

	// --- text state ---
	case "BT":
		in.tm, in.tlm = identity, identity
		in.geomValid = false
		in.textClip = 0
	case "ET":
		// Text shown in a clipping mode becomes part of the clipping
		// path when its text object ends.
		if in.textClip != 0 {
			g.clip = in.textClip
			in.textClip = 0
		}
	case "Tc":
		if a := last(args, 1); a != nil {
			g.tc = finite(scan.Float(a[0]))
		}
	case "Tw":
		if a := last(args, 1); a != nil {
			g.tw = finite(scan.Float(a[0]))
		}
	case "Tz":
		if a := last(args, 1); a != nil {
			g.th = finite(scan.Float(a[0])) / 100
			in.geomValid = false
		}
	case "TL":
		if a := last(args, 1); a != nil {
			g.tl = finite(scan.Float(a[0]))
		}
	case "Ts":
		if a := last(args, 1); a != nil {
			g.rise = finite(scan.Float(a[0]))
		}
	case "Tr":
		if a := last(args, 1); a != nil {
			if mode := scan.Float(a[0]); mode >= 0 && mode <= 7 {
				g.mode = uint8(mode)
			}
		}
	case "Tf":
		if a := last(args, 2); a != nil {
			if a[0].Kind == content.Name {
				g.font = in.lookupFont(scan.Raw(a[0]))
				g.fontSet = true
			}
			g.size = finite(scan.Float(a[1]))
			in.geomValid = false
		}

	// --- text position ---
	case "Td":
		if a := last(args, 2); a != nil {
			in.moveLine(finite(scan.Float(a[0])), finite(scan.Float(a[1])))
		}
	case "TD":
		if a := last(args, 2); a != nil {
			ty := finite(scan.Float(a[1]))
			g.tl = -ty
			in.moveLine(finite(scan.Float(a[0])), ty)
		}
	case "Tm":
		if a := last(args, 6); a != nil {
			in.tm = toMatrix(scan, a)
			in.tlm = in.tm
			in.geomValid = false
		}
	case "T*":
		in.moveLine(0, -g.tl)

	// --- text showing ---
	case "Tj":
		if a := last(args, 1); a != nil {
			in.show(scan, a[0])
		}
	case "TJ":
		if a := last(args, 1); a != nil && a[0].Kind == content.Array {
			// An array that moves back by the word spacing takes it off
			// a space: the program set the spacing for one space of the
			// line, a tab, and not for the others (show).
			in.tabSpaces = false
			// The numbers of the array are read once: where they are
			// looked through first, they are kept for what follows.
			elems, nums := scan.Elems(a[0]), in.nums[:0]
			if g.tw > 0 && g.size > 0 {
				back := g.tw / g.size * 1000
				for _, e := range elems {
					if e.IsNumber() {
						v := finite(scan.Float(e))
						nums = append(nums, v)
						in.tabSpaces = in.tabSpaces || v > 0.98*back && v < 1.02*back
					}
				}
				in.nums = nums
			}
			strings := 0
			if g.tc > 0 {
				for _, e := range elems {
					if e.IsString() {
						strings++
					}
				}
			}
			in.parted = strings > 1
			k := 0
			for _, e := range elems {
				if e.IsNumber() {
					// Thousandths of the font size, against the
					// direction of writing.
					var v float64
					if k < len(nums) {
						v = nums[k]
						k++
					} else {
						v = finite(scan.Float(e))
					}
					shift := -v / 1000 * g.size
					if g.font != nil && g.font.Vertical {
						in.advance(0, shift)
					} else {
						in.advance(shift*g.th, 0)
						if shift < 0 {
							in.kernBack(-shift * g.th)
						}
					}
				} else {
					in.show(scan, e)
				}
			}
			in.tabSpaces, in.parted = false, false
		}
	case "'":
		in.moveLine(0, -g.tl)
		if a := last(args, 1); a != nil {
			in.show(scan, a[0])
		}
	case "\"":
		if a := last(args, 3); a != nil {
			g.tw, g.tc = finite(scan.Float(a[0])), finite(scan.Float(a[1]))
			in.moveLine(0, -g.tl)
			in.show(scan, a[2])
		}

	// --- marked content ---
	case "BMC":
		in.beginMarked(scan, nil, content.Operand{})
	case "BDC":
		if a := last(args, 2); a != nil {
			in.beginMarked(scan, scan.Raw(a[0]), a[1])
		} else {
			in.beginMarked(scan, nil, content.Operand{})
		}
	case "EMC":
		in.endMarked()

	// --- paths and painting ---
	// Of a path, only the rules it paints are followed, and only when
	// they are asked for (rules.go), and the clip it makes (clip.go). Of
	// what is painted, that it is painted through text that clips matters
	// (Run.ClipPainted).
	case "m", "l", "h", "c", "v", "y", "re", "n", "w":
		switch p := &in.path; {
		case op[0] == 'n':
			in.endPath(scan)
		case p.follow:
			p.add(scan, string(op), args, &g.ctm)
		case p.at == 0 && (op[0] == 'm' || op[0] == 'r'):
			in.beginPath(scan, string(op), args)
		case op[0] != 'w':
			p.more = true
		}
		if in.followPaths {
			in.pathOperator(scan, string(op), args)
		}
		if in.outline.on {
			if op[0] == 'n' {
				in.outline.have = false
			} else {
				in.outlinePath(scan, op[0], args)
			}
		}
		if in.gs.fillPattern != "" {
			if op[0] == 'n' {
				in.pathHave = false
			} else {
				in.trackPattern(scan, string(op), args)
			}
		}
	case "f", "F", "f*", "S", "s", "B", "B*", "b", "b*":
		if in.followPaths {
			in.pathOperator(scan, string(op), args)
		}
		in.paints++
		in.painted()
		if in.outline.on {
			stroke, fill := op[0] != 'f' && op[0] != 'F', op[0] != 'S' && op[0] != 's'
			in.outlined(false, (!fill || Unpainted(g.fillAlpha)) && (!stroke || Unpainted(g.strokeAlpha)))
		}
		if in.gs.fillPattern != "" {
			if op[0] == 'S' || op[0] == 's' {
				in.pathHave = false // a stroke fills no area
			} else {
				in.fillPattern()
			}
		}
		in.endPath(scan) // what it paints is not clipped by it
	case "W", "W*":
		in.path.clips = true
	// --- colour: only what says that a fill is a pattern (pattern.go) ---
	case "cs":
		g.fillPattern = "" // a colour space sets its initial colour
		in.fillSpace(scan, args)
	case "sc", "g", "rg", "k":
		g.fillPattern = ""
		in.fillColour(scan, string(op), args)
	case "scn":
		// Only a tiling pattern can paint an image: the path is followed
		// for one alone (a shading pattern is a pattern too).
		g.fillPattern = ""
		in.fillColour(scan, "sc", args)
		if n := len(args); n > 0 && args[n-1].Kind == content.Name {
			name := in.decodeName(scan.Raw(args[n-1]))
			if in.tilingPattern(name).Kind == syntax.Stream {
				g.fillPattern = string(name)
			}
		}
	case "sh":
		in.paints++
		in.painted()
		if in.outline.on {
			in.outlined(true, Unpainted(g.fillAlpha))
		}
	case "BI":
		in.inlineImage(scan, args)
		in.painted()
	case "Do":
		if a := last(args, 1); a != nil && a[0].Kind == content.Name {
			in.drawXObject(scan.Raw(a[0]))
		}
	}
}

// painted notes that something other than text is painted through the
// text that clips, if text does.
func (in *interp) painted() {
	in.paintedThroughClip()
}

// paintedThroughClip notes that the text of the clipping path in force
// has been painted through: such text is drawn after all, in whatever
// is painted while it clips.
func (in *interp) paintedThroughClip() {
	if id := in.gs.clip; id != 0 {
		for int(id) >= len(in.clipPainted) {
			in.clipPainted = append(in.clipPainted, false)
		}
		in.clipPainted[id] = true
	}
}

func (in *interp) moveLine(tx, ty float64) {
	in.tlm = matrix{1, 0, 0, 1, tx, ty}.mul(in.tlm)
	in.tm = in.tlm
}

// advance moves the text position by a displacement in text space.
func (in *interp) advance(tx, ty float64) {
	in.tm[4] += tx*in.tm[0] + ty*in.tm[2]
	in.tm[5] += tx*in.tm[1] + ty*in.tm[3]
}

// decodeName returns a name operand with its #xx escapes resolved.
func (in *interp) decodeName(raw []byte) []byte {
	if slices.Contains(raw, '#') {
		p := syntax.NewParser(append(append(in.name[:0], '/'), raw...), 0, 0)
		v, _ := p.Object()
		in.name = append(in.name[:0], v.Data...)
		return in.name
	}
	return raw
}

// Lookups in the current resource dictionary. Each part of it is
// resolved once per page and level.

func (in *interp) fontDict() syntax.Value {
	r := &in.rs[in.level]
	if !r.hasFonts {
		r.fonts, r.hasFonts = in.f.Resolve(r.dict.Get("Font")), true
	}
	return r.fonts
}

func (in *interp) xobjectDict() syntax.Value {
	r := &in.rs[in.level]
	if !r.hasXObjs {
		r.xobjs, r.hasXObjs = in.f.Resolve(r.dict.Get("XObject")), true
	}
	return r.xobjs
}

func (in *interp) gstateDict() syntax.Value {
	r := &in.rs[in.level]
	if !r.hasGS {
		r.gstates, r.hasGS = in.f.Resolve(r.dict.Get("ExtGState")), true
	}
	return r.gstates
}

func (in *interp) spaceDict() syntax.Value {
	r := &in.rs[in.level]
	if !r.hasCS {
		r.spaces, r.hasCS = in.f.Resolve(r.dict.Get("ColorSpace")), true
	}
	return r.spaces
}

func (in *interp) propertyDict() syntax.Value {
	r := &in.rs[in.level]
	if !r.hasPrs {
		r.props, r.hasPrs = in.f.Resolve(r.dict.Get("Properties")), true
	}
	return r.props
}

// named finds a resource by its name in the dictionary of its kind. The
// first of two entries with one name counts. A page can use ten
// thousand names, each from a dictionary that lists as many, so a large
// dictionary is not searched from its start for every one.
func (in *interp) named(kind int, dict syntax.Value, name []byte) syntax.Value {
	if len(dict.List) < 2*indexedFrom || !dict.IsDict() {
		return dict.Get(string(name))
	}
	r := &in.rs[in.level]
	index := r.index[kind]
	if index == nil {
		index = make(map[string]int, len(dict.List)/2)
		for i := len(dict.List)&^1 - 2; i >= 0; i -= 2 {
			if k := &dict.List[i]; k.Kind == syntax.Name {
				index[string(k.Data)] = i + 1
			}
		}
		r.index[kind] = index
	}
	if i, ok := index[string(name)]; ok {
		return dict.List[i]
	}
	return syntax.Value{}
}

func (in *interp) lookupFont(raw []byte) *font.Font {
	name := in.decodeName(raw)
	cache := in.rs[in.level].fontCache
	if f, ok := cache[string(name)]; ok {
		return f
	}
	var f *font.Font
	if ref := in.named(resFont, in.fontDict(), name); !ref.IsNull() {
		f = in.loadFont(ref)
	}
	cache[string(name)] = f
	return f
}

// --- marked content and optional content ---

func (in *interp) beginMarked(scan *content.Scanner, tag []byte, props content.Operand) {
	if len(in.mc) >= maxMarkedDepth {
		// What the sequence declares is not read: actual text, a layer
		// that is off, an identifier in the structure tree.
		in.cut(boundMarked, 1, 0)
		in.mcOver++
		return
	}
	m := marked{mcid: -1}
	// The property list is a dictionary in the stream or a name in the
	// /Properties resources. Only three things in it matter here, and
	// most lists have none: look before parsing.
	var dict syntax.Value
	switch props.Kind {
	case content.Dict:
		// The identifier of the page's own content. A form's content has
		// identifiers of its own, which the structure tree refers to by
		// the form: what a form draws is under the sequence that drew it.
		if in.level == 0 {
			m.mcid = mcidIn(scan.Raw(props))
		}
		if bytes.Contains(scan.Raw(props), []byte("ActualText")) {
			in.name = append(append(append(in.name[:0], "<<"...), scan.Raw(props)...), ">>"...)
			parser := syntax.NewParser(in.name, 0, 64)
			dict, _ = parser.Object()
		}
	case content.Name:
		ref := in.named(resProps, in.propertyDict(), in.decodeName(scan.Raw(props)))
		if string(tag) == "OC" {
			m.off = in.contentOff(ref)
		} else {
			dict = in.f.Resolve(ref)
			if n, ok := in.f.Resolve(dict.Get("MCID")).Integer(); ok && in.level == 0 && n >= 0 && n < 1<<31 {
				m.mcid = int32(n)
			}
		}
	}
	if text := in.f.Resolve(dict.Get("ActualText")); text.Kind == syntax.String {
		m.actual = true
		m.lo = int32(len(in.actual))
		in.actual = append(in.actual, charset.TextString(text.Data)...)
		m.hi = int32(len(in.actual))
		in.inActual++
	}
	if m.off {
		in.offDepth++
	}
	if m.mcid >= 0 {
		in.setMCID(m.mcid)
	}
	if string(tag) == "Artifact" {
		switch props.Kind {
		case content.Dict:
			m.pagination = hasName(scan.Raw(props), "Pagination")
		case content.Name:
			d := in.f.Resolve(in.named(resProps, in.propertyDict(), in.decodeName(scan.Raw(props))))
			m.pagination = in.f.Resolve(d.Get("Type")).IsName("Pagination")
		}
		if m.pagination {
			in.pagination++
		}
	}
	in.mc = append(in.mc, m)
}

// hasName reports whether a property list written in the stream has the
// name /name: an artifact's /Type /Pagination, without parsing it.
func hasName(raw []byte, name string) bool {
	for i := 0; i < len(raw); {
		k := bytes.Index(raw[i:], []byte("/"+name))
		if k < 0 {
			return false
		}
		end := i + k + 1 + len(name)
		if end == len(raw) || !syntax.IsRegular(raw[end]) {
			return true
		}
		i = end
	}
	return false
}

// mcidIn reads the /MCID of a property list written in the stream,
// without parsing it: -1 if it has none.
func mcidIn(raw []byte) int32 {
	i := bytes.Index(raw, []byte("/MCID"))
	if i < 0 {
		return -1
	}
	i += len("/MCID")
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\r' || raw[i] == '\n') {
		i++
	}
	n, digits := int64(0), 0
	for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' && digits < 10 {
		n = n*10 + int64(raw[i]-'0')
		i++
		digits++
	}
	if digits == 0 || n >= 1<<31 || i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
		return -1
	}
	return int32(n)
}

func (in *interp) endMarked() {
	if in.mcOver > 0 {
		in.mcOver-- // it closes a sequence that was not kept
		return
	}
	// A form cannot close what its caller opened.
	if n := len(in.mc); n > in.mcFloor[in.level] {
		in.popMarked()
	}
}

func (in *interp) popMarked() {
	n := len(in.mc)
	m := in.mc[n-1]
	in.mc = in.mc[:n-1]
	if m.off {
		in.offDepth--
	}
	if m.pagination {
		in.pagination--
	}
	if m.mcid >= 0 {
		under := int32(-1)
		for k := len(in.mc) - 1; k >= 0 && under < 0; k-- {
			under = in.mc[k].mcid
		}
		in.setMCID(under)
	}
	if m.actual {
		in.inActual--
		in.actual = in.actual[:m.lo]
	}
}

// --- images and forms ---

// pixels bounds the stated width or height of an image to what a count
// of pixels can be.
func pixels(v float64) float64 {
	const most = 1 << 30
	switch {
	case !(v > 0): // also not a number
		return 0
	case v > most:
		return most
	}
	return math.Floor(v)
}

// maxImagesPerPage bounds the images listed for one page. A page that
// draws one image a million times is not asking for a million entries.
const maxImagesPerPage = 100000

// addImage records an image drawn now: where it is, and when in the
// order of painting. It is called before the image is counted as
// painted.
func (in *interp) addImage(img Image) {
	if len(in.images) >= maxImagesPerPage {
		in.cut(boundImages, 1, 0)
		return
	}
	// A size in pixels is a count. A file can state any number.
	img.Width, img.Height = pixels(img.Width), pixels(img.Height)
	// An image fills the unit square of the coordinate system it is
	// drawn in; one of a pattern's cell, the box the pattern fills.
	c := in.gs.ctm
	if in.patternFill != nil {
		c = *in.patternFill
	}
	img.Rect = [4]float64{c[4], c[5], hypot(c[0], c[1]), hypot(c[2], c[3])}
	img.Quad = c.quad([4]float64{0, 0, 1, 1})
	// Its first row is at the top of the square: its columns run down.
	m := in.gs.ctm
	img.Axes = [4]float64{m[0], m[1], 0 - m[2], 0 - m[3]}
	if in.patternFill != nil {
		img.inner = img.Axes // the cell is read in the pattern's space
		img.Axes = in.base.axes(img.inner)
	}
	img.MCID = in.mcid
	// What the file declares of how it is shown, by the state that says
	// the same of a run drawn here (text.go).
	own := img.OptionalOff // an image XObject that is optional content itself
	img.OptionalOff = own || in.offDepth > 0
	img.NoPaint = Unpainted(in.gs.fillAlpha)
	img.After = int32(len(in.text))
	img.Paints = in.paints
	img.Fill, img.FillUnknown = in.gs.fill, in.gs.fillUnknown || in.gs.fillPattern != ""
	img.SeeThrough = img.SeeThrough || in.gs.seenThrough() || in.patternFill != nil
	img.Tiled = in.patternFill != nil
	img.clip(in)
	if in.patternFill != nil {
		// What the cell itself says, apart from where the pattern fills:
		// known for the opacity only when the fill is painted.
		img.innerOff = own || in.offDepth > in.patternOffDepth
		img.innerNoPaint = img.NoPaint && !in.patternNoPaint
	}
	if n := len(in.images); n == cap(in.images) && n >= 256 {
		in.images = slices.Grow(in.images, n) // twice as many: a page can have thousands of small ones
	}
	in.images = append(in.images, img)
}

// clip notes the clip in force on the image.
func (img *Image) clip(in *interp) {
	c := in.clipNow()
	img.Clip, img.Clipped, img.ClipShape = c.box, c.set, c.shape || in.gs.clip != 0
}

// Unpainted reports whether what is painted with the opacity alpha, as
// the graphics state sets it (/ca, /CA, with the transparency groups
// around), paints nothing: the one test for the fill and the stroke of
// a run and for an image.
func Unpainted(alpha float32) bool { return alpha <= 0 }

// drawXObject handles Do: an image is counted as painted and, when
// images are asked for, recorded; a form is interpreted. Nothing is
// decoded for an image: its size is in its dictionary.
func (in *interp) drawXObject(rawName []byte) {
	name := in.decodeName(rawName)
	ref := in.named(resXObject, in.xobjectDict(), name)
	num := file.RefNumber(ref)
	if d, ok := in.imageOf[num]; ok {
		in.drawImage(name, d)
		return
	}
	xobj := in.f.Resolve(ref)
	if !xobj.IsDict() {
		return
	}
	if xobj.Has("AF") {
		in.associated(xobj)
	}
	switch subtype := in.f.Resolve(xobj.Get("Subtype")); {
	case subtype.IsName("Image"):
		d := imageDict{obj: int64(xobj.Obj)}
		d.width = in.f.Resolve(xobj.Get("Width")).Number()
		d.height = in.f.Resolve(xobj.Get("Height")).Number()
		if cs, _ := in.f.ResolveSmall(xobj.Get("ColorSpace")); cs.Kind == syntax.Name {
			d.space = "/" + cs.NameString()
		}
		if xobj.Has("F") {
			in.outside(xobj, false)
		}
		// An XObject of any kind may be optional content itself, as a
		// form is (drawForm).
		d.off = in.contentOff(xobj.Get("OC"))
		d.seeThrough = seeThrough(xobj)
		if num != 0 {
			if in.imageOf == nil {
				in.imageOf = map[int64]imageDict{}
			}
			in.imageOf[num] = d
		}
		in.drawImage(name, d)
	case subtype.IsName("Form"):
		if xobj.Has("Ref") || xobj.Has("F") {
			in.outside(xobj, xobj.Has("Ref"))
		}
		in.drawForm(xobj)
	}
}

// imageDict is what is read of the dictionary of an image XObject where it
// is drawn.
type imageDict struct {
	obj           int64
	width, height float64
	space         string
	off           bool // it is optional content itself, and off
	seeThrough    bool // it can leave parts of the page unpainted
}

// drawImage records the image of d, drawn by the name that the resources
// give it, and counts it as painted.
func (in *interp) drawImage(name []byte, d imageDict) {
	in.addImage(Image{Name: "/" + string(name), Obj: d.obj, Width: d.width, Height: d.height, ColorSpace: d.space, OptionalOff: d.off, SeeThrough: d.seeThrough})
	in.painted()
}

// seeThrough reports whether the dictionary of an image XObject says that
// it can leave parts of the page unpainted: a stencil mask, or an image
// with a mask of any kind.
//
// It resolves nothing, because it is asked of every image drawn, whatever
// the options: an entry can refer to an array of any size, which would be
// parsed again for each image that names it. So a mask that is referred to
// counts as one, whatever it is, and a number or a truth value counts only
// where it is written in the dictionary, which is how it is written.
func seeThrough(xobj syntax.Value) bool {
	for _, key := range [2]string{"SMask", "Mask"} {
		if !xobj.Get(key).IsNull() {
			return true
		}
	}
	if n, ok := xobj.Get("SMaskInData").Integer(); ok && n != 0 {
		return true
	}
	stencil := xobj.Get("ImageMask")
	return stencil.Kind == syntax.Bool && stencil.N != 0
}

// MaxAssociated bounds the associated files taken from the XObjects of
// one page.
const MaxAssociated = 4096

// associated notes the files that XObject xobj names as associated with
// it, once for the XObject however often it is drawn.
func (in *interp) associated(xobj syntax.Value) {
	if xobj.Obj != 0 {
		if in.withAF[xobj.Obj] {
			return
		}
		if in.withAF == nil {
			in.withAF = map[uint32]bool{}
		}
		in.withAF[xobj.Obj] = true
	}
	files := in.f.Resolve(xobj.Get("AF")).Elems()
	room := max(MaxAssociated-len(in.res.Associated), 0)
	if len(files) > room {
		in.res.AssociatedCut += len(files) - room
		files = files[:room]
	}
	in.res.Associated = append(in.res.Associated, files...)
}

// outside notes stream stm, through which the page draws from outside
// the file (ref: a reference XObject), once. A stream that is no object
// of its own, which a well-formed file does not have, is noted once for
// the page however many there are: nothing tells them apart.
func (in *interp) outside(stm syntax.Value, ref bool) {
	obj := int64(stm.Obj)
	if in.external[obj] {
		return
	}
	if in.external == nil {
		in.external = map[int64]bool{}
	}
	in.external[obj] = true
	in.res.External = append(in.res.External, ExternalStream{Obj: obj, Ref: ref})
}

// drawForm interprets a Form XObject: its content, under its /Matrix,
// with its own resources. Depth, the forms already open and the total
// number of forms are all bounded, so a form that draws itself, or a
// tree of forms that doubles at every level, ends.
func (in *interp) drawForm(xobj syntax.Value) {
	if xobj.Kind != syntax.Stream || in.stopped {
		return
	}
	if in.level >= in.opts.MaxFormDepth || in.formCalls >= maxFormsPerPage {
		in.cut(boundForms, 1, 0)
		return
	}
	if slices.Contains(in.formActive, xobj.Obj) {
		return // the form draws itself
	}
	in.formCalls++
	in.formActive = append(in.formActive, xobj.Obj)

	// What the form may change is put back when it ends: the graphics
	// state, the text position, and the marked content it left open.
	saved, savedTm, savedTlm := in.gs, in.tm, in.tlm
	in.geomValid = false
	stackDepth, mcDepth := len(in.stack), len(in.mc)
	off := in.contentOff(xobj.Get("OC"))
	if off {
		in.offDepth++
	}
	if m := in.f.Resolve(xobj.Get("Matrix")).Elems(); len(m) == 6 {
		var fm matrix
		for i := range fm {
			fm[i] = finite(in.f.Resolve(m[i]).Number())
		}
		in.gs.ctm = fm.mul(in.gs.ctm)
	}
	base, path := in.base, in.path
	in.path = clipPath{}
	if in.patternFill == nil { // else that of what the pattern fills
		in.base = in.gs.ctm
		if b := in.f.Resolve(xobj.Get("BBox")).Elems(); len(b) == 4 {
			var box [4]float64
			for i := range box {
				box[i] = finite(in.f.Resolve(b[i]).Number())
			}
			in.clipToBox(box)
		}
	}
	// A transparency group is painted as one thing, with the opacity in
	// force where it is drawn. Inside it the opacities start afresh.
	if group := in.f.Resolve(xobj.Get("Group")); group.IsDict() && in.f.Resolve(group.Get("S")).IsName("Transparency") {
		g := &in.gs
		g.groupSeen = g.seenThrough()
		g.alphaScale = g.fillAlpha
		g.strokeAlpha = g.fillAlpha
	}

	level := in.level + 1
	// A form without resources of its own uses those of what draws it.
	dict := in.f.Resolve(xobj.Get("Resources"))
	if !dict.IsDict() {
		dict = in.rs[in.level].dict
	}
	in.resourcesAt(level).reset(dict)
	for len(in.stackFloor) <= level {
		in.stackFloor = append(in.stackFloor, 0)
		in.mcFloor = append(in.mcFloor, 0)
	}
	in.stackFloor[level], in.mcFloor[level] = stackDepth, mcDepth
	qOver, mcOver := in.qOver, in.mcOver
	in.qOver, in.mcOver = 0, 0

	if data := in.decodeContent(&in.formBufs, level, xobj); data != nil {
		scan := in.scannerAt(level)
		scan.Reset(data)
		in.level = level
		in.exec(scan)
		in.level = level - 1
		in.elemsCut(scan)
	}

	for len(in.mc) > mcDepth {
		in.popMarked()
	}
	if off {
		in.offDepth--
	}
	in.stack = in.stack[:min(len(in.stack), stackDepth)]
	in.qOver, in.mcOver = qOver, mcOver
	in.gs, in.tm, in.tlm = saved, savedTm, savedTlm
	in.dropClips()
	in.base, in.path = base, path
	in.geomValid = false
	in.formActive = in.formActive[:len(in.formActive)-1]
}
