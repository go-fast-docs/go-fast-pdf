// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"cmp"
	"errors"
	"math"
	"slices"
	"sort"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Recovery: reading a file whose cross-reference data is wrong.
//
// The objects of a PDF announce themselves ("12 0 obj"), so a reader can
// find them without the cross-reference data by scanning the file. That
// is done in two situations:
//
//   - The cross-reference data as a whole is unusable: no startxref, an
//     offset that leads nowhere, no trailer, no catalog. Open then calls
//     rebuild, and the scan replaces the table.
//   - The table is usable but wrong about an object, or does not mention
//     it. The first such object triggers one scan of the file, kept as a
//     second index beside the table (recovered).
//
// Whether an object is taken from the recovery index depends only on that
// object's own entry, never on what was read before, so the result does
// not depend on the order in which goroutines ask.
//
// An object that the scan found ends, at the latest, where the next
// object header that the scan found begins: it is parsed no further
// (scanned.end). Without that, an object that opens a string and never
// closes it is parsed to the end of the file, and a file of many of them
// costs objects times size: the scan looks at every object that says it
// is a catalog, a cross-reference stream, an encryption dictionary or an
// object stream. With it, each pass of the scan costs the size of the
// file.

// found is one object header located by the scan.
type found struct {
	num int64
	gen uint16
	off int64
}

// scanObjects returns every indirect object header in data, in file
// order: a number, a generation and the keyword obj, separated by white
// space and standing on their own.
func scanObjects(data []byte, maxObjects int) []found {
	out, _ := scanObjectsStop(data, maxObjects, nil)
	return out
}

// scanObjectsStop is scanObjects that can be given up: stop, when not
// nil, is asked now and then, and its error is returned.
//
// The headers are counted first and the list made at that length: a
// list that grows as they are found is, each time it grows, there
// twice. That is one more search of the file for the keyword.
func scanObjectsStop(data []byte, maxObjects int, stop func() error) ([]found, error) {
	n := 0
	if err := scanHeaders(data, 0, maxObjects, stop, func(found) bool { n++; return true }); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	out := make([]found, 0, n)
	err := scanHeaders(data, 0, maxObjects, stop, func(o found) bool { out = append(out, o); return true })
	if err != nil {
		return nil, err
	}
	return out, nil
}

// scanHeaders gives to yield, in file order, every object header of
// data whose keyword is at pos or after it, until yield returns false.
// stop, when not nil, is asked now and then, and its error is returned.
func scanHeaders(data []byte, pos, maxObjects int, stop func() error, yield func(found) bool) error {
	for n := 0; ; n++ {
		if stop != nil && n&1023 == 1023 {
			if err := stop(); err != nil {
				return err
			}
		}
		i := bytes.Index(data[pos:], []byte("obj"))
		if i < 0 {
			return nil
		}
		k := pos + i
		pos = k + 3
		if o, ok := headerBefore(data, k, maxObjects); ok && !yield(o) {
			return nil
		}
	}
}

// headerBefore returns the object header whose keyword obj is at k, if
// there is one: a number, a generation and the keyword, separated by
// white space and standing on their own.
func headerBefore(data []byte, k, maxObjects int) (found, bool) {
	// The keyword must end here ("object" does not count) and be
	// preceded by white space ("endobj" does not count).
	if k+3 < len(data) && syntax.IsRegular(data[k+3]) {
		return found{}, false
	}
	j := k
	for j > 0 && syntax.IsSpace(data[j-1]) {
		j--
	}
	if j == k {
		return found{}, false
	}
	gen, j, ok := digitsBefore(data, j, 5)
	if !ok {
		return found{}, false
	}
	sep := j
	for j > 0 && syntax.IsSpace(data[j-1]) {
		j--
	}
	if j == sep {
		return found{}, false
	}
	num, j, ok := digitsBefore(data, j, 10)
	if !ok || (j > 0 && syntax.IsRegular(data[j-1])) {
		return found{}, false
	}
	if num <= 0 || num >= int64(maxObjects) {
		return found{}, false
	}
	return found{num: num, gen: uint16(min(gen, 65535)), off: int64(j)}, true
}

// digitsBefore reads the run of at most max digits that ends at end and
// returns its value and where it starts.
func digitsBefore(data []byte, end, max int) (value int64, start int, ok bool) {
	start = end
	for start > 0 && end-start < max && data[start-1] >= '0' && data[start-1] <= '9' {
		start--
	}
	if start == end {
		return 0, end, false
	}
	for _, c := range data[start:end] {
		value = value*10 + int64(c-'0')
	}
	return value, start, true
}

// mentions reports whether the first part of the object at off, up to
// its stream data or its end, contains the given name. It is a cheap
// test that spares parsing every object of a large file. The object
// ends at next at the latest, where the header after it begins: the
// test looks at no more, so that a pass over the objects of a file
// looks at each byte once, however short the objects are.
func (f *File) mentions(off, next int64, name string) bool {
	window := f.data[off:min(int64(len(f.data)), off+1024, max(next, off))]
	f.rec.scan.looked.Add(int64(len(window)))
	if i := bytes.Index(window, []byte("stream")); i >= 0 {
		window = window[:i]
	}
	if i := bytes.Index(window, []byte("endobj")); i >= 0 {
		window = window[:i]
	}
	return bytes.Contains(window, []byte(name))
}

// scanned is what a scan of the file found, kept for reading the
// objects it found: where their headers begin.
//
// Four bytes are kept for a header (eight in a file of 4 GiB or more),
// for the first headers of the file up to headsKept of them, which is
// one for each 32 bytes of the file and 65,536 at least: 1/8 of the
// size of the file at most, or 256 KiB. A file has more headers than
// that when its objects are shorter than 32 bytes on average, header
// and endobj included. Where the header after one past those kept
// begins is found by searching the file from there, as the scan did:
// that costs the length of the object, each time it is read.
type scanned struct {
	data       []byte
	maxObjects int
	// small or large are where the headers kept begin, in file order.
	small []uint32 // a file below 4 GiB
	large []int64
	// all is set when every header of the file is kept.
	all bool
	// parsed counts the bytes of the file that were parsed for objects
	// the scan found, for the tests: what the scan costs.
	parsed atomic.Int64
	// searched counts the bytes searched for a header past those kept,
	// for the tests.
	searched atomic.Int64
	// looked counts the bytes that the scan itself looked at: the two
	// passes that find the headers, the search for the trailers, and
	// the beginnings of the objects that are tested for what they say
	// they are (mentions).
	looked atomic.Int64

	// mu guards from and to, the last search for a header past those
	// kept: no header begins after from and before to, where one does,
	// or where the file ends. Asking again within them searches nothing:
	// the trailers of a file, which are asked for one after the other,
	// cost one search between two headers and not one each.
	mu       sync.Mutex
	from, to int64
	searches bool

	past past
}

// work is what the scan and the reading of the objects it found have
// cost so far: the bytes parsed, searched and looked at, added.
func (s *scanned) work() int64 { return s.parsed.Load() + s.searched.Load() + s.looked.Load() }

// headsKept is how many headers are kept of a file of size bytes.
func headsKept(size int) int { return max(1<<16, size/32) }

// set keeps where the headers of objects are, of a scan of data.
func (s *scanned) set(data []byte, maxObjects int, objects []found) {
	s.data, s.maxObjects = data, maxObjects
	s.small, s.large, s.searches = nil, nil, false
	s.past.started, s.past.spent, s.past.closed = false, false, nil
	n := min(len(objects), headsKept(len(data)))
	s.all = n == len(objects)
	if int64(len(data)) > math.MaxUint32 {
		s.large = make([]int64, n)
		for i := range s.large {
			s.large[i] = objects[i].off
		}
		return
	}
	s.small = make([]uint32, n)
	for i := range s.small {
		s.small[i] = uint32(objects[i].off)
	}
}

// after returns where the first header after off begins, or -1 when
// there is none. stop, when not nil, is asked while the file is
// searched for a header past those kept, and its error is returned:
// nothing is kept of a search that was given up.
//
// A search costs the bytes from off to the header found. The offsets
// asked for are those of headers, whose searches do not overlap, or
// follow one another (the trailers of a file, the objects looked at in
// file order by closes), where the last search answers for all that
// lie within it.
func (s *scanned) after(off int64, stop func() error) (int64, error) {
	if s.large != nil {
		if i, _ := slices.BinarySearch(s.large, off+1); i < len(s.large) {
			return s.large[i], nil
		}
	} else if off < math.MaxUint32 {
		if i, _ := slices.BinarySearch(s.small, uint32(off+1)); i < len(s.small) {
			return int64(s.small[i]), nil
		}
	}
	if s.all || off+1 >= int64(len(s.data)) {
		return -1, nil
	}
	// Past the headers kept: found as the scan found it.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.searches && off >= s.from && off < s.to {
		if s.to >= int64(len(s.data)) {
			return -1, nil
		}
		return s.to, nil
	}
	next := int64(len(s.data))
	// The keyword of a header that begins after off is after off.
	err := scanHeaders(s.data, int(max(off+1, 0)), s.maxObjects, stop, func(o found) bool {
		if o.off <= off {
			return true // its number begins at off or before it
		}
		next = o.off
		return false
	})
	if err != nil {
		return 0, givenUp{err}
	}
	s.searched.Add(next - off)
	s.from, s.to, s.searches = off, next, true
	if next >= int64(len(s.data)) {
		return -1, nil
	}
	return next, nil
}

// end returns where the object whose header begins at off ends at the
// latest: where the next header begins, or where the file ends. The
// error is that of a search given up (after).
func (s *scanned) end(off int64, stop func() error) (int, error) {
	next, err := s.after(off, stop)
	if err != nil {
		return 0, err
	}
	if next >= 0 {
		return int(next), nil
	}
	return len(s.data), nil
}

// past is what is known of the objects of a scanned file that are not
// closed where the next header begins (File.closes).
type past struct {
	mu sync.Mutex
	// started is set once left and next are.
	started bool
	// next is where the header of the first object not looked at yet
	// begins, -1 when all were.
	next int64
	// left is what is left of the bytes that may be parsed past the
	// next header, for all the objects of the file together.
	left int64
	// spent is set when left was used up, or closed is full, at the
	// object whose header begins at spentFrom: it and the objects
	// after it are not read past the next header.
	spent     bool
	spentFrom int64
	// closed are the objects that close past the next header, and
	// where: in file order.
	closed []closedAt
}

// closedAt is an object, by where its header begins, that is closed at
// end, past the next header.
type closedAt struct{ off, end int64 }

const (
	// pastTimes is how many times the size of the file may be parsed
	// past the next header, for all its objects together.
	pastTimes = 2
	// pastObjects is how many objects of a file are read past the next
	// header.
	pastObjects = 4096
)

// How an object that is not closed where the next header begins is
// read.
const (
	// pastCut: as far as the next header. It does not close where an
	// object ends, anywhere in the file.
	pastCut = iota
	// pastClosed: as far as where it closes.
	pastClosed
	// pastSpent: as far as the next header, because the file has more
	// such objects than are read further: where it closes was not
	// looked for.
	pastSpent
)

// closes says how the object whose header the scan found at off, and
// which is not closed where the next header begins, is read, and where
// it ends when that is past the next header.
//
// A string can hold what reads as a header ("as written in 9 0 obj of
// the old file"), and the object is then not closed at the "header": it
// is read on, to where it closes, when it ends there as an object does,
// with endobj, with stream, at the next header or at the end of the
// file. An object that is damaged does not: a string that is never
// closed runs to the end of the file, or to a parenthesis of something
// else. It is read as far as the next header, as before.
//
// What is parsed past the next header is bounded, for all the objects
// of the file together, by pastTimes its size, and the objects read so
// by pastObjects: a file of objects that each open a string costs that,
// and not objects times size. The bound is used in file order, whatever
// the order the objects are asked for in: the objects before the one
// asked for are looked at first, each as far as the next header, which
// is once the size of the file at most. What is read is then the same
// for any number of workers.
//
// What reads as a header inside such an object stays the header of an
// object, as it was before the scan was bounded: an object that takes
// in others because it is damaged and closes by chance must not make
// those others disappear.
//
// The error is that of a reading given up (stopper): the objects looked
// at before it stay looked at, and the next reader goes on from there.
func (f *File) closes(off int64) (end int, how int, err error) {
	s := &f.rec.scan
	p := &s.past
	stop := f.stopper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started {
		first, err := s.after(-1, stop)
		if err != nil {
			return 0, 0, f.gaveUp(err)
		}
		p.started, p.next, p.left = true, first, pastTimes*int64(len(f.data))
	}
	for n := 0; !p.spent && p.next >= 0 && p.next <= off; n++ {
		if stop != nil && n&63 == 63 {
			if err := stop(); err != nil {
				return 0, 0, f.gaveUp(err)
			}
		}
		at := p.next
		next, err := s.after(at, stop)
		if err != nil {
			return 0, 0, f.gaveUp(err)
		}
		// From here the object at at is looked at whole, or not at all: the
		// parsing of a big one is given up where it waits for its turn.
		if p.next = next; p.next < 0 {
			break // the last object ends with the file
		}
		_, _, found, _, err := f.parseTo(at, -1, int(p.next), false)
		if isGivenUp(err) {
			p.next = at // not looked at: the next reader begins with it
			return 0, 0, f.gaveUp(err)
		}
		if !found.short {
			continue
		}
		if p.left <= 0 || len(p.closed) >= pastObjects {
			p.spent, p.spentFrom = true, at
			break
		}
		limit := min(int64(len(f.data)), at+p.left)
		_, _, found, pos, err := f.parseTo(at, -1, int(limit), false)
		if isGivenUp(err) {
			p.next = at
			return 0, 0, f.gaveUp(err)
		}
		p.left -= int64(pos) - at
		switch {
		case found.short && limit < int64(len(f.data)):
			p.spent, p.spentFrom = true, at
		case !found.short && f.endsAt(pos):
			p.closed = append(p.closed, closedAt{at, int64(pos)})
		}
	}
	if p.spent && off >= p.spentFrom {
		return 0, pastSpent, nil
	}
	if i, ok := slices.BinarySearchFunc(p.closed, off, func(c closedAt, off int64) int { return cmp.Compare(c.off, off) }); ok {
		return int(p.closed[i].end), pastClosed, nil
	}
	return 0, pastCut, nil
}

// endsAt reports whether an object that closes at pos ends there as an
// object does: endobj or stream follows, or the header of the next
// object, or nothing.
//
// Whether a header begins there is read there (headerAt). It was asked
// of the scan, as where the next header after the byte before begins:
// past the headers kept that is a search of the file as far as the next
// header, for each object looked at, and a file of objects nested in
// one another before a long run with no header was searched 1,083 times
// over for one object.
func (f *File) endsAt(pos int) bool {
	at := syntax.SkipSpace(f.data, pos)
	return at >= len(f.data) || syntax.HasPrefixAt(f.data, at, "endobj") || syntax.HasPrefixAt(f.data, at, "stream") ||
		headerAt(f.data, at, f.limits.MaxObjects)
}

// headerAt reports whether the header of an object begins at at, as
// scanHeaders finds them: a number of at most ten digits that follows
// no regular character, white space, a generation whose last five
// digits follow white space, white space, and the keyword obj on its
// own.
func headerAt(data []byte, at, maxObjects int) bool {
	_, ok := headerKeyword(data, at, maxObjects)
	return ok
}

// headerKeyword is headerAt, and returns where the keyword obj of the
// header is.
func headerKeyword(data []byte, at, maxObjects int) (int, bool) {
	_, kw, ok := headerParts(data, at, maxObjects)
	return kw, ok
}

// headerParts is headerKeyword, and returns the number of the object.
func headerParts(data []byte, at, maxObjects int) (num int64, kw int, ok bool) {
	if at < 0 || at >= len(data) || at > 0 && syntax.IsRegular(data[at-1]) {
		return 0, 0, false
	}
	i := at
	for i < len(data) && data[i] >= '0' && data[i] <= '9' {
		if i-at >= 10 {
			return 0, 0, false // the ten digits before the white space follow a digit
		}
		num = num*10 + int64(data[i]-'0')
		i++
	}
	if i == at || num <= 0 || num >= int64(maxObjects) {
		return 0, 0, false
	}
	sep := i
	for i < len(data) && syntax.IsSpace(data[i]) {
		i++
	}
	if i == sep {
		return 0, 0, false
	}
	gen := i
	for i < len(data) && data[i] >= '0' && data[i] <= '9' {
		i++
	}
	// A generation of more than five digits is read by its last five,
	// which then follow a digit and no white space.
	if i == gen || i-gen > 5 {
		return 0, 0, false
	}
	sep = i
	for i < len(data) && syntax.IsSpace(data[i]) {
		i++
	}
	if i == sep || !syntax.HasPrefixAt(data, i, "obj") {
		return 0, 0, false
	}
	if i+3 < len(data) && syntax.IsRegular(data[i+3]) {
		return 0, 0, false
	}
	return num, i, true
}

// headerWithin reports whether the header of an object begins after
// off and before end, where the object whose header begins at off was
// read to: text that reads as a header, in a string of the object, or
// the header of the object after it, which the object runs into. The
// bytes looked at are those of the object, and the digits and white
// space after it, which a header that begins in it can go on in.
func headerWithin(data []byte, off int64, end, maxObjects int) bool {
	if int64(end) <= off {
		return false
	}
	to := end
	for to < len(data) && (syntax.IsSpace(data[to]) || data[to] >= '0' && data[to] <= '9') {
		to++
	}
	to = min(len(data), to+4) // obj, and what follows it
	for pos := int(off) + 1; ; {
		i := bytes.Index(data[pos:to], []byte("obj"))
		if i < 0 {
			return false
		}
		k := pos + i
		pos = k + 3
		if o, ok := headerBefore(data, k, maxObjects); ok && o.off > off {
			return o.off < int64(end)
		}
	}
}

// stopped asks, for one in 64 of the steps of a loop, counted by n,
// whether the reading was given up, and returns the error of that.
func (f *File) stopped(n int) error {
	if n&63 != 63 {
		return nil
	}
	if stop := f.stopper(); stop != nil {
		return stop()
	}
	return nil
}

// stopper returns the function that says whether the reading was given
// up: that of the opening of the file (OpenStop) while it is opened,
// that of the view (StopBy) after; nil for none.
func (f *File) stopper() func() error {
	if f.stop != nil {
		return f.stop
	}
	if f.log != nil && f.log.stop != nil {
		return f.log.stop.Err
	}
	return nil
}

// stoppedNow asks, for every object that is looked up, whether the reading
// was given up, and notes it: from then on every object is null.
func (f *File) stoppedNow() bool {
	var err error
	switch {
	case f.GaveUp(), f.stop != nil && f.rec.gaveUp != nil:
		return true
	case f.stop != nil:
		err = f.stop()
	case f.log != nil && f.log.stop != nil:
		err = f.log.stop.Err()
	}
	if err != nil {
		f.gaveUp(err)
	}
	return err != nil
}

// Once reads, for all the readers of the file, what is read once. Unlike
// with a sync.Once, a reading that was given up (read returns false) does
// not count: the next reader that needs it makes it.
type Once struct {
	mu   sync.Mutex
	done atomic.Bool
}

func (o *Once) Do(read func() (whole bool)) {
	if o.done.Load() {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.done.Load() {
		return
	}
	whole := true // also where read panics, as with a sync.Once
	defer func() { o.done.Store(whole) }()
	whole = read()
}

// A Stopper says whether a reading was given up: Err returns the error
// of that, and nil while the reading goes on. A context.Context is one.
// A pointer is one without an allocation, where a function that refers
// to something is one allocation each time it is made: a view is made
// for every page.
type Stopper interface{ Err() error }

// stopFunc is a function as a Stopper.
type stopFunc func() error

func (s stopFunc) Err() error { return s() }

// StopBy gives the view a function that is asked, for each object that is
// looked up and while the file is scanned for one that its
// cross-reference data gets wrong (recovered), whether the reading was
// given up: from its error on every object is null, and the scan is made
// again for the next reader that needs it. What a view that was given up
// read is to be thrown away. A Record read through the view has its stop.
func (f *File) StopBy(stop Stopper) {
	if f.log != nil {
		f.log.stop = stop
	}
}

// recoverTrailer puts a trailer together from what the file still has:
// its trailer dictionaries and the dictionaries of its cross-reference
// streams, later ones overriding earlier ones, and failing those the
// last object that says it is the catalog.
func (f *File) recoverTrailer(objects []found) (syntax.Value, error) {
	type candidate struct {
		pos  int64
		dict syntax.Value
	}
	var candidates []candidate
	keyword := []byte("trailer")
	next := bytes.Index(f.data, keyword)
	f.rec.scan.looked.Add(int64(len(f.data))) // for the keyword, all in all
	for n := 0; next >= 0; n++ {
		if err := f.stopped(n); err != nil {
			return syntax.Value{}, err
		}
		if f.spent() {
			break
		}
		at := next + len(keyword)
		// A trailer dictionary ends before the next trailer keyword and
		// before the next object: it is parsed no further. One that
		// opens a string and does not close it would be parsed to the
		// end of the file, for every keyword of a file of them.
		end, err := f.rec.scan.end(int64(at), f.stop)
		if err != nil {
			return syntax.Value{}, err
		}
		if next = bytes.Index(f.data[at:], keyword); next >= 0 {
			next += at
			end = min(end, next)
		}
		p := syntax.NewParser(f.data[:end], at, f.limits.MaxNesting)
		v, err := p.Object()
		f.rec.scan.parsed.Add(int64(p.Pos() - at))
		if err == nil && v.Kind == syntax.Dict {
			candidates = append(candidates, candidate{int64(at), v})
		}
		if len(candidates) > f.limits.MaxXRefSections {
			break
		}
	}
	for n, o := range objects {
		if err := f.stopped(n); err != nil {
			return syntax.Value{}, err
		}
		if f.spent() {
			break
		}
		if !f.mentions(o.off, nextOff(objects, n), "/XRef") {
			continue
		}
		if v, err := f.parseAt(o.off, o.num); err == nil && v.Kind == syntax.Stream && v.Get("Type").IsName("XRef") {
			candidates = append(candidates, candidate{o.off, v.AsDict()})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].pos < candidates[j].pos })

	keys := []string{"Root", "Info", "Encrypt", "ID"}
	values := make([]syntax.Value, len(keys))
	for _, c := range candidates {
		for i, key := range keys {
			if v := c.dict.Get(key); !v.IsNull() {
				values[i] = v
			}
		}
	}
	if values[0].IsNull() {
		for i, o := range slices.Backward(objects) {
			if err := f.stopped(i); err != nil {
				return syntax.Value{}, err
			}
			if f.spent() {
				break
			}

			if !f.mentions(o.off, nextOff(objects, i), "/Catalog") {
				continue
			}
			if v, err := f.parseAt(o.off, o.num); err == nil && v.Kind == syntax.Dict && v.Get("Type").IsName("Catalog") {
				values[0] = syntax.Value{Kind: syntax.Ref, N: o.num, Gen: o.gen}
				break
			}
		}
	}
	if values[2].IsNull() {
		// No trailer says the file is encrypted. If it holds an
		// encryption dictionary all the same, it is: reading it as if
		// it were not would pass ciphertext on as text.
		for i, o := range slices.Backward(objects) {
			if err := f.stopped(i); err != nil {
				return syntax.Value{}, err
			}
			if f.spent() {
				break
			}

			if !f.mentions(o.off, nextOff(objects, i), "/Standard") {
				continue
			}
			v, err := f.parseAt(o.off, o.num)
			if err == nil && v.Kind == syntax.Dict && v.Get("Filter").IsName("Standard") && v.Has("O") && v.Has("U") && v.Has("P") {
				values[2] = syntax.Value{Kind: syntax.Ref, N: o.num, Gen: o.gen}
				f.rec.lostTrailer = true
				break
			}
		}
	}
	var list []syntax.Value
	for i, key := range keys {
		if !values[i].IsNull() {
			list = append(list, syntax.Value{Kind: syntax.Name, Data: []byte(key)}, values[i])
		}
	}
	return syntax.Value{Kind: syntax.Dict, List: list}, nil
}

// located says where the scan found an object and how late in the file
// that place is. Of two places for one object the later one is the newer
// revision.
type located struct {
	e   entry
	pos int64
	// stm is the object number of the object stream that holds the
	// object, when e says it is inside one. e identifies the stream by
	// its offset; the rebuilt table identifies it by this number.
	stm int64
}

// locate builds the index of every object the scan can reach: the
// objects found directly, and those inside the object streams among
// them. An object stream is identified by the offset of its own header,
// which is also its position for deciding which revision is newer.
//
// depth is passed on to everything that might follow a reference. The
// index built on first need passes noResolve: while it is being built no
// reference may be followed, because following one could ask for the
// index itself.
//
// The error is that of a reading given up (OpenStop).
func (f *File) locate(objects []found, depth int) (map[int64]located, error) {
	index := make(map[int64]located, len(objects))
	for _, o := range objects {
		index[o.num] = located{e: entry{kind: entryOffset, off: o.off, gen: o.gen}, pos: o.off}
	}
	for n, o := range objects {
		if err := f.stopped(n); err != nil {
			return nil, err
		}
		if f.spent() {
			if f.rec.unlooked == 0 {
				f.rec.unlooked, f.rec.found = len(objects)-n, len(objects)
			}
			break
		}
		if !f.mentions(o.off, nextOff(objects, n), "/ObjStm") {
			continue
		}
		// An object stream is decoded: the stop is asked before each,
		// and not for one object in 64 only.
		if stop := f.stopper(); stop != nil {
			if err := stop(); err != nil {
				return nil, err
			}
		}
		s, _, err := f.objStmAt(o, depth)
		if err != nil {
			continue
		}
		for i, num := range s.nums {
			if num <= 0 || num >= int64(f.limits.MaxObjects) {
				continue
			}
			if have, ok := index[num]; ok && have.pos > o.off {
				continue // a newer copy of the object comes later in the file
			}
			index[num] = located{e: entry{kind: entryCompressed, off: o.off, idx: int32(i)}, pos: o.off, stm: o.num}
		}
	}
	return index, nil
}

// nextOff returns where the header after that of objects[i] begins, of
// the objects of a scan, in file order: the end of the file, as far as
// a test of a few bytes goes, after the last.
func nextOff(objects []found, i int) int64 {
	if i+1 < len(objects) {
		return objects[i+1].off
	}
	return math.MaxInt64
}

// scanWork is how many times the size of a file its opening by a scan
// (rebuild) may parse and search, bytes parsed and bytes searched
// added: the two passes that find the headers, the search for the
// trailers, a look at the beginning of each object for each of the
// four things that are looked for (cross-reference streams, a catalog,
// an encryption dictionary, object streams), the parsing of those
// that have one, and of the objects not closed where the next begins
// (closes). A file made of objects that each say they are all four,
// around others that are not closed, takes more: the scan then ends
// what it is looking for, the file is read by what was found, and it
// says that objects of it may not have been found (spent). What is
// under way when the bound is reached is finished: one object more.
var scanWork int64 = 16

// spent reports whether the opening of the file by a scan has parsed
// and searched more than scanWork times its size, and notes it. It
// says so only while a file is opened by a scan, which one goroutine
// does: what is found is the same every time.
func (f *File) spent() bool {
	if !f.rebuilding {
		return false
	}
	s := &f.rec.scan
	if !f.rec.spent && s.work() > scanWork*int64(len(f.data)) {
		f.rec.spent = true
	}
	return f.rec.spent
}

// objStmAt loads the object stream whose header the scan found. It is
// cached under a key that cannot collide with an object number.
func (f *File) objStmAt(o found, depth int) (*objStm, *stmRec, error) {
	return f.objStm(-o.off-1, depth, objStmGet(o))
}

// objStmGet reads the object stream whose header the scan found.
func objStmGet(o found) func(*File) syntax.Value {
	return func(v *File) syntax.Value {
		val, err := v.parseScanned(o.off, o.num)
		if err != nil || !val.Get("Type").IsName("ObjStm") {
			return syntax.Value{}
		}
		return v.decryptObject(val, int64(val.Obj), val.Gen, o.off)
	}
}

// noResolve is a depth at which no indirect reference is followed.
const noResolve = 9

// rebuild replaces the cross-reference data with what a scan of the file
// finds. It is used when the data as a whole is unusable.
func (f *File) rebuild() error {
	objects, err := scanObjectsStop(f.data, f.limits.MaxObjects, f.stop)
	if err != nil {
		return err
	}
	if len(objects) == 0 {
		return malformed("the file contains no objects")
	}
	f.rec.scan.set(f.data, f.limits.MaxObjects, objects)
	f.rec.scan.looked.Add(2 * int64(len(f.data))) // the two passes for the headers
	f.rec.scanned.Store(true)
	f.rebuilding = true
	defer func() { f.rebuilding = false }()
	// First the objects found directly, which is enough to read the
	// trailer and the encryption dictionary; then, with decryption in
	// place, the objects inside object streams.
	f.xref, f.far, f.set, f.xrefStms = nil, nil, 0, nil
	f.rebuilt = true
	f.disagree = 0 // the cross-reference data is not what is read
	for _, o := range objects {
		if _, ok := f.entryOf(o.num); ok && o.num > 0 {
			f.redefined++ // the later definition is the one read
		}
		f.putEntry(o.num, entry{kind: entryOffset, off: o.off, gen: o.gen})
	}
	f.settle()
	f.resetObjects()
	if f.trailer, err = f.recoverTrailer(objects); err != nil {
		return err
	}
	// Nothing else may trigger a second scan: the table now is the scan.
	f.rec.built.Store(true)
	if err := f.setupEncryption(); err != nil {
		return err
	}
	index, err := f.locate(objects, 0)
	if err != nil {
		return err
	}
	for num, loc := range index {
		if loc.e.kind == entryCompressed {
			// The table names an object stream by its number.
			loc.e.off = loc.stm
		}
		f.putEntry(num, loc.e)
	}
	f.settle()
	f.resetObjects()
	if f.Resolve(f.trailer.Get("Root")).IsDict() {
		return nil
	}
	// No trailer names a usable catalog. Look for an object that says it
	// is one, the highest-numbered first; that includes objects inside
	// object streams, which the first search could not see.
	nums := make([]int64, 0, len(index))
	for num := range index {
		nums = append(nums, num)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] > nums[j] })
	for n, num := range nums {
		if err := f.stopped(n); err != nil {
			return err
		}
		if f.spent() {
			break
		}
		if v := f.Object(num); v.Kind == syntax.Dict && v.Get("Type").IsName("Catalog") {
			f.trailer.List = append([]syntax.Value{{Kind: syntax.Name, Data: []byte("Root")}, {Kind: syntax.Ref, N: num}}, f.trailer.List...)
			return nil
		}
	}
	return malformed("the file has no document catalog")
}

// Rebuilt reports whether the file's cross-reference data was unusable
// and its objects were found by scanning, and how many of the objects
// found that way were defined more than once. Of several definitions
// the last in the file is read, as it is the newest when a file was
// saved in steps.
func (f *File) Rebuilt() (rebuilt bool, redefined int) { return f.rebuilt, f.redefined }

// Disagree returns the number of objects that the cross-reference table
// of a hybrid section and its cross-reference stream (XRefStm) put in
// two places: a program that reads only tables and one that reads the
// stream read different objects. The table's place is the one read.
func (f *File) Disagree() int { return f.disagree }

// putEntry sets the entry of object num, replacing any earlier one.
func (f *File) putEntry(num int64, e entry) {
	if num <= 0 || num >= int64(f.limits.MaxObjects) {
		return
	}
	if !f.dense(num) {
		f.putFar(num, e)
		return
	}
	delete(f.far, num)
	f.xref[num] = e
}

// recovery is the second index, built on first need.
type recovery struct {
	// lostTrailer is set when the encryption dictionary was found by
	// scanning because no trailer names it.
	lostTrailer bool
	// mu is held while index is made; built is set once it is. gaveUp
	// is the error of the function given to OpenStop, when it ended the
	// making of index while the file was opened: the opening returns it.
	mu     sync.Mutex
	built  atomic.Bool
	gaveUp error
	// scanned is set once scan holds where the headers of the file
	// begin (rebuild, index, heads).
	scanned atomic.Bool
	// spent is set when the opening of the file by a scan reached its
	// bound of work (File.spent). unlooked are the objects of the found
	// that the look for object streams had not reached then (locate).
	spent           bool
	unlooked, found int
	index           map[int64]located
	// used is what building index used and found, through a view of its
	// own: every object stream of the file, as far as the limit goes.
	used *Record
	// scan is where the scan found the objects: of the scan that
	// replaced the table (rebuild), or of the one that made index.
	scan scanned
}

// index makes the second index, of a scan of the file, for the first
// reader that needs it, and reports whether it is there. The scan and
// the reading of the object streams it finds can be given up, by the
// function of the opening or of the view (stopper): nothing is kept
// then, and the next reader that needs the index makes it. The error
// is that of a reading given up (GivenUp), and nil when the index is
// there.
func (f *File) index() error {
	f.rec.mu.Lock()
	defer f.rec.mu.Unlock()
	if f.rec.built.Load() {
		return nil
	}
	if f.rec.gaveUp != nil {
		return givenUp{f.rec.gaveUp} // the opening was given up: it is not asked again
	}
	stop := f.stopper()
	objects, err := scanObjectsStop(f.data, f.limits.MaxObjects, stop)
	var index map[int64]located
	var used *Record
	if err == nil {
		if !f.rec.scanned.Load() {
			f.rec.scan.set(f.data, f.limits.MaxObjects, objects)
			f.rec.scanned.Store(true)
		}
		f.rec.scan.looked.Add(2 * int64(len(f.data)))
		used = f.Record(func(v *File) { index, err = v.locate(objects, noResolve) })
		if err == nil && f.GaveUp() {
			err = errNotRead
		}
	}
	if err != nil {
		if f.stop != nil {
			f.rec.gaveUp = err
		}
		return f.gaveUp(err)
	}
	f.rec.index, f.rec.used = index, used
	f.rec.built.Store(true)
	return nil
}

// heads makes sure that where the headers of the objects of the file
// begin is known (rec.scan): by a scan of the file, made, while the
// cross-reference data is read, for the first object that is not
// closed within longObject bytes, or that holds what reads as a header
// (parseWhileXRef). The error is that of a reading given up: nothing is
// kept then, and the next reader that needs the scan makes it.
func (f *File) heads() error {
	if f.rec.scanned.Load() {
		return nil
	}
	f.rec.mu.Lock()
	defer f.rec.mu.Unlock()
	if f.rec.scanned.Load() {
		return nil
	}
	if f.rec.gaveUp != nil {
		return givenUp{f.rec.gaveUp}
	}
	objects, err := scanObjectsStop(f.data, f.limits.MaxObjects, f.stopper())
	if err != nil {
		if f.stop != nil {
			f.rec.gaveUp = err
		}
		return f.gaveUp(err)
	}
	f.rec.scan.set(f.data, f.limits.MaxObjects, objects)
	f.rec.scan.looked.Add(2 * int64(len(f.data)))
	f.rec.scanned.Store(true)
	return nil
}

// givenUp is the error of a reading that was given up by the function
// of the opening or of the view (stopper): what was being read is not
// known, which is not that it is not there. Nothing that was read with
// such an error is kept for another reader: an object that the scan
// was to find is not null because the scan was ended.
type givenUp struct{ err error }

func (e givenUp) Error() string { return "the reading was given up: " + e.err.Error() }
func (e givenUp) Unwrap() error { return e.err }

// errNotRead is the error of what was not read whole: the reader gave up.
var errNotRead error = givenUp{errors.New("an object was not read")}

// isGivenUp reports whether err is that of a reading given up.
func isGivenUp(err error) bool {
	if err == nil {
		return false // asked for every object read: nothing is made for it
	}
	var g givenUp
	return errors.As(err, &g)
}

// gaveUp notes in the view that a reading through it was given up, with
// the error err of its function, and returns the error of that.
func (f *File) gaveUp(err error) error {
	if f.log != nil {
		f.log.gaveUp = true
	}
	if f.stop != nil && f.rec.gaveUp == nil {
		// While the file is opened: the error of the opening, whatever
		// was made of what the search did not find.
		f.rec.gaveUp = err
		if g := (givenUp{}); errors.As(err, &g) {
			f.rec.gaveUp = g.err
		}
	}
	if isGivenUp(err) {
		return err
	}
	return givenUp{err}
}

// GaveUp reports whether a reading through the view was given up
// (StopBy): what the view read is then to be thrown away, and nothing
// read through it afterwards is kept for other readers.
func (f *File) GaveUp() bool { return f.log != nil && f.log.gaveUp }

// recovered returns object num as the scan finds it, for an object the
// cross-reference data gets wrong or does not mention, as parseObject
// does: its note says it was found by scanning, and holds what the scan
// used. ok is false if the file does not contain the object. The error
// is that of a reading given up (givenUp): whether the file contains
// the object is then not known.
func (f *File) recovered(num int64, depth int) (_ *objSlot, ok bool, _ error) {
	if !f.rec.built.Load() {
		if err := f.index(); err != nil {
			return nil, false, err
		}
	}
	loc, ok := f.rec.index[num]
	if !ok {
		return nil, false, nil
	}
	s := &objSlot{}
	var err error
	var bad bool
	var what faults
	switch loc.e.kind {
	case entryOffset:
		var end int
		if end, err = f.rec.scan.end(loc.e.off, f.stopper()); err == nil {
			if s.v, _, what, err = f.parseBounded(loc.e.off, num, end, false); err == nil {
				s.v, bad = f.decrypt(s.v, num, loc.e.gen, loc.e.off)
			}
		}
	case entryCompressed:
		var o *objStm
		// The stream's own number is not needed again: it is identified
		// by where it is.
		// The stream is used when the object is read (read), whose
		// reader may not use it: what is kept is the same for any.
		key := -loc.e.off - 1
		if o, _, err = f.loadObjStm(key, depth, objStmGet(found{num: -1, off: loc.e.off})); err == nil {
			s.v, what, err = o.object(f, key, num, int(loc.e.idx), false)
			s.stm = key
		}
	}
	if isGivenUp(err) {
		return nil, false, f.gaveUp(err)
	}
	if err != nil {
		return nil, false, nil
	}
	s.note = &Record{warns: []gofastcore.Warning{{Code: gofastcore.WarnInputRepaired, Severity: gofastcore.SeverityInfo,
		Message: "some objects could not be read where the cross-reference data says, or it does not name them; they were found by scanning the file"}}}
	if bad {
		s.note.warns = append(s.note.warns, undecryptable)
	}
	what.note(s.note, num)
	if f.rec.used != nil {
		s.note.recs = []*Record{f.rec.used}
	}
	s.empty = what.empty
	return s, true, nil
}
