// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"cmp"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// tableBounds are the places that the cross-reference data of a file
// gives, in order: an object that the data leads to ends, at the latest,
// at the next of them (parseByTable). They are made once, for the first
// object that needs them (parseAtCut), from the data as it stands once
// it is read, and do not change after.
//
// Text that reads as the header of an object inside an object, in a
// string of it, is no place that the data gives: it does not end the
// object, which is read whole when it closes before the next object
// that the data names, however many such objects the file has and
// whatever they are. Each object is parsed no further than the next
// place, and those of the objects read lie between one place and the
// next: reading every object once parses the size of the file once for
// the objects whose header stands alone at their place, and once more
// for the others, whatever the order they are read in.
//
// They take 16 bytes for each object of the table while they are made,
// and 16 at most after.
type tableBounds struct {
	mu    sync.Mutex
	built atomic.Bool
	// offs are the places the data gives, without repeats.
	offs []int64
	// heads are those of them where the header of the object that the
	// data names there stands, after nothing but white space and as the
	// scan finds headers (headerAt): objects of the file by the data and
	// by themselves.
	heads []int64
	// parsed counts the bytes parsed for objects read by the places, and
	// looked those looked at to make them, for the tests.
	parsed, looked atomic.Int64
}

// build makes the places of f's cross-reference data, unless they are
// made already.
func (b *tableBounds) build(f *File) {
	if b.built.Load() {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.built.Load() {
		return
	}
	type place struct{ off, num int64 }
	var places []place
	add := func(num int64, e entry) {
		if e.kind == entryOffset && e.off >= 0 && e.off < int64(len(f.data)) {
			places = append(places, place{e.off, num})
		}
	}
	n := len(f.far)
	for i := range f.xref {
		if f.xref[i].kind == entryOffset {
			n++
		}
	}
	places = make([]place, 0, n)
	for num := range f.xref {
		add(int64(num), f.xref[num])
	}
	for num, e := range f.far {
		add(num, e)
	}
	slices.SortFunc(places, func(a, b place) int {
		if c := cmp.Compare(a.off, b.off); c != 0 {
			return c
		}
		return cmp.Compare(a.num, b.num)
	})
	// Where the white space from each place ends: a place inside the
	// white space after the one before it ends where that ended, which
	// is not looked at again.
	reach, at := int64(-1), 0
	// The header at the last place looked at: places in the white space
	// before one header are many places of it, looked at once.
	lastAt, lastNum, lastOK := -1, int64(0), false
	for _, p := range places {
		if len(b.offs) == 0 || b.offs[len(b.offs)-1] != p.off {
			b.offs = append(b.offs, p.off)
		}
		if p.off >= reach {
			at = skipWhite(f.data, int(p.off))
			reach = int64(at)
			b.looked.Add(reach - p.off)
		}
		if len(b.heads) > 0 && b.heads[len(b.heads)-1] == p.off {
			continue
		}
		if at != lastAt {
			lastAt = at
			var kw int
			lastNum, kw, lastOK = headerParts(f.data, at, f.limits.MaxObjects)
			b.looked.Add(int64(max(kw+3-at, 1)))
		}
		if lastOK && lastNum == p.num {
			b.heads = append(b.heads, p.off)
		}
	}
	b.built.Store(true)
}

// after returns the first of places, in order, that is after kw, or end
// when none is.
func (b *tableBounds) after(places []int64, kw int, end int) int {
	i, found := slices.BinarySearch(places, int64(kw))
	if found {
		i++
	}
	if i < len(places) {
		return int(places[i])
	}
	return end
}

// skipWhite returns where the white space that begins at pos ends.
func skipWhite(data []byte, pos int) int {
	for pos < len(data) && syntax.IsSpace(data[pos]) {
		pos++
	}
	return pos
}
