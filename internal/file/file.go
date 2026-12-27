// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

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
	// ObjCacheBytes is the budget for parsed objects. When more than
	// that is kept, all of it is let go and the keeping starts afresh;
	// an object parsed for the fourth time (keepAfter) is kept from then
	// on, beside it, up to pinTimes (4) times ObjCacheBytes: past that,
	// such an object is kept as any other.
	ObjCacheBytes int64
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
type File struct {
	*core
	log *Log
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
	bigTurn  bigTurn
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
	// lastBig is the big object parsed last (parse). It is not weighed
	// with the others: it is one object, and the next one takes its place.
	lastBig atomic.Pointer[bigObject]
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
	}{c: core{data: data, base: base, limits: limits, encObj: -1, password: password, keys: keys}}
	f := &both.f
	f.core = &both.c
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

// boundBigUsed counts the objects of more than bigElems elements that were
// named where only a small one has a meaning: as the colour space, colour
// key, decode array or filters of an image. Such an object is not read,
// and the image is read as if the entry were unreadable.
var boundBigUsed = &Bound{Key: "bigused", Message: func(n, _ int64) string {
	return fmt.Sprintf("some objects of more than %d elements were named as the colour space, colour key, decode array or filters of an image, where only a small one has a meaning; they were not read (%d objects)", bigElems, n)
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
	return f.tally(f.parseAtCut(offset, want, false))
}

// parseScanned is parseAt for an object whose header a scan of the file
// found: it ends where the next header that the scan found begins.
func (f *File) parseScanned(offset int64, want int64) (syntax.Value, error) {
	end, err := f.rec.scan.end(offset, f.stopper())
	if err != nil {
		return syntax.Value{}, f.gaveUp(err)
	}
	return f.tally(f.parseBounded(offset, want, end, false))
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
func (f *File) parseAtCut(offset int64, want int64, small bool) (_ syntax.Value, num int64, found faults, _ error) {
	if offset < 0 || offset >= int64(len(f.data)) {
		return f.parseBounded(offset, want, len(f.data), small) // the error of that
	}
	if f.rebuilt {
		// The offset is that of a header the scan found.
		end, err := f.rec.scan.end(offset, f.stopper())
		if err != nil {
			return syntax.Value{}, 0, faults{}, f.gaveUp(err)
		}
		return f.parseBounded(offset, want, end, small)
	}
	if f.objs == nil {
		return f.parseWhileXRef(offset, want, small)
	}
	if !f.bounds.built.Load() {
		end := int(min(int64(len(f.data)), offset+longObject))
		v, num, found, pos, kw, err := f.parseFrom(offset, want, end, small)
		if err != nil {
			return v, num, found, err
		}
		if !found.short && (pos < end || end == len(f.data)) && f.alone(offset, kw) &&
			!headerWithin(f.data, int64(kw), pos, f.limits.MaxObjects) {
			return v, num, found, nil
		}
		f.bounds.build(f)
	}
	return f.parseByTable(offset, want, small)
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
func (f *File) parseByTable(offset int64, want int64, small bool) (syntax.Value, int64, faults, error) {
	kw, ok := f.keywordAt(offset)
	if !ok {
		return f.parseBounded(offset, want, len(f.data), small) // the error of that
	}
	b := &f.bounds
	end := b.after(b.offs, int(kw), len(f.data))
	if f.alone(offset, int(kw)) {
		end = b.after(b.heads, int(kw), len(f.data))
	}
	v, num, found, pos, err := f.parseTo(offset, want, end, small)
	b.parsed.Add(int64(pos) - offset)
	if end >= len(f.data) {
		found.short = false // the end of the file is no bound
	} else if found.short {
		found.at, found.end = f.base+offset, f.base+int64(end)
	}
	return v, num, found, err
}

// alone reports whether the header of the object read at offset, whose
// keyword obj is at kw, begins after nothing but white space there, and
// is a header as the scan finds them (headerAt).
func (f *File) alone(offset int64, kw int) bool {
	at := skipWhite(f.data, int(offset))
	k, ok := headerKeyword(f.data, at, f.limits.MaxObjects)
	return ok && k == kw
}

// parseWhileXRef reads an object while the cross-reference data is
// read: a cross-reference stream, or an object it refers to. There are
// no places of that data to end it by yet: one that is not closed within
// longObject bytes, or holds what reads as a header, ends where the next
// header that a scan of the file finds begins, and is read past it as in
// a file read by scanning (parseBoundedAt).
func (f *File) parseWhileXRef(offset int64, want int64, small bool) (_ syntax.Value, num int64, found faults, _ error) {
	var keyword int64
	if !f.rec.scanned.Load() {
		end := int(min(int64(len(f.data)), offset+longObject))
		v, num, found, pos, kw, err := f.parseFrom(offset, want, end, small)
		if err != nil {
			return v, num, found, err
		}
		if !found.short && (pos < end || end == len(f.data)) && !headerWithin(f.data, int64(kw), pos, f.limits.MaxObjects) {
			return v, num, found, nil
		}
		if err := f.heads(); err != nil {
			return syntax.Value{}, 0, faults{}, err
		}
		keyword = int64(kw)
	} else {
		var ok bool
		if keyword, ok = f.keywordAt(offset); !ok {
			return f.parseBounded(offset, want, len(f.data), small) // the error of that
		}
	}
	end, err := f.rec.scan.end(keyword, f.stopper())
	if err != nil {
		return syntax.Value{}, 0, faults{}, f.gaveUp(err)
	}
	// The object is known to the scan by where its header begins.
	key := keyword
	if o, ok := headerBefore(f.data, int(keyword), f.limits.MaxObjects); ok {
		key = o.off
	}
	return f.parseBoundedAt(offset, key, want, end, small)
}

// keywordAt returns where the keyword obj of the header at offset is,
// as the parser reads the header there.
func (f *File) keywordAt(offset int64) (int64, bool) {
	_, _, pos, ok := f.parseHeader(f.data, offset)
	return int64(pos) - 3, ok
}

// longHeader is how far the header of an object, "12 0 obj", is read with
// the white space and the comments before and in it: a string or a comment
// of a million bytes was read to its end for each entry that led into it.
// An object whose header ends further on is found by a scan of the file.
const longHeader = 4 << 10

// parseHeader reads the header of an object at offset, within data, and
// returns where it ends; ok is false when there is none.
func (f *File) parseHeader(data []byte, offset int64) (num, gen int64, pos int, ok bool) {
	near := data[:min(int64(len(data)), offset+longHeader)]
	p := syntax.NewParser(near, int(offset), f.limits.MaxNesting)
	n, err1 := p.Object()
	g, err2 := p.Object()
	kw, err3 := p.Object()
	ok = err1 == nil && err2 == nil && err3 == nil && n.Kind == syntax.Int && g.Kind == syntax.Int &&
		kw.Kind == syntax.Keyword && kw.Equal("obj") && (p.Pos() < len(near) || len(near) == len(data))
	return n.N, g.N, p.Pos(), ok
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
func (f *File) parseBounded(offset int64, want int64, end int, small bool) (v syntax.Value, num int64, found faults, err error) {
	return f.parseBoundedAt(offset, offset, want, end, small)
}

// parseBoundedAt is parseBounded of the object read from offset whose
// header the scan found at key: the same place in a file read by
// scanning, and after offset where the cross-reference data leads to
// white space or a comment before the header.
func (f *File) parseBoundedAt(offset, key int64, want int64, end int, small bool) (v syntax.Value, num int64, found faults, err error) {
	v, num, found, _, err = f.parseTo(offset, want, end, small)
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
		v, num, found, _, err = f.parseTo(offset, want, to, small)
		found.short = false
	case pastSpent:
		found.short, found.lost = false, true
	}
	return v, num, found, err
}

// parseTo reads the indirect object at offset from the bytes of the
// file before end. found.short says that a string, an array or a
// dictionary of it was not closed at end, and pos where the parser
// stopped.
func (f *File) parseTo(offset int64, want int64, end int, small bool) (_ syntax.Value, num int64, found faults, pos int, _ error) {
	v, num, found, pos, _, err := f.parseFrom(offset, want, end, small)
	return v, num, found, pos, err
}

// parseFrom is parseTo, and says where the keyword obj of the header
// was read.
func (f *File) parseFrom(offset int64, want int64, end int, small bool) (_ syntax.Value, num int64, found faults, pos, keyword int, _ error) {
	if offset < 0 || offset >= int64(len(f.data)) {
		return syntax.Value{}, 0, faults{}, 0, 0, fmt.Errorf("offset %d is outside the file", offset)
	}
	num, gen, pos, ok := f.parseHeader(f.data[:end], offset)
	p := syntax.NewParser(f.data[:end], pos, f.limits.MaxNesting)
	if f.rebuilt || f.rec.scanned.Load() {
		defer func() { f.rec.scan.parsed.Add(int64(p.Pos()) - offset) }()
	}
	if !ok {
		return syntax.Value{}, 0, faults{}, pos, 0, fmt.Errorf("no object at offset %d", offset)
	}
	if want >= 0 && num != want {
		return syntax.Value{}, 0, faults{}, pos, 0, fmt.Errorf("offset %d holds object %d, not %d", offset, num, want)
	}
	keyword = pos - 3
	if small {
		// Read only as far as bigElems, to know whether the object is big:
		// found.cut says so. The value is not kept, and the big turn is not
		// taken (parseSmall).
		v, big, err := f.parseSmall(&p)
		found = faults{cut: big, skipped: p.Skipped, short: p.Unclosed}
		return v, num, found, p.Pos(), keyword, err
	}
	v, err := f.parse(&p, bigKey{at: pos, end: end})
	found, pos = faults{cut: p.Cut, skipped: p.Skipped, short: p.Unclosed}, p.Pos()
	if err == io.EOF || errors.Is(err, syntax.ErrSyntax) {
		found.empty = true
		return syntax.Value{}, num, found, pos, keyword, nil // "N G obj endobj" and the like: null
	}
	if err != nil {
		return syntax.Value{}, num, found, pos, keyword, err
	}
	if v.Kind == syntax.Keyword {
		found.empty = true
		return syntax.Value{}, num, found, pos, keyword, nil // endobj directly: null
	}
	if v.Kind == syntax.Dict {
		if start, ok := syntax.StreamData(f.data, p.Pos()); ok {
			v = syntax.Value{Kind: syntax.Stream, List: v.List, N: int64(start), Obj: uint32(num), Gen: generation(gen)}
		}
	}
	return v, num, found, pos, keyword, nil
}

// Object returns object number num. A free or missing object is null, as
// the specification says. An object that cannot be read is null too, and
// the reason is recorded as a warning.
func (f *File) Object(num int64) syntax.Value { return f.object(num, 0) }

// Empty reports whether the file has object num with nothing in it, as
// "12 0 obj endobj": it is read as null, as one that the file does not
// have is.
func (f *File) Empty(num int64) bool {
	s, err := f.parseObject(num, 0)
	return err == nil && s.empty
}

// objCell keeps an object as it was read (slot), and counts the times it
// was parsed.
type objCell struct {
	slot   atomic.Pointer[objSlot]
	parses atomic.Uint32
	// big is set once an object is found to be big (of more than bigElems
	// elements), so that a later ResolveSmall of it costs no parse.
	big atomic.Bool
	// notBig is set once an object is found not to be big, so that it is
	// asked once too: an object named by every image is not parsed again
	// for each to learn it.
	notBig atomic.Bool
	// smallParses counts the bounded parses done to learn whether the
	// object is big (bigObject); a big object is probed once however often
	// it is named.
	smallParses atomic.Uint32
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
// of a file weigh five times ObjCacheBytes at most, and one object
// (objSlot.weigh). An object parsed for the keepAfter-th time that would
// pass it is kept as any other, and parsed again when it is let go, as
// before keepAfter: that takes a file whose objects needed again and
// again weigh more than 16 MiB parsed. The nodes of a number tree that
// are kept without their arrays are within it (NumberTree.short).
const pinTimes = 4

// pin reserves w bytes of what may be kept for the rest of the reading,
// and reports whether they fit.
func (f *File) pin(w int64) bool {
	most := pinTimes * f.limits.ObjCacheBytes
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
// for nothing).
type objSlot struct {
	v     syntax.Value
	stm   int64
	note  *Record
	empty bool // the object is there and has no value (Empty)
	// weighs is what weigh said of it when it was parsed, for the readers
	// of a view (Heavy); 0 for an object that only a scan of the file found.
	weighs int64
}

func (f *File) object(num int64, depth int) syntax.Value {
	return f.read(num, f.slot(num, depth))
}

// slot returns object num as it is kept, or as it is parsed now, which f
// does not note yet (read); nil for one that f cannot read.
func (f *File) slot(num int64, depth int) *objSlot {
	if num <= 0 || depth > 8 || f.stoppedNow() {
		return nil
	}
	var cell *objCell
	far := false
	if num < int64(len(f.xref)) {
		// While the cross-reference data is read there is no slot to
		// keep an object in: a cross-reference stream can be reached
		// after a table has named objects, and its /Length or its
		// filters can be references to them. Such an object is read as
		// the data read so far finds it, and is not kept.
		if num < int64(len(f.objs)) {
			cell = &f.objs[num]
		}
	} else if _, ok := f.far[num]; !ok {
		// Beyond what the cross-reference data covers: an object that
		// only a scan of the file finds, or none, which is not kept.
		c, known := f.farCells.Load(num)
		if !known {
			s, ok, _ := f.recovered(num, depth)
			if ok && f.objs != nil {
				f.farCells.LoadOrStore(num, &objCell{})
			}
			return s
		}
		cell, far = c.(*objCell), true
	} else if f.objs != nil {
		c, _ := f.farCells.LoadOrStore(num, &objCell{})
		cell, far = c.(*objCell), true
	}
	if cell != nil {
		if cached := cell.slot.Load(); cached != nil {
			return cached
		}
	}
	s, err := f.parseObject(num, depth)
	if s != nil {
		s.weighs = s.weigh()
	}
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
	if cell == nil || f.GaveUp() {
		return s
	}
	// An object parsed for the keepAfter-th time is kept for the rest
	// of the reading: one that every page refers to, and that is let go
	// as often as what is kept is, is parsed keepAfter times at most,
	// however many pages there are.
	if cell.parses.Add(1) >= keepAfter {
		if w := s.weighs; f.pin(w) {
			if !cell.slot.CompareAndSwap(nil, s) {
				f.pinned.Add(-w) // another reader kept it first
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
		if f.kept.Add(s.weighs) > f.limits.ObjCacheBytes && f.letGo.CompareAndSwap(false, true) {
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
		s.v, _, what, err = f.parseAtCut(e.off, num, false)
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
		s.v, what, err = f.fromObjStm(e.off, num, int(e.idx), depth, false)
		if errors.Is(err, errObjStmSpent) || isGivenUp(err) {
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
			return &objSlot{v: rs.v, stm: rs.stm, note: n, empty: rs.empty}, nil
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
	}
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
	if s.weighs > heavyObject && f.log != nil {
		f.log.heavy += s.weighs
	}
	return s.v
}

// heavyObject is the weight from which an object counts in Heavy: that of
// some 1,000 values.
const heavyObject = 64 << 10

// Heavy returns what the heavy objects read through the view weigh, each as
// often as it was read: such an object is often parsed again each time
// (keepAfter, lastBig), and a small object can name it any number of times.
// It is the same whether it was parsed or was still kept.
func (f *File) Heavy() int64 {
	if f.log == nil {
		return 0
	}
	return f.log.heavy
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

// weigh estimates the memory an object that is kept takes: its values, the
// bytes of its names and strings, copies or not (one written with an escape
// is), and what was found wrong with it.
func (s *objSlot) weigh() int64 {
	values, data := count(&s.v)
	if s.note != nil {
		data += 512
	}
	return values*int64(unsafe.Sizeof(s.v)) + data
}

// count counts the values of an object, at any depth (it is nested no
// deeper than Limits.MaxNesting), and the bytes of its names and strings.
func count(v *syntax.Value) (values, data int64) {
	values, data = 1, int64(len(v.Data))
	for i := range v.List {
		n, b := int64(1), int64(len(v.List[i].Data))
		if len(v.List[i].List) > 0 {
			n, b = count(&v.List[i])
		}
		values, data = values+n, data+b
	}
	return values, data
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

// ResolveSmall is Resolve for an entry of an image that has a meaning only
// when small: its colour space, colour key, decode array or filters. It
// returns the value of Resolve, and false, for a value that is not a
// reference to a big object (one of more than bigElems elements); for such
// a reference it returns null and true, having read at most the first
// bigElems elements of the object, once, and nothing of it is kept. A big
// object is one however it is read, and the answer does not depend on what
// was read before or on how many readers there are.
func (f *File) ResolveSmall(v syntax.Value) (out syntax.Value, big bool) {
	return f.resolveSmall(v, 0)
}

func (f *File) resolveSmall(v syntax.Value, depth int) (out syntax.Value, big bool) {
	for hops := 0; v.Kind == syntax.Ref; hops++ {
		if hops >= 32 {
			return syntax.Value{}, false
		}
		num := v.N
		if f.bigObject(num, depth) {
			f.CutOnce(boundBigUsed, strconv.FormatInt(num, 10), 1, 0)
			return syntax.Value{}, true
		}
		v = f.object(num, depth)
	}
	return v, false
}

// cellFor returns the cell that keeps object num, or nil for an object
// that has no cell (one beyond the cross-reference data that is not kept).
func (f *File) cellFor(num int64) (cell *objCell) {
	if num < int64(len(f.xref)) {
		if num < int64(len(f.objs)) {
			return &f.objs[num]
		}
		return nil
	}
	if _, ok := f.far[num]; !ok {
		c, _ := f.farCells.Load(num)
		cell, _ = c.(*objCell)
		return cell
	}
	if f.objs != nil {
		c, _ := f.farCells.LoadOrStore(num, &objCell{})
		cell, _ = c.(*objCell)
	}
	return cell
}

// bigObject reports whether object num is big: of more than bigElems
// elements. The answer is remembered in the object's cell, so that the
// first call parses at most its first bigElems elements and every later one
// costs nothing, with any number of readers. An object read whole by
// Resolve first is probed the same way: the answer does not depend on
// what was read before. The big turn is never taken and lastBig is never
// set.
func (f *File) bigObject(num int64, depth int) bool {
	if num <= 0 {
		return false // no such object, as in slot
	}
	cell := f.cellFor(num)
	if cell != nil {
		if cell.big.Load() {
			return true
		}
		if cell.notBig.Load() {
			return false
		}
		cell.smallParses.Add(1)
	}
	big, known := f.parseObjectSmall(num, depth)
	if cell != nil && known {
		if big {
			cell.big.Store(true)
		} else {
			cell.notBig.Store(true)
		}
	}
	return big
}

// parseObjectSmall reads object num only as far as bigElems, to know
// whether it is big. It is the narrow path of parseObject that does not
// read the whole of a big object, and does not keep it: nothing of it is
// noted or counted here. An object in an object stream is found the same
// way.
func (f *File) parseObjectSmall(num int64, depth int) (big, known bool) {
	e, _ := f.entryOf(num)
	switch e.kind {
	case entryOffset:
		if _, _, what, err := f.parseAtCut(e.off, num, true); err == nil {
			return what.cut, true
		}
	case entryCompressed:
		if _, what, err := f.fromObjStm(e.off, num, int(e.idx), depth, true); err == nil {
			return what.cut, true
		}
	}
	// An object the table does not name, or that is not where it says, is
	// found by Resolve itself (recovered): it is not known to be big here,
	// nor is one whose reading was given up, and it is asked again.
	return false, false
}

// RefNumber returns the object number v refers to, or 0 if v is not a
// reference. Object 0 is never a real object.
func RefNumber(v syntax.Value) int64 {
	if v.Kind == syntax.Ref {
		return v.N
	}
	return 0
}
