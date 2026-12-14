package file

import (
	"bytes"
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
func scanObjectsStop(data []byte, maxObjects int, stop func() error) ([]found, error) {
	var out []found
	for pos, n := 0, 0; ; n++ {
		if stop != nil && n&1023 == 1023 {
			if err := stop(); err != nil {
				return nil, err
			}
		}
		i := bytes.Index(data[pos:], []byte("obj"))
		if i < 0 {
			return out, nil
		}
		k := pos + i
		pos = k + 3
		// The keyword must end here ("object" does not count) and be
		// preceded by white space ("endobj" does not count).
		if k+3 < len(data) && syntax.IsRegular(data[k+3]) {
			continue
		}
		j := k
		for j > 0 && syntax.IsSpace(data[j-1]) {
			j--
		}
		if j == k {
			continue
		}
		gen, j, ok := digitsBefore(data, j, 5)
		if !ok {
			continue
		}
		sep := j
		for j > 0 && syntax.IsSpace(data[j-1]) {
			j--
		}
		if j == sep {
			continue
		}
		num, j, ok := digitsBefore(data, j, 10)
		if !ok || (j > 0 && syntax.IsRegular(data[j-1])) {
			continue
		}
		if num <= 0 || num >= int64(maxObjects) {
			continue
		}
		out = append(out, found{num: num, gen: uint16(min(gen, 65535)), off: int64(j)})
	}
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
// test that spares parsing every object of a large file.
func (f *File) mentions(off int64, name string) bool {
	window := f.data[off:min(int64(len(f.data)), off+1024)]
	if i := bytes.Index(window, []byte("stream")); i >= 0 {
		window = window[:i]
	}
	if i := bytes.Index(window, []byte("endobj")); i >= 0 {
		window = window[:i]
	}
	return bytes.Contains(window, []byte(name))
}

// scanned is what a scan of the file found, kept for reading the
// objects it found.
type scanned struct {
	// heads are where the object headers begin, in file order.
	heads []int64
	// parsed counts the bytes of the file that were parsed for objects
	// the scan found, for the tests: what the scan costs.
	parsed atomic.Int64
}

// set keeps where the headers of objects are.
func (s *scanned) set(objects []found) {
	s.heads = make([]int64, len(objects))
	for i, o := range objects {
		s.heads[i] = o.off
	}
}

// end returns where the object whose header begins at off ends at the
// latest: where the next header begins, or size, the end of the file.
func (s *scanned) end(off int64, size int) int {
	if i, _ := slices.BinarySearch(s.heads, off+1); i < len(s.heads) {
		return int(s.heads[i])
	}
	return size
}

// stopped asks, for one in 64 of the steps of a loop, counted by n,
// whether the reading of the file was given up (OpenStop), and returns
// the error of that.
func (f *File) stopped(n int) error {
	if f.stop == nil || n&63 != 63 {
		return nil
	}
	return f.stop()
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
	for n := 0; next >= 0; n++ {
		if err := f.stopped(n); err != nil {
			return syntax.Value{}, err
		}
		at := next + len(keyword)
		// A trailer dictionary ends before the next trailer keyword and
		// before the next object: it is parsed no further. One that
		// opens a string and does not close it would be parsed to the
		// end of the file, for every keyword of a file of them.
		end := f.rec.scan.end(int64(at), len(f.data))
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
		if !f.mentions(o.off, "/XRef") {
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
		for i := len(objects) - 1; i >= 0; i-- {
			if err := f.stopped(i); err != nil {
				return syntax.Value{}, err
			}
			o := objects[i]
			if !f.mentions(o.off, "/Catalog") {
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
		for i := len(objects) - 1; i >= 0; i-- {
			if err := f.stopped(i); err != nil {
				return syntax.Value{}, err
			}
			o := objects[i]
			if !f.mentions(o.off, "/Standard") {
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
		if !f.mentions(o.off, "/ObjStm") {
			continue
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
		return v.decryptObject(val, int64(val.Obj), val.Gen)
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
	f.rec.scan.set(objects)
	// First the objects found directly, which is enough to read the
	// trailer and the encryption dictionary; then, with decryption in
	// place, the objects inside object streams.
	f.xref, f.far, f.set = nil, nil, 0
	f.rebuilt = true
	f.disagree = 0 // the cross-reference data is not what is read
	for _, o := range objects {
		if _, ok := f.entryOf(o.num); ok && o.num > 0 {
			f.redefined++ // the later definition is the one read
		}
		f.putEntry(o.num, entry{kind: entryOffset, off: o.off, gen: o.gen})
	}
	f.settle()
	f.objs = make([]atomic.Pointer[objSlot], len(f.xref))
	f.resetFilled()
	if f.trailer, err = f.recoverTrailer(objects); err != nil {
		return err
	}
	// Nothing else may trigger a second scan: the table now is the scan.
	f.rec.once.Do(func() {})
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
	f.objs = make([]atomic.Pointer[objSlot], len(f.xref))
	f.resetFilled()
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
	once        sync.Once
	index       map[int64]located
	// used is what building index used and found, through a view of its
	// own: every object stream of the file, as far as the limit goes.
	used *Record
	// scan is where the scan found the objects: of the scan that
	// replaced the table (rebuild), or of the one that made index.
	scan scanned
	objs sync.Map // object number -> *objSlot
}

// recovered returns object num as the scan finds it, for an object the
// cross-reference data gets wrong or does not mention, as parseObject
// does: its note says it was found by scanning, and holds what the scan
// used. ok is false if the file does not contain the object.
func (f *File) recovered(num int64, depth int) (*objSlot, bool) {
	f.rec.once.Do(func() {
		objects := scanObjects(f.data, f.limits.MaxObjects)
		f.rec.scan.set(objects)
		f.rec.used = f.Record(func(v *File) {
			f.rec.index, _ = v.locate(objects, noResolve)
		})
	})
	loc, ok := f.rec.index[num]
	if !ok {
		return nil, false
	}
	if cached, ok := f.rec.objs.Load(num); ok {
		return cached.(*objSlot), true
	}
	s := &objSlot{}
	var err error
	var bad bool
	var what faults
	switch loc.e.kind {
	case entryOffset:
		if s.v, _, what, err = f.parseBounded(loc.e.off, num, f.rec.scan.end(loc.e.off, len(f.data))); err == nil {
			s.v, bad = f.decrypt(s.v, num, loc.e.gen)
		}
	case entryCompressed:
		var o *objStm
		// The stream's own number is not needed again: it is identified
		// by where it is.
		// The stream is used when the object is read (read), whose
		// reader may not use it: what is kept is the same for any.
		key := -loc.e.off - 1
		if o, _, err = f.loadObjStm(key, depth, objStmGet(found{num: -1, off: loc.e.off})); err == nil {
			s.v, what, err = o.object(f, num, int(loc.e.idx))
			s.stm = key
		}
	}
	if err != nil {
		return nil, false
	}
	s.note = &Record{warns: []gofastcore.Warning{{Code: gofastcore.WarnInputRepaired, Severity: gofastcore.SeverityInfo,
		Message: "the cross-reference data is wrong about some objects; they were found by scanning the file"}}}
	if bad {
		s.note.warns = append(s.note.warns, undecryptable)
	}
	what.note(s.note, num)
	if f.rec.used != nil {
		s.note.recs = []*Record{f.rec.used}
	}
	actual, _ := f.rec.objs.LoadOrStore(num, s)
	return actual.(*objSlot), true
}
