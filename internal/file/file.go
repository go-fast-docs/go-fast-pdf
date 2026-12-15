// Package file reads the structure of a PDF file: the cross-reference
// data, the objects, the streams and the page tree.
//
// A File is immutable after Open and safe for use from many goroutines.
// It holds the whole input in memory and parses objects on first use.
package file

import (
	"bytes"
	"crypto"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Limits bounds what a file can make the reader do. Every quantity that
// the file's content controls has one.
type Limits struct {
	// MaxStreamBytes is the largest size one stream may decode to. A
	// longer stream is cut there.
	MaxStreamBytes int64
	// MaxObjects is the highest object number accepted.
	MaxObjects int
	// MaxPages is the largest number of pages read from the page tree.
	MaxPages int
	// MaxNesting bounds the nesting of arrays and dictionaries.
	MaxNesting int
	// MaxXRefSections bounds the chain of cross-reference sections.
	MaxXRefSections int
	// ObjStmCacheBytes is the budget for decoded object streams.
	ObjStmCacheBytes int64
	// ObjCacheBytes is the budget for parsed objects: the bytes each was
	// read from, and 64 for each of its values (objSlot.cost). When more
	// than that is kept, all of it is let go and the keeping starts
	// afresh; an object parsed for the fourth time (keepAfter) is kept
	// from then on, beside it, up to pinTimes (4) times ObjCacheBytes:
	// past that, such an object is kept as any other.
	ObjCacheBytes int64
	// PageReadBytes and FileReadBytes bound what reading objects takes,
	// counted as ObjCacheBytes is: of one page, or of what is read once
	// for the file, 256 times the size of the file besides, and no more
	// than MaxDecodedBytes where that is more than PageReadBytes; of one
	// reading of the document, and of the opening of the file, 1,024
	// times the size of the file besides (reads).
	PageReadBytes, FileReadBytes int64
	// ReadsLeft is, for a document embedded in another, what that has
	// left of its own FileReadBytes, which this one takes what it reads
	// from too; nil for none.
	ReadsLeft *atomic.Int64
	// MaxDecodedBytes bounds what belongs to no page: what the object
	// streams decode to, each counted the first time it is decoded, and
	// what the pages of the page tree take to be held (PageCost). Past
	// it no object stream is decoded and the page tree is read no
	// further, with limit.exceeded. 0 means no limit.
	MaxDecodedBytes int64
}

// DefaultLimits returns the limits used when none are given.
func DefaultLimits() Limits {
	return Limits{
		MaxStreamBytes: 64 << 20,
		// The most indirect objects the format allows a file to have
		// (ISO 32000-1, Annex C).
		MaxObjects:       8388607,
		MaxPages:         1 << 20,
		MaxNesting:       syntax.DefaultMaxDepth,
		MaxXRefSections:  1024,
		ObjStmCacheBytes: 64 << 20,
		ObjCacheBytes:    4 << 20,
		PageReadBytes:    128 << 20,
		FileReadBytes:    1 << 30,
	}
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxStreamBytes <= 0 {
		l.MaxStreamBytes = d.MaxStreamBytes
	}
	if l.MaxObjects <= 0 {
		l.MaxObjects = d.MaxObjects
	}
	if l.MaxPages <= 0 {
		l.MaxPages = d.MaxPages
	}
	if l.MaxNesting <= 0 {
		l.MaxNesting = d.MaxNesting
	}
	if l.MaxXRefSections <= 0 {
		l.MaxXRefSections = d.MaxXRefSections
	}
	if l.ObjStmCacheBytes <= 0 {
		l.ObjStmCacheBytes = d.ObjStmCacheBytes
	}
	if l.ObjCacheBytes <= 0 {
		l.ObjCacheBytes = d.ObjCacheBytes
	}
	if l.PageReadBytes <= 0 {
		l.PageReadBytes = d.PageReadBytes
	}
	if l.FileReadBytes <= 0 {
		l.FileReadBytes = d.FileReadBytes
	}
	return l
}

// Entry kinds of the cross-reference data.
const (
	// entryMissing: no cross-reference section mentions the object. It
	// is the zero value. The object may still be in the file; see
	// recovered.
	entryMissing = iota
	// entryFree: a section says the object is free, that is, deleted.
	entryFree
	entryOffset
	entryCompressed
)

// entry says where one object is: at a byte offset, or at an index
// inside an object stream.
type entry struct {
	off  int64 // byte offset, or the object stream's number
	idx  int32 // index inside the object stream
	gen  uint16
	kind uint8
}

// File is an opened PDF file, or a view of one (View): what is shared by
// the file and its views is in core, and a view has a log of its own.
// reads is the account of what is read through it.
type File struct {
	*core
	log   *Log
	reads *reads
}

// core is the file, which its views share.
type core struct {
	// root is the File with no log: the file itself.
	root   *File
	data   []byte
	base   int64 // where data begins in the input (the %PDF- header, or 0)
	limits Limits
	xref   []entry
	// far holds the entries of objects whose numbers are far beyond the
	// number of entries set (dense): one entry numbered in the millions
	// must not make a table of millions. An object is in xref or in far,
	// never both; one of far is not cached in objs. set counts the
	// entries set.
	far     map[int64]entry
	set     int
	trailer syntax.Value
	objCache
	enc *decrypter
	// stop, while a file is opened, says whether the reading was given
	// up (OpenStop): it is asked while the file is scanned.
	stop func() error
	// rebuilding is set while the file is opened by a scan (rebuild).
	rebuilding bool
	// password is what the caller gave to open an encrypted file, and
	// keys the private keys for a file encrypted for a certificate.
	password string
	keys     []crypto.Decrypter
	// decrypted says how the file was decrypted (Decrypted).
	decrypted string
	encObj    int64 // object number of the encryption dictionary, -1 if none
	// xrefStms is where the cross-reference streams begin that the
	// cross-reference data of the file was read from: the objects that
	// are not encrypted in an encrypted file (isXRefStm). It is made
	// while the file is opened, and read after that.
	xrefStms []int64
	stms     objStmCache
	// left is what is left of Limits.MaxDecodedBytes (charge). chargeMu
	// is held while the file is charged for object streams and while
	// what views read is done to it (Apply).
	left     atomic.Int64
	chargeMu sync.Mutex
	pages    []Page
	// pagesCut is set when Limits.MaxDecodedBytes ended the page tree
	// before its last page (PagesCut).
	pagesCut bool
	rec      recovery
	// bounds are the places that the cross-reference data gives, in
	// order: where an object it leads to ends at the latest (parseAtCut).
	bounds tableBounds
	// ends is where the endstream keywords of the file are, found when a
	// stream first has to be ended by its keyword (rawBounds).
	ends endstreams
	// rebuilt and redefined describe a file read by scanning; see
	// Rebuilt.
	rebuilt   bool
	redefined int
	// hybrid holds, while the cross-reference stream of a hybrid section
	// is read, where the section's table puts each object it has in use;
	// disagree counts the objects the stream puts elsewhere (Disagree).
	hybrid map[int64]entry
	// xmlNotes are what the XML packets read break of the rules of XML,
	// by packet (NoteXML), under mu.
	xmlNotes map[string]*xmlNoted
	disagree int

	mu sync.Mutex
	// warnings are the problems of the file, by their code (Warn).
	warnings map[string]*codeWarnings
	counted  int
	// cuts counts what fixed bounds left out of the document (Cut).
	cuts Cuts

	// Cache holds values derived from the file by other packages, such as
	// parsed fonts, keyed by them.
	Cache sync.Map
}

// objCache is what is kept of the objects read, all of it: what is kept
// of them and counted for them goes here, so that resetObjects, which
// makes the whole of it afresh, cannot leave a part behind.
type objCache struct {
	objs []objCell
	// farCells are the cells of the objects of far, made as they are
	// read: such an object is kept once it is parsed for the
	// keepAfter-th time, and not before.
	farCells sync.Map // object number -> *objCell
	// pinned is the estimated size of the objects kept for the rest of
	// the reading (keepAfter): pinTimes times ObjCacheBytes at most.
	pinned atomic.Int64
	// kept is the estimated size of what objs holds, and letGo is set
	// while it is being emptied. filled are the numbers of the objects
	// held, so that emptying it clears those and not every slot of a
	// file of many objects.
	kept     atomic.Int64
	letGo    atomic.Bool
	filledMu sync.Mutex
	filled   []int64
}

// resetObjects lets go of every object read and makes room for those of
// the cross-reference data as it is now. It is for the opening of the
// file, which one goroutine does, and is called whenever what an object
// is can have changed: the cross-reference data is complete, or is made
// of a scan, or the encryption is set up.
func (f *File) resetObjects() {
	f.objCache = objCache{
		objs:   make([]objCell, len(f.xref)),
		filled: make([]int64, 0, min(len(f.xref), 256)),
	}
}

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", gofastcore.ErrMalformed, fmt.Sprintf(format, args...))
}

// Open reads the cross-reference data and the page tree of a PDF held in
// memory. data must not be modified afterwards.
//
// A file whose cross-reference data cannot be used is read by finding
// its objects directly; such a file carries an input.repaired warning.
func Open(data []byte, limits Limits) (*File, error) {
	return OpenPassword(data, limits, "")
}

// OpenPassword is Open for a file that may be encrypted. The password is
// tried as the user password and as the owner password; the empty user
// password, which opens most encrypted files, is always tried too.
//
// An encrypted file that the password does not open is
// ErrPasswordRequired when no password was given and ErrWrongPassword
// otherwise. Nothing is decrypted with a key that was not checked. A
// file that encrypts only its attached files is opened all the same,
// and those are not decoded (Locked).
func OpenPassword(data []byte, limits Limits, password string) (*File, error) {
	return OpenKeys(data, limits, password, nil)
}

// OpenKeys is OpenPassword with private keys as well, for a file
// encrypted for a certificate (the public-key security handler). Such a
// file that none of the keys opens is ErrKeyRequired.
func OpenKeys(data []byte, limits Limits, password string, keys []crypto.Decrypter) (*File, error) {
	return OpenStop(data, limits, password, keys, nil)
}

// OpenStop is OpenKeys that can be given up: stop, when not nil, is
// asked while a file whose cross-reference data is unusable is scanned
// for its objects, once for every few of them and before each object
// stream the scan decodes, and so while the file is scanned for an
// object that its cross-reference data gets wrong, the objects of the
// page tree included. The error it returns ends the reading and is
// returned. A context's Err is such a function.
func OpenStop(data []byte, limits Limits, password string, keys []crypto.Decrypter, stop func() error) (*File, error) {
	limits = limits.withDefaults()
	// Offsets count from the %PDF- header, which need not be the first
	// byte of the file. Some files with leading bytes count from the
	// start of the file all the same, so both are tried.
	header := headerOffset(data)
	bases := []int{header}
	if header != 0 {
		bases = append(bases, 0)
	}
	var first error
	for _, base := range bases {
		f := newFile(data[base:], int64(base), limits, password, keys)
		f.stop = stop
		err := f.load()
		if err == nil && f.rec.gaveUp == nil {
			// The page tree is read while the stop still holds: an object
			// of it that the cross-reference data gets wrong sets off a
			// scan of the file, which it ends.
			f.finish()
		}
		f.stop = nil
		if f.rec.gaveUp != nil {
			// The file was scanned for an object that its cross-reference
			// data gets wrong, and that was given up: what was read
			// without it is not the file, whether it could be read or not.
			return nil, f.rec.gaveUp
		}
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, gofastcore.ErrMalformed) {
			return nil, err // unsupported encryption and the like
		}
		if first == nil {
			first = err
		}
	}
	f := newFile(data[header:], int64(header), limits, password, keys)
	f.stop = stop
	err := f.rebuild()
	if err == nil && f.rec.gaveUp == nil {
		f.finish()
	}
	f.stop = nil // asked while the file is opened, and not after
	if f.rec.gaveUp != nil {
		// A search that was given up is not always the error of what
		// asked for it: what was read after it is not the file.
		return nil, f.rec.gaveUp
	}
	if err != nil {
		if g := (givenUp{}); errors.As(err, &g) {
			return nil, g.err
		}
		if !errors.Is(err, gofastcore.ErrMalformed) {
			return nil, err
		}
		return nil, fmt.Errorf("%w; reading the objects directly did not help: %v", first, err)
	}
	f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
		"the cross-reference data is unusable; the objects were found by scanning the file")
	if f.rec.spent {
		// A bound of the work, and no fault of the file: limit.exceeded.
		// What is left out are objects inside object streams that were
		// not looked for: the objects of the scan that the look for them
		// had not reached, when it had not looked at them all.
		msg := fmt.Sprintf("the scan of the file for its objects read more than %d times its size, and was ended there: the file is read by what was found, and objects of it may not have been found", scanWork)
		if f.rec.unlooked > 0 {
			msg += fmt.Sprintf(" (%d of the %d objects found were not looked at for an object stream)", f.rec.unlooked, f.rec.found)
		}
		f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, msg)
	}
	return f, nil
}

func newFile(data []byte, base int64, limits Limits, password string, keys []crypto.Decrypter) *File {
	// One allocation for both.
	both := &struct {
		f File
		c core
		r reads
	}{c: core{data: data, base: base, limits: limits, encObj: -1, password: password, keys: keys}}
	f := &both.f
	f.core, f.reads = &both.c, &both.r
	f.reads.limit, f.reads.outer = f.readMost(limits.FileReadBytes, fileTimes), limits.ReadsLeft
	f.root = f
	f.left.Store(math.MaxInt64)
	if limits.MaxDecodedBytes > 0 {
		f.left.Store(limits.MaxDecodedBytes)
	}
	return f
}

// charge takes n bytes from what is left of Limits.MaxDecodedBytes and
// reports whether they were there to take. Once it has reported false it
// always does, and the file has a limit.exceeded warning that says what
// was left out: what(), which is called only then.
func (f *File) charge(n int64, what func() string) bool {
	if f.left.Add(-n) >= 0 {
		return true
	}
	f.left.Store(-1)
	f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage(what()))
	return false
}

// maxElems is the most elements of arrays and dictionaries that one
// object is read with: as many values as Limits.MaxDecodedBytes holds,
// and minElems at least, so that a low limit leaves the structure of a
// file readable. An array can take thirty times the bytes it is written
// in.
func (f *File) maxElems() int {
	if f.limits.MaxDecodedBytes <= 0 {
		return 0
	}
	return int(min(max(f.limits.MaxDecodedBytes/int64(unsafe.Sizeof(syntax.Value{})), minElems), math.MaxInt32))
}

// minElems is the least that maxElems is: 4 MiB of values.
const minElems = 1 << 16

// boundObjElems is the bound of maxElems.
var boundObjElems = &Bound{Key: "objelems", Message: func(n, _ int64) string {
	return gofastcore.DecodeLimitMessage(fmt.Sprintf("objects with more elements than it holds were cut there (%d objects)", n))
}}

// headerOffset returns the position of the %PDF- header if it is within
// the first kilobyte, and 0 otherwise.
func headerOffset(data []byte) int {
	if i := bytes.Index(data[:min(len(data), 1024)], []byte("%PDF-")); i > 0 {
		return i
	}
	return 0
}

// load reads the cross-reference data, sets up decryption and checks
// that the catalog can be reached.
func (f *File) load() error {
	if err := f.readXRef(); err != nil {
		return err
	}
	f.settle()
	f.resetObjects()
	if err := f.setupEncryption(); err != nil {
		return err
	}
	if f.enc != nil {
		f.forget()
	}
	if catalog := f.Resolve(f.trailer.Get("Root")); !catalog.IsDict() {
		return malformed("the document catalog is missing or is a %s", catalog.Kind)
	}
	return nil
}

// forget lets go of what was read of an encrypted file before its
// encryption was set up, but for the cross-reference data and the
// encryption dictionary themselves: all of it was read as written.
//
// A reference in the dictionary of a cross-reference stream (its
// /Length, its filters), or in the encryption dictionary, is followed
// while those are read. Where the cross-reference data does not name
// the object, or is wrong about it, the file is scanned for it (index),
// and the scan decodes the object streams of the file to see what is
// in them: still encrypted then, they hold nothing that can be read,
// and the scan was kept with none of their objects for as long as the
// file was open. The objects read, with their strings as written, were
// kept too, and the object streams as they were decoded. None of that
// is kept: it is read again, decrypted, by the first reader that needs
// it. Where the headers of the objects begin does not depend on the
// encryption, and stays.
func (f *File) forget() {
	f.rec.mu.Lock()
	f.rec.built.Store(false)
	f.rec.index, f.rec.used = nil, nil
	f.rec.mu.Unlock()
	f.stms.mu.Lock()
	f.stms.stms, f.stms.order, f.stms.bytes, f.stms.recs = nil, nil, 0, nil
	f.stms.mu.Unlock()
	// The objects kept: the encryption dictionary is read again as it
	// was, since its strings are not encrypted (decrypt).
	f.resetObjects()
	// What the object streams read so were charged.
	f.left.Store(math.MaxInt64)
	if f.limits.MaxDecodedBytes > 0 {
		f.left.Store(f.limits.MaxDecodedBytes)
	}
}

// finish reads the page tree. It is part of the opening, and of what the
// function given to OpenStop ends.
func (f *File) finish() {
	f.pages = f.flattenPages(f.Resolve(f.trailer.Get("Root")).Get("Pages"))
}

// A damaged file can have a problem in every object, so the problems of
// a file are kept by their code: the first maxPerCode of a code in the
// order of their messages, and a count of the others, which Warnings
// gives as one more warning of that code. Messages are counted once
// each, up to maxCounted messages over all codes.
const (
	maxPerCode = 8
	maxCounted = 1 << 20
)

// codeWarnings are the problems of one code.
type codeWarnings struct {
	kept     []gofastcore.Warning // in the order of their messages
	seen     map[uint64]bool      // the messages, by a hash of them
	severity gofastcore.Severity  // the highest of them
	uncount  bool                 // seen past maxCounted
}

// Warn records a problem that concerns the file as a whole. A message
// recorded already is not recorded again.
//
// Problems are found as objects are read, and several goroutines read
// objects in no fixed order. So that the result does not depend on that
// order, the problems kept of a code are not the first ones found but
// the first ones in the order of their messages.
//
// A view notes the problem in its log (Apply).
func (f *File) Warn(severity gofastcore.Severity, code, message string) {
	if f.log != nil {
		f.log.warn(gofastcore.Warning{Code: code, Severity: severity, Message: message})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.warnings == nil {
		f.warnings = map[string]*codeWarnings{}
	}
	cw := f.warnings[code]
	if cw == nil {
		cw = &codeWarnings{seen: map[uint64]bool{}}
		f.warnings[code] = cw
	}
	h := fnv.New64a()
	h.Write([]byte(message))
	sum := h.Sum64()
	if cw.seen[sum] {
		return
	}
	if f.counted < maxCounted {
		cw.seen[sum] = true
		f.counted++
	} else {
		cw.uncount = true
	}
	cw.severity = max(cw.severity, severity)
	w := gofastcore.Warning{Code: code, Severity: severity, Message: message}
	i, _ := slices.BinarySearchFunc(cw.kept, w, func(a, b gofastcore.Warning) int { return strings.Compare(a.Message, b.Message) })
	switch {
	case len(cw.kept) < maxPerCode:
		cw.kept = slices.Insert(cw.kept, i, w)
	case i < maxPerCode:
		cw.kept = slices.Insert(cw.kept[:maxPerCode-1], i, w)
	}
}

// Warnings returns the problems recorded so far, in the order of their
// code and message: of each code, those kept and, when there were more,
// a warning that counts the others.
func (f *File) Warnings() []gofastcore.Warning {
	f.mu.Lock()
	defer f.mu.Unlock()
	codes := make([]string, 0, len(f.warnings))
	for code := range f.warnings {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	var out []gofastcore.Warning
	for _, code := range codes {
		cw := f.warnings[code]
		out = append(out, cw.kept...)
		if n := len(cw.seen) - len(cw.kept); n > 0 || cw.uncount {
			msg := fmt.Sprintf("%d more warnings with this code are not listed", n)
			if cw.uncount {
				msg = fmt.Sprintf("more than %d more warnings with this code are not listed", n)
			}
			out = append(out, gofastcore.Warning{Code: code, Severity: cw.severity, Message: msg})
		}
	}
	// What the bounds cut, among the warnings of its code.
	out = append(out, f.cuts.Warnings()...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// Limits returns the limits the file was opened with.
func (f *File) Limits() Limits { return f.limits }

// Size returns the size of the input in bytes.
func (f *File) Size() int { return len(f.data) }

// Trailer returns the trailer dictionary of the newest revision.
func (f *File) Trailer() syntax.Value { return f.trailer }

// IsEncrypted reports whether the file has an encryption dictionary.
func (f *File) IsEncrypted() bool { return f.trailer.Has("Encrypt") }

// Catalog returns the document catalog, or null.
func (f *File) Catalog() syntax.Value {
	if c := f.Resolve(f.trailer.Get("Root")); c.IsDict() {
		return c
	}
	return syntax.Value{}
}

// Info returns the document information dictionary, or null.
func (f *File) Info() syntax.Value {
	if info := f.Resolve(f.trailer.Get("Info")); info.IsDict() {
		return info
	}
	return syntax.Value{}
}

// AfterEnd returns the bytes that follow the last %%EOF of the file and
// the end of its line: data after the file's logical end. An update
// added to a file ends in a %%EOF of its own, so only what follows the
// last one is after the end. nil when there is no %%EOF.
func (f *File) AfterEnd() []byte {
	i := bytes.LastIndex(f.data, []byte("%%EOF"))
	if i < 0 {
		return nil
	}
	tail := f.data[i+len("%%EOF"):]
	switch {
	case bytes.HasPrefix(tail, []byte("\r\n")):
		tail = tail[2:]
	case len(tail) > 0 && (tail[0] == '\n' || tail[0] == '\r'):
		tail = tail[1:]
	}
	return tail
}

// --- cross-reference data ---

func (f *File) readXRef() error {
	// The offset of the newest section follows the last startxref.
	tail := f.data
	if len(tail) > 2048 {
		tail = tail[len(tail)-2048:]
	}
	i := bytes.LastIndex(tail, []byte("startxref"))
	if i < 0 {
		// Not near the end: bytes were appended after %%EOF.
		tail = f.data
		if i = bytes.LastIndex(tail, []byte("startxref")); i < 0 {
			return malformed("startxref not found")
		}
	}
	pos := len(f.data) - len(tail) + i + len("startxref")
	v, end := syntax.ParseNumber(f.data, syntax.SkipSpace(f.data, pos))
	if v.Kind != syntax.Int || end == syntax.SkipSpace(f.data, pos) {
		return malformed("no offset after startxref")
	}

	seen := map[int64]bool{}
	offset := v.N
	for sections := 0; ; sections++ {
		if offset < 0 || offset >= int64(len(f.data)) {
			if sections == 0 {
				return malformed("cross-reference offset %d is outside the file", offset)
			}
			break
		}
		if seen[offset] || sections >= f.limits.MaxXRefSections {
			break // a loop in the /Prev chain, or an absurd one
		}
		seen[offset] = true

		var trailer syntax.Value
		var err error
		at := syntax.SkipSpace(f.data, int(offset))
		if syntax.HasPrefixAt(f.data, at, "xref") {
			trailer, err = f.readXRefTable(at + len("xref"))
		} else {
			trailer, err = f.readXRefStream(offset)
		}
		if err != nil {
			if sections == 0 {
				return err
			}
			// An older revision is unreadable; the newer ones stand.
			f.Warn(gofastcore.SeverityWarning, "pdf.xref_section_unreadable", err.Error())
			break
		}
		if sections == 0 {
			f.trailer = trailer
		}
		prev, ok := trailer.Get("Prev").Integer()
		if !ok {
			break
		}
		offset = prev
	}
	if f.trailer.Kind != syntax.Dict {
		return malformed("no trailer dictionary")
	}
	return nil
}

// setEntry records where object num is, unless a newer section already
// said so.
func (f *File) setEntry(num int64, e entry) {
	if num < 0 || num >= int64(f.limits.MaxObjects) {
		return
	}
	if !f.dense(num) {
		if _, ok := f.far[num]; !ok {
			f.putFar(num, e)
		}
		return
	}
	if _, ok := f.far[num]; ok {
		return
	}
	if f.xref[num].kind == entryMissing {
		f.xref[num] = e
	}
}

// dense reports whether the entry of object num is kept in the table,
// growing it to hold num, and counts one more entry set. The table grows
// no further than eight times the entries set, and 65,536 at least.
func (f *File) dense(num int64) bool {
	f.set++
	if num < int64(len(f.xref)) {
		return true
	}
	if num >= max(1<<16, 8*int64(f.set)) {
		return false
	}
	f.growXRef(num)
	return true
}

// settle moves into the table the entries of far that it may hold once
// all the entries are set: those of objects numbered past the entries of
// a section read before the others, as an incremental update is.
func (f *File) settle() {
	most := max(1<<16, 8*int64(f.set))
	for num, e := range f.far {
		if num < most {
			f.growXRef(num)
			f.xref[num] = e
			delete(f.far, num)
		}
	}
}

// putFar keeps the entry of object num in far.
func (f *File) putFar(num int64, e entry) {
	if f.far == nil {
		f.far = map[int64]entry{}
	}
	f.far[num] = e
}

// generation is a generation number of the file as it is kept, in 16
// bits: one that is more than they hold is the greatest they hold, as
// the parser has it for a reference and the scan for a header, and a
// negative one is 0. Cut to 16 bits, 65536 would be generation 0.
func generation(n int64) uint16 {
	return uint16(max(0, min(n, math.MaxUint16)))
}

// entryOf returns the entry of object num, and false when there is none.
func (f *File) entryOf(num int64) (entry, bool) {
	if num >= 0 && num < int64(len(f.xref)) && f.xref[num].kind != entryMissing {
		return f.xref[num], true
	}
	e, ok := f.far[num]
	return e, ok
}

// growXRef makes the table long enough to hold object num. New entries
// are entryMissing, the zero value. The capacity at least doubles when it
// has to grow, so filling a table costs time in proportion to its size,
// in whatever order the objects come.
func (f *File) growXRef(num int64) {
	if num < int64(len(f.xref)) {
		return
	}
	if num < int64(cap(f.xref)) {
		f.xref = f.xref[:num+1]
		return
	}
	grown := make([]entry, num+1, max(int(num)+1, 2*cap(f.xref)))
	copy(grown, f.xref)
	f.xref = grown
}

// readXRefTable reads a classic cross-reference table, positioned after
// the xref keyword, and the trailer dictionary that follows it. Entries
// are read as tokens, so their exact width does not matter.
func (f *File) readXRefTable(pos int) (syntax.Value, error) {
	type pending struct {
		num int64
		e   entry
	}
	var entries []pending
	p := syntax.NewParser(f.data, pos, f.limits.MaxNesting)
	for {
		first, err := p.Object()
		if err != nil {
			return syntax.Value{}, malformed("cross-reference table ends without a trailer")
		}
		if first.Kind == syntax.Keyword && first.Equal("trailer") {
			break
		}
		count, err := p.Object()
		if first.Kind != syntax.Int || err != nil || count.Kind != syntax.Int || count.N < 0 {
			return syntax.Value{}, malformed("cross-reference subsection header is not two integers")
		}
		for i := int64(0); i < count.N; i++ {
			start := syntax.SkipSpace(f.data, p.Pos())
			if start >= len(f.data) {
				return syntax.Value{}, malformed("cross-reference table ends without a trailer")
			}
			p.SetPos(start)
			off, err1 := p.Object()
			gen, err2 := p.Object()
			kind, err3 := p.Object()
			if err1 != nil || err2 != nil || err3 != nil || off.Kind != syntax.Int || gen.Kind != syntax.Int ||
				kind.Kind != syntax.Keyword || !(kind.Equal("n") || kind.Equal("f")) {
				// One damaged entry costs at most one object, not the
				// file. Each entry is a line: continue with the next. The
				// object stays unmentioned, so it can still be found by
				// scanning.
				end := start
				for end < len(f.data) && f.data[end] != '\n' && f.data[end] != '\r' {
					end++
				}
				p.SetPos(end)
				f.Warn(gofastcore.SeverityWarning, "pdf.xref_entry_unreadable",
					fmt.Sprintf("cross-reference entry for object %d is not readable", first.N+i))
				continue
			}
			e := entry{kind: entryFree, gen: generation(gen.N)}
			if kind.Equal("n") {
				e.kind, e.off = entryOffset, off.N
			}
			if len(entries) < f.limits.MaxObjects {
				entries = append(entries, pending{first.N + i, e})
			}
		}
	}
	trailer, err := p.Object()
	if err != nil || trailer.Kind != syntax.Dict {
		return syntax.Value{}, malformed("the trailer is not a dictionary")
	}

	// In a hybrid-reference file the trailer names a cross-reference
	// stream that holds the objects kept in object streams. It ranks
	// after this table's objects and before its free entries, which some
	// producers write for those very objects, and before /Prev.
	for _, pe := range entries {
		if pe.e.kind == entryOffset {
			f.setEntry(pe.num, pe.e)
		}
	}
	if at, ok := trailer.Get("XRefStm").Integer(); ok {
		f.hybrid = make(map[int64]entry, len(entries))
		for _, pe := range entries {
			if pe.e.kind == entryOffset {
				f.hybrid[pe.num] = pe.e
			}
		}
		if _, err := f.readXRefStream(at); err != nil {
			f.Warn(gofastcore.SeverityWarning, "pdf.xref_section_unreadable", err.Error())
		}
		f.hybrid = nil
	}
	for _, pe := range entries {
		if pe.e.kind == entryFree {
			f.setEntry(pe.num, pe.e)
		}
	}
	return trailer, nil
}

// readXRefStream reads a cross-reference stream at offset. Its
// dictionary doubles as the trailer.
func (f *File) readXRefStream(offset int64) (syntax.Value, error) {
	stm, err := f.parseAt(offset, -1)
	if err != nil {
		return syntax.Value{}, malformed("no cross-reference section at offset %d: %v", offset, err)
	}
	if stm.Kind != syntax.Stream {
		return syntax.Value{}, malformed("object at offset %d is not a cross-reference stream", offset)
	}
	// A cross-reference stream is never encrypted, and f.enc is not set
	// up yet in any case.
	data, err := f.decode(stm, nil, f.limits.MaxStreamBytes, asWritten, 0)
	if err != nil && len(data) == 0 {
		return syntax.Value{}, malformed("cross-reference stream: %v", err)
	}

	var w [3]int
	widths := stm.Get("W").Elems()
	if len(widths) < 3 {
		return syntax.Value{}, malformed("cross-reference stream has no usable /W")
	}
	for i := range w {
		n, ok := widths[i].Integer()
		if !ok || n < 0 || n > 8 {
			return syntax.Value{}, malformed("cross-reference stream field width %d", n)
		}
		w[i] = int(n)
	}
	rowLen := w[0] + w[1] + w[2]
	if rowLen == 0 {
		return syntax.Value{}, malformed("cross-reference stream has empty rows")
	}

	// /Index lists pairs of first object number and count; the default
	// is one range from 0 to /Size.
	index := stm.Get("Index").Elems()
	if len(index) < 2 {
		size, _ := stm.Get("Size").Integer()
		index = []syntax.Value{{Kind: syntax.Int}, {Kind: syntax.Int, N: size}}
	}
	field := func(b []byte) int64 {
		var v int64
		for _, c := range b {
			v = v<<8 | int64(c)
		}
		return v
	}
	for i := 0; i+1 < len(index); i += 2 {
		first, ok1 := index[i].Integer()
		count, ok2 := index[i+1].Integer()
		if !ok1 || !ok2 || first < 0 {
			break
		}
		for k := int64(0); k < count && len(data) >= rowLen; k++ {
			row := data[:rowLen]
			data = data[rowLen:]
			typ := int64(1) // the default when the type field is absent
			if w[0] > 0 {
				typ = field(row[:w[0]])
			}
			f2, f3 := field(row[w[0]:w[0]+w[1]]), field(row[w[0]+w[1]:])
			var e entry
			switch typ {
			case 0:
				e = entry{kind: entryFree}
			case 1:
				e = entry{kind: entryOffset, off: f2, gen: generation(f3)}
			case 2:
				e = entry{kind: entryCompressed, off: f2, idx: int32(f3)}
			default:
				continue // a type this reader does not know: treat as absent
			}
			// In a hybrid section, the table's entry for an object comes
			// first; a reader that knows only tables reads it, one that
			// reads the stream may take the stream's (Disagree).
			if te, ok := f.hybrid[first+k]; ok && e.kind != entryFree && (te.kind != e.kind || te.off != e.off || te.idx != e.idx) {
				f.disagree++
			}
			f.setEntry(first+k, e)
		}
	}
	if !slices.Contains(f.xrefStms, offset) {
		f.xrefStms = append(f.xrefStms, offset)
	}
	return stm.AsDict(), nil
}

// isXRefStm reports whether the object at offset is a cross-reference
// stream: one that the cross-reference data of the file was read from,
// by a startxref, a /Prev or an /XRefStm that leads there. Such a
// stream is not encrypted, and neither are the strings of its
// dictionary (ISO 32000-1, 7.5.8.2). What the object says it is does
// not decide it: /Type /XRef on an attached file had it handed on as
// its ciphertext with the right password, and on a content stream
// written in the clear had it read in a file that encrypts its
// streams. A file read by scanning has no such stream: the trailer is
// taken from what says it is one, as written, and the object itself
// is decrypted as any other if it is read.
func (f *File) isXRefStm(offset int64) bool { return slices.Contains(f.xrefStms, offset) }

// --- objects ---

// parseAt reads the indirect object at a byte offset. want is the object
// number expected there, or -1 for any.
func (f *File) parseAt(offset int64, want int64) (syntax.Value, error) {
	return f.tally(f.parseAtCut(offset, want))
}

// parseScanned is parseAt for an object whose header a scan of the file
// found: it ends where the next header that the scan found begins.
func (f *File) parseScanned(offset int64, want int64) (syntax.Value, error) {
	end, err := f.rec.scan.end(offset, f.stopper())
	if err != nil {
		return syntax.Value{}, f.gaveUp(err)
	}
	return f.tally(f.parseBounded(offset, want, end))
}

// tally counts in the file what reading an object found, and returns
// the object.
func (f *File) tally(v syntax.Value, num int64, found faults, err error) (syntax.Value, error) {
	if found.cut {
		f.CutOnce(boundObjElems, strconv.FormatInt(num, 10), 1, 0)
	}
	if found.skipped > 0 {
		f.CutOnce(boundObjSkipped, strconv.FormatInt(num, 10), 1, int64(found.skipped))
	}
	if found.short {
		f.CutOnce(found.shortBound(num))
	}
	if found.lost {
		f.CutOnce(boundObjLost, strconv.FormatInt(num, 10), 1, 0)
	}
	return v, err
}

// faults is what reading one object found that the reader had to deal
// with: the object is read all the same.
type faults struct {
	// cut: it has more elements than maxElems, and was cut there.
	cut bool
	// moved: its object stream has it at another index than the
	// cross-reference data says (objStm.object).
	moved bool
	// skipped: the places in its arrays and dictionaries where bytes
	// that are no part of a value were read past (syntax.Parser.Skipped).
	skipped int
	// bytes is how many bytes were read for the object, what is before
	// its header and what was read twice among them.
	bytes int64
	// empty: it has no value, as "12 0 obj endobj", and is read as null.
	empty bool
	// short: in a file read by scanning, a string, an array or a
	// dictionary of it is not closed where the next object begins, and
	// it was read as far as there (parseBounded): it does not close
	// where an object ends, anywhere in the file.
	short bool
	// lost: as short, in a file read by scanning, and where it closes was
	// not looked for, the file having more such objects than are read
	// past the next header (File.closes): what it has past that header is
	// not in it (limit.exceeded).
	lost bool
	// at and end: for an object that cross-reference data leads to and
	// that is short, where in the input it begins and the place of that
	// data where it was cut (parseByTable); 0 and 0 for one found by
	// scanning.
	at, end int64
}

// shortBound is how a short object is counted: of a file read by
// scanning, by its number; of one that cross-reference data leads to,
// by its number and the two places, which the warning names for the
// first of them (boundTableShort).
func (x faults) shortBound(num int64) (*Bound, string, int64, int64) {
	if x.end > 0 {
		return boundTableShort, fmt.Sprintf("%020d %d %d", num, x.at, x.end), 1, 0
	}
	return boundObjShort, strconv.FormatInt(num, 10), 1, 0
}

// any reports whether anything was found.
func (x faults) any() bool { return x.cut || x.moved || x.short || x.lost || x.skipped > 0 }

// note puts what was found for object num into the note of its slot.
func (x faults) note(r *Record, num int64) {
	id := strconv.FormatInt(num, 10)
	if x.cut {
		r.cuts.AddOnce(boundObjElems, id, 1, 0)
	}
	if x.skipped > 0 {
		r.cuts.AddOnce(boundObjSkipped, id, 1, int64(x.skipped))
	}
	if x.short {
		r.cuts.AddOnce(x.shortBound(num))
	}
	if x.lost {
		r.cuts.AddOnce(boundObjLost, id, 1, 0)
	}
	if x.moved {
		r.warns = append(r.warns, movedInStm)
	}
}

// boundObjShort counts the objects that have a string, an array or a
// dictionary that is not closed where the next object begins: in a file
// read by scanning, objects that do not close where an object ends
// anywhere after it either (File.closes); in a file read by its
// cross-reference data, objects not closed where the next place of that
// data begins (parseByTable). Such an object is read as far as the next
// object: what follows is that object, and no part of this one. That is
// said, with how many (input.repaired).
var boundObjShort = &Bound{Key: "objshort", Repair: true, Message: func(n, _ int64) string {
	return fmt.Sprintf("some objects have a string, an array or a dictionary that is not closed where the next object begins; they were read as far as there (%d objects)", n)
}}

// boundTableShort counts the objects that cross-reference data leads
// to and that have a string, an array or a dictionary that is not closed
// where the next place that data gives begins (parseByTable). The file
// states two things that do not agree: an object, and another one inside
// it or right after where it is not closed. The object is read as far as
// that place; the warning names the first such object and the two places
// (input.repaired).
var boundTableShort = &Bound{Key: "tableshort", Repair: true, Message: func(n, _ int64) string {
	return fmt.Sprintf("some objects have a string, an array or a dictionary that is not closed where the cross-reference data puts another object; they were read as far as there (%d objects)", n)
}, First: func(id string) string {
	var num, at, end int64
	fmt.Sscanf(id, "%d %d %d", &num, &at, &end)
	return fmt.Sprintf("; the first, object %d at byte %d, was read as far as byte %d", num, at, end)
}}

// boundObjLost counts the objects found by scanning that are not closed
// where the next object begins, and for which where they close was not
// looked for: the file has more such objects than are read past the
// next one (pastTimes, pastObjects). They are read as far as the next
// object, and may have had more. That is a bound of the work, and no
// fault of the file: limit.exceeded, with how many.
var boundObjLost = &Bound{Key: "objlost", Message: func(n, _ int64) string {
	return fmt.Sprintf("objects found by scanning that are not closed where the next object begins are read past it within a bound (twice the size of the file, 4,096 objects); those past the bound were read as far as the next object, and what they have after it is left out (%d objects)", n)
}}

// boundObjSkipped counts the objects that have, inside an array or a
// dictionary, bytes that are no part of a value: a name with a space
// in it and not written as the format asks, a stray keyword. They are
// read past, one place at a time, and the object is read; that is said,
// with how many (input.repaired).
var boundObjSkipped = &Bound{Key: "objskipped", Repair: true, Message: func(n, places int64) string {
	return fmt.Sprintf("some objects have bytes inside an array or a dictionary that are no part of a value there; those were read past and the objects were read (%d objects, %d places)", n, places)
}}

// parseAtCut is parseAt, and says what was found in reading the object,
// numbered num, rather than counting it: that it had more elements than
// maxElems, and was cut there, and where bytes of it were read past.
//
// An object ends where it closes, or where the next object begins,
// whichever comes first: an object that opens a string and never closes
// it was read to the end of the file when a table led to it, and a file
// of them cost their number times its size. Where the next object
// begins is known in three ways:
//
//   - In a file read by scanning, it is the next header the scan found
//     (parseBounded), and an object not closed there is read on when it
//     closes further on (closes).
//   - In a file read by its cross-reference data, it is the next place
//     that data gives (bounds): text that reads as a header inside an
//     object, in a string of it, is no object of the file and does not
//     end it, whatever other objects of the file are. An object is cut
//     only where it is not closed by the next place the data names.
//   - While the cross-reference data is still read, there are no places
//     to go by, and a cross-reference stream is read as in a file read by
//     scanning (heads).
//
// The places of the cross-reference data are put in order once, for the
// first object that is not closed within longObject bytes, holds what
// reads as a header, or has white space and its header not alone before
// it (tableBounds): a file whose objects are all closed, with no such
// text in them, does not need them, and its objects are read as they
// stand. What an object is does not depend on which was read first: an
// object read as it stands is closed before the next place.
func (f *File) parseAtCut(offset int64, want int64) (_ syntax.Value, num int64, found faults, _ error) {
	if f.rebuilt && offset >= 0 && offset < int64(len(f.data)) {
		// The offset is that of a header the scan found.
		end, err := f.rec.scan.end(offset, f.stopper())
		if err != nil {
			return syntax.Value{}, 0, faults{}, f.gaveUp(err)
		}
		return f.parseBounded(offset, want, end)
	}
	h, err := f.header(offset, want, len(f.data))
	if err != nil {
		return syntax.Value{}, 0, faults{bytes: h.read}, err
	}
	if f.objs == nil {
		return f.parseWhileXRef(h)
	}
	if !f.bounds.built.Load() {
		if v, found, ok, err := f.parseAsItStands(h); ok && (err != nil || f.alone(h)) {
			return v, h.num, found, err
		}
		f.bounds.build(f)
	}
	return f.parseByTable(h)
}

// parseAsItStands reads an object as far as longObject bytes past its
// header. ok is false for one that is not closed there, or that holds
// what reads as the header of an object: where it ends is then to be
// found.
func (f *File) parseAsItStands(h header) (v syntax.Value, found faults, ok bool, err error) {
	end := min(len(f.data), h.keyword+longObject)
	v, found, pos, err := f.parseBody(h, end)
	ok = err != nil || !found.short && (pos < end || end == len(f.data)) &&
		!headerWithin(f.data, int64(h.keyword), pos, f.limits.MaxObjects)
	return v, found, ok, err
}

// parseByTable reads the object at an offset that the cross-reference
// data gives, as far as it closes or the next place of that data at the
// latest (tableBounds). An object whose header stands alone after white
// space at offset ends at the next place where the header of the object
// that the data names there stands so: a place that leads elsewhere,
// into an object, does not end the objects before it. Any other object
// ends at the next place that the data gives at all. Not closed there,
// it is read as far as there, and that is said (input.repaired). The end
// of the file is no such place.
func (f *File) parseByTable(h header) (syntax.Value, int64, faults, error) {
	b := &f.bounds
	end := b.after(b.offs, h.keyword, len(f.data))
	if f.alone(h) {
		end = b.after(b.heads, h.keyword, len(f.data))
	}
	v, found, pos, err := f.parseBody(h, end)
	b.parsed.Add(int64(pos) - h.offset)
	if end >= len(f.data) {
		found.short = false // the end of the file is no bound
	} else if found.short {
		found.at, found.end = f.base+h.offset, f.base+int64(end)
	}
	return v, h.num, found, err
}

// alone reports whether the header h begins after nothing but white
// space, and is a header as the scan finds them (headerAt).
func (f *File) alone(h header) bool {
	k, ok := headerKeyword(f.data, h.white, f.limits.MaxObjects)
	return ok && k == h.keyword
}

// parseWhileXRef reads an object while the cross-reference data is
// read: a cross-reference stream, or an object it refers to. There are
// no places of that data to end it by yet: one that is not closed within
// longObject bytes, or holds what reads as a header, ends where the next
// header that a scan of the file finds begins, and is read past it as in
// a file read by scanning (parseBoundedAt).
func (f *File) parseWhileXRef(h header) (_ syntax.Value, num int64, found faults, _ error) {
	if !f.rec.scanned.Load() {
		if v, found, ok, err := f.parseAsItStands(h); ok {
			return v, h.num, found, err
		}
		if err := f.heads(); err != nil {
			return syntax.Value{}, 0, faults{}, err
		}
	}
	end, err := f.rec.scan.end(int64(h.keyword), f.stopper())
	if err != nil {
		return syntax.Value{}, 0, faults{}, f.gaveUp(err)
	}
	// The object is known to the scan by where its header begins.
	key := int64(h.keyword)
	if o, ok := headerBefore(f.data, h.keyword, f.limits.MaxObjects); ok {
		key = o.off
	}
	return f.parseBoundedAt(h.offset, key, h.num, end)
}

// header is the header of an object, "12 0 obj", as it was read from
// offset: white is where the white space there ends, and keyword where
// the keyword obj begins. read is how many bytes were read for it.
type header struct {
	offset         int64
	num            int64
	gen            uint16
	white, keyword int
	read           int64
}

// longNumber is the most characters that a number of the header of an
// object is read to have. White space and comments can come before it,
// and before each part of it, and those can be of any length.
const longNumber = 64

// header reads the header of the object want, or of any for -1, that
// begins at offset, after white space and comments, and ends before end.
// What stands there and is no header is read no further than it takes to
// tell: it was read whole, and a number, a word or a string of a million
// bytes that a thousand entries of a table lead into cost a thousand
// times its size.
func (f *File) header(offset, want int64, end int) (header, error) {
	if offset < 0 || offset >= int64(len(f.data)) {
		return header{}, fmt.Errorf("offset %d is outside the file", offset)
	}
	data := f.data[:end]
	h := header{offset: offset, white: skipWhite(data, int(offset))}
	num, at, ok := headerNumber(data, h.white)
	if ok {
		h.num = num
		num, at, ok = headerNumber(data, at)
		h.gen = generation(num)
	}
	if ok {
		at = syntax.SkipSpace(data, at)
		ok = syntax.HasPrefixAt(data, at, "obj")
		h.keyword = at
	}
	h.read = int64(at) - offset
	if !ok {
		return h, fmt.Errorf("no object at offset %d", offset)
	}
	if want >= 0 && h.num != want {
		return h, fmt.Errorf("offset %d holds object %d, not %d", offset, h.num, want)
	}
	return h, nil
}

// headerNumber reads an integer after the white space and the comments
// at pos, and returns where it ends.
func headerNumber(data []byte, pos int) (n int64, end int, ok bool) {
	at := syntax.SkipSpace(data, pos)
	near := data[:min(len(data), at+longNumber)]
	v, end := syntax.ParseNumber(near, at)
	return v.N, end, v.Kind == syntax.Int && end > at && (end < len(near) || len(near) == len(data))
}

// longObject is how far an object of a file read by its cross-reference
// data is read before the places of that data are put in order
// (parseAtCut), or, while that data is read, the file is scanned for the
// headers of its objects (parseWhileXRef): an object that is not closed
// by then is either very long or not closed at all, and where the next
// object begins says which.
const longObject = 1 << 20

// parseBounded is parseAtCut of an object that ends at end at the
// latest, which is where the next header that a scan found begins, or
// the end of the file. An object that is not closed there is read on
// when it closes further on (File.closes); nothing past end is parsed
// as part of the object otherwise.
func (f *File) parseBounded(offset int64, want int64, end int) (v syntax.Value, num int64, found faults, err error) {
	return f.parseBoundedAt(offset, offset, want, end)
}

// parseBoundedAt is parseBounded of the object read from offset whose
// header the scan found at key: the same place in a file read by
// scanning, and after offset where the cross-reference data leads to
// white space or a comment before the header.
func (f *File) parseBoundedAt(offset, key int64, want int64, end int) (v syntax.Value, num int64, found faults, err error) {
	v, num, found, _, err = f.parseTo(offset, want, end)
	if !found.short || end >= len(f.data) {
		found.short = false // the end of the file is no bound
		return v, num, found, err
	}
	to, how, err := f.closes(key)
	if err != nil {
		return syntax.Value{}, 0, faults{}, err
	}
	switch how {
	case pastClosed:
		first := found.bytes
		v, num, found, _, err = f.parseTo(offset, want, to)
		found.short = false
		found.bytes += first
	case pastSpent:
		found.short, found.lost = false, true
	}
	return v, num, found, err
}

// parseTo reads the indirect object at offset from the bytes of the
// file before end. found.short says that a string, an array or a
// dictionary of it was not closed at end, and pos where the parser
// stopped.
func (f *File) parseTo(offset int64, want int64, end int) (_ syntax.Value, num int64, found faults, pos int, _ error) {
	h, err := f.header(offset, want, end)
	if err != nil {
		if f.rebuilt || f.rec.scanned.Load() {
			f.rec.scan.parsed.Add(h.read)
		}
		return syntax.Value{}, 0, faults{bytes: h.read}, int(h.offset + h.read), err
	}
	v, found, pos, err := f.parseBody(h, end)
	return v, h.num, found, pos, err
}

// parseBody is parseTo of the object whose header was read.
func (f *File) parseBody(h header, end int) (_ syntax.Value, found faults, pos int, _ error) {
	p := syntax.NewParser(f.data[:end], h.keyword+len("obj"), f.limits.MaxNesting)
	p.Limit(f.maxElems())
	v, err := p.Object()
	pos = p.Pos()
	found = faults{cut: p.Cut, skipped: p.Skipped, short: p.Unclosed, bytes: int64(pos) - h.offset}
	if f.rebuilt || f.rec.scanned.Load() {
		f.rec.scan.parsed.Add(found.bytes)
	}
	if err == io.EOF || errors.Is(err, syntax.ErrSyntax) {
		found.empty = true // "N G obj endobj" and the like: null
		return syntax.Value{}, found, pos, nil
	}
	if err != nil {
		return syntax.Value{}, found, pos, err
	}
	if v.Kind == syntax.Keyword {
		found.empty = true // endobj directly: null
		return syntax.Value{}, found, pos, nil
	}
	if v.Kind == syntax.Dict {
		if start, ok := syntax.StreamData(f.data, pos); ok {
			v = syntax.Value{Kind: syntax.Stream, List: v.List, N: int64(start), Obj: uint32(h.num), Gen: h.gen}
		}
	}
	return v, found, pos, nil
}

// Object returns object number num. A free or missing object is null, as
// the specification says. An object that cannot be read is null too, and
// the reason is recorded as a warning.
func (f *File) Object(num int64) syntax.Value { return f.object(num, 0) }

// Empty reports whether the file has object num with nothing in it, as
// "12 0 obj endobj": it is read as null, as one that the file does not
// have is.
func (f *File) Empty(num int64) bool {
	s := f.slotOf(num, 0)
	return s != nil && s.empty
}

// objCell keeps an object as it was read (slot), and counts the times it
// was parsed.
type objCell struct {
	slot   atomic.Pointer[objSlot]
	parses atomic.Uint32
}

// keepAfter is the number of times an object is parsed, at most: the
// objects kept are let go when they pass ObjCacheBytes, and an object
// parsed for the keepAfter-th time is kept from then on. What is kept so
// are the objects that the reading needs again and again, such as the
// resources that every page shares: one heavier than ObjCacheBytes was
// let go as soon as it was kept, and parsed again for every page.
const keepAfter = 4

// pinTimes bounds what is kept so: pinTimes times ObjCacheBytes of
// estimated size, 16 MiB by default. With what is kept as any object
// is (ObjCacheBytes, and the object that passes it), the parsed objects
// of a file that are kept for all its readers weigh five times
// ObjCacheBytes at most, and one object (objSlot.cost); what each reader
// holds besides is bounded by its account (reads). An object parsed for
// the keepAfter-th time that would
// pass it is kept as any other, and parsed again when it is let go, as
// before keepAfter, until the account of the reader ends that: that
// takes a file whose objects needed again and again weigh more than 16
// MiB parsed. A reading of the document holds as much again for its
// pages (File.Take).
const pinTimes = 4

// pinMost is what pinTimes allows.
func (f *File) pinMost() int64 { return pinTimes * f.limits.ObjCacheBytes }

// pin reserves w bytes of what may be kept for the rest of the reading,
// and reports whether they fit.
func (f *File) pin(w int64) bool {
	most := f.pinMost()
	for {
		was := f.pinned.Load()
		if was+w > most || was+w < was {
			return false
		}
		if f.pinned.CompareAndSwap(was, was+w) {
			return true
		}
	}
}

// objSlot is an object as it was read, with what reading it takes: the
// object stream it is in, by its key (0 for none), and note, what was
// found wrong with it, which each view that reads it notes again (nil
// for nothing). cost is what reading it is counted as, and what it is
// weighed as: the bytes read for it, and what its values and its note
// are weighed as (reads.go). It is the same whoever reads it.
type objSlot struct {
	v    syntax.Value
	stm  int64
	note *Record
	cost int64
	// empty says that the object is there and has no value (Empty).
	empty bool
}

func (f *File) object(num int64, depth int) syntax.Value {
	if num <= 0 || depth > 8 {
		return syntax.Value{}
	}
	if held := f.find(num); held != nil {
		return f.read(num, held)
	}
	if f.Spent() {
		return syntax.Value{}
	}
	s := f.slotOf(num, depth)
	if s == nil || !f.take(num, s) {
		return syntax.Value{}
	}
	return f.read(num, s)
}

// slotOf returns the object num as it is kept, or parses it, and keeps
// it: nil for one that is not read.
func (f *File) slotOf(num int64, depth int) *objSlot {
	var cell *objCell
	far := num >= int64(len(f.xref))
	if !far {
		// While the cross-reference data is read there is no slot to
		// keep an object in: a cross-reference stream can be reached
		// after a table has named objects, and its /Length or its
		// filters can be references to them. Such an object is read as
		// the data read so far finds it, and is not kept.
		if num < int64(len(f.objs)) {
			cell = &f.objs[num]
		}
	} else if c, ok := f.farCells.Load(num); ok {
		// Beyond the table: an object of far, or one that only a scan of
		// the file finds.
		cell = c.(*objCell)
	}
	if cell != nil {
		if cached := cell.slot.Load(); cached != nil {
			return cached
		}
	}
	from := f.reads.from
	if from != nil {
		if held := from.shared(num); held != nil {
			return held
		}
	}
	if err := f.ask(); err != nil {
		f.gaveUp(err)
		return nil
	}
	s, err := f.parseObject(num, depth)
	if isGivenUp(err) {
		// The reading was given up: what the object is is not known,
		// and nothing is kept, nor said. The reader throws away what it
		// read (GaveUp).
		return nil
	}
	if err != nil {
		// The object stream it is in is not used: nothing is kept, for
		// another reader may use it.
		f.Warn(gofastcore.SeverityWarning, "pdf.object_unreadable", fmt.Sprintf("object %d: %v", num, err))
		return nil
	}
	// What was read through a view that was given up is not kept: an
	// object can be null, or cut, because a scan it needed was ended.
	if f.objs == nil || f.GaveUp() {
		return s
	}
	if from != nil && s.cost > heavyObject {
		from.fill(num, s)
	}
	if cell == nil {
		if s.v.IsNull() && s.note == nil {
			return s // no such object: a file can name any number of them
		}
		c, _ := f.farCells.LoadOrStore(num, &objCell{})
		cell = c.(*objCell)
	}
	// An object parsed for the keepAfter-th time is kept for the rest
	// of the reading: one that every page refers to, and that is let go
	// as often as what is kept is, is parsed keepAfter times at most,
	// however many pages there are.
	if cell.parses.Add(1) >= keepAfter {
		if f.pin(s.cost) {
			if !cell.slot.CompareAndSwap(nil, s) {
				f.pinned.Add(-s.cost) // another reader kept it first
			}
			return s
		}
		// Past pinTimes: kept as any other object, below.
	}
	// Two goroutines may parse the same object; both get the same result
	// and one of the copies is dropped.
	if !far && cell.slot.CompareAndSwap(nil, s) {
		f.filledMu.Lock()
		f.filled = append(f.filled, num)
		f.filledMu.Unlock()
		// What is kept is bounded: a file of many pages has an object or
		// several for each, and they are not needed once the page is read.
		// When the budget is used up everything is let go; what is still
		// wanted is parsed again.
		if f.kept.Add(s.cost) > f.limits.ObjCacheBytes && f.letGo.CompareAndSwap(false, true) {
			f.filledMu.Lock()
			nums := f.filled
			f.filled = make([]int64, 0, len(nums))
			f.filledMu.Unlock()
			for _, n := range nums {
				f.objs[n].slot.Store(nil)
			}
			f.kept.Store(0)
			f.letGo.Store(false)
		}
	}
	return s
}

// parseObject reads object num as the cross-reference data, or else the
// scan, finds it. The result is the same whoever reads it, and is kept:
// what was found wrong is in its note, which f does not note yet (read).
// The error is that of an object stream that f may not use
// (errObjStmSpent), or of a reading given up (givenUp), and then
// nothing is read and nothing is kept.
func (f *File) parseObject(num int64, depth int) (*objSlot, error) {
	s := &objSlot{}
	var err error
	var what faults
	var warns []gofastcore.Warning
	found := true
	e, _ := f.entryOf(num)
	switch e.kind {
	case entryOffset:
		s.v, _, what, err = f.parseAtCut(e.off, num)
		if isGivenUp(err) {
			// The search for where the object ends was given up: that
			// is not that the table is wrong about it.
			return nil, err
		}
		if err == nil {
			var bad bool
			if s.v, bad = f.decrypt(s.v, num, e.gen, e.off); bad {
				warns = append(warns, undecryptable)
			}
		}
	case entryCompressed:
		s.v, what, err = f.fromObjStm(e.off, num, int(e.idx), depth)
		if errors.Is(err, errObjStmSpent) {
			return nil, err
		}
		s.stm = e.off
	case entryMissing:
		found = false
	}
	if err != nil || !found {
		// The table is wrong about this object, or silent. The object
		// may still be in the file.
		rs, ok, gone := f.recovered(num, depth)
		if gone != nil {
			return nil, gone
		}
		if ok {
			n := &Record{recs: []*Record{rs.note}}
			if s.stm != 0 {
				// The object stream the table names was read for it.
				n.stms = []int64{s.stm}
			}
			return &objSlot{v: rs.v, stm: rs.stm, note: n, cost: rs.cost + what.bytes, empty: rs.empty}, nil
		}
	}
	if err != nil {
		warns = append(warns, gofastcore.Warning{Code: "pdf.object_unreadable", Severity: gofastcore.SeverityWarning,
			Message: fmt.Sprintf("object %d: %v", num, err)})
		s.v = syntax.Value{}
		what.moved = false // not found there after all
	}
	if len(warns) > 0 || what.any() {
		s.note = &Record{warns: warns}
		what.note(s.note, num)
		s.cost = noteCost
	}
	s.cost += what.bytes + weigh(&s.v)
	s.empty = what.empty
	return s, nil
}

// read returns the object of slot s, read through f, and notes in f what
// reading it takes: the object stream it is in, unless f may not use it,
// and then the object is null, and its note.
func (f *File) read(num int64, s *objSlot) syntax.Value {
	if s == nil {
		return syntax.Value{}
	}
	if s.stm != 0 && !f.usesStm(s.stm) {
		f.Warn(gofastcore.SeverityWarning, "pdf.object_unreadable", fmt.Sprintf("object %d: object stream %d: %v", num, f.stmObj(s.stm), errObjStmSpent))
		return syntax.Value{}
	}
	if s.note != nil {
		f.Use(s.note)
	}
	return s.v
}

// usesStm is useStm for an object stream decoded before.
func (f *File) usesStm(key int64) bool {
	if l := f.log; l != nil && (key == l.last || l.stms.has(key)) {
		l.last = key
		return true
	}
	rec := f.stms.rec(key)
	if rec == nil {
		return true
	}
	return f.useStm(key, rec)
}

// stmObj returns the object number of the object stream with the given
// key.
func (f *File) stmObj(key int64) int64 {
	if rec := f.stms.rec(key); rec != nil && rec.obj != 0 {
		return rec.obj
	}
	return key
}

// decryptObject decrypts the strings of an object read from the file
// itself. Objects from object streams are not encrypted individually.
func (f *File) decryptObject(v syntax.Value, num int64, gen uint16, offset int64) syntax.Value {
	v, bad := f.decrypt(v, num, gen, offset)
	if bad {
		f.Warn(undecryptable.Severity, undecryptable.Code, undecryptable.Message)
	}
	return v
}

// decrypt is decryptObject, and reports damaged strings rather than
// warning of them. offset is where the object was read. The strings of
// the encryption dictionary are not encrypted, nor are those of a
// cross-reference stream: both are known by how the file leads to
// them, the trailer's /Encrypt and the cross-reference data (isXRefStm).
func (f *File) decrypt(v syntax.Value, num int64, gen uint16, offset int64) (_ syntax.Value, bad bool) {
	if f.enc == nil || num == f.encObj || f.isXRefStm(offset) {
		return v, false
	}
	v, n := f.enc.decryptStrings(v, uint32(num), gen)
	return v, n > 0
}

// undecryptable is the warning of strings that could not be decrypted.
var undecryptable = gofastcore.Warning{Code: "pdf.string_undecryptable", Severity: gofastcore.SeverityWarning,
	Message: "some encrypted strings are damaged and could not be decrypted; they are left empty"}

// Resolve follows indirect references until it reaches a value that is
// not one. A chain that does not end resolves to null.
func (f *File) Resolve(v syntax.Value) syntax.Value { return f.resolve(v, 0) }

func (f *File) resolve(v syntax.Value, depth int) syntax.Value {
	for hops := 0; v.Kind == syntax.Ref; hops++ {
		if hops >= 32 {
			return syntax.Value{}
		}
		v = f.object(v.N, depth)
	}
	return v
}

// RefNumber returns the object number v refers to, or 0 if v is not a
// reference. Object 0 is never a real object.
func RefNumber(v syntax.Value) int64 {
	if v.Kind == syntax.Ref {
		return v.N
	}
	return 0
}
