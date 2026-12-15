package file

import (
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
	// (File.short), and plain the others, by their object numbers. mu is
	// held while a node is read for the first time, so that a long one is
	// parsed once, whoever asks.
	mu    sync.Mutex
	long  map[int64]*syntax.Value
	plain set[int64]
}

// Find returns the value of a key, read through f, or null.
func (t *NumberTree) Find(f *File, key int64) syntax.Value {
	ref := t.Root
	node, short := t.node(f, ref)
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
					if short && v.Kind == syntax.Array {
						v = f.arrayOf(ref.N, v.N)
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
		node, short = t.node(f, ref)
	}
	return syntax.Value{}
}

// node returns what ref refers to, read through f as Resolve reads it, or
// without its arrays, and then short is set.
func (t *NumberTree) node(f *File, ref syntax.Value) (_ syntax.Value, short bool) {
	num := RefNumber(ref)
	if num == 0 {
		return f.Resolve(ref), false
	}
	t.mu.Lock()
	kept := t.long[num]
	if kept == nil && !t.plain.has(num) {
		defer t.mu.Unlock()
		s := f.slot(num, 0)
		// Nothing is kept of a reading that was given up, nor of an object
		// that f could not read for the limit of its object streams.
		if s != nil && !f.GaveUp() {
			if v := f.short(num, s); v == nil {
				t.plain.add(num)
			} else if t.long == nil {
				t.long = map[int64]*syntax.Value{num: v}
			} else {
				t.long[num] = v
			}
		}
		if v := f.read(num, s); v.Kind != syntax.Ref {
			return v, false
		}
		return f.Resolve(ref), false
	}
	t.mu.Unlock()
	if kept != nil {
		// It takes its object stream, as the whole object does (read).
		if e, _ := f.entryOf(num); e.kind != entryCompressed || f.usesStm(e.off) {
			return *kept, true
		}
	}
	return f.Resolve(ref), false
}

// A node is kept without its arrays when its /Nums has longNode values or
// more, the arrays' counted, which is a sixteenth of what a file keeps of
// objects by default, and shortNode times as many as are left without them
// at least.
const (
	longNode  = 4096
	shortNode = 16
)

// short returns the node of a number tree in slot s, object num, without
// the arrays in its /Nums; each says where it begins (syntax.Value.N). It
// is nil for a node that is read whole each time: one that is not long,
// one with something wrong, which is not as the bytes have it, and one for
// which there is no room in what is kept for the rest of the reading (pin).
func (f *File) short(num int64, s *objSlot) *syntax.Value {
	list := s.v.Get("Nums").Elems()
	values := len(list)
	for i := range list {
		values += len(list[i].List)
	}
	if values < longNode || values < shortNode*len(list) || len(list) < 2 || s.note != nil {
		return nil
	}
	if e, _ := f.entryOf(num); e.kind != entryOffset && e.kind != entryCompressed {
		return nil // found by a scan
	}
	nums, ok1 := withoutArrays(s.v.Get("Nums"))
	limits, ok2 := withoutArrays(s.v.Get("Limits"))
	v := syntax.Value{Kind: syntax.Dict, List: []syntax.Value{
		{Kind: syntax.Name, Data: []byte("Nums")}, nums,
		{Kind: syntax.Name, Data: []byte("Limits")}, limits,
	}}
	if !ok1 || !ok2 || !f.pin((&objSlot{v: v}).weigh()) {
		return nil
	}
	return &v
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

// arrayOf reads the array that begins at a place of object num by itself,
// as reading the object reads it. The object was read before with nothing
// wrong found in it (short), and f may use its object stream (node).
func (f *File) arrayOf(num, at int64) syntax.Value {
	e, _ := f.entryOf(num)
	data := f.data
	if e.kind == entryCompressed {
		s, _, err := f.objStm(e.off, 0, func(v *File) syntax.Value { return v.object(e.off, 1) })
		if err != nil {
			return syntax.Value{}
		}
		data = s.data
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
