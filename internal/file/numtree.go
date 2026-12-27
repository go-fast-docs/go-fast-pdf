// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"slices"
	"sync"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// NumberTree finds values in a number tree by their keys: each node says
// which keys its branches hold (/Limits), and the keys of a leaf are
// sorted. It is safe for several views of the file at once.
//
// A lookup reads the nodes before the one that has its key as well, for
// their limits. The leaves of the parent tree of a tagged file can be
// very long: some write the array of each page in the leaf itself, with
// tens of thousands of values. Such a leaf, parsed, is more than the file
// keeps of objects, and it was parsed again for every page after it. So a
// node is kept without those arrays, and an array is parsed by itself,
// from where the leaf has it, when its key is looked up.
type NumberTree struct {
	Root syntax.Value
	// long are the long nodes read so far, without their arrays
	// (NumberTree.short), and plain the others, by their object numbers. mu is
	// held while a node is read for the first time, so that a long one is
	// parsed once, whoever asks, and while texts changes.
	mu    sync.Mutex
	long  map[int64]*shortNode
	plain set[int64]
	// texts are the nodes whose arrays are kept as they are written, the
	// first kept first, and size is what those take (keep).
	texts []*shortNode
	size  int64
}

// shortNode is a long node without the arrays in its /Nums, each of which
// says where it begins (syntax.Value.N).
type shortNode struct {
	v syntax.Value
	// Of a node in an object stream, the first array begins at at in the
	// stream and the last one at last, text is the bytes from at to the end
	// of the last while they are kept, and whole is what the node weighs
	// with the arrays, parsed.
	at, last int64
	text     []byte
	whole    int64
}

// Find returns the value of a key, read through f, or null.
func (t *NumberTree) Find(f *File, key int64) syntax.Value {
	ref := t.Root
	node, long := t.node(f, ref)
	for depth := 0; depth < 32 && node.IsDict(); depth++ {
		if list := f.Resolve(node.Get("Nums")).Elems(); len(list) > 1 {
			lo, hi := 0, len(list)/2
			for lo < hi {
				mid := (lo + hi) / 2
				k, ok := f.Resolve(list[2*mid]).Integer()
				switch {
				case !ok:
					return syntax.Value{}
				case k == key:
					v := list[2*mid+1]
					if long != nil && v.Kind == syntax.Array {
						v = t.array(f, ref.N, v.N, long)
					}
					return v
				case k < key:
					lo = mid + 1
				default:
					hi = mid
				}
			}
			return syntax.Value{}
		}
		var next syntax.Value
		for _, kid := range f.Resolve(node.Get("Kids")).Elems() {
			k, _ := t.node(f, kid)
			limits := f.Resolve(k.Get("Limits")).Elems()
			if len(limits) != 2 {
				continue
			}
			first, ok1 := f.Resolve(limits[0]).Integer()
			last, ok2 := f.Resolve(limits[1]).Integer()
			if ok1 && ok2 && key >= first && key <= last {
				next = kid
				break
			}
		}
		ref = next
		node, long = t.node(f, ref)
	}
	return syntax.Value{}
}

// node returns what ref refers to, read through f as Resolve reads it, or
// without its arrays, and then long is how it is kept.
func (t *NumberTree) node(f *File, ref syntax.Value) (_ syntax.Value, long *shortNode) {
	num := RefNumber(ref)
	if num == 0 {
		return f.Resolve(ref), nil
	}
	t.mu.Lock()
	long = t.long[num]
	if long == nil && !t.plain.has(num) {
		defer t.mu.Unlock()
		s := f.slot(num, 0)
		v := f.read(num, s)
		// Nothing is kept of a reading that was given up, nor of a node that
		// f could not read for the limit of its object streams.
		if s != nil && v.Kind == s.v.Kind && !f.GaveUp() {
			switch n := t.short(f, num, s, v); {
			case n == nil && f.GaveUp():
			case n == nil:
				t.plain.add(num)
			case t.long == nil:
				t.long = map[int64]*shortNode{num: n}
			default:
				t.long[num] = n
			}
		}
		if v.Kind != syntax.Ref {
			return v, nil
		}
		return f.Resolve(ref), nil
	}
	t.mu.Unlock()
	if long != nil {
		// Whole for as long as the file has it so.
		if num < int64(len(f.objs)) {
			if s := f.objs[num].slot.Load(); s != nil {
				return f.read(num, s), nil
			}
		}
		// It takes its object stream, as the whole object does (read).
		if e, _ := f.entryOf(num); e.kind != entryCompressed || f.usesStm(e.off) {
			return long.v, long
		}
	}
	return f.Resolve(ref), nil
}

// A node is kept without its arrays when its /Nums has longNode values or
// more, the arrays' counted, which is a sixteenth of what a file keeps of
// objects by default, and perValue times as many as are left without them
// at least.
const (
	longNode = 4096
	perValue = 16
)

// short returns how a node of a number tree is kept without its arrays,
// object num in slot s, read as v. It is nil for a node that is read whole
// each time: one that is not long, one with something wrong, which is not
// as the bytes have it, and one for which there is no room in what is kept
// for the rest of the reading (pin).
//
// The object stream that a node is in can be let go, and would be decoded
// again for every page: so the arrays of such a node are kept as they are
// written, once one of them is read by itself (text). That is mostly a fifth
// of what they take parsed or less. Where it is more than a quarter, the
// node is read whole, if the file can keep it so. Under mu.
func (t *NumberTree) short(f *File, num int64, s *objSlot, v syntax.Value) *shortNode {
	list := v.Get("Nums").Elems()
	values := len(list)
	for i := range list {
		values += len(list[i].List)
	}
	if values < longNode || values < perValue*len(list) || len(list) < 2 || s.note != nil {
		return nil
	}
	e, _ := f.entryOf(num)
	if e.kind != entryOffset && e.kind != entryCompressed {
		return nil // found by a scan
	}
	nums, ok1 := withoutArrays(v.Get("Nums"))
	limits, ok2 := withoutArrays(v.Get("Limits"))
	if !ok1 || !ok2 {
		return nil
	}
	n := &shortNode{v: syntax.Value{Kind: syntax.Dict, List: []syntax.Value{
		{Kind: syntax.Name, Data: []byte("Nums")}, nums,
		{Kind: syntax.Name, Data: []byte("Limits")}, limits,
	}}}
	if e.kind == entryCompressed {
		n.whole = s.weigh()
		for i := range nums.List {
			if nums.List[i].Kind == syntax.Array {
				if n.last = nums.List[i].N; n.at == 0 {
					n.at = n.last
				}
			}
		}
		if n.whole <= pinTimes*f.limits.ObjCacheBytes && n.last-n.at > n.whole/4 {
			return nil
		}
	}
	if !t.pin(f, (&objSlot{v: n.v}).weigh()) {
		return nil
	}
	return n
}

// keep keeps text, the arrays of n as they are written, in half of what may
// be kept for the rest of the reading at most: the first kept are let go for
// them, and are kept again when they are next read. Where there is no room,
// n.text stays nil, and they are read from the stream. Under mu.
func (t *NumberTree) keep(f *File, text []byte, n *shortNode) {
	size, most := int64(len(text)), pinTimes*f.limits.ObjCacheBytes/2
	if size > most {
		return
	}
	for len(t.texts) > 0 && t.size+size > most {
		t.drop(f, t.texts[0])
	}
	if t.pin(f, size) {
		n.text = bytes.Clone(text)
		t.texts, t.size = append(t.texts, n), t.size+size
	}
}

// pin is File.pin, for which arrays that are kept are let go, the first
// kept first. Under mu.
func (t *NumberTree) pin(f *File, w int64) bool {
	for !f.pin(w) {
		if len(t.texts) == 0 {
			return false
		}
		t.drop(f, t.texts[0])
	}
	return true
}

// drop lets go of the arrays kept of n. Under mu.
func (t *NumberTree) drop(f *File, n *shortNode) {
	if i := slices.Index(t.texts, n); i >= 0 {
		t.texts = slices.Delete(t.texts, i, i+1)
		t.size -= int64(len(n.text))
		f.pinned.Add(-int64(len(n.text)))
		n.text = nil
	}
}

// withoutArrays returns a copy of an array with the arrays in it empty, and
// any other value as it is; false where a dictionary, a string or a name
// would be kept with it.
func withoutArrays(v syntax.Value) (syntax.Value, bool) {
	if v.Kind != syntax.Array {
		return v, v.List == nil && v.Data == nil
	}
	v.List = append([]syntax.Value(nil), v.List...)
	for i := range v.List {
		e := &v.List[i]
		if e.Kind == syntax.Array {
			e.List = nil
		}
		if e.List != nil || e.Data != nil {
			return v, false
		}
	}
	return v, true
}

// array reads the array that begins at a place of object num by itself, as
// reading the object reads it: the object is kept as n, and f may use its
// object stream (node).
func (t *NumberTree) array(f *File, num, at int64, n *shortNode) syntax.Value {
	e, _ := f.entryOf(num)
	data := f.data
	if e.kind == entryCompressed {
		if data = t.text(f, num, e.off, n); data == nil {
			return syntax.Value{} // given up
		}
		at -= n.at
	}
	p := syntax.NewParser(data, int(at), f.limits.MaxNesting)
	v, err := p.Object()
	if err != nil {
		return syntax.Value{}
	}
	if e.kind == entryCompressed {
		detach(&v)
	} else {
		v, _ = f.decrypt(v, num, e.gen, e.off)
	}
	return v
}

// text returns the arrays of n, object num in object stream stm, as they are
// written: those kept, or those of the stream, which are kept then. If there
// is no room for them, and the file keeps the whole node until the objects
// are let go (slot), it is read whole from then on.
func (t *NumberTree) text(f *File, num, stm int64, n *shortNode) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n.text != nil {
		return n.text
	}
	s, _, err := f.objStm(stm, 0, func(v *File) syntax.Value { return v.object(stm, 1) })
	if err != nil {
		return nil
	}
	p := syntax.NewParser(s.data, int(n.last), f.limits.MaxNesting)
	p.Object()
	text := s.data[n.at:p.Pos()]
	if t.long[num] == n {
		if t.keep(f, text, n); n.text == nil && n.whole <= f.limits.ObjCacheBytes {
			delete(t.long, num)
			t.plain.add(num)
			f.pinned.Add(-(&objSlot{v: n.v}).weigh())
		}
	}
	return text
}
