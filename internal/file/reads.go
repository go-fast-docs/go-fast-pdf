package file

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// What reading the objects of a file takes is counted, and bounded.
//
// A file of a few kilobytes can have objects of a million values that
// every page names, thousands of entries that lead into one long run of
// white space, an object stream whose objects all begin near its start
// and are never closed, or two large object streams whose objects are
// needed in turn. What is kept of the objects and the streams read is
// bounded, so each of them was read again each time it was needed, and
// a page that names many of them held them all.
//
// Each reader has an account (reads), and holds what it read last
// (holding). It is charged for what it would read if it were the only
// reader and kept nothing but that: an object that it holds costs
// hitCost, any other the bytes read for it and valueSize for each of its
// values (objSlot.cost), and the object stream it is in, unless that is
// held, what it decodes to. Whether another reader kept the object makes
// no difference, so what a reader is charged depends on the file and on
// what it reads, in its own order, and not on the number of workers. What
// is charged as held is there: it is not read again.
//
// An object costs what it holds at least, since a string that had to be
// copied is not longer than what it was read from.
//
// There is an account for each page, and for each thing that is read
// once for the file (View, Record); one for each reading of the document
// (Reading), which is charged, in page order, for what its pages were,
// as if it had read that itself (Take); and one for the file itself, as
// it is opened and described.
const (
	// valueSize is what a value is weighed as.
	valueSize = 64
	// noteCost is what the note of an object is weighed as: the records
	// and the text of what was found wrong with it.
	noteCost = 512
	// hitCost is what a reader is charged for an object that it holds.
	hitCost = 64
	// lightUse is the cost up to which what a page read is not told
	// apart when a reading is charged for the page: the sum is.
	lightUse = 16 << 10
	// lightRecord is the cost up to which what is read once for the file
	// is not charged to the pages that use it (Record).
	lightRecord = 4 << 10
	// pageHoldsAfter and fileHoldsAfter are what a page, and a reading of
	// the document or the file itself, is charged before it holds objects
	// of no more than lightUse: each is charged for each time until then.
	// Few files come to it, and holding every object of a long outline
	// would take as long as a tenth of reading it.
	pageHoldsAfter, fileHoldsAfter = 1 << 20, 64 << 20
	// pageTimes and fileTimes are how many times the size of the file
	// may be read for one page, and for one reading of the document,
	// besides Limits.PageReadBytes and FileReadBytes.
	pageTimes, fileTimes = 256, 4096
	// maxPageReads is the most that may be read for one page, whatever
	// the size of the file.
	maxPageReads = 1 << 30
	// MaxFonts is the number of fonts of a file that are kept at a time
	// (internal/font). A document that uses more is charged for a font
	// by every page that uses it, for it can be read again for each.
	MaxFonts = 1024
)

// readMost is base and times the size of the file.
func (f *File) readMost(base, times int64) int64 {
	size := int64(len(f.data)) * times
	if base > math.MaxInt64-size {
		return math.MaxInt64
	}
	return base + size
}

// pageMost is what may be read for one page: PageReadBytes and pageTimes
// the size of the file, and no more than maxPageReads. A page can hold
// the objects it reads, so this bounds what they take whatever the size
// of the file.
func (f *File) pageMost() int64 {
	return min(f.readMost(f.limits.PageReadBytes, pageTimes), max(f.limits.PageReadBytes, maxPageReads))
}

// PageReadMessage and ReadLimitMessage are the messages of
// limit.exceeded where the bound on what reading the objects of the file
// takes was reached, for a page and for the document; what says what is
// left out.
func (f *File) PageReadMessage(what string) string {
	return fmt.Sprintf("the bound on what reading the objects of one page takes was reached (%d bytes, with %d counted for each value); %s",
		f.pageMost(), valueSize, what)
}

func (f *File) ReadLimitMessage(what string) string {
	return fmt.Sprintf("the bound on what reading the objects of the file takes was reached (%d bytes, with %d counted for each value, for the document and the files attached to it); %s",
		f.readMost(f.limits.FileReadBytes, fileTimes), valueSize, what)
}

// held is what a holding has of an object or of an object stream, by its
// key: v is nil while it is charged for and not there, which the next
// reading of it puts right (fill).
type held[T any] struct {
	key, cost int64
	v         *T
}

// holding is what a reader read last: the things it used since they came
// to more than gen, and those it used before that, as far back as the
// same amount again. So it has all that was used last up to gen, and
// twice that, and one thing more for each half, at most.
type holding[T any] struct {
	few        [4]held[T] // young, while it is no more
	n          int
	young, old map[int64]held[T]
	weight     int64 // of young
	// any is set while there is something, for those that look without
	// the lock of the account.
	any atomic.Bool
}

// get returns what is held by the key, which is then what was used last.
func (h *holding[T]) get(key, gen int64) (held[T], bool) {
	for i := range h.n {
		if h.few[i].key == key {
			return h.few[i], true
		}
	}
	if e, ok := h.young[key]; ok {
		return e, true
	}
	e, ok := h.old[key]
	if ok {
		delete(h.old, key)
		h.put(e, gen)
	}
	return e, ok
}

// put holds e, which is not held.
func (h *holding[T]) put(e held[T], gen int64) {
	h.any.Store(true)
	h.weight += e.cost + valueSize
	if h.young == nil && h.n < len(h.few) {
		h.few[h.n] = e
		h.n++
	} else {
		h.spread()
		h.young[e.key] = e
	}
	if h.weight > gen {
		h.spread()
		h.old, h.young, h.weight = h.young, nil, 0
	}
}

func (h *holding[T]) spread() {
	if h.young == nil {
		h.young = map[int64]held[T]{}
	}
	for i := range h.n {
		h.young[h.few[i].key] = h.few[i]
		h.few[i] = held[T]{}
	}
	h.n = 0
}

// peek returns what is held by the key, and leaves the order as it is.
func (h *holding[T]) peek(key int64) *T {
	for i := range h.n {
		if h.few[i].key == key {
			return h.few[i].v
		}
	}
	if e, ok := h.young[key]; ok {
		return e.v
	}
	return h.old[key].v
}

// fill puts v where the holding has the key and nothing for it.
func (h *holding[T]) fill(key int64, v *T) {
	for i := range h.n {
		if h.few[i].key == key && h.few[i].v == nil {
			h.few[i].v = v
			return
		}
	}
	for _, m := range [...]map[int64]held[T]{h.young, h.old} {
		if e, ok := m[key]; ok && e.v == nil {
			e.v = v
			m[key] = e
			return
		}
	}
}

func (h *holding[T]) clear() {
	h.few, h.n, h.young, h.old, h.weight = [4]held[T]{}, 0, nil, nil, 0
	h.any.Store(false)
}

// use is an object, or an object stream, that a page or a record was
// charged more than lightUse for.
type use struct {
	key, cost int64
	stm       bool
}

// tally is what a reading was charged for, for the readers that are
// charged as if they had read it: each of uses, in the order they were
// read, and all the rest as one sum.
type tally struct {
	light int64
	uses  []use
}

func (t *tally) cost() int64 {
	sum := t.light
	for i := range t.uses {
		sum += t.uses[i].cost
	}
	return sum
}

// reads is the account of one reader. A view is read through by one
// goroutine, and so is what is read through a reading of the document or
// the file itself; but their pages look at what those hold, so that is
// under mu (shared).
type reads struct {
	// limit is the most that spent may be. over is set once it was more:
	// from then on nothing is read.
	limit int64
	over  atomic.Bool
	// outer is Limits.ReadsLeft, of a reading and of the file itself:
	// what they read is taken from it too, and over is set once it is
	// spent.
	outer *atomic.Int64
	// from is the account that the reader reads for, the reading of a
	// page, or the page of a record: what that holds is not read again.
	from *reads
	// quiet is set where the caller says what the bound left out: for a
	// page (View), and for the description of the document (Quiet).
	quiet bool

	shared bool
	mu     sync.Mutex
	// spent is what was charged.
	spent int64
	// decoded is what the object streams decoded for a view decode to,
	// each time, and asked what that and spent were when the stop of the
	// reading was last asked (File.ask).
	decoded, asked int64
	objs           holding[objSlot]
	stms           holding[objStm]
	lastStm        int64 // the key of the last stream used, which most uses repeat

	// Of a view: what its reading of objects was charged for, without
	// the records it used.
	tally
	few [4]use

	// Of a reading and of the file itself: the records charged, and how
	// many of those are fonts.
	used  set[recordKey]
	fonts int
}

func (r *reads) lock() {
	if r.shared {
		r.mu.Lock()
	}
}

func (r *reads) unlock() {
	if r.shared {
		r.mu.Unlock()
	}
}

// A Reading is the file with an account of its own, for one reading of
// the document. The zero value is made ready by Of.
type Reading struct {
	f File
	r reads
}

// Of makes r the reading of f, and returns the file as it reads it:
// what is read through that is done to the file at once, as through the
// file itself. A file that stays open can be read any number of times.
func (r *Reading) Of(f *File) *File {
	r.f.core, r.f.reads = f.core, &r.r
	r.r.shared = true
	r.r.outer = f.limits.ReadsLeft
	r.r.limit = f.readMost(f.limits.FileReadBytes, fileTimes)
	if r.r.left() <= 0 {
		r.r.over.Store(true)
	}
	return &r.f
}

// ReadsLeft returns what is left of what may be read through the
// reading f, for a document embedded in this one (Limits.ReadsLeft), and
// SpendReads takes what that one read.
func (f *File) ReadsLeft() int64 {
	r := f.reads
	r.lock()
	defer r.unlock()
	return r.left()
}

func (f *File) SpendReads(cost int64) {
	r := f.reads
	r.lock()
	defer r.unlock()
	r.add(cost)
}

// left is what may still be read.
func (r *reads) left() int64 {
	left := r.limit - r.spent
	if r.outer != nil {
		left = min(left, r.outer.Load())
	}
	return max(left, 0)
}

// Spent reports whether the reader has reached the bound on what it may
// read: nothing more is read through f.
func (f *File) Spent() bool { return f.reads.over.Load() }

// add adds to what was charged, and reports whether that is past the
// limit.
func (r *reads) add(cost int64) (over bool) {
	if r.spent += cost; r.spent > r.limit {
		r.over.Store(true)
	}
	if r.outer != nil && r.outer.Add(-cost) < 0 {
		r.over.Store(true)
	}
	return r.over.Load()
}

// addLight adds cost, of what is not told apart.
func (r *reads) addLight(cost int64) {
	r.light += cost
	r.add(cost)
}

// addUse adds the cost of what was read and not held.
func (r *reads) addUse(key, cost int64, stm bool) {
	if cost <= lightUse {
		r.addLight(cost)
		return
	}
	r.add(cost)
	if !r.shared {
		if r.uses == nil {
			r.uses = r.few[:0]
		}
		r.uses = append(r.uses, use{key, cost, stm})
	}
}

// hit charges the reader for the object num if it holds it (known), and
// returns it if it is there too.
func (f *File) hit(num int64) (s *objSlot, known bool) {
	r := f.reads
	if !r.objs.any.Load() {
		return nil, false
	}
	r.lock()
	defer r.unlock()
	e, known := r.objs.get(num, f.objsHeld())
	if known {
		r.addLight(hitCost)
	}
	return e.v, known
}

// take charges the reader for the object num, as it was read, unless hit
// did (known), and holds it. It reports false, and says so, when that is
// past what may be read: the object is then not read.
func (f *File) take(num int64, s *objSlot, known bool) bool {
	var stm int64
	var stream *objStm
	if s.stm != 0 && s.stm != f.reads.lastStm {
		if c, rec := f.stms.get(s.stm); rec != nil {
			stm, stream = rec.size, c
		}
	}
	r := f.reads
	r.lock()
	defer r.unlock()
	if known {
		r.objs.fill(num, s)
	} else {
		if s.stm != 0 && s.stm != r.lastStm {
			if _, ok := r.stms.get(s.stm, f.stmsHeld()); !ok {
				r.stms.put(held[objStm]{s.stm, stm, stream}, f.stmsHeld())
				r.addUse(s.stm, stm, true)
			}
			r.lastStm = s.stm
		}
		if s.cost > lightUse || r.spent > r.holdsAfter() {
			r.objs.put(held[objSlot]{num, s.cost, s}, f.objsHeld())
		}
		r.addUse(num, s.cost, false)
	}
	if r.over.Load() {
		f.sayOver()
		return false
	}
	return true
}

func (r *reads) holdsAfter() int64 {
	if r.shared {
		return fileHoldsAfter
	}
	return pageHoldsAfter
}

// objsHeld is how much of the objects used last a reader holds, and
// twice that at most: what a file keeps for good (pinMost), and
// ObjCacheBytes for the file itself, which holds each from the first
// time it is read.
func (f *File) objsHeld() int64 {
	if f == f.root {
		return f.limits.ObjCacheBytes
	}
	return f.pinMost()
}

// stmsHeld is how much of the object streams used last a reader holds,
// and twice that at most.
func (f *File) stmsHeld() int64 { return max(f.limits.ObjStmCacheBytes/2, 1) }

// pay charges the account for what another reading was charged for, as if
// its reader had read that.
func (f *File) pay(r *reads, t *tally) {
	r.add(t.light)
	for _, u := range t.uses {
		if u.stm {
			if _, ok := r.stms.get(u.key, f.stmsHeld()); !ok {
				r.stms.put(held[objStm]{key: u.key, cost: u.cost}, f.stmsHeld())
				r.add(u.cost)
			}
		} else if _, ok := r.objs.get(u.key, f.objsHeld()); !ok {
			r.objs.put(held[objSlot]{key: u.key, cost: u.cost}, f.objsHeld())
			r.add(u.cost)
		}
	}
	r.lastStm = 0
}

// heldObj returns the object num, and heldStm the object stream of the
// key, if one that f reads for holds it; gotObj and gotStm hand it to
// those that were charged for it and have not got it.
func (f *File) heldObj(num int64) *objSlot {
	for r := f.reads.from; r != nil; r = r.from {
		if r.objs.any.Load() {
			r.lock()
			s := r.objs.peek(num)
			r.unlock()
			if s != nil {
				return s
			}
		}
	}
	return nil
}

func (f *File) gotObj(num int64, s *objSlot) {
	if s.cost <= lightUse {
		return
	}
	for r := f.reads.from; r != nil; r = r.from {
		if r.objs.any.Load() {
			r.lock()
			r.objs.fill(num, s)
			r.unlock()
		}
	}
}

func (f *File) heldStm(key int64) *objStm {
	for r := f.reads; r != nil; r = r.from {
		if r.stms.any.Load() {
			r.lock()
			s := r.stms.peek(key)
			r.unlock()
			if s != nil {
				return s
			}
		}
	}
	return nil
}

func (f *File) gotStm(key int64, s *objStm) {
	for r := f.reads; r != nil; r = r.from {
		if r.stms.any.Load() {
			r.lock()
			r.stms.fill(key, s)
			r.unlock()
		}
	}
}

func (f *File) sayOver() {
	if !f.reads.quiet {
		f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, f.ReadLimitMessage("the objects past it are not read"))
	}
}

// Quiet leaves it to the caller to say what is not read once f is spent.
func (f *File) Quiet() { f.reads.quiet = true }

// Release lets go of what the reader holds: the page was read, and what
// is kept of it waits for its turn in the document; or the file was
// opened, or described.
func (f *File) Release() {
	r := f.reads
	r.lock()
	defer r.unlock()
	r.objs.clear()
	r.stms.clear()
	r.lastStm = 0
}

// recordKey tells the records charged to a reading apart: a font by the
// number of its object, since one that was let go is read again, which
// makes another record; any other by itself.
type recordKey struct {
	font int64
	r    *Record
}

func (r *Record) key() recordKey {
	if r.font != 0 {
		return recordKey{font: r.font}
	}
	return recordKey{r: r}
}

// OfFont says that the record is that of the font of object num.
func (r *Record) OfFont(num int64) {
	if r != nil {
		r.font = num
	}
}

// noteRecord notes in the view that the record r is used, and charges
// the view for it, unless it was noted before.
func (f *File) noteRecord(r *Record) bool {
	if !f.log.recs.add(r) {
		return false
	}
	if f.pay(f.reads, &r.tally); f.Spent() {
		f.sayOver()
	}
	return true
}

// payRecord charges the account of the file itself, or of a reading, for
// the record r and those it used, once.
func (f *File) payRecord(r *Record) {
	a := f.reads
	a.lock()
	defer a.unlock()
	f.payOnce(a, r)
	for _, sub := range r.recs {
		f.payOnce(a, sub)
	}
	if a.over.Load() {
		f.sayOver()
	}
}

// payOnce charges a for the record r, unless it was: for a font again
// once there are more than are kept.
func (f *File) payOnce(a *reads, r *Record) {
	if r == nil || r.light == 0 && len(r.uses) == 0 {
		return
	}
	if a.used.add(r.key()) {
		if r.font != 0 {
			a.fonts++
		}
	} else if r.font == 0 || a.fonts <= MaxFonts {
		return
	}
	f.pay(a, &r.tally)
}

// Take charges the reading f for the page read through the view v, as if
// it had read itself what the page was charged for. It is called in page
// order, once for each page that is put in the document; once the
// reading is spent no other is.
func (f *File) Take(v *File) {
	if v == nil {
		return
	}
	r := f.reads
	r.lock()
	defer r.unlock()
	f.pay(r, &v.reads.tally)
	for rec := range v.log.recs.all() {
		f.payOnce(r, rec)
	}
}

// weigh is what the values of an object are weighed as.
func weigh(v *syntax.Value) int64 { return valueSize * values(v) }

// values counts the values an object is made of. A parsed object is
// nested no deeper than Limits.MaxNesting, and so is the recursion.
func values(v *syntax.Value) int64 {
	n := int64(1 + len(v.List))
	for i := range v.List {
		if len(v.List[i].List) > 0 {
			n += values(&v.List[i]) - 1
		}
	}
	return n
}

// detach gives v, which was just parsed and is not shared yet, names and
// strings of its own, in one piece: it then holds nothing of the bytes
// it was parsed from.
func detach(v *syntax.Value) {
	if n := dataBytes(v); n > 0 {
		ownData(v, make([]byte, 0, n))
	}
}

func dataBytes(v *syntax.Value) int {
	n := len(v.Data)
	for i := range v.List {
		n += dataBytes(&v.List[i])
	}
	return n
}

func ownData(v *syntax.Value, room []byte) []byte {
	if len(v.Data) > 0 {
		at := len(room)
		room = append(room, v.Data...)
		v.Data = room[at:len(room):len(room)]
	}
	for i := range v.List {
		room = ownData(&v.List[i], room)
	}
	return room
}
