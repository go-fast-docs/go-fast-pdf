// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"hash/fnv"
	"iter"
	"math"
	"slices"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// The pages of a document are read side by side, and a worker may read
// pages past the one where a limit ends the document. So that the
// document does not depend on which worker reads what first, a page is
// read through a view of the file (View): what reading it does to the
// file, the warnings it finds, what bounds cut, the object streams it
// uses, is kept in the view's log and done to the file by Apply, in page
// order, for the pages that are kept, and for no other.
//
// What is read once for the whole file and used by many pages, an
// object stream, a font, is read through a view of its own (Record):
// what that reading does is kept with what it read, and each page that
// uses it, the one that read it or one that found it read, notes it in
// its log (Use). The file is charged for an object stream once, for the
// first page in page order that uses it, whichever worker decoded it.
//
// The file itself, a File with no log, does at once what is read
// through it: what is read before the pages and after them, and in page
// order between them.

// A Log is what reading through a view did to the file.
type Log struct {
	// limit is the most that the object streams used may decode to, all
	// together, and used is what those used decode to. full is set when
	// an object stream was not used because it went past limit: from
	// then on no object stream is used that was not before.
	limit, used int64
	full        bool
	// uncharged is set when only the object streams that the file has
	// not been charged for count against limit (Within).
	uncharged bool
	// heavy is what the heavy objects weigh that were read (Heavy).
	heavy int64
	// stop, when set, says whether the reading through the view was
	// given up (StopBy).
	stop Stopper
	// gaveUp is set once a reading through the view was given up
	// (File.gaveUp).
	gaveUp bool
	stms   set[int64] // the object streams used, by their key
	last   int64      // the key of the last stream used, which most uses repeat
	recs   set[*Record]
	warns  []gofastcore.Warning
	seen   map[uint64]bool
	cuts   Cuts
	xml    []xmlEntry
}

// A Record is what a reading done once for the file used and found: the
// object streams it used, other records, the warnings and cuts it made.
// It is done to the file once, by the first Apply or Use on the file
// itself that reaches it.
type Record struct {
	stms    []int64
	recs    []*Record
	warns   []gofastcore.Warning
	cuts    Cuts
	xml     []xmlEntry
	applied atomic.Bool
}

// limitOf is the limit of a view of the file: Limits.MaxDecodedBytes,
// or none.
func limitOf(c *core) int64 {
	if c.limits.MaxDecodedBytes > 0 {
		return c.limits.MaxDecodedBytes
	}
	return math.MaxInt64
}

// View returns a view of the file, for reading one page: what is read
// through it is noted in it, and done to the file by Apply. The object
// streams that it uses may decode to Limits.MaxDecodedBytes, all
// together; one that would take it past that is not used, and the view
// is over the limit (Over).
func (f *File) View() *File {
	v := &view{f: File{core: f.core}, l: Log{limit: limitOf(f.core)}}
	v.f.log = &v.l
	return &v.f
}

// view is a view of a file with its log, in one allocation. A page is
// read through one as it is (Page.Dict, Page.Resources): the page is
// not copied for it.
type view struct {
	f File
	l Log
}

// Within makes the view's object streams decode to left at most, all
// together, of those the file has not been charged for: a page read as
// far as what is left of the limit goes. It is called before anything is
// read through the view.
func (f *File) Within(left int64) {
	f.log.limit, f.log.uncharged = max(left, 0), true
}

// Root returns the file itself that f is a view of, or f.
func (f *File) Root() *File { return f.core.root }

// Over reports whether the view did not use an object stream because the
// object streams it used would have decoded to more than
// Limits.MaxDecodedBytes. Such a page is not within the limit whatever
// was read before it: the file had that much at most for all of it.
func (f *File) Over() bool { return f.log != nil && f.log.full }

// Record reads with fn through a view of its own, and returns what the
// reading used and found, for Use: nil for nothing. It is how what is
// read once and kept for many pages is read: its result is the same
// whoever reads it. What was read is kept only if the reading was not
// given up (GaveUp): f has given up with it.
func (f *File) Record(fn func(*File)) *Record {
	v := f.View()
	if f.log != nil {
		v.log.stop = f.log.stop
	}
	fn(v)
	if v.log.gaveUp && f.log != nil {
		f.log.gaveUp = true
	}
	return v.log.record()
}

// record is what the log holds, as a Record: nil for nothing.
func (l *Log) record() *Record {
	if l.stms.len() == 0 && l.recs.len() == 0 && len(l.warns) == 0 && len(l.cuts.by) == 0 && len(l.xml) == 0 {
		return nil
	}
	r := &Record{warns: l.warns, cuts: l.cuts, xml: l.xml}
	if n := l.stms.len(); n > 0 {
		r.stms = make([]int64, 0, n)
		for key := range l.stms.all() {
			r.stms = append(r.stms, key)
		}
		slices.Sort(r.stms)
	}
	if n := l.recs.len(); n > 0 {
		r.recs = make([]*Record, 0, n)
		for rec := range l.recs.all() {
			r.recs = append(r.recs, rec)
		}
	}
	return r
}

// Use notes in the view that what r read is used, or, on the file
// itself, does to the file what r did, if it was not done before.
func (f *File) Use(r *Record) {
	if r == nil {
		return
	}
	if f.log == nil {
		f.chargeMu.Lock()
		defer f.chargeMu.Unlock()
		f.applyRecord(r, true)
		return
	}
	l := f.log
	if !l.recs.add(r) {
		return
	}
	for _, sub := range r.recs {
		if sub != nil {
			l.recs.add(sub)
		}
	}
	// What was read is used: its object streams count, even past the
	// limit, which only makes the view over it.
	for _, key := range r.stms {
		if !l.stms.has(key) {
			if rec := f.stms.rec(key); rec != nil {
				f.addStm(key, rec, true)
			}
		}
	}
}

// warn notes a warning in the log, once.
func (l *Log) warn(w gofastcore.Warning) {
	h := fnv.New64a()
	h.Write([]byte(w.Code))
	h.Write([]byte{0, byte(w.Severity)})
	h.Write([]byte(w.Message))
	sum := h.Sum64()
	if l.seen[sum] {
		return
	}
	if l.seen == nil {
		l.seen = map[uint64]bool{}
	}
	l.seen[sum] = true
	l.warns = append(l.warns, w)
}

// objStmsPast is what the limit leaves out once it stops the object
// streams.
func objStmsPast() string { return "object streams past it are not read" }

// useStm notes that the object stream with the given key, whose record
// is rec, is used, and reports whether it may be. In a view it may be
// unless it would take what the view's object streams decode to past
// its limit; on the file itself, unless the file has not that much left
// of Limits.MaxDecodedBytes (charge), and the file is charged for it.
func (f *File) useStm(key int64, rec *stmRec) bool {
	l := f.log
	if l == nil {
		f.chargeMu.Lock()
		defer f.chargeMu.Unlock()
		if rec.charged.Load() {
			return true
		}
		cost := rec.size
		for _, dep := range rec.deps() {
			if d := f.stms.rec(dep); d != nil && !d.charged.Load() {
				cost += d.size
			}
		}
		if cost > 0 && !f.charge(cost, objStmsPast) {
			return false
		}
		f.chargeStm(rec)
		for _, dep := range rec.deps() {
			if d := f.stms.rec(dep); d != nil {
				f.chargeStm(d)
			}
		}
		if rec.fx != nil {
			f.applyRecord(rec.fx, false)
		}
		return true
	}
	if key == l.last || l.stms.has(key) {
		l.last = key
		return true
	}
	if !f.addStm(key, rec, false) {
		return false
	}
	l.last = key
	return true
}

// addStm adds the object stream key and those its reading used to the
// view's, if they fit its limit, or whatever its limit if past is set;
// it reports whether they were added.
func (f *File) addStm(key int64, rec *stmRec, past bool) bool {
	l := f.log
	if l.full && !past {
		return false
	}
	var cost int64
	if !l.uncharged || !rec.charged.Load() {
		cost = rec.size
	}
	for _, dep := range rec.deps() {
		if !l.stms.has(dep) {
			if d := f.stms.rec(dep); d != nil && (!l.uncharged || !d.charged.Load()) {
				cost += d.size
			}
		}
	}
	if l.used+cost > l.limit || l.used+cost < l.used {
		if !l.full {
			l.full = true
			l.warn(gofastcore.Warning{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError,
				Message: gofastcore.DecodeLimitMessage(objStmsPast())})
		}
		if !past {
			return false
		}
	}
	l.used += cost
	l.stms.add(key)
	for _, dep := range rec.deps() {
		l.stms.add(dep)
	}
	if rec.fx != nil && l.recs.add(rec.fx) {
		for _, sub := range rec.fx.recs {
			l.recs.add(sub)
		}
	}
	return true
}

// mayDecode reports whether an object stream that is not decoded yet,
// or not kept, may be decoded to be used: one that the view uses
// already, or any until the view or the file has spent its limit.
func (f *File) mayDecode(key int64) bool {
	if l := f.log; l != nil {
		return l.stms.has(key) || !l.full
	}
	if rec := f.stms.rec(key); rec != nil && rec.charged.Load() {
		return true
	}
	if f.left.Load() > 0 {
		return true
	}
	// What is not read says so.
	f.charge(1, objStmsPast)
	return false
}

// chargeStm marks the object stream charged. f is the file itself,
// under chargeMu, as for applyRecord and chargeAll.
func (f *File) chargeStm(rec *stmRec) { rec.charged.Store(true) }

// applyRecord does to the file what r did, unless it was done, and, if
// stms is set, charges the file for its object streams. Under chargeMu.
func (f *File) applyRecord(r *Record, stms bool) {
	if r == nil || r.applied.Swap(true) {
		return
	}
	for i := range r.warns {
		w := &r.warns[i]
		f.Warn(w.Severity, w.Code, w.Message)
	}
	if len(r.cuts.by) > 0 {
		f.mu.Lock()
		f.cuts.AddAll(&r.cuts)
		f.mu.Unlock()
	}
	for i := range r.xml {
		f.noteXML(r.xml[i])
	}
	for _, sub := range r.recs {
		f.applyRecord(sub, false)
	}
	if stms {
		f.chargeAll(r.stms)
	}
}

// chargeAll charges the file for the object streams of keys that it has
// not been charged for. What goes past what is left of the limit is
// charged all the same: it was read. Under chargeMu.
func (f *File) chargeAll(keys []int64) {
	var cost int64
	for _, key := range keys {
		if rec := f.stms.rec(key); rec != nil && !rec.charged.Load() {
			cost += rec.size
		}
	}
	f.chargeCost(cost)
	for _, key := range keys {
		if rec := f.stms.rec(key); rec != nil {
			f.chargeStm(rec)
		}
	}
}

// chargeSet is chargeAll for the keys of a set.
func (f *File) chargeSet(keys *set[int64]) {
	var cost int64
	for key := range keys.all() {
		if rec := f.stms.rec(key); rec != nil && !rec.charged.Load() {
			cost += rec.size
		}
	}
	f.chargeCost(cost)
	for key := range keys.all() {
		if rec := f.stms.rec(key); rec != nil {
			f.chargeStm(rec)
		}
	}
}

// chargeCost takes cost from what is left of the limit, also past it.
func (f *File) chargeCost(cost int64) {
	if cost > 0 {
		f.charge(cost, objStmsPast)
	}
}

// StreamCost returns what the object streams that the view used, and
// that the file has not been charged for, decode to: what Apply would
// charge.
func (f *File) StreamCost() int64 {
	if f.log == nil {
		return 0
	}
	var cost int64
	for key := range f.log.stms.all() {
		if rec := f.stms.rec(key); rec != nil && !rec.charged.Load() {
			cost += rec.size
		}
	}
	return cost
}

// RecordCost returns what the object streams decode to that the reading of
// r used, but for those that the file was charged for or is to be by f,
// the view that r was made from, and those of counted, to which they are
// added: for what is read beside the pages, whose object streams have a
// count of their own and are not charged to the file.
func (f *File) RecordCost(r *Record, counted map[int64]bool) int64 {
	if r == nil {
		return 0
	}
	var cost int64
	for _, key := range r.stms {
		if counted[key] || f.log != nil && f.log.stms.has(key) {
			continue
		}
		if rec := f.stms.rec(key); rec != nil && !rec.charged.Load() {
			counted[key] = true
			cost += rec.size
		}
	}
	return cost
}

// Note does to the file what the reading of r found, its warnings and its
// cuts, and does not charge it for the object streams that it used
// (RecordCost).
func (f *File) Note(r *Record) {
	root := f.root
	root.chargeMu.Lock()
	defer root.chargeMu.Unlock()
	root.applyRecord(r, false)
}

// Left returns what is left of Limits.MaxDecodedBytes for what belongs
// to no page, the object streams among it; less than zero once it is
// spent.
func (f *File) Left() int64 { return f.left.Load() }

// Charge charges the file for the object streams that the view used and
// it was not charged for, also past what is left of the limit: a page
// that is kept, in page order (StreamCost).
func (f *File) Charge() {
	if f == nil || f.log == nil {
		return
	}
	root := f.root
	root.chargeMu.Lock()
	defer root.chargeMu.Unlock()
	root.chargeSet(&f.log.stms)
}

// Apply does to the file what was read through the view: it is charged
// (Charge), and it gets the warnings and the cuts, those of what the
// view used that was read once for the file (Record) among them, unless
// they were done to it before. A page has it done when it is handed on
// in the document.
func (f *File) Apply() {
	if f == nil || f.log == nil {
		return
	}
	l, root := f.log, f.root
	root.chargeMu.Lock()
	defer root.chargeMu.Unlock()
	root.chargeSet(&l.stms)
	// Records in no fixed order: what they do to the file does not
	// depend on it.
	for r := range l.recs.all() {
		root.applyRecord(r, false)
	}
	for i := range l.warns {
		w := &l.warns[i]
		root.Warn(w.Severity, w.Code, w.Message)
	}
	if len(l.cuts.by) > 0 {
		root.mu.Lock()
		root.cuts.AddAll(&l.cuts)
		root.mu.Unlock()
	}
	for i := range l.xml {
		root.noteXML(l.xml[i])
	}
}

// set is a set that holds a few members without allocating.
type set[T comparable] struct {
	few  [4]T
	n    int
	more map[T]bool
}

func (s *set[T]) has(v T) bool {
	for i := range s.n {
		if s.few[i] == v {
			return true
		}
	}
	return s.more[v]
}

// add adds v, and reports whether it was not there.
func (s *set[T]) add(v T) bool {
	if s.has(v) {
		return false
	}
	if s.n < len(s.few) {
		s.few[s.n] = v
		s.n++
		return true
	}
	if s.more == nil {
		s.more = map[T]bool{}
	}
	s.more[v] = true
	return true
}

func (s *set[T]) len() int { return s.n + len(s.more) }

// all gives the members, in no fixed order.
func (s *set[T]) all() iter.Seq[T] {
	return func(yield func(T) bool) {
		for i := range s.n {
			if !yield(s.few[i]) {
				return
			}
		}
		for v := range s.more {
			if !yield(v) {
				return
			}
		}
	}
}
