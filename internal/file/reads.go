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
// A file of a few kilobytes can have an object of a million values that
// every page names, thousands of entries that lead into one long run of
// white space, or an object stream whose objects all begin near its
// start and are never closed. What is kept of the objects read is
// bounded, so each of them was read again each time it was needed, and
// a page that names many of them held them all.
//
// An object costs the bytes read for it and valueSize for each of its
// values (objSlot.cost). That is at least what it holds, since a string
// that had to be copied is not longer than what it was read from. A
// reader is charged for each object it reads, whether or not it was
// found kept for another reader: so what it is charged depends on the
// file and on what it reads, and not on the number of workers.
//
// There is an account (reads) for each page, and for each thing that is
// read once for the file (View, Record); one for each reading of the
// document (Reading), to which those of its pages are moved in page
// order (Take); and one for the file itself, as it is opened and
// described.
const (
	// valueSize is what a value is weighed as.
	valueSize = 64
	// noteCost is what the note of an object is weighed as: the records
	// and the text of what was found wrong with it.
	noteCost = 512
	// heavyObject is the cost past which an object is held by the page
	// that reads it until the page is read, and is then not read again
	// for it.
	heavyObject = 64 << 10
	// lightRecord is the cost up to which what is read once for the file
	// is not charged to the pages that use it (Record).
	lightRecord = 4 << 10
	// pageTimes and fileTimes are how many times the size of the file
	// may be read for one page, and for one reading of the document,
	// besides Limits.PageReadBytes and FileReadBytes.
	pageTimes, fileTimes = 256, 1024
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
// the size of the file, and no more than Limits.MaxDecodedBytes where
// that is more than PageReadBytes. A page holds the objects it reads, so
// this bounds what they take whatever the size of the file.
func (f *File) pageMost() int64 {
	most := f.readMost(f.limits.PageReadBytes, pageTimes)
	if limit := f.limits.MaxDecodedBytes; limit > 0 {
		most = min(most, max(limit, f.limits.PageReadBytes))
	}
	return most
}

// ReadLimitMessage is the message of limit.exceeded where a bound on
// what reading the objects of the file takes was reached; what says what
// is left out.
func (f *File) ReadLimitMessage(what string) string {
	return fmt.Sprintf("the bound on what reading the objects of the file takes was reached (%d bytes for a page; %d for the document, with the files attached to it; %d are counted for each value); %s",
		f.pageMost(), f.readMost(f.limits.FileReadBytes, fileTimes), valueSize, what)
}

// reads is the account of one reader. A view is read through by one
// goroutine; what is marked as under mu is what others use too: the
// account of the file itself, or of a reading of the document.
type reads struct {
	// limit is the most that spent may be. over is set once it was more:
	// from then on nothing is read.
	limit int64
	over  atomic.Bool
	// outer is Limits.ReadsLeft, of a reading and of the file itself:
	// what they read is taken from it too, and over is set once it is
	// spent.
	outer *atomic.Int64
	// from is the account of the reading that a page belongs to: what
	// that holds the page does not parse.
	from *reads

	mu sync.Mutex
	// spent is what was read: in a view each object of more than
	// heavyObject once, and every record used.
	spent int64
	// decoded is what the object streams decoded for a view decode to,
	// each time, and asked what that and spent were when the stop of the
	// reading was last asked (File.ask). decoded is not charged.
	decoded, asked int64
	// slots are the objects of more than heavyObject that are held. One
	// with no slot is, in a view, one that was read and let go
	// (Release), and in a reading, one that the next page to parse it
	// hands over (fill).
	slots map[int64]*objSlot

	// Of a view: the objects of slots in the order they were read, what
	// of spent are records, and what of it are neither.
	heavy          []heavyRead
	records, plain int64

	// Of a reading: how many slots there are, and their cost; the
	// objects of more than heavyObject that a page used, the records
	// charged, and how many of those are fonts.
	kept  atomic.Int32
	held  int64
	seen  map[int64]bool
	used  set[recordKey]
	fonts int
}

type heavyRead struct{ num, cost int64 }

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
	r.r.outer = f.limits.ReadsLeft
	r.r.limit = f.readMost(f.limits.FileReadBytes, fileTimes)
	return &r.f
}

// ReadsLeft returns what is left of what may be read through the
// reading f, for a document embedded in this one (Limits.ReadsLeft), and
// SpendReads takes what that one read.
func (f *File) ReadsLeft() int64 {
	r := f.reads
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.left()
}

func (f *File) SpendReads(cost int64) {
	r := f.reads
	r.mu.Lock()
	defer r.mu.Unlock()
	r.add(cost)
}

// left is what may still be read. Under mu.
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

// shared returns the object num if the account holds it.
func (r *reads) shared(num int64) *objSlot {
	if r.kept.Load() == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.slots[num]
}

// fill hands the object num to the account if that holds it and has not
// got it yet.
func (r *reads) fill(num int64, s *objSlot) {
	if r.kept.Load() == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if have, ok := r.slots[num]; ok && have == nil {
		r.slots[num] = s
	}
}

// find returns the object num if the view holds it.
func (f *File) find(num int64) *objSlot {
	if f.log == nil {
		return nil
	}
	return f.reads.slots[num]
}

// take charges the reader for the object num, as it was read. It reports
// false, and says so, when that is past what may be read: the object is
// then not read.
func (f *File) take(num int64, s *objSlot) bool {
	r := f.reads
	if f.log == nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	if r.add(s.cost) {
		f.sayOver()
		return false
	}
	if f.log == nil {
		return true
	}
	if _, again := r.slots[num]; again || s.cost <= heavyObject {
		r.plain += s.cost
		if !again {
			return true
		}
	} else {
		if r.slots == nil {
			r.slots = map[int64]*objSlot{}
		}
		r.heavy = append(r.heavy, heavyRead{num, s.cost})
	}
	r.slots[num] = s
	return true
}

// add adds to what was read, and reports whether that is past the limit.
func (r *reads) add(cost int64) (over bool) {
	if r.spent += cost; r.spent > r.limit {
		r.over.Store(true)
	}
	if r.outer != nil && r.outer.Add(-cost) < 0 {
		r.over.Store(true)
	}
	return r.over.Load()
}

func (f *File) sayOver() {
	f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, f.ReadLimitMessage("the objects past it are not read"))
}

// Release lets go of the objects that the view holds: the page was read,
// and what is kept of it waits for its turn in the document.
func (f *File) Release() {
	if f.log != nil {
		for num := range f.reads.slots {
			f.reads.slots[num] = nil
		}
	}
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
	if r.cost > 0 {
		f.reads.records += r.cost
		if f.reads.add(r.cost) {
			f.sayOver()
		}
	}
	return true
}

// payRecord charges the account of the file itself, or of a reading, for
// the record r and those it used, once.
func (f *File) payRecord(r *Record) {
	a := f.reads
	a.mu.Lock()
	defer a.mu.Unlock()
	over := a.pay(r)
	for _, sub := range r.recs {
		over = a.pay(sub) || over
	}
	if over {
		f.sayOver()
	}
}

func (r *reads) pay(rec *Record) (over bool) {
	if rec == nil || !r.use(rec) {
		return false
	}
	return r.add(rec.cost)
}

// use notes that the account is charged for the record rec, and reports
// whether it was not before.
func (r *reads) use(rec *Record) bool {
	if rec.cost == 0 || !r.used.add(rec.key()) {
		return false
	}
	if rec.font != 0 {
		r.fonts++
	}
	return true
}

// due is what a reading, with the account r, is charged for a page, with
// the account v and the log l: the objects it read, but for those that
// the reading holds, and what was read once, by it or by another page,
// where no page before it used it. Under mu.
func (r *reads) due(v *reads, l *Log) int64 {
	cost, again, fonts := v.plain, int64(0), r.fonts
	for _, h := range v.heavy {
		if _, ok := r.slots[h.num]; !ok {
			cost += h.cost
		}
	}
	for rec := range l.recs.all() {
		switch {
		case rec.cost == 0:
		case !r.used.has(rec.key()):
			cost += rec.cost
			if rec.font != 0 {
				fonts++
			}
		case rec.font != 0:
			again += rec.cost
		}
	}
	if fonts > MaxFonts {
		cost += again
	}
	return cost
}

// Fits reports whether the page read through the view v is within the
// bound on a page, and within what is left of the reading f.
func (f *File) Fits(v *File) bool {
	if v == nil {
		return true
	}
	if v.Spent() {
		return false
	}
	r := f.reads
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.due(v.reads, v.log) <= r.left()
}

// Take charges the reading f for the page read through the view v, which
// is kept. It is called in page order, once for each page.
//
// An object of more than heavyObject that a second page uses is held
// from then on, pinMost of them all together: it is parsed for no page
// after that, and no page is charged for it. The resources that all the
// pages of a large file share are one.
func (f *File) Take(v *File) {
	if v == nil {
		return
	}
	r := f.reads
	r.mu.Lock()
	defer r.mu.Unlock()
	r.add(r.due(v.reads, v.log))
	for rec := range v.log.recs.all() {
		r.use(rec)
	}
	for _, h := range v.reads.heavy {
		if _, ok := r.slots[h.num]; ok {
			continue
		}
		if !r.seen[h.num] {
			if r.seen == nil {
				r.seen = map[int64]bool{}
			}
			r.seen[h.num] = true
		} else if r.held+h.cost <= f.pinMost() {
			if r.slots == nil {
				r.slots = map[int64]*objSlot{}
			}
			r.slots[h.num] = nil
			r.held += h.cost
			r.kept.Add(1)
		}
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
