package gofastpdf

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
)

// File is an open PDF file. Nothing of its pages is read until a page is
// asked for, and no page is kept once it has been handed out, so a file
// of any number of pages can be gone through in the memory that the
// file itself and a few pages take.
//
// A File is safe for use by several goroutines at once. Close it when
// done with it.
//
// The whole file is held in memory while it is open: a PDF is read from
// its end and by offsets all over it.
//
// An XPS or OpenXPS document is opened by the same functions and is a
// File like any other (see the package documentation). Format says
// which of the formats a file is.
type File struct {
	e *Extractor
	f *file.File
	// x is the document when the file is an XPS or OpenXPS document, and
	// then f and pages are not set (xps.go).
	x    *xps.Document
	opts gofastcore.Options
	name string
	size int64

	pages []file.Page
	// n is the number of pages.
	n int
	// The pages that Options.Parts and Limits.MaxParts select: the range
	// in pages, how many were asked for, and whether the limit cut them.
	lo, hi  int
	asked   int
	tooMany bool
	budget  int64 // Limits.MaxDecodedBytes, resolved
	// imageStream is the most that one stream read for an image may
	// decode to, within the room for pictures (pictureRoom).
	imageStream int64
	// textLimit is Limits.MaxTextBytes, resolved for the size of the
	// file (gofastcore.Limits.TextLimit). It bounds the outline
	// when it is read; a reading of the pages counts against a budget
	// made from it.
	textLimit int64

	once file.Once
	desc described

	// controls counts the control characters removed from the strings
	// of the document, storedControls those of the stored part.
	controls, storedControls removed

	// What reading the structure of an XPS document found (xps.go): of
	// its outline, and of its core properties.
	fixedOutlineMany, fixedStructureDamaged, fixedStructureSpent bool
	fixedPropsDamaged, fixedPropsSpent                           bool
	// fixedBadDates are the dates of the core properties that cannot be
	// read, by their keys of Metadata.Extra, where they are as written.
	fixedBadDates []string
	// fixedTitlesCut and fixedLevels are those of xps.OutlineInfo, and
	// fixedPropsCut the core properties cut (xps.Properties.Cut).
	fixedTitlesCut, fixedLevels, fixedPropsCut int

	// What the pages read through this handle have shown so far: their
	// places that hold things meant to run, those that point outside the
	// file, and those that hold content of a kind that is not read (all
	// under externalMu).
	externalMu sync.Mutex
	active     actives
	external   places
	unread     unreads
	// doctypes: of an XPS document, the document type declarations with
	// an internal subset passed over in the parts read for its pages.
	doctypes doctypeCounts
	// outside: of an XPS document, the elements that name a resource
	// outside the package, in the parts read for its pages.
	outside xps.Externals
	closed  atomic.Bool
}

// ErrClosed is returned by the methods of a File that has been closed.
var ErrClosed = errors.New("gofastpdf: the file is closed")

// Open opens the PDF file at path. opts may be nil; see the package
// documentation for what each option does. An error wraps one of the
// errors of gofastcore: ErrMalformed, ErrPasswordRequired,
// ErrWrongPassword, ErrKeyRequired, ErrUnsupported, ErrLimitExceeded,
// ErrNoPartsSelected.
func Open(path string, opts *gofastcore.Options) (*File, error) {
	return new(Extractor).Open(path, opts)
}

// OpenBytes opens a PDF file that is in memory. The data is used as it
// is, not copied: it must not change while the File is open.
func OpenBytes(data []byte, opts *gofastcore.Options) (*File, error) {
	return new(Extractor).OpenBytes(data, opts)
}

// OpenReaderAt opens a PDF file of size bytes read from r. All of it is
// read at once; r is not used after OpenReaderAt returns. Bytes handed
// over with gofastcore.OwnedBytes are read in place, as OpenBytes reads
// them, without a copy.
func OpenReaderAt(r io.ReaderAt, size int64, opts *gofastcore.Options) (*File, error) {
	return new(Extractor).OpenReaderAt(r, size, opts)
}

// Open opens the PDF file at path. See the function Open.
func (e *Extractor) Open(path string, opts *gofastcore.Options) (*File, error) {
	return e.open(context.Background(), path, opts)
}

// open is Open for Extract, which has a context: a file that has to be
// scanned for its objects, its cross-reference data being unusable, is
// given up when the context is done, with the context's error.
func (e *Extractor) open(ctx context.Context, path string, opts *gofastcore.Options) (*File, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return nil, err
	}
	f, err := e.openReaderAt(ctx, in, info.Size(), opts)
	if err != nil {
		return nil, err
	}
	if f.name == "" {
		f.name = filepath.Base(path)
	}
	return f, nil
}

// OpenReaderAt opens a PDF file of size bytes read from r. See the
// function OpenReaderAt.
func (e *Extractor) OpenReaderAt(r io.ReaderAt, size int64, opts *gofastcore.Options) (*File, error) {
	return e.openReaderAt(context.Background(), r, size, opts)
}

// openReaderAt is OpenReaderAt for Extract (open).
func (e *Extractor) openReaderAt(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*File, error) {
	if err := checkSize(size, opts); err != nil {
		return nil, err
	}
	if r == nil {
		// An extractor that only lists an embedded file may hand its
		// child no reader. That is no document, and must not be a panic.
		return nil, fmt.Errorf("%w: no input to read", gofastcore.ErrMalformed)
	}
	if data, ok := gofastcore.BytesOf(r, size); ok {
		return e.openBytes(ctx, data, opts)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(r, 0, size), data); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("reading the input: %w: %w", err, gofastcore.ErrMalformed)
	}
	return e.openBytes(ctx, data, opts)
}

// checkSize refuses an input that is larger than the limit before any
// of it is read.
func checkSize(size int64, opts *gofastcore.Options) error {
	if size < 0 {
		return fmt.Errorf("%w: negative size", gofastcore.ErrMalformed)
	}
	var limit int64
	if opts != nil {
		limit = opts.Limits.MaxInputBytes
	}
	if limit = gofastcore.ResolveLimit(limit, DefaultMaxInputBytes); size > limit {
		return fmt.Errorf("%w: the input is %d bytes and the limit is %d", gofastcore.ErrLimitExceeded, size, limit)
	}
	return nil
}

// OpenBytes opens a PDF file that is in memory. See the function
// OpenBytes.
func (e *Extractor) OpenBytes(data []byte, opts *gofastcore.Options) (*File, error) {
	return e.openBytes(context.Background(), data, opts)
}

// openBytes is OpenBytes for Extract (open).
//
// A panic while the file is opened, a defect of the library, is an
// error that says "internal error" and not the end of the process: the
// file is refused as malformed input. That covers the header of a PDF
// file, its cross-reference data and the scan for its objects where
// that is unusable, and the package of an XPS document. A panic of a
// private key that the caller gave (Options.Keys) is not one of the
// library: it reaches the caller with its own value.
func (e *Extractor) openBytes(ctx context.Context, data []byte, opts *gofastcore.Options) (opened *File, err error) {
	defer func() {
		if r := recover(); r != nil {
			if c, ok := r.(file.CallerPanic); ok {
				// A private key of the caller's panicked (Options.Keys):
				// that is no defect of this library and nothing wrong
				// with the file, and is handed on as it was raised.
				panic(c.Value)
			}
			opened, err = nil, fmt.Errorf("%w: %s while the file was opened", gofastcore.ErrMalformed, internalError(r))
		}
	}()
	if panicHook != nil {
		panicHook("open")
	}
	if opts == nil {
		opts = &gofastcore.Options{}
	}
	if err := checkSize(int64(len(data)), opts); err != nil {
		return nil, err
	}
	budget := gofastcore.ResolveLimit(opts.Limits.MaxDecodedBytes, defaultDecoded(int64(len(data))))
	stream := e.MaxStreamBytes
	switch {
	case stream > 0:
	case opts.Limits.MaxDecodedBytes < 0:
		stream = 1 << 40
	default:
		stream = maxStreamBytes
	}
	stmCache := e.ObjectStreamCacheBytes
	if stmCache <= 0 {
		stmCache = min(budget, objStmCacheBytes)
	}
	limits := file.Limits{MaxStreamBytes: min(budget, stream), ObjStmCacheBytes: stmCache, ObjCacheBytes: e.ObjectCacheBytes,
		MaxDecodedBytes: budget}
	// A document of another format that this library reads: XPS and
	// OpenXPS, which are packages and not PDF files (xps.go).
	fixed, err := openFixed(data, budget)
	// A zip archive that holds no XPS document is read as a PDF file, and
	// is refused as what it is when it is no PDF file either.
	// openFixed returns the error itself: asked for by its type, it does
	// not escape, where errors.As made it an allocation of every opening.
	noFixed, _ := err.(*noFixedError)
	if noFixed != nil {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	var inner *file.File
	var pages []file.Page
	n := 0
	if fixed != nil {
		n = len(fixed.Pages)
	} else {
		// A context that is never done has no Done channel: nothing is
		// asked of it.
		var stop func() error
		if ctx.Done() != nil {
			stop = ctx.Err
		}
		inner, err = file.OpenStop(data, limits, opts.Password, opts.Keys, stop)
		if err != nil {
			if noFixed != nil && errors.Is(err, gofastcore.ErrMalformed) {
				return nil, noFixed
			}
			return nil, err
		}
		pages = inner.Pages()
		if len(pages) == 0 {
			if noFixed != nil {
				return nil, noFixed
			}
			return nil, fmt.Errorf("%w: %w", gofastcore.ErrMalformed, file.ErrNoPages)
		}
		n = len(pages)
	}

	// The pages asked for.
	rng := opts.Parts
	if rng.First < 1 {
		rng.First = 1
	}
	if rng.Last < 0 || rng.Last != 0 && rng.First > rng.Last || rng.First > n {
		return nil, fmt.Errorf("%w: pages %d to %d of a document of %d", gofastcore.ErrNoPartsSelected, opts.Parts.First, opts.Parts.Last, n)
	}
	if rng.Last == 0 || rng.Last > n {
		rng.Last = n
	}
	f := &File{e: e, f: inner, x: fixed, opts: *opts, name: opts.Name, size: int64(len(data)), pages: pages, n: n, budget: budget, imageStream: stream,
		textLimit: opts.Limits.TextLimit(int64(len(data)))}
	f.lo, f.hi, f.asked = rng.First-1, rng.Last, rng.Last-rng.First+1
	if most := gofastcore.ResolveLimit(int64(opts.Limits.MaxParts), math.MaxInt64); int64(f.asked) > most {
		f.hi, f.tooMany = f.lo+int(most), true
	}
	return f, nil
}

// Close releases the file. The parts, pages and lines that were handed
// out stay valid. Closing twice is not an error.
func (f *File) Close() error {
	f.closed.Store(true)
	if f.f != nil {
		f.f.LetGo()
	}
	return nil
}

// NumPages returns the number of pages in the file, whatever range of
// them the options select.
func (f *File) NumPages() int { return f.n }

// Metadata returns what the file says about itself: title, author,
// dates, the program that made it. No page is read for it.
func (f *File) Metadata() gofastcore.Metadata {
	md := f.describe().meta
	md.Authors = append([]string(nil), md.Authors...)
	md.Keywords = append([]string(nil), md.Keywords...)
	if md.Extra != nil {
		extra := make(map[string]string, len(md.Extra))
		for k, v := range md.Extra {
			extra[k] = v
		}
		md.Extra = extra
	}
	return md
}

// Outline returns the bookmarks of the file, each with the page it
// points at. No page is read for it.
func (f *File) Outline() []gofastcore.OutlineItem {
	return append([]gofastcore.OutlineItem(nil), f.describe().outline...)
}

// Warnings returns what concerns the file as a whole, as the warnings
// of a Document do: that it was read through repair, that it holds
// scripts, that it points outside itself, that it holds content of a
// kind that is not read. What is known without reading a page is there
// from the start; a page that is read can add input.active_content,
// input.external_reference or input.unread_content, so the value is
// final only when every part has been produced.
func (f *File) Warnings() []gofastcore.Warning {
	d := f.describe()
	f.externalMu.Lock()
	active, external, unread, doctypes, outside := maps.Clone(f.active), maps.Clone(f.external), maps.Clone(f.unread), maps.Clone(f.doctypes), maps.Clone(f.outside)
	f.externalMu.Unlock()
	ws := f.warnings([]actives{d.active, active}, []places{d.external, external}, []unreads{d.unread, unread}, doctypes, outside)
	if w, ok := f.lockedWarning(-1); ok {
		ws = append(ws, w)
	}
	if d.outlineCut {
		ws = append(ws, gofastcore.Warning{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError,
			Message: gofastcore.TextLimitMessage(fmt.Sprintf("the outline ends after %d entries", len(d.outline)))})
	}
	return ws
}

// lockedWarning is the warning of a file that is encrypted and that no
// password or key opened, and that is read all the same, because it
// encrypts only its attached files (file.Locked): what a reader of the
// document has to know even if it looks at no attached file. n is how
// many attached files were not opened for it, when they have been gone
// through, and -1 before that.
//
// It says what the encryption dictionary says, and no more: that the
// streams are not encrypted is the default of the file, which a stream
// that names a crypt filter of its own does not follow. Such a stream
// is encrypted, was not read, and says so where it is used; the
// warning said of every such file that its pages were not encrypted
// and were read.
func (f *File) lockedWarning(n int) (gofastcore.Warning, bool) {
	if f.f == nil {
		return gofastcore.Warning{}, false
	}
	why := f.f.Locked()
	if why == nil {
		return gofastcore.Warning{}, false
	}
	msg := "the file is encrypted and was not opened: " + why.Error() +
		"; its strings are not encrypted, nor are its streams other than its attached files, but for a stream that names a crypt filter of its own: what is not encrypted was read, and such a stream was not; its attached files are encrypted and were not opened"
	if n >= 0 {
		msg += fmt.Sprintf(" (%d attached files)", n)
	}
	return gofastcore.Warning{Code: gofastcore.WarnInputUnreadContent, Severity: gofastcore.SeverityWarning, Message: cleanString(msg)}, true
}

// warnings returns the warnings of the file itself, in an order that
// does not depend on which worker found what.
//
// external are the places that point outside the file, and unread those
// that hold content of a kind that is not read, in sets that may share
// some: each counts once. doctypes are, of an XPS document, the document
// type declarations passed over in the parts read for its pages.
func (f *File) warnings(active []actives, external []places, unread []unreads, doctypes doctypeCounts, outside xps.Externals) []gofastcore.Warning {
	if f.x != nil {
		return f.fixedWarnings(outside, doctypes)
	}
	ws := f.f.Warnings()
	for i := range ws {
		ws[i].Message = cleanString(ws[i].Message)
	}
	add := func(severity gofastcore.Severity, code, message string) {
		ws = append(ws, gofastcore.Warning{Code: code, Severity: severity, Message: message})
	}
	// What the XML packets read (the XMP metadata, the XFA form) break of
	// the rules of XML, read leniently or as written, in the document's
	// one input.repaired, at severity warning, as XPS says its parts'.
	if msg := xmlNotesMessage(f.f.XMLNotes()); msg != "" {
		ws = repaired(ws, cleanString(msg))
	}
	if n := f.f.Disagree(); n > 0 {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputAmbiguous,
			fmt.Sprintf("the cross-reference table and the cross-reference stream of a hybrid section put %d objects in two places; where the table puts each was read", n))
	}
	if rebuilt, redefined := f.f.Rebuilt(); rebuilt && redefined > 0 {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputAmbiguous,
			fmt.Sprintf("the cross-reference data is unusable and %d objects are defined more than once; the last definition of each was read", redefined))
	}
	if msg := activeMessage(active...); msg != "" {
		add(gofastcore.SeverityInfo, gofastcore.WarnInputActiveContent, msg)
	}
	if msg, ok := externalMessage(external...); ok {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference, msg)
	}
	if msg := unreadMessage(unread...); msg != "" {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputUnreadContent, msg)
	}
	if how := f.f.Decrypted(); how != "" {
		add(gofastcore.SeverityInfo, gofastcore.WarnInputDecrypted, "the file was decrypted: "+how)
	}
	if w, ok := f.controls.warning("the strings of the document: its information, outline, page labels, names and attached files"); ok {
		ws = append(ws, w)
	}
	// Data after the end of the file is told where its text is, in the
	// stored part, and here when there is no such part to tell it.
	if w, ok := f.trailingData(); ok && !f.storedComes() {
		ws = append(ws, w)
	}
	return ws
}

// trailingData returns the warning that data follows the last %%EOF of
// the file, if it does.
//
// It is a warning, as go-fast-ooxml gives it: bytes that are not text
// are not in the output, and content left out is never info.
func (f *File) trailingData() (gofastcore.Warning, bool) {
	d := f.describe()
	n := d.afterEnd
	if n == 0 {
		return gofastcore.Warning{}, false
	}
	msg := fmt.Sprintf("%d bytes follow the last %%%%EOF of the file", n)
	if f.x != nil {
		msg = fmt.Sprintf("%d bytes follow the end of the archive", n)
	}
	return gofastcore.Warning{Code: gofastcore.WarnInputTrailingData, Severity: gofastcore.SeverityWarning, Message: msg}, true
}

// storedComes reports whether the document has a stored part with the
// text of the data after its end: the whole file is read, and that data
// is text.
func (f *File) storedComes() bool {
	d := f.describe()
	if f.opts.Parts != (gofastcore.PartRange{}) || f.tooMany {
		return false
	}
	for i := range d.stored {
		if d.stored[i].Attrs[gofastcore.AttrStored] == gofastcore.StoredAfterEnd {
			return true
		}
	}
	return false
}

// state is what putting parts together in page order carries from one
// part to the next: what is left of the limits on decoded bytes and on
// text, and which images have had their data.
type state struct {
	f      *File
	budget int64
	// images holds the images that have had their data, each in the
	// position it is shown in: with what their blocks say of it.
	images map[string]*givenImage
	// fileImages holds what is known of each image as the file stores it, by
	// its ID, which has no position.
	fileImages map[string]*storedImage
	// pictures is what is left for the pictures (pictureRoom), and
	// making makes their data; it is nil where no data is asked for.
	// shared is set where what the files of the pictures take is taken, at
	// the end, from what this document and the one it is embedded in share,
	// and had is what there was for them.
	pictures *pictureRoom
	shared   bool
	had      int64
	making   *pictureMaker
	// stop ends the reading of the images of a page when it holds true:
	// that of making, or where that is nil want.stop, and nil for a page
	// read by itself.
	stop *atomic.Bool
	// imagesCut and attachmentsCut are set when data was left out because
	// the budget ran out.
	imagesCut, attachmentsCut bool
	// imagesLong and attachmentsLong count what was left out because
	// one stream decodes to more than MaxStreamBytes.
	imagesLong, attachmentsLong int
	// attachmentsLocked counts the attached files that were not opened
	// because the file that encrypts them was not (lockedWarning).
	attachmentsLocked int
	// partCuts counts what bounds left out of the images of a part, and
	// unsizedDamaged the images of a part of an XPS document whose size
	// is not read because they are damaged where it is written, by ID.
	partCuts       file.Cuts
	unsizedDamaged map[string]bool

	// dec is the count of decoded bytes that this document shares with
	// the documents embedded in it and with the one it is embedded in.
	// The pages are counted in budget; the two are made to agree before
	// an embedded file is handed on and when the reading ends.
	dec *gofastcore.DecodeBudget
	// text counts the text of the document against Limits.MaxTextBytes.
	text *gofastcore.TextBudget
	// outline is the number of entries of the outline that the text
	// budget had room for, and outlineCut says that those are not all.
	outline    int
	outlineCut bool
	// unread is set when an attached file was not read because the text
	// budget was spent.
	unread bool

	// fonts are the font programs of an XPS document, and pdfFonts the
	// fonts of a PDF, that have been counted against the budget (xps.go).
	fonts    map[string]bool
	pdfFonts map[pdfFontKey]bool
	// admitted is set once a page is within the budget. embedded is set
	// for a document embedded in another, which may be listed with no
	// part (gofastcore.Validate).
	admitted, embedded bool

	// funcs reads the functions of the colour spaces of the images, each
	// once, for their data, and funcWork is what is left of
	// maxFunctionWorkAll. kindFuncs reads them for what the images are
	// (kindOfImage), which is the same whatever was read for the data.
	// They are made with the first image.
	funcs, kindFuncs *function.Reader
	funcWork         int
	// jbig2 reads the JBIG2 data of the images and of their masks.
	jbig2 jbig2Reader
	// pictureStms are the object streams counted in pictures, by key.
	pictureStms map[int64]bool
}

// newState is the state for a page read by itself: the limits apply to
// it alone.
func (f *File) newState() *state {
	_, text := gofastcore.WithTextBudgetFor(context.Background(), f.opts.Limits, f.size)
	_, dec := gofastcore.WithDecodeBudget(context.Background(), f.opts.Limits, defaultDecoded(f.size))
	room := pictureRoom{files: f.budget}
	room.from(dec)
	st := &state{f: f, budget: f.budget, dec: dec, pictures: &room, images: map[string]*givenImage{}, text: text}
	if st.makeBy(context.Background(), 1); st.making != nil {
		st.making.data = room.data
	}
	return st
}

// begin is the state for one reading of the pages in order, and the
// context that carries its budgets to the extractors of attached files.
// The budgets are this file's, or what the document it is embedded in
// has left of its own, which ctx says.
//
// The titles of the outline are taken from the text budget here, before
// any page: where a document is cut must not depend on when its outline
// happens to be read.
func (f *File) begin(ctx context.Context) (context.Context, *state) {
	st := &state{f: f, images: map[string]*givenImage{}, embedded: gofastcore.DecodeBudgetFrom(ctx) != nil}
	st.makeBy(ctx, f.workers())
	ctx, st.dec = gofastcore.WithDecodeBudget(ctx, f.opts.Limits, defaultDecoded(f.size))
	st.budget = st.dec.Left()
	if st.making != nil {
		ctx = st.roomForPictures(ctx)
	}
	ctx, st.text = gofastcore.WithTextBudgetFor(ctx, f.opts.Limits, f.size)
	d := f.describe()
	for st.outline < len(d.outline) {
		if !st.text.Take(len(d.outline[st.outline].Title)) {
			st.outlineCut = true
			break
		}
		st.outline++
	}
	if d.outlineCut && !st.outlineCut {
		// The outline was cut when it was read, at the limit of this
		// file. Nothing is left for the pages.
		st.outlineCut = true
		st.text.Exhaust()
	}
	return ctx, st
}

// pagesCut reports whether the limit on decoded bytes ended the page
// tree of a PDF before its last page.
func (f *File) pagesCut() bool { return f.f != nil && f.f.PagesCut() }

// admit takes what page out cost from the budget for decoded bytes, in
// page order. A page that costs more than is left ends the document
// before it (keep is false), at the same page whatever the number of
// workers, and cut is set. The first page of a document that is not
// embedded in another is the exception, for such a document has a part
// at least: it is read again under what is left (w, as each filled it),
// and the document holds it as far as the limit goes, says so on it, and
// ends with it.
//
// What a page costs is what its content decoded to and the fonts it is
// the first to use, against the budget of the reading, and the object
// streams it is the first to use, against what the file has left of the
// limit for what belongs to no page (file.File.Left). A page that is
// kept has what reading it did to the file done to it
// (file.File.Apply); one that is not adds nothing to the document.
func (st *state) admit(out *pageOut, w want) (keep, cut bool) {
	// What the fonts of the page were checked with is not kept with it
	// (it may hold faces read for this page alone).
	defer func() { out.asks, out.answers = nil, nil }()
	cost := out.decoded + st.newFonts(out)
	if cost <= st.budget && st.streamsFit(out) {
		st.budget -= cost
		st.admitted = true
		out.view.Charge()
		return true, false
	}
	if st.admitted || st.embedded {
		st.budget -= cost
		out.textTicket.Done()
		return false, true
	}
	w.limit = -1 // nothing
	if st.budget > 0 {
		w.limit = st.budget
	}
	w.within = true
	// Its text is wanted, also when the limit on text cut it: that limit
	// ended the document at this page, not before it.
	w.textEnd = nil
	// With the fonts the order of the pages gave it.
	w.answers = out.answers
	out.textTicket.Done()
	st.f.readPageInto(out, out.part.Number-1, w, nil)
	if stopped(w.stop) {
		return false, false // not whole: the context has ended
	}
	out.view.Charge()
	st.budget = -1
	st.admitted = true
	out.part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
		gofastcore.DecodeLimitMessage("the page is read as far as the limit goes, and what follows it is not read"))
	return true, true
}

// pastText reports whether page out comes after the page where the
// limit on text is known to end the document (want.textEnd): it is not
// put in the document, and is neither counted nor looked at, for what
// it holds depends on when it was read. It only waits to be compared
// (furnitureWindow.cut), holding nothing of the pools.
func (st *state) pastText(out *pageOut, w want) bool {
	if w.textEnd == nil {
		return false
	}
	if end := w.textEnd.Load(); end == 0 || int64(out.part.Number) <= end {
		return false
	}
	out.textTicket.Done()
	return true
}

// streamsFit reports whether the object streams that page out is the
// first to use fit what the file has left of the limit.
func (st *state) streamsFit(out *pageOut) bool {
	v := out.view
	if v == nil {
		return true
	}
	if v.Over() {
		return false
	}
	cost := v.StreamCost()
	return cost == 0 || cost <= v.Left()
}

// end closes the budgets: what this document used is taken from the
// document it is embedded in.
//
// Nothing is left running: a picture still being made, where the reading
// ended early, is given up.
func (st *state) end() {
	if st.making != nil {
		st.making.end()
	}
	st.settlePictures()
	if st.shared {
		st.budget -= st.had - st.pictures.files
	}
	st.settle()
	st.dec.Close()
	st.text.Close()
}

// settle makes the shared count of decoded bytes say what this document
// has left.
func (st *state) settle() {
	st.dec.Settle(st.budget)
}

// stored is the part for what the file holds and shows on no page:
// scripts, entries of its own in the document information, what its
// metadata packet says beyond that, fields of a form that are on no
// page. It comes after the pages and is numbered after them, and it is
// there only when the whole document was asked for and read to its end,
// and holds something or was cut by its bound, which it then says.
// ok is false when there is no such part, and whole when the limit on
// text cut it.
func (st *state) stored() (part gofastcore.Part, ok, whole bool) {
	f := st.f
	d := f.describe()
	if len(d.stored) == 0 && !d.storedCut || f.opts.Parts != (gofastcore.PartRange{}) || f.tooMany {
		return part, false, true
	}
	part = gofastcore.Part{Kind: gofastcore.PartStored, Number: f.n + 1}
	// A copy: the part is the caller's to change, and what was read is
	// read once for the file.
	part.Blocks = make([]gofastcore.Block, len(d.stored))
	for i, b := range d.stored {
		attrs := make(map[string]string, len(b.Attrs))
		for k, v := range b.Attrs {
			attrs[k] = v
		}
		b.Attrs = attrs
		part.Blocks[i] = b
	}
	if d.storedCut {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the text that the file stores and shows on no page does not fit the %d bytes the stored part holds, where a string or a stream takes room for three times its bytes until it is read; the rest is not read", maxStoredBytes))
	}
	if w, ok := f.trailingData(); ok && f.storedComes() {
		part.Warnings = append(part.Warnings, w)
	}
	if w, ok := f.storedControls.warning("the stored data"); ok {
		part.Warnings = append(part.Warnings, w)
	}
	whole = st.charge(&part, false)
	roundPart(&part)
	part.Finish()
	return part, true, whole
}

// charge takes a part from the budget for text: its name, where the
// file gives it one, and for each of its blocks the text and gofastcore.BlockCost, which is
// the rule of the shared model: a block of no text is not free.
// It reports whether all of it was there to take. If not, the part is
// cut before the block that did not fit, and says so; nothing after it
// is read. Nor is anything after a part that textCut says the limit cut
// before it was laid out.
func (st *state) charge(part *gofastcore.Part, textCut bool) bool {
	ok := st.text.Take(len(part.Name))
	if !ok {
		part.Name = ""
	}
	kept := 0
	for ok && kept < len(part.Blocks) {
		if ok = st.text.Take(blockBytes(&part.Blocks[kept])); ok {
			kept++
		}
	}
	if ok && textCut {
		// The limit cut the page before it was laid out, and said so on
		// it: nothing after it is read.
		st.text.Exhaust()
		return false
	}
	if ok {
		return true
	}
	clear(part.Blocks[kept:])
	part.Blocks = part.Blocks[:kept]
	part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
		gofastcore.TextLimitMessage("this part is cut there"))
	return false
}

// finish completes the part of one page: the name its label gives it,
// the label its blocks are given (labelPlaces), and the IDs and data of
// its images. It returns false where the context ended the page's reading.
func (st *state) finish(out *pageOut) (whole bool) {
	part := &out.part
	if label := st.f.describe().label; label != nil {
		name := label(part.Number - 1)
		if name != "" && name != strconv.Itoa(part.Number) {
			part.Name = name
		}
		out.label = name
		if len(name) > maxPageLabelBytes {
			st.partCuts.Add(boundPageLabel, 1, int64(len(name)))
			out.label = ""
		}
	}
	inline := 0
	plans, layer := planLayers(out)
	for _, ref := range out.images {
		if stopped(st.stop) {
			return false
		}
		st.image(out, ref, &inline, layer[ref.block])
	}
	if plans != nil {
		st.mergeLayers(out, plans)
	}
	// The object streams that reading the images used, which the page
	// is the first to use, are charged with the page's.
	out.view.Charge()
	if n := len(st.unsizedDamaged); n > 0 {
		msg := "the beginning of 1 image on the page, where its size is written, cannot be read; it is given no size"
		if n > 1 {
			msg = fmt.Sprintf("the beginnings of %d images on the page, where their sizes are written, cannot be read; they are given no size", n)
		}
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged, msg)
		clear(st.unsizedDamaged)
	}
	warnCuts(part, &st.partCuts)
	return !stopped(st.stop) && (out.view == nil || !out.view.GaveUp())
}

// labelPlaces gives every place on the part of a page the page's label
// (Loc.PageLabel), the label the file states for it (/PageLabels), as
// pageLabels writes it: each block's and each row's and column's of a
// table. It is done when the part is complete, before it is charged,
// since the blocks are joined, split and made anew until then (lists,
// notes, headings). A page with no label, or one longer than
// maxPageLabelBytes, gives none.
func labelPlaces(part *gofastcore.Part, label string) {
	if label == "" {
		return
	}
	for i := range part.Blocks {
		b := &part.Blocks[i]
		b.Loc.PageLabel = label
		if t := b.Table; t != nil {
			for j := range t.RowLocs {
				t.RowLocs[j].PageLabel = label
			}
			for j := range t.ColLocs {
				t.ColLocs[j].PageLabel = label
			}
		}
	}
}

// note keeps what a page that was read says about the file.
func (f *File) note(out *pageOut) {
	if len(out.active) > 0 || len(out.external) > 0 || len(out.unread) > 0 || len(out.doctypes) > 0 || len(out.outside) > 0 {
		f.externalMu.Lock()
		f.active.addAll(out.active)
		f.external.addAll(out.external)
		f.unread.addAll(out.unread)
		f.doctypes.Merge(out.doctypes)
		f.outside.Merge(out.outside)
		f.externalMu.Unlock()
	}
}

// namedDests returns the destinations whose names become anchors: with
// Options.Spans, which gives the links that point at them; nil without.
// Reading every named destination of a file takes as long as some pages
// of it, and without the links the page and the box of a block say
// where it is (anchors.go).
func (f *File) namedDests() *destinations {
	if !f.opts.Spans {
		return nil
	}
	return f.describe().dests
}

// prepare reads what the pages need of the whole document, and returns the
// error of ctx if that ended it.
func (f *File) prepare(ctx context.Context) error {
	if f.describeFor(ctx); ctx.Err() != nil {
		return ctx.Err()
	}
	if d := f.namedDests(); d != nil {
		// Read here, where the context ends it, for those who use them.
		v := f.f.View()
		v.StopBy(ctx)
		d.on(v).named(1)
	}
	return ctx.Err()
}

// pageLimit is the most that one page may decode to: for a PDF the lower
// of extract.MaxPageDecoded and the limit on decoded bytes, for an XPS document
// the limit (xps.Document.ReadPage).
func (f *File) pageLimit() int64 {
	if f.x != nil {
		return f.budget
	}
	return min(extract.MaxPageDecoded, f.budget)
}

// readPage reads the page with index i, from 0, of the file. A page of
// a PDF is read through a view of the file of its own (pageOut.view).
func (f *File) readPage(i int, w want, ws *workState) (out pageOut) {
	f.readPageInto(&out, i, w, ws)
	return out
}

// readPageInto is readPage, into out, whatever out held before.
func (f *File) readPageInto(out *pageOut, i int, w want, ws *workState) {
	if w.limit == 0 {
		w.limit = f.pageLimit()
	}
	w.textLimit = f.textLimit
	if f.x != nil {
		f.e.fixedPage(out, f, i, w, ws)
		return
	}
	v, p := f.f.View(), &f.pages[i]
	if w.within {
		v.Within(f.f.Left())
	}
	if stop := w.stop; stop != nil {
		// A page that is given up gives up the scan of the file that it
		// may have set off, for an object the cross-reference data gets
		// wrong.
		v.StopBy((*pageStop)(stop))
	}
	f.e.page(out, v, p, &f.opts, w, ws)
	out.view = v
}

// workers is how many pages are read at a time, and how many pictures
// are made beside them.
func (f *File) workers() int {
	if f.opts.Workers > 0 {
		return f.opts.Workers
	}
	return runtime.GOMAXPROCS(0)
}

// each reads the selected pages and calls fn with each in page order,
// until fn returns false. Several pages are read at a time, and no more
// than a few are held that fn has not had yet. It returns the error of
// ctx if that ended it.
//
// w is filled with what the pages are read with, so that fn can read a
// page again in the same way (state.admit).
//
// The pages read side by side decode, all together, no more than budget
// at once, besides the first that has not been handed to fn
// (extract.Pool). In the same way they collect no more than text of
// text, counted as the limit on text counts it, which a page holds
// until its text is counted (pageOut.textTicket): what they hold at once
// follows the limits whatever the number of workers, and where the
// limits cut the document is decided in page order, as each page alone
// is cut by the same bounds.
//
// out is fn's until fn returns, and no longer: the next page is read
// into it. What fn keeps of a page it copies (furnitureWindow.push).
func (f *File) each(ctx context.Context, wp *want, budget, text int64, fn func(out *pageOut) bool) error {
	pages := f.hi - f.lo
	// The links of the pages go where the destinations say: for spans,
	// and for an image that is a link (Image.Href), which is given
	// whatever Options.Spans says.
	wp.dests = f.describe().dests
	wp.structure = f.describe().structure
	workers := min(f.workers(), pages)

	// The page being read is abandoned when the context ends.
	var stop atomic.Bool
	var textEnd atomic.Int64
	wp.stop, wp.textEnd = &stop, &textEnd
	making := wp.making
	w := *wp
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() { stop.Store(true) })()

	// The fonts of an XPS document, decided in page order.
	var fonts xps.Ledger
	if workers <= 1 {
		var ws workState
		defer ws.release()
		// One for all the pages, each read into it in turn.
		out := new(pageOut)
		for i := range pages {
			if err := ctx.Err(); err != nil {
				return err
			}
			making.page()
			f.readPageInto(out, f.lo+i, w, &ws)
			making.leave()
			if err := ctx.Err(); err != nil {
				return err
			}
			f.settleFonts(&fonts, out, w) // may read the page again
			if err := ctx.Err(); err != nil {
				return err
			}
			if out.textCut {
				extract.EndText(&textEnd, out.part.Number)
			}
			if !fn(out) {
				return ctx.Err()
			}
		}
		return nil
	}

	// A feeder hands the pages to the workers in order and queues, in the
	// same order, the place each result will arrive at. The queue is
	// bounded, so the workers cannot run far ahead of fn.
	type job struct {
		page int
		out  chan pageOut
	}
	var pool *extract.Pool
	if f.x == nil {
		pool = extract.NewPool(max(budget, 0), f.lo)
		if making != nil {
			pool.Waits, pool.GoesOn = making.leave, making.page
		}
		defer pool.Close()
		defer context.AfterFunc(ctx, pool.Close)()
	}
	texts := extract.NewPool(max(text, 0), f.lo)
	if making != nil {
		texts.Waits, texts.GoesOn = making.leave, making.page
	}
	defer texts.Close()
	defer context.AfterFunc(ctx, texts.Close)()
	jobs := make(chan job)
	queue := make(chan chan pageOut, 2*workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var ws workState
			defer ws.release()
			// One for the pages of this worker: each is sent on as a copy.
			out := new(pageOut)
			for j := range jobs {
				w := w
				w.ticket, w.textTicket = pool.Ticket(j.page), texts.Ticket(j.page)
				making.page()
				f.readPageInto(out, j.page, w, &ws)
				making.leave()
				out.textTicket = w.textTicket
				j.out <- *out
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(jobs)
		defer close(queue)
		for i := range pages {
			out := make(chan pageOut, 1)
			select {
			case queue <- out:
			case <-ctx.Done():
				return
			}
			select {
			case jobs <- job{f.lo + i, out}:
			case <-ctx.Done():
				return
			}
		}
	}()
	// Nothing is left running when each returns.
	defer wg.Wait()
	defer cancel()

	head := f.lo
	// One for all the pages, each received into it in turn.
	out := new(pageOut)
	for next := range queue {
		select {
		case *out = <-next:
		case <-ctx.Done():
			return ctx.Err()
		}
		head++
		f.settleFonts(&fonts, out, w)
		// Said before the pages that wait for the pools go on, so that
		// they see it (extract.Options.TextEnd).
		if out.textCut {
			extract.EndText(&textEnd, out.part.Number)
		}
		pool.Head(head)
		texts.Head(head)
		if err := ctx.Err(); err != nil {
			return err
		}
		if !fn(out) {
			return ctx.Err()
		}
	}
	return ctx.Err()
}

// settleFonts checks the fonts that a page of an XPS document was given,
// in page order (xps.Document.Settle): a page given other fonts than
// the order of the pages gives it is read again with those. out keeps
// them, for a page read again later (state.admit).
func (f *File) settleFonts(l *xps.Ledger, out *pageOut, w want) {
	if f.x == nil {
		return
	}
	answers, same := f.x.Settle(l, out.asks)
	if same {
		out.answers = answers
		return
	}
	// The page is the head: it holds nothing of the pools.
	out.textTicket.Done()
	w.ticket, w.textTicket, w.answers = nil, nil, answers
	f.readPageInto(out, out.part.Number-1, w, nil)
}

// Parts returns the parts of the selected pages, one at a time and in
// page order. Several pages are read at a time (Options.Workers), a few
// ahead of the one being handed out, and none is kept after it has been
// handed out.
//
// A part is never an error: a page that cannot be read is a part with
// part.failed. The error is not nil once, at the end, when the parts
// could not all be produced: the context ended, or a limit of
// Options.Limits was reached (ErrLimitExceeded). The part that comes
// with an error is empty.
//
// The parts are those of Document. Stopping the loop early stops the
// reading.
func (f *File) Parts(ctx context.Context) iter.Seq2[gofastcore.Part, error] {
	return func(yield func(gofastcore.Part, error) bool) {
		if f.closed.Load() {
			yield(gofastcore.Part{}, ErrClosed)
			return
		}
		if err := f.prepare(ctx); err != nil {
			yield(gofastcore.Part{}, err)
			return
		}
		ctx, st := f.begin(ctx)
		defer st.end()
		var limit error
		last, stopped := 0, false
		// Each page is compared with the pages around it before it is
		// handed on (furniture.go).
		win := furnitureWindow{ctx: ctx, titles: titlesByPage(f.describe().outline), dests: f.namedDests()}
		emit := func(out *pageOut) bool {
			// What the handle says of the file follows the parts it has
			// handed out, not the pages that wait to be compared.
			out.view.Apply()
			f.note(out)
			labelPlaces(&out.part, out.label)
			whole := st.charge(&out.part, out.textCut)
			out.textTicket.Done()
			if !st.deliver(&out.part, out.shown) {
				win.ended = true
				return false
			}
			if !yield(out.part, nil) {
				stopped = true
				return false
			}
			if !whole {
				limit = fmt.Errorf("%w: %s", gofastcore.ErrLimitExceeded,
					gofastcore.TextLimitMessage(fmt.Sprintf("page %d is cut there and what follows it is not read", out.part.Number)))
			}
			return whole
		}
		w := want{making: st.making}
		err := f.each(ctx, &w, st.budget, st.text.Left(), func(out *pageOut) bool {
			if st.pastText(out, w) {
				return win.push(out, emit)
			}
			if st.making == nil {
				st.stop = w.stop
			}
			keep, cut := st.admit(out, w)
			if keep {
				if !st.finish(out) {
					return false
				}
				last = out.part.Number
			}
			if cut {
				limit = fmt.Errorf("%w: %s", gofastcore.ErrLimitExceeded,
					gofastcore.DecodeLimitMessage(fmt.Sprintf("what follows page %d is not read", last)))
			}
			return keep && win.push(out, emit) && !cut
		})
		if err == nil && !stopped {
			if win.flush(emit); win.ended {
				err = ctx.Err()
			}
		}
		if !stopped && err == nil && limit == nil && !f.pagesCut() {
			// What the file holds and shows on no page comes last.
			if part, ok, whole := st.stored(); ok {
				if !yield(part, nil) {
					return
				}
				if !whole {
					limit = fmt.Errorf("%w: %s", gofastcore.ErrLimitExceeded,
						gofastcore.TextLimitMessage("what the file stores is cut there"))
				}
			}
		}
		switch {
		case stopped:
		case err != nil:
			yield(gofastcore.Part{}, err)
		case limit != nil:
			yield(gofastcore.Part{}, limit)
		case f.pagesCut():
			yield(gofastcore.Part{}, fmt.Errorf("%w: %s", gofastcore.ErrLimitExceeded,
				gofastcore.DecodeLimitMessage(fmt.Sprintf("the page tree is read to page %d; the pages after it are not read", f.n))))
		case f.tooMany:
			yield(gofastcore.Part{}, fmt.Errorf("%w: %d pages were asked for and the limit is %d; the pages after it are not read",
				gofastcore.ErrLimitExceeded, f.asked, f.hi-f.lo))
		}
	}
}

// Page is one page of an open file.
type Page struct {
	f *File
	p *file.Page // nil for a page of an XPS document
	n int        // its number, from 1
}

// Page returns page n of the file, the first being 1. Any page of the
// file can be asked for, whatever range the options select. Nothing is
// read until a method of the page is called.
func (f *File) Page(n int) (*Page, error) {
	if f.closed.Load() {
		return nil, ErrClosed
	}
	if n < 1 || n > f.n {
		return nil, fmt.Errorf("%w: page %d of a document of %d", gofastcore.ErrNoPartsSelected, n, f.n)
	}
	if f.x != nil {
		return &Page{f: f, n: n}, nil
	}
	return &Page{f: f, p: &f.pages[n-1], n: n}, nil
}

// Number returns the number of the page in its file, from 1.
func (p *Page) Number() int { return p.n }

// Part reads the page and returns its part, as Document and Parts give
// it. A page that cannot be read is a part with part.failed, not an
// error; the error is ErrClosed after Close.
//
// A page read by itself knows nothing of the pages before it. With
// Options.Images at ImagesData, each image therefore has its data on
// the first block that shows it on this page, also when an earlier page
// shows it too, where Document and Parts give the data once for the
// document. The limits on decoded bytes and on text apply to the page
// by itself. And it is compared with no other page: it has no running
// headers or footers but those it declares (artifacts of pagination in
// its margins), no paragraph of it continues the page before, its
// headings are found by the type of this page alone, and a hyphen at the
// end of a line is the line break's only if this page has the word whole.
func (p *Page) Part() (gofastcore.Part, error) {
	out, err := p.read(want{})
	return out.part, err
}

func (p *Page) read(w want) (pageOut, error) {
	f := p.f
	if f.closed.Load() {
		return pageOut{}, ErrClosed
	}
	// The links of the pages go where the destinations say: for spans,
	// and for an image that is a link (Image.Href), which is given
	// whatever Options.Spans says.
	w.dests = f.describe().dests
	w.structure = f.describe().structure
	// The page is read as far as what the file has left of the limit
	// goes, and what reading it did is done to the file.
	w.within = true
	out := f.readPage(p.n-1, w, nil)
	// Its fonts, as for the first page of a document.
	var fonts xps.Ledger
	f.settleFonts(&fonts, &out, w)
	st := f.newState()
	st.finish(&out)
	st.deliver(&out.part, out.shown)
	out.view.Apply()
	// Its headings, by the type of this page alone.
	var s sizes
	s.add(&out.part, out.styles)
	if hyphened(out.styles) {
		words := wordSet{on: true}
		words.add(&out.part, out.styles)
		words.join(&out.part, out.styles)
	}
	notes(&out.part, out.styles, out.marks, &s)
	lists(&out.part, out.styles, out.items)
	headings(&out.part, out.styles, &s, titlesByPage(f.describe().outline)[out.part.Number])
	nameAnchors(context.Background(), &out.part, f.namedDests().named(out.part.Number))
	nameAnchors(context.Background(), &out.part, out.anchors)
	labelPlaces(&out.part, out.label)
	st.charge(&out.part, out.textCut)
	f.note(&out)
	return out, nil
}

// Document reads the selected pages and returns the whole document, as
// Extract does: the parts, and with them the document information, the
// outline, the attached files and the warnings of the file.
func (f *File) Document(ctx context.Context) (*gofastcore.Document, error) {
	if f.closed.Load() {
		return nil, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := f.prepare(ctx); err != nil {
		return nil, err
	}
	doc := gofastcore.New(f.Format())
	doc.Source.Name, doc.Source.MIME, doc.Source.Size = f.name, f.mime(), f.size
	doc.Parts = make([]gofastcore.Part, 0, f.hi-f.lo)

	// The parts are put together in page order, and the budget for
	// decoded bytes is charged in that order, so where a document is cut
	// does not depend on how the workers were scheduled.
	// So is the budget for text, after the titles of the outline.
	ctx, st := f.begin(ctx)
	defer st.end()
	var attachments []attachment
	// The pictures of the parts, which are made while the pages are read.
	var shown [][]shownImage
	spent := false
	var active actives
	var external places
	var unread unreads
	var doctypes doctypeCounts
	var outside xps.Externals
	last, cut := 0, 0
	// Each page is compared with the pages around it before it is put
	// in the document (furniture.go).
	win := furnitureWindow{ctx: ctx, titles: titlesByPage(f.describe().outline), dests: f.namedDests()}
	// What a page says of the file is taken when the page is put in the
	// document, not before: a page that waits to be compared and is not
	// put in it, past where the limit on text ends the document, adds
	// nothing.
	emit := func(out *pageOut) bool {
		labelPlaces(&out.part, out.label)
		whole := st.charge(&out.part, out.textCut)
		out.textTicket.Done()
		if !whole {
			cut = out.part.Number
		}
		doc.Parts = append(doc.Parts, out.part)
		if len(out.shown) > 0 {
			shown = append(shown, make([][]shownImage, len(doc.Parts)-len(shown))...)
			shown[len(doc.Parts)-1] = out.shown
		}
		out.view.Apply()
		f.note(out)
		active.addAll(out.active)
		external.addAll(out.external)
		unread.addAll(out.unread)
		doctypes.Merge(out.doctypes)
		outside.Merge(out.outside)
		attachments = append(attachments, out.attachments...)
		return whole
	}
	w := want{making: st.making}
	err := f.each(ctx, &w, st.budget, st.text.Left(), func(out *pageOut) bool {
		if st.pastText(out, w) {
			return win.push(out, emit)
		}
		if st.making == nil {
			st.stop = w.stop
		}
		keep, cut := st.admit(out, w)
		spent = spent || cut
		if !keep {
			return false
		}
		if !st.finish(out) {
			return false
		}
		last = out.part.Number
		return win.push(out, emit) && !cut
	})
	if err != nil {
		return nil, err
	}
	win.flush(emit)
	for i, s := range shown {
		if !st.deliver(&doc.Parts[i], s) {
			return nil, ctx.Err()
		}
	}
	st.settlePictures() // what is left is for the attached files

	d := f.describe()
	if !spent && cut == 0 && !f.pagesCut() {
		if part, ok, whole := st.stored(); ok {
			if !whole {
				cut = part.Number
			}
			doc.Parts = append(doc.Parts, part)
		}
	}
	doc.Metadata, doc.Outline = f.Metadata(), f.Outline()[:st.outline]
	st.attach(ctx, doc, append(append([]attachment(nil), d.attachments...), attachments...))
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	doc.Warnings = append(f.warnings([]actives{d.active, active}, []places{d.external, external}, []unreads{d.unread, unread}, doctypes, outside), doc.Warnings...)
	if w, ok := f.lockedWarning(st.attachmentsLocked); ok {
		doc.Warnings = append(doc.Warnings, w)
	}
	if f.tooMany {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("%d pages were asked for and the limit is %d; the pages after it are not read", f.asked, f.hi-f.lo))
	}
	if spent {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(fmt.Sprintf("what follows page %d is not read", last)))
	}
	if st.attachmentsCut {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("some attached files were not extracted"))
	}
	if st.imagesCut {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("the data of some images is not included"))
	}
	if st.attachmentsLong > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("attached files that decode to more than the limit of %d bytes for one stream were not extracted (%d files)", f.f.Limits().MaxStreamBytes, st.attachmentsLong))
	}
	if st.imagesLong > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("images that decode to more than the limit of %d bytes for one stream were not given their data (%d images)", f.imageStream, st.imagesLong))
	}
	if st.outlineCut {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.TextLimitMessage(fmt.Sprintf("the outline ends after %d entries", st.outline)))
	}
	if cut > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.TextLimitMessage(fmt.Sprintf("part %d is cut there and what follows it is not read", cut)))
	}
	if st.unread {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.TextLimitMessage("some attached files were not read"))
	}

	return doc, nil
}

// xmlNotesMessage words what the XML packets read break of the rules of
// XML, each kind named by what it is: "the XMP metadata: 1 place breaks
// the rules of XML, read as written: 1 attribute given twice in one tag".
// The document type declarations passed over come first, then the
// places read leniently, as go-fast-xml words them.
func xmlNotesMessage(notes []file.XMLNotes) string {
	var all []string
	for _, n := range notes {
		var said []string
		if msg := xmlscan.InternalSubsetMessage(n.Doctypes); msg != "" {
			said = append(said, msg)
		}
		if n.Lenient == 1 {
			said = append(said, "1 place where the markup is not well formed read leniently (for example, an end tag that does not match the element open)")
		} else if n.Lenient > 1 {
			said = append(said, fmt.Sprintf("%d places where the markup is not well formed read leniently (for example, an end tag that does not match the element open)", n.Lenient))
		}
		if msg := n.Malformed.Message(); msg != "" {
			said = append(said, msg)
		}
		if len(said) > 0 {
			all = append(all, n.Label+": "+strings.Join(said, "; "))
		}
	}
	return strings.Join(all, "; ")
}

// pageStop is the flag of a page that is given up (want.stop) as a
// file.Stopper: a view is given it with no allocation, where a function
// that looks at the flag is one for every page.
type pageStop atomic.Bool

func (s *pageStop) Err() error {
	if (*atomic.Bool)(s).Load() {
		return errGivenUp
	}
	return nil
}

// errGivenUp ends what a page that was given up had set off in the
// file (file.StopBy). It is never returned: what such a page read is
// thrown away.
var errGivenUp = errors.New("the page was given up")
