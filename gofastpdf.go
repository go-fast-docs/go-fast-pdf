// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
)

// Format is the name of the format in Source.Format of a PDF file.
const Format = "pdf"

// The names of the other formats this library reads, in Source.Format:
// XPS 1.0 (the XML Paper Specification) and OpenXPS (ECMA-388). Both are
// packages of pages laid out as those of a PDF are, and are read into
// the same parts and blocks. Which of the two a file is, is said by the
// package and not by the name of the file.
const (
	FormatXPS     = "xps"
	FormatOpenXPS = "oxps"
)

// The defaults for the limits of gofastcore.Limits that are left zero.
const (
	// DefaultMaxInputBytes is the largest input read.
	DefaultMaxInputBytes = 1 << 30
	// DefaultMaxDecodedBytes is the most that the streams of one
	// document may decode to, taken together, besides 8 bytes for each
	// byte of the file: the default grows with the file.
	DefaultMaxDecodedBytes = 1 << 30
)

// decodedPerInputByte is what the default limit on decoded bytes grows by
// for each byte of the file, as that on text does (gofastcore's
// Limits.TextLimit).
const decodedPerInputByte = 8

// defaultDecoded returns the default of Limits.MaxDecodedBytes for a file
// of size bytes: DefaultMaxDecodedBytes and 8 times size, or the largest
// int64 where that does not fit in one. The limit is there for a small
// file that stands for far more than it is, and a large one full of
// pictures is none: a report of 404 MiB needs more than 1 GiB for them.
func defaultDecoded(size int64) int64 {
	if size = max(size, 0); size > (math.MaxInt64-DefaultMaxDecodedBytes)/decodedPerInputByte {
		return math.MaxInt64
	}
	return DefaultMaxDecodedBytes + decodedPerInputByte*size
}

// maxStreamBytes is the most one stream may decode to, unless the limit
// on all of them together is lower.
const maxStreamBytes = 64 << 20

// objStmCacheBytes is how much decoded object-stream data is kept, unless
// the limit on decoded bytes is lower (Extractor.ObjectStreamCacheBytes).
const objStmCacheBytes = 64 << 20

// Extractor extracts PDF files into the shared document model. The zero
// value is ready to use and safe for concurrent use; the functions of
// this package that are not its methods use the zero value.
//
// Settings that only PDF has are fields of this type. Zero means the
// default for each.
type Extractor struct {
	// MaxStreamBytes is the most that one stream of the file may decode
	// to: a page's content, an image, an attached file. The default is
	// 64 MiB, or Limits.MaxDecodedBytes where that is lower (8 times that
	// for the samples of an image). A stream
	// that is larger is cut there and its part gets limit.exceeded.
	MaxStreamBytes int64
	// ObjectStreamCacheBytes is how much decoded object-stream data is
	// kept, with the tables of the objects in it, so that an object
	// stream is not decoded again for every object in it. The default is
	// 64 MiB, or Limits.MaxDecodedBytes where that is lower.
	ObjectStreamCacheBytes int64
	// ObjectCacheBytes is how much of the parsed objects of a file is
	// kept, so that an object used by many pages is parsed once. Their
	// values and the bytes of their names and strings are weighed. The
	// default is 4 MiB. When more is kept, all of it is let go: this is
	// what keeps a file of many pages from taking more memory with every
	// page that is read. An object parsed for the fourth time is kept
	// from then on, beside it, up to four times ObjectCacheBytes: an
	// object that the pages need again and again is parsed four times at
	// most, however many pages there are, while it fits (SECURITY.md). Of
	// the objects of more than 65,536 values the last one parsed is kept
	// beside all that until the file is closed. The
	// long leaves of a tagged file's parent tree are kept within it as
	// well, without the arrays in them, and the arrays of those in object
	// streams as they are written, in half of it at most.
	ObjectCacheBytes int64
	// NoRuledTables leaves out the tables found by the rules they are
	// drawn with, and the following of a page's paths that finding them
	// takes: about 5 percent of the instructions over a mixed set of
	// documents, less on pages of text. Tables of tagged files, and those
	// found by how their text lines up, are found as before.
	NoRuledTables bool
	// NoOffPageText leaves out the text that is wholly outside the
	// visible box of its page, which a viewer and a printer do not show:
	// the notes of a printer beside the trim marks, text moved off a page
	// and not deleted. It is in the document by default, as everything
	// that a file holds is, with a box that tells where it is. A run of
	// text that is partly on the page stays whole.
	NoOffPageText bool
	// SkipScanImages, with Options.Images at ImagesData, holds back the
	// data of the images on scanned pages that hold their text: those
	// with the warning part.image_text on which at least this many
	// characters have no ink or lie under a picture (200, for instance).
	// Their images are still listed, with their place and size and with
	// Attrs["no_data"], and are not decoded. 0, the default, holds back
	// nothing: the text under a scan comes from the text recognition
	// of another program and can be wrong, and a figure, an equation or a
	// signature is in the picture alone.
	SkipScanImages int
}

var _ gofastcore.Extractor = (*Extractor)(nil)

// Formats returns the formats this extractor handles: "pdf", "xps" and
// "oxps".
func (*Extractor) Formats() []string { return []string{Format, FormatXPS, FormatOpenXPS} }

// Extract reads a PDF file of size bytes from r and returns it as a
// document: one part per page, the text of each page as paragraphs in
// reading order.
//
// opts may be nil. See the package documentation for what each option
// does here. Extract is Open, Document and Close in one.
func Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return new(Extractor).Extract(ctx, r, size, opts)
}

// ExtractFile is Extract for the file at path. The name of the file is
// the document's Source.Name unless opts gives another.
func ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return new(Extractor).ExtractFile(ctx, path, opts)
}

// Extract implements gofastcore.Extractor. See the function Extract.
func (e *Extractor) Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := e.openReaderAt(ctx, r, size, opts)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Document(ctx)
}

// ExtractFile is Extract for the file at path. See the function
// ExtractFile.
func (e *Extractor) ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := e.open(ctx, path, opts)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Document(ctx)
}

// internalError is the message of a panic that a recover stopped: a
// defect of the library, which ends one page, one image or the reading
// of the catalog and not the process. Fuzzing fails on the words
// "internal error" (checkContract), so the recovers hide no defect.
func internalError(r any) string {
	return cleanString(fmt.Sprintf("internal error: %v", r))
}

// panicHook, when set by a test, is called where a panic is recovered
// from: "page", "image", "describe", "child"; at "layout", before a
// page that was read is laid out; and for each "name" and each "link" that
// is compared with the blocks and the links of a page.
var panicHook func(where string)

// Warning codes that only this library uses. Each states a fact about
// the file or about what was done with it.
const (
	// WarnGlyphTextAssumed: characters on the page are set in a font
	// that does not say which characters its glyphs are; they were read
	// as the characters their codes stand for.
	WarnGlyphTextAssumed = "pdf.glyph_text_assumed"
	// WarnGlyphTextByOutline: characters on the page are set in glyphs
	// that the file gives no text; they were read by their outlines,
	// which are those of glyphs of the Noto Arabic fonts the library
	// knows (Sans, Naskh and Kufi, Regular and Bold, one version each).
	WarnGlyphTextByOutline = "pdf.glyph_text_by_outline"
	// WarnFontMissing: text on the page is set in a font that the page's
	// resources do not define.
	WarnFontMissing = "pdf.font_missing"
	// WarnContentStreamDamaged: a content stream of the page is damaged;
	// what could be decoded before the damage was read.
	WarnContentStreamDamaged = "pdf.content_stream_damaged"
	// WarnContentStreamUnreadable: a content stream of the page could
	// not be decoded at all.
	WarnContentStreamUnreadable = "pdf.content_stream_unreadable"
	// WarnContentBytesSkipped: bytes of a content stream of the page are
	// not valid syntax and were skipped.
	WarnContentBytesSkipped = "pdf.content_bytes_skipped"
	// WarnObjectUnreadable: an object of the file could not be read and
	// was taken as null. It is a warning of the document.
	WarnObjectUnreadable = "pdf.object_unreadable"
	// WarnPageTreeDamaged: a node of the page tree is not what it should
	// be; the pages under it may be missing.
	WarnPageTreeDamaged = "pdf.page_tree_damaged"
	// WarnXRefSectionUnreadable: a section of the cross-reference data
	// could not be read.
	WarnXRefSectionUnreadable = "pdf.xref_section_unreadable"
	// WarnXRefEntryUnreadable: an entry of the cross-reference data is
	// unusable.
	WarnXRefEntryUnreadable = "pdf.xref_entry_unreadable"
	// WarnStringUndecryptable: a string of an encrypted file could not be
	// decrypted.
	WarnStringUndecryptable = "pdf.string_undecryptable"
)

// pageOut is what one page worker hands to the merge.
type pageOut struct {
	// formulas are the descriptions of the formulas drawn as text, until
	// they are put among the blocks (described.go).
	formulas []extra
	part     gofastcore.Part
	done     bool
	// textCut is set when the limit on text cut the page before it was
	// laid out (extract.Result.TextCut). It stands beside done, where it
	// takes no room: the furniture window holds ten pageOut.
	textCut bool
	decoded int64
	// label is the page's label, which every place on it is given
	// (labelPlaces): empty where the file states none, or one longer
	// than maxPageLabelBytes.
	label string
	// textTicket holds the text of the page against the pool of the pages
	// read side by side, until the page is counted (state.charge).
	textTicket *extract.Ticket
	// images says, for each image block of the part, which image it is.
	images []imageRef
	// layers are the image blocks that are the layers of one picture, the
	// paper first (merged.go).
	layers [][]int32
	// shown are the images whose blocks say what their data is, which is
	// given when the page is handed on (state.deliver).
	shown []shownImage
	// scan is what the page says of being a scan that holds its text, and
	// held is set where the data of its images is held back for that
	// (noteScan).
	scan pageScan
	held bool
	// styles says, for each block of the part, how its text is set; the
	// zero Style for a block that is not text of the page.
	styles []layout.Style
	// lines are the lines of the page, when they were asked for.
	lines []layout.Line
	// marks are the raised marks of the page: where its text refers to
	// notes (notes.go).
	marks []string
	// What the page contributes to the document's warnings: its places
	// that hold things meant to run, those that point outside the file,
	// and those that hold content of a kind that is not read.
	active   actives
	external places
	unread   unreads
	// actions are the objects of the actions, and of the lists of next
	// actions, already looked at for these places (scanAction).
	actions map[int64]bool
	// doctypes counts the document type declarations with an internal
	// subset passed over in the parts read for a page of an XPS document.
	doctypes doctypeCounts
	// outside counts the elements that name a resource outside the
	// package, in the parts read for a page of an XPS document.
	outside xps.Externals
	// fonts are the font programs the page uses, for a page of an XPS
	// document: each is counted against the limit on decoded bytes once,
	// with the first page that uses it (state.newFonts).
	fonts []xps.FontUse
	// asks are the fonts a page of an XPS document names, with what it
	// was given, and answers what it was read with when the document gave
	// them (want.answers): Document.Settle checks them in page order.
	asks    []xps.FontAsk
	answers *xps.Answers
	// pdfFonts are the fonts a page of a PDF uses, counted the same way.
	pdfFonts []extract.FontUse
	// anchors are the places of the page that the document names, for a
	// page of an XPS document (xps.go); a PDF's are its destinations.
	anchors []named
	// attachments are the files attached to the page by annotations.
	attachments []attachment
	// scripts are the scripts of the actions that were looked at.
	scripts []script
	// items is what the structure tree says of the list items the
	// blocks are in, nil for none.
	items map[int64]treeItem
	// view is the view of the file that a page of a PDF was read
	// through: what reading it did to the file is done to the file when
	// the page is kept (state.admit), and only then.
	view *file.File
}

type imageRef struct {
	block  int32
	obj    int64 // the object number of an image XObject, 0 for none
	inline bool
	turn   corepicture.Turn // which way up the page shows it
	// cut is how much the page's clip cuts off the picture, as it is
	// stored (cutOf); the zero Cut cuts nothing.
	cut corepicture.Cut
	// fill is the colour a stencil mask is painted with (extract.Image).
	fill [3]uint8
	// The dictionary of an inline image, and its data when data is
	// asked for (extract.Image).
	dict syntax.Value
	data []byte // part is the part that the image is, in an XPS document.
	part string
}

// want says what a page is read for besides its part.
type want struct {
	// making shares its workers with the pages (pictureMaker.page); nil
	// where no pictures are made.
	making *pictureMaker
	// lines asks for the lines of the page with their words.
	lines bool
	// dests finds where the links of the page go, with Options.Spans.
	dests *destinations
	// structure is the structure tree of a tagged PDF, nil for none.
	structure *structure
	// stop, when set, is looked at as the page is read: once it holds
	// true the page is abandoned, and what is returned for it is to be
	// thrown away.
	stop *atomic.Bool
	// limit is the most that the page may decode
	// (extract.Options.MaxDecodedBytes): 0 for File.pageLimit, negative
	// for nothing.
	limit int64
	// textLimit is what the text of the page may be at most before it is
	// laid out (extract.Options.MaxTextBytes): File.textLimit, which
	// File.readPageInto sets.
	textLimit int64
	// ticket is the page's share of what the pages read side by side may
	// decode at once (extract.Pool); nil for a page read by itself.
	// textTicket is its share of the text they may hold.
	ticket, textTicket *extract.Ticket
	// textEnd holds the number of the first page that the limit on text
	// is known to end the document at, 0 for none yet: the pages of a PDF
	// read after it collect no text (extract.Options.TextEnd), which
	// would not be handed on. Those of an XPS document are read as
	// before: its reader stops reading a page whose text is full, and
	// what else it finds on the page would then depend on when the page
	// was read.
	textEnd *atomic.Int64
	// within is set for a page of a PDF read as far as what the file has
	// left of the limit on decoded bytes goes, for the object streams
	// it uses (file.File.Within).
	within bool
	// answers, for a page of an XPS document, are the fonts it is read
	// with, as the order of the pages gives them (xps.Document.Settle);
	// nil for those the document has read so far.
	answers *xps.Answers
}

// stopped reports whether a page that is read with stop (want.stop) was
// called off.
func stopped(stop *atomic.Bool) bool { return stop != nil && stop.Load() }

// page extracts one page into a part. It never fails: a page that
// cannot be read is a part with a part.failed warning.
// workState is what one goroutine that reads the pages of a document
// keeps from one page for the next: the state of the reading and the
// builder of the layout, with their buffers (extract.Worker,
// layout.Worker).
type workState struct {
	ex  extract.Worker
	lay layout.Worker
	// xps reads the pages of an XPS document; it is made for the first
	// of them (fixedPage), for a PDF has no use for it.
	xps *fixedState
	// The structure tree and the destinations as the page being read
	// reads them (on).
	structure structure
	dests     destinations
}

// fixedState is what workState keeps for the pages of an XPS document:
// the reader with its buffers (xps.Worker), and the room for what reading
// one page gives, the results of its reading and of its layout.
type fixedState struct {
	w    xps.Worker
	info xps.PageInfo
	lay  layout.Result
	res  extract.Result
}

// on returns s and d as read through f, the view of the page being read
// (structure.on, destinations.on), held in ws when there is one.
func (ws *workState) on(f *file.File, s *structure, d *destinations) (*structure, *destinations) {
	if ws == nil {
		return s.on(f), d.on(f)
	}
	if s != nil {
		ws.structure = *s
		ws.structure.f = f
		s = &ws.structure
	}
	if d != nil {
		ws.dests = *d
		ws.dests.f = f
		d = &ws.dests
	}
	return s, d
}

func (ws *workState) release() {
	ws.ex.Release()
	ws.lay.Release()
	ws.structure, ws.dests = structure{}, destinations{}
}

// page reads page p. ws, if not nil, keeps what the next page of the same
// goroutine can reuse.
func (e *Extractor) page(out *pageOut, f *file.File, p *file.Page, opts *gofastcore.Options, w want, ws *workState) {
	*out = pageOut{done: true}
	part := &out.part
	part.Kind, part.Number = gofastcore.PartPage, p.Number
	defer part.Finish()
	defer roundPart(part) // before Finish, after a recovered panic
	defer func() {
		if r := recover(); r != nil {
			// A panic anywhere in the page: its layout, tables, notes. The
			// page is a failed part with nothing else, as one that could
			// not be read (internalError).
			width, height := part.Width, part.Height
			*out = pageOut{done: true}
			part.Kind, part.Number, part.Width, part.Height = gofastcore.PartPage, p.Number, width, height
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, internalError(r))
		}
	}()
	if p.Err != nil {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, cleanString(p.Err.Error()))
		return
	}
	m, width, height := p.Display()
	part.Width, part.Height = width, height
	// What the structure tree and the destinations read for the page is
	// read through f, the page's view of the file.
	w.structure, w.dests = ws.on(f, w.structure, w.dests)
	if panicHook != nil {
		panicHook("page")
	}

	var lay layout.Result
	images := 0
	// Spans are made from the words of the lines, placed by their share
	// of their run: near enough to tell which words a link covers.
	// What fixed bounds leave out of the page, reported at its end.
	var limits file.Cuts
	// The control characters removed from the strings of the page that
	// are not its content: its annotations, links, the descriptions and
	// identifiers of its structure, the names of its fonts.
	var controls removed
	// What the page has of its annotations besides their appearances is
	// taken as the appearances are drawn, each annotation read once
	// (pageAnnots): the links, for spans; the notes and the values of
	// form fields, the text of which notes takes; the files attached and
	// the actions, after those of the page itself.
	notes := reader{f: f, room: maxPageNoteBytes, rm: &controls}
	pa := newPageAnnots(f, p, m, notes, opts.Spans, w.dests)
	var annot func(int, int64, syntax.Value, bool)
	if pa != nil {
		annot = pa.annot
	}
	at := &actionHost{host: p.Obj}
	if p.Obj == 0 {
		at.host, at.at = hostPage, int64(p.Number)
	}
	scanActions(f, p.Dict(f).Get("AA"), out, at)
	// What the structure tree of a tagged PDF says of the page.
	tags, ordered := w.structure.pageTags(p, &limits)
	var headingOf func(int32) uint8
	var itemOf func(int32) (int64, bool)
	var rankOf func(int32) int32
	var paraOf func(int32) int32
	if tags != nil {
		headingOf = func(mcid int32) uint8 {
			if mcid >= 0 && int(mcid) < len(tags) {
				return tags[mcid].heading
			}
			return 0
		}
		itemOf = func(mcid int32) (int64, bool) {
			if mcid >= 0 && int(mcid) < len(tags) {
				return tags[mcid].item, tags[mcid].label
			}
			return 0, false
		}
		rankOf = ordered.rank
		// The paragraphs of the tree end paragraphs where a sentence
		// ends (layout.Options.ParaBreaksOnly).
		paraOf = func(mcid int32) int32 {
			if mcid >= 0 && int(mcid) < len(tags) {
				return tags[mcid].para
			}
			return 0
		}
	}
	// The tables of a tagged PDF that the page's content is in.
	tables := w.structure.pageTables(tags, &limits)
	var exWorker *extract.Worker
	var layWorker *layout.Worker
	if ws != nil {
		exWorker, layWorker = &ws.ex, &ws.lay
	}
	// The function that lays the page out takes of w only what it uses:
	// it is held with what it takes, for each page.
	lines, structure, stop := w.lines, w.structure, w.stop
	var drawn func(int32) bool
	if slices.ContainsFunc(tags, func(t tag) bool { return t.alt != "" }) {
		drawn = func(mcid int32) bool { return int(mcid) < len(tags) && tags[mcid].alt != "" }
	}
	res := extract.Page(f, p, extract.Options{Drawn: drawn, Words: w.lines, Rules: !e.NoRuledTables, Stop: w.stop, Annot: annot, Worker: exWorker,
		MaxDecodedBytes: w.limit, Ticket: w.ticket, MaxTextBytes: w.textLimit, TextTicket: w.textTicket, TextEnd: w.textEnd,
		InlineDicts: opts.Images != gofastcore.ImagesNone, InlineData: opts.Images == gofastcore.ImagesData,
		Use: func(c *extract.Content) {
			// The links of the page's annotations, read by now, make
			// spans only when they are asked for.
			var links []layout.Link
			if opts.Spans {
				links = pa.linksOf()
			}
			// The images that give the description of their figure: of
			// each figure, the first drawn under it. With no image blocks,
			// only those have a block, which holds the description as text.
			gives := figureImages(c.Images, tags)
			page := layout.Page{M: m, Width: width, Height: height}
			says := describedNotes(page, c, tags, gives)
			var placed func(int) bool
			noImages := opts.Images == gofastcore.ImagesNone
			if noImages && gives != nil {
				placed = func(i int) bool { return gives[i] }
			}
			// Made here, where nothing outside holds it: it stays off the heap.
			lopts := layout.Options{
				Worker: layWorker, Images: !noImages || placed != nil, Placed: placed, Lines: lines,
				Spans: opts.Spans, Links: links, Stop: stop, Heading: headingOf, Item: itemOf, Rank: rankOf,
				Para: paraOf, ParaBreaksOnly: true,
				OnPage: e.NoOffPageText, Figures: says.figures,
			}
			tables.options(tags, &lopts)
			if panicHook != nil {
				panicHook("layout")
			}
			lay = layout.Build(layout.Page{M: m, Width: width, Height: height}, c, lopts)
			if tables.drop(&lay) {
				// Tables that the page does not bear out are its text again.
				lay = layout.Build(layout.Page{M: m, Width: width, Height: height}, c, lopts)
			}
			if lay.BigGrid {
				limits.Add(boundTableCells, 1, 0)
			}
			images = len(c.Images)
			out.formulas = says.formulas
			for k, i := range lay.Images {
				if i := int(i) - len(c.Images); i >= 0 {
					mc := says.mcids[i]
					b := &lay.Blocks[k]
					b.Text, b.Origin, b.Attrs = tags[mc].alt, gofastcore.OriginNative, attributeAlt()
					lay.Styles[k].Marked = mc + 1
					controls.add(int(tags[mc].altControls))
				}
			}
			e.noteScan(out, c, &layout.Page{M: m, Width: width, Height: height}, &lay, opts, &limits)
			// The layers of a scanned page, which are given as one picture
			// (merged.go): by the blocks of their images, the paper first.
			if !noImages && (!lay.HasText || out.scan.is()) {
				groups := layerGroups(f, c, &layout.Page{M: m, Width: width, Height: height}, func(i int) corepicture.Turn { return turnOf(c.Images[i].Axes, m) })
				if len(groups) > 0 {
					blockOf := make(map[int32]int32, len(lay.Images))
					for k, i := range lay.Images {
						if i >= 0 {
							blockOf[i] = int32(k)
						}
					}
					for _, g := range groups {
						blocks := make([]int32, 0, len(g))
						for _, i := range g {
							if k, ok := blockOf[i]; ok {
								blocks = append(blocks, k)
							}
						}
						if len(blocks) == len(g) {
							out.layers = append(out.layers, blocks)
						}
					}
				}
			}
			for k, i := range lay.Images {
				if i >= 0 && int(i) < len(c.Images) {
					// The description of the figure the image is part of,
					// once for the figure.
					if gives != nil && gives[i] {
						mc := c.Images[i].MCID
						lay.Blocks[k].Text = tags[mc].alt
						controls.add(int(tags[mc].altControls))
					}
					if tags != nil {
						lay.Styles[k].Marked = c.Images[i].MCID + 1
					}
					if noImages {
						// No image blocks: the description stands where the
						// image would, as text the file keeps for a reader
						// who cannot see the figure (a note of type
						// attribute, as an annotation's /Contents is): it is
						// not drawn on the page, and it is the image's, not
						// text of the page (part.image_only, below).
						b := &lay.Blocks[k]
						b.Kind, b.Image, b.Origin = gofastcore.KindNote, nil, gofastcore.OriginNative
						b.Attrs = attributeAlt()
						continue
					}
					// An image that is a link (Image.Href).
					if img := lay.Blocks[k].Image; img != nil {
						var objs []int64
						if mc := c.Images[i].MCID; ordered != nil && mc >= 0 && int(mc) < len(ordered.elems) {
							objs = structure.linkAnnots(ordered.elems[mc])
						}
						if stopped(stop) {
							return // each image is compared with every link
						}
						img.Href = pa.imageHref(lay.Blocks[k].Loc.BBox, objs, stop)
					}
					out.images = append(out.images, imageRef{block: int32(k), obj: c.Images[i].Obj, inline: c.Images[i].Inline,
						turn: turnOf(c.Images[i].Axes, m), cut: cutOf(&c.Images[i]), fill: c.Images[i].Fill,
						dict: c.Images[i].Dict, data: c.Images[i].Data})
				}
			}
		}})
	if res.Err == extract.ErrStopped {
		lay, out.images, out.scan, out.formulas = layout.Result{}, nil, pageScan{}, nil // not whole
	}
	out.lines, out.styles, out.marks = lay.Lines, lay.Styles, lay.Marks
	out.decoded, out.pdfFonts, out.textCut = res.Decoded, res.Fonts, res.TextCut
	streamPlaces(&out.external, p.Number, res.External)
	// The files associated (/AF) with the page, with what it draws and
	// with the structure elements of its content: attached files of the
	// page, given once each by the document.
	// What bounds left out on the way is counted with them.
	associated(f, p.Dict(f).Get("AF"), out)
	assoc := res.Associated
	cut := res.AssociatedCut
	if ordered != nil {
		assoc = append(assoc, ordered.w.associated...)
		cut += ordered.w.associatedCut
	}
	for i, fs := range assoc {
		if len(out.attachments) >= maxAttachments {
			cut += len(assoc) - i
			break
		}
		out.attachments = append(out.attachments, attachment{spec: fs})
	}
	cutDoc(f, boundAttachments, int64(cut), 0)
	tables.fill(lay.Blocks, &lay, w.textLimit)
	part.Blocks = lay.Blocks
	part.Warnings = append(part.Warnings, res.Warnings...)
	// The headings that the structure tree names.
	for k := range part.Blocks {
		if b := &part.Blocks[k]; k < len(lay.Styles) && lay.Styles[k].Heading > 0 && b.Kind == gofastcore.KindParagraph && layout.PageText(b.Display) {
			setHeading(part, k, int(lay.Styles[k].Heading))
			b.Origin = gofastcore.OriginNative
		}
	}
	// The items of the lists of the tree, made into list items with
	// those found by their markers (lists.go).
	out.items = treeItems(lay.Styles, tags)
	// The identifiers of the elements of the tree, each on the first block
	// that its content begins (anchors.go).
	if tags != nil {
		var used map[string]bool
		for k := range min(len(part.Blocks), len(lay.Styles)) {
			mc := lay.Styles[k].Marked - 1
			if mc < 0 || int(mc) >= len(tags) || tags[mc].id == "" || used[tags[mc].id] {
				continue
			}
			if used == nil {
				used = map[string]bool{}
			}
			used[tags[mc].id] = true
			part.Blocks[k].Loc.Anchor = tags[mc].id
			controls.add(int(tags[mc].idControls))
		}
	}

	// What the page says outside its content: the text of its
	// annotations and the values of its form fields.
	extras, notesCut := pa.extrasOf()
	for i := range out.formulas {
		controls.add(int(out.formulas[i].controls))
	}
	extras = append(extras, out.formulas...)
	out.formulas = nil
	pa.merge(out, &limits, &notes)
	// A note of an annotation that marks text goes after the block that
	// comes before the annotation in the order of the structure tree,
	// where the tree places it (by the first content of each block).
	tagged := func(sp int64) int {
		if ordered == nil {
			return -1
		}
		before := ordered.before(w.structure.parentTree.Find(f, sp))
		best, rank := -1, int32(0)
		for k := range min(len(part.Blocks), len(out.styles)) {
			if mc := out.styles[k].Marked - 1; mc >= 0 {
				if r := ordered.rank(mc); r > 0 && r <= before && r > rank {
					best, rank = k, r
				}
			}
		}
		return best
	}
	out.addNotes(extras, tagged)
	if notesCut {
		noteWarning(part)
	}

	switch {
	case res.Err != nil:
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, res.Err.Error())
	case lay.HasText || len(extras) > 0:
		// Text drawn on the page, with a display reason or without, or
		// what an annotation or a field of the page says. What a figure
		// says an image shows is the image's: a page of images alone is
		// one whether they are described or not, and whatever
		// Options.Images is.
	case res.DecodeCut:
		// A limit left content unread (limit.exceeded): whether the page
		// has text is not known.
	case images > 0:
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, fmt.Sprintf("the page has %d images and no text", images))
	default:
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "the page has no text and no images")
	}
	warnScan(out)
	if lay.Controls > 0 && !part.Has(gofastcore.WarnTextUnmappedGlyphs) {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			fmt.Sprintf("%d characters on the page are control characters and appear as U+FFFD", lay.Controls))
	}
	controls.add(lay.Removed)
	warnCuts(part, &limits)
	// A message can quote the file: a name, part of an object.
	for i := range part.Warnings {
		part.Warnings[i].Message = cleanString(part.Warnings[i].Message)
	}
	// The scripts of the page's actions and of its annotations: stored
	// and never shown, so read as text, marked with what they are, after
	// everything else of the page.
	code, notWhole, scriptsCut := scriptBlocks(&notes, out.scripts, map[string]bool{})
	notReadWhole(&out.active, &out.unread, notWhole)
	if len(code) > 0 || scriptsCut {
		part.Blocks = append(part.Blocks, code...)
		if scriptsCut && !notesCut {
			noteWarning(part)
		}
	}
	if w, ok := controls.warning("the strings of the page"); ok {
		part.Warnings = append(part.Warnings, w)
	}
	out.scripts = nil
	out.actions = nil
}

// figureImages tells, for each image of a page, whether it gives the
// description (/Alt) of the figure, or of the formula drawn as a picture,
// of the structure tree it is part of:
// the first image drawn under each figure that has one does, so that a
// figure of several images is described once. nil when none does.
func figureImages(images []extract.Image, tags []tag) []bool {
	var gives []bool
	var seen map[int64]bool
	for i := range images {
		mc := images[i].MCID
		if mc < 0 || int(mc) >= len(tags) || tags[mc].alt == "" {
			continue
		}
		key := describedKey(tags, mc)
		if seen[key] {
			continue
		}
		if gives == nil {
			gives, seen = make([]bool, len(images)), map[int64]bool{}
		}
		seen[key] = true
		gives[i] = true
	}
	return gives
}
