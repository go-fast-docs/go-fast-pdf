// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// findWhole looks a key up with every node on the way read whole, as Find
// did before it kept the long ones without their arrays.
func findWhole(f *File, root syntax.Value, key int64) syntax.Value {
	node := f.Resolve(root)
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
					return list[2*mid+1]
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
			k := f.Resolve(kid)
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
		node = f.Resolve(next)
	}
	return syntax.Value{}
}

// longArray is an array of n values, the last of them a reference to
// object num.
func longArray(num, n int) string {
	return "[" + strings.Repeat("null ", n-1) + fmt.Sprintf("%d 0 R]", num)
}

// leaf is a leaf of a number tree with ten keys from first on, each with a
// long array.
func leaf(first int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<< /Limits [%d %d] /Nums [", first, first+9)
	for k := first; k < first+10; k++ {
		fmt.Fprintf(&b, "%d %s\n", k, longArray(100+k, 600))
	}
	return b.String() + "] >>"
}

// leafOf is a leaf with the limits and the list given.
func leafOf(limits, nums string) string {
	return "<< /Limits " + limits + " /Nums [" + nums + "] >>"
}

// The number tree of a case is object 10, its leaves 11, 12 and 13 with the
// keys 0 to 29, unless nodes says otherwise. kept are the nodes that are
// kept without their arrays once every key was looked up.
var numberTrees = []struct {
	name   string
	nodes  map[int]string
	kept   []int64
	limits Limits
	edit   func(b *pdftest.Builder)
	damage func(data []byte) []byte
}{
	{name: "whole", kept: []int64{11, 12, 13}},
	{name: "a root that is a leaf", kept: []int64{10},
		nodes: map[int]string{10: leaf(5)}},
	{name: "keys out of order and twice", kept: []int64{11, 12, 13},
		nodes: map[int]string{12: leafOf("[10 19]", "12 "+longArray(1, 3000)+" 10 "+longArray(2, 3000)+" 19 "+longArray(3, 9)+" 12 "+longArray(4, 10)+" 11 [1] 14 [2]")}},
	{name: "keys that are references, and no numbers", kept: []int64{11, 12, 13},
		nodes: map[int]string{11: leafOf("[0 9]", "0 "+longArray(1, 3000)+" 14 0 R "+longArray(2, 3000)+" 2 [7] 3.0 [8 0 R] [4] [9] 5 [5]"), 14: "1"}},
	{name: "values that are references, and other values", kept: []int64{11, 12, 13},
		nodes: map[int]string{11: leafOf("[0 9]", "0 14 0 R 1 "+longArray(2, 5000)+" 2 null 3 4 4 true 5 [] 6 [[1 [2]] 3] 7 99 0 R 8 [(a) << /S /P >>]"), 14: longArray(5, 20)}},
	{name: "values that are dictionaries and strings", kept: []int64{12, 13},
		nodes: map[int]string{11: leafOf("[0 9]", "0 << /S /P >> 1 "+longArray(2, 5000)+" 2 (string) 3 /Name")}},
	{name: "limits that are wrong", kept: []int64{11, 12},
		nodes: map[int]string{11: strings.Replace(leaf(0), "[0 9]", "[9 0]", 1), 12: strings.Replace(leaf(10), "[10 19]", "[0 25]", 1), 13: strings.Replace(leaf(20), "[20 29]", "[/a (b)]", 1)}},
	{name: "limits that are references, and none", kept: []int64{11, 12, 13},
		nodes: map[int]string{11: strings.Replace(leaf(0), "[0 9]", "14 0 R", 1), 12: strings.Replace(leaf(10), "[10 19]", "[15 0 R 19]", 1), 13: strings.Replace(leaf(20), "/Limits [20 29]", "", 1), 14: "[0 9]", 15: "10"}},
	{name: "limits of one number, and in an array", kept: []int64{11, 12, 13},
		nodes: map[int]string{11: strings.Replace(leaf(0), "[0 9]", "[0]", 1), 12: strings.Replace(leaf(10), "[10 19]", "[[10] 19]", 1)}},
	{name: "bytes that are no value", kept: []int64{11, 13},
		nodes: map[int]string{12: strings.Replace(leaf(10), "null 112 0 R", "null ) ) 112 0 R", 1)}},
	{name: "a leaf that is not closed", kept: []int64{11, 13},
		nodes: map[int]string{12: strings.TrimSuffix(leaf(10), "] >>")}},
	{name: "the list in an object of its own", kept: []int64{12, 13},
		nodes: map[int]string{11: "<< /Limits [0 9] /Nums 14 0 R >>", 14: "[0 " + longArray(1, 3000) + " 1 " + longArray(2, 3000) + "]"}},
	{name: "one long array, and kids", kept: []int64{11, 12, 13},
		nodes: map[int]string{10: "<< /Nums [" + longArray(1, 5000) + "] /Kids [11 0 R 12 0 R 13 0 R] >>"}},
	{name: "a leaf that refers to another", kept: []int64{12, 13},
		nodes: map[int]string{11: "14 0 R", 14: leaf(0)}},
	{name: "a leaf in the list of kids itself, and a tree that loops", kept: []int64{12},
		nodes: map[int]string{10: "<< /Kids [" + leaf(0) + " 12 0 R 10 0 R 14 0 R 99 0 R] >>", 14: "<< /Limits [20 29] /Kids [14 0 R] >>"}},
	{name: "a leaf with more elements than the limit", kept: []int64{11, 13}, limits: Limits{MaxDecodedBytes: 1 << 20},
		nodes: map[int]string{12: leafOf("[10 19]", "10 "+longArray(1, 60000)+" 11 "+longArray(2, 60000))}},
	{name: "no room in what is kept", kept: []int64{11}, limits: Limits{ObjCacheBytes: 9 * int64(unsafe.Sizeof(syntax.Value{}))}},
	{name: "a leaf of a later revision", kept: []int64{11, 12, 13}, edit: func(b *pdftest.Builder) {
		b.Update()
		b.Set(12, leafOf("[10 19]", "10 "+longArray(7, 3000)+" 13 "+longArray(8, 3000)))
	}},
	{name: "a leaf that is deleted", kept: []int64{11, 13}, edit: func(b *pdftest.Builder) { b.Update(); b.Free(12) }},
	{name: "read by scanning", kept: []int64{11, 12, 13}, damage: func(data []byte) []byte {
		return data[:bytes.LastIndex(data, []byte("startxref"))]
	}},
	{name: "a place that is wrong in the table", kept: []int64{11, 13}, damage: func(data []byte) []byte {
		at := bytes.Index(data, []byte("\n12 0 obj")) + 1
		return bytes.Replace(data, fmt.Appendf(nil, "%010d 00000 n", at), fmt.Appendf(nil, "%010d 00000 n", at+9), 1)
	}},
}

// brief is the beginning of a value, for a message.
func brief(v syntax.Value) string { return fmt.Sprintf("%.200s", fmt.Sprint(v)) }

// addNumberTree adds the number tree of a case to a file.
func addNumberTree(b *pdftest.Builder, nodes map[int]string) {
	for n, body := range map[int]string{10: "<< /Kids [11 0 R 12 0 R 13 0 R] >>", 11: leaf(0), 12: leaf(10), 13: leaf(20)} {
		b.Set(n, body)
	}
	for n, body := range nodes {
		b.Set(n, body)
	}
}

// noPlaces is a value without where its arrays begin, which is another place
// in the arrays kept of an object stream than in the stream.
func noPlaces(v syntax.Value) syntax.Value {
	if v.Kind == syntax.Array {
		v.N = 0
	}
	v.List = slices.Clone(v.List)
	for i := range v.List {
		v.List[i] = noPlaces(v.List[i])
	}
	return v
}

// letGo lets go of the long nodes that the file has whole, as reading more of
// it does: they are read without their arrays from then on.
func letGo(f *File, t *NumberTree) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for num := range t.long {
		f.objs[num].slot.Store(nil)
	}
}

// checkKept checks what a tree keeps of arrays as they are written: half of
// what may be kept for the rest of the reading at most, and counted in it.
func checkKept(t *testing.T, f *File, tree *NumberTree) {
	t.Helper()
	var size int64
	for _, n := range tree.texts {
		size += int64(len(n.text))
	}
	most := pinTimes * f.limits.ObjCacheBytes
	if size != tree.size || size > most/2 || size > f.pinned.Load() || f.pinned.Load() > most {
		t.Errorf("%d bytes of arrays are kept, counted as %d, and %d in all; want %d and %d at most", size, tree.size, f.pinned.Load(), most/2, most)
	}
}

// sameAsWhole looks every key up, and some that are not there, in an order
// that begins in the middle, with Find in one opening of a file and with
// findWhole in another: each through a view of its own, as pages are read.
// What they give and what they do to the file is the same.
func sameAsWhole(t *testing.T, opened func() *File, root syntax.Value, kept []int64) {
	t.Helper()
	f, g := opened(), opened()
	tree := NumberTree{Root: root}
	for i := range 80 {
		key := int64((i*7+15)%40 - 2)
		v, w := f.View(), g.View()
		got, want := v.Resolve(tree.Find(v, key)), w.Resolve(findWhole(w, root, key))
		if !reflect.DeepEqual(noPlaces(got), noPlaces(want)) {
			t.Fatalf("key %d: %s; want %s", key, brief(got), brief(want))
		}
		if v.Over() != w.Over() || v.StreamCost() != w.StreamCost() {
			t.Fatalf("key %d: over the limit %v, the object streams cost %d; want %v, %d", key, v.Over(), v.StreamCost(), w.Over(), w.StreamCost())
		}
		v.Apply()
		w.Apply()
		letGo(f, &tree)
		checkKept(t, f, &tree)
	}
	if got, want := f.Warnings(), g.Warnings(); !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %v; want %v", got, want)
	}
	if f.Left() != g.Left() {
		t.Errorf("%d left of the limit; want %d", f.Left(), g.Left())
	}
	short := slices.Sorted(maps.Keys(tree.long))
	if !slices.Equal(short, kept) {
		t.Errorf("the nodes %v are kept without their arrays; want %v", short, kept)
	}
}

// A value of a number tree is what it was when the nodes were read whole
// each time, and the same is found wrong with the file, whether the nodes
// are as they should be or not.
func TestNumberTreeAsReadWhole(t *testing.T) {
	root := syntax.Value{Kind: syntax.Ref, N: 10}
	for _, c := range numberTrees {
		for _, packed := range []bool{false, true} {
			if packed && (c.damage != nil || c.name == "a leaf that is not closed") {
				continue // made for a file with a table, and objects of their own
			}
			t.Run(fmt.Sprintf("%s, packed %v", c.name, packed), func(t *testing.T) {
				b := doc(func(b *pdftest.Builder) { b.ObjStm = packed }, "BT ET")
				addNumberTree(b, c.nodes)
				if c.edit != nil {
					c.edit(b)
				}
				data := b.Bytes()
				if c.damage != nil {
					data = c.damage(data)
				}
				sameAsWhole(t, func() *File {
					f, err := Open(data, c.limits)
					if err != nil {
						t.Fatal(err)
					}
					return f
				}, root, c.kept)
			})
		}
	}
}

// The strings of an array that is read by itself are decrypted with the
// key of the object it is in.
func TestNumberTreeEncrypted(t *testing.T) {
	root := syntax.Value{Kind: syntax.Ref, N: 10}
	for _, broken := range []bool{false, true} {
		enc := newEncDoc(stdCF, "StdCF", "StdCF", true)
		sealed := hexString(enc.seal(cipherAESV2, 12, "said in the leaf"))
		if broken {
			sealed = "<0102>"
		}
		data := enc.layout(cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			addNumberTree(b, map[int]string{12: leafOf("[10 19]", "10 "+longArray(1, 5000)+" 11 ["+sealed+" [<< /A "+sealed+" >>]]")})
		})
		opened := func() *File {
			f, err := Open(data, Limits{})
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
		kept := []int64{11, 12, 13}
		if broken {
			kept = []int64{11, 13}
		}
		sameAsWhole(t, opened, root, kept)
		f, tree := opened(), NumberTree{Root: root}
		for range 2 {
			letGo(f, &tree)
			if v := tree.Find(f, 11); !broken && (len(v.List) != 2 || string(v.List[0].Data) != "said in the leaf") {
				t.Errorf("the array is %v", v)
			}
		}
	}
}

// A page may use object streams up to a limit: a node in one that would
// pass it is null, kept without its arrays or not.
func TestNumberTreeOverTheLimit(t *testing.T) {
	root := syntax.Value{Kind: syntax.Ref, N: 10}
	b := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
	b.Update() // an object stream of its own for the tree
	addNumberTree(b, nil)
	f := open(t, b.Bytes())
	tree := NumberTree{Root: root}
	if v := f.View(); len(tree.Find(v, 12).List) != 600 {
		t.Fatal("the array of key 12 is not found")
	}
	letGo(f, &tree)
	v := f.View()
	v.Within(1000)
	if got := tree.Find(v, 12); !got.IsNull() || !v.Over() {
		t.Errorf("past the limit: %s, over %v", brief(got), v.Over())
	}
	if v := f.View(); len(tree.Find(v, 12).List) != 600 {
		t.Error("the array of key 12 is not found after that")
	}
}

// A long leaf is parsed once, however many pages and readers look keys up
// in it or in the leaves after it: it was parsed for every one of them.
func TestLongLeafIsParsedOnce(t *testing.T) {
	root := syntax.Value{Kind: syntax.Ref, N: 10}
	b := doc(nil, "BT ET")
	addNumberTree(b, nil)
	data := b.Bytes()
	limits := Limits{ObjCacheBytes: 128 << 10} // less than one leaf, parsed
	f, err := Open(data, limits)
	if err != nil {
		t.Fatal(err)
	}
	tree := NumberTree{Root: root}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for key := range int64(30) {
				v := f.View()
				if got := tree.Find(v, key); len(got.List) != 600 || got.List[599].N != 100+key {
					t.Errorf("key %d: %s", key, brief(got))
				}
				v.Apply()
			}
		})
	}
	wg.Wait()
	for n := 11; n <= 13; n++ {
		if got := f.objs[n].parses.Load(); got != 1 {
			t.Errorf("leaf %d was parsed %d times; want once", n, got)
		}
	}
	if got := f.pinned.Load(); got > 3*64*40 {
		t.Errorf("%d bytes are kept of the three leaves", got)
	}
	// Read whole each time, as it was.
	if f, err = Open(data, limits); err != nil {
		t.Fatal(err)
	}
	for key := range int64(30) {
		findWhole(f, root, key)
	}
	if got := f.objs[13].parses.Load(); got < 10 {
		t.Errorf("the last leaf, read whole for each of its 10 keys, was parsed %d times: the test shows nothing", got)
	}
}

// Nothing is kept of a node whose reading was given up, whenever that was:
// the tree gives every array whole after it, to the readers that were not.
// The leaf is found by a scan, or is in an object stream.
func TestNumberTreeGivenUp(t *testing.T) {
	scanned := bytes.Replace(besideTheTable(300, false), []byte("xref\n0 5"), fmt.Appendf(nil, "900 0 obj\n%s\nendobj\nxref\n0 5", leaf(0)), 1)
	at := bytes.LastIndex(scanned, []byte("\nxref")) + 1
	scanned = fmt.Appendf(scanned[:bytes.LastIndex(scanned, []byte("startxref"))], "startxref\n%d\n%%%%EOF\n", at)
	b := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
	b.Update() // an object stream of its own for the tree
	addNumberTree(b, nil)
	for root, data := range map[int64][]byte{900: scanned, 10: b.Bytes()} {
		given := 0
		for after := range 12 {
			f := open(t, data)
			tree := NumberTree{Root: syntax.Value{Kind: syntax.Ref, N: root}}
			v, calls := f.View(), 0
			v.StopBy(stopFunc(func() error {
				if calls++; calls > after {
					return errors.New("given up")
				}
				return nil
			}))
			got := tree.Find(v, 3)
			if v.GaveUp() {
				given++
			} else if len(got.List) != 600 {
				t.Errorf("object %d, not given up: the array is %s", root, brief(got))
			}
			if n := len(tree.long) + tree.plain.len(); after == 0 && n != 0 {
				t.Errorf("object %d: %d nodes are kept of a reading that was given up at once", root, n)
			}
			if w := f.pinned.Load(); len(tree.long) == 0 && w != 0 {
				t.Errorf("object %d, given up after %d: %d bytes are counted for nothing", root, after, w)
			}
			for range 2 {
				letGo(f, &tree)
				if got := tree.Find(f.View(), 3); len(got.List) != 600 {
					t.Errorf("object %d, given up after %d: the array is %s for the next reader", root, after, brief(got))
				}
			}
		}
		if given < 2 {
			t.Errorf("object %d: given up %d times: the test shows nothing", root, given)
		}
	}
}

// An array that is read by itself from an object stream has strings of its
// own, as the objects of the stream have: it does not keep the stream.
func TestNumberTreeArrayKeepsNoStream(t *testing.T) {
	b := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
	addNumberTree(b, map[int]string{11: leafOf("[0 9]", "0 "+longArray(1, 5000)+" 1 [(said) << /AF /Name >> ()]")})
	f := open(t, b.Bytes())
	tree := NumberTree{Root: syntax.Value{Kind: syntax.Ref, N: 10}}
	tree.Find(f, 0)
	letGo(f, &tree)
	v := tree.Find(f, 1) // the leaf is kept without its arrays
	want := fmt.Sprint(v)
	for _, n := range tree.long {
		clear(n.text)
	}
	if len(tree.long) != 1 || len(v.List) != 3 {
		t.Fatalf("%d long nodes, and the array is %s", len(tree.long), brief(v))
	}
	for _, s := range f.stms.stms {
		clear(s.data)
	}
	if got := fmt.Sprint(v); got != want {
		t.Errorf("the array is %s once the stream is cleared; want %s", got, want)
	}
}

// A leaf in an object stream does not need the stream again for every page:
// one that the file could keep whole, parsed, did not, and kept without its
// arrays it did, where the stream had been let go for others. The streams
// are counted as they are decoded, beside a reading that reads every node
// whole. The sizes are in what the file keeps of objects, ObjCacheBytes.
func TestPackedLeafAndItsStream(t *testing.T) {
	const keys, kept = 10, 512 << 10
	weight := kept / int(unsafe.Sizeof(syntax.Value{})) // in values
	for _, c := range []struct {
		name    string
		values  int  // of the leaf
		spaces  int  // after each array
		decodes int  // at most, where the stream is let go
		whole   bool // the leaf is read whole
	}{
		{"less than the objects kept", 3 * weight / 5, 0, 1, false},
		{"less than four times that", 2 * weight, 0, 1, false},
		{"more than that", 6 * weight, 0, 1, false},
		{"more than the half of it as written", 26 * weight, 0, keys, false},
		{"mostly white space", 3 * weight / 5, 16000, keepAfter, true},
	} {
		for _, fits := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, the streams fit %v", c.name, fits), func(t *testing.T) {
				var nums strings.Builder
				for k := range keys {
					fmt.Fprintf(&nums, "%d %s%s", k, longArray(1, c.values/keys), strings.Repeat(" ", c.spaces))
				}
				if c.values < longNode {
					t.Fatalf("a leaf of %d values is not a long one", c.values)
				}
				b := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
				b.Set(10, "<< /Kids [11 0 R] >>")
				b.Update() // the leaf has an object stream of its own
				b.Set(11, leafOf(fmt.Sprintf("[0 %d]", keys-1), nums.String()))
				// Two more streams, with an object for each page in each.
				pad := strings.Repeat(" ", 100<<10)
				for _, first := range []int{100, 200} {
					b.Update()
					for k := range keys {
						b.Set(first+k, "<< /Subtype /Link >>")
					}
					b.Set(first+keys, "null"+pad)
				}
				limits := Limits{ObjCacheBytes: kept, ObjStmCacheBytes: 64 << 20}
				if !fits {
					limits.ObjStmCacheBytes = 150 << 10
				}
				read := func(find func(f *File, key int64) syntax.Value) int {
					f, err := Open(b.Bytes(), limits)
					if err != nil {
						t.Fatal(err)
					}
					e, _ := f.entryOf(11)
					decodes := 0
					for key := range int64(keys) {
						f.Object(100 + key)
						f.Object(200 + key)
						had := f.stms.stms[e.off]
						if got := find(f, key); len(got.List) != c.values/keys || RefNumber(got.List[len(got.List)-1]) != 1 {
							t.Fatalf("key %d: %s", key, brief(got))
						}
						if now := f.stms.stms[e.off]; now != nil && now != had {
							decodes++
						}
					}
					return decodes
				}
				root := syntax.Value{Kind: syntax.Ref, N: 10}
				tree := NumberTree{Root: root}
				got := read(func(f *File, key int64) syntax.Value { defer checkKept(t, f, &tree); return tree.Find(f, key) })
				want := read(func(f *File, key int64) syntax.Value { return findWhole(f, root, key) })
				most := c.decodes
				if fits {
					most = 1
				}
				if got > want || got > most {
					t.Errorf("the stream of the leaf was decoded %d times, and %d with the leaf read whole; want %d at most", got, want, most)
				}
				if whole := tree.plain.has(11); whole != c.whole {
					t.Errorf("the leaf is read whole: %v", whole)
				}
			})
		}
	}
}

// Leaves whose arrays, as they are written, are more than may be kept of
// them, read by several at once: the first kept are let go, and read again.
func TestPackedLeavesShareTheRoom(t *testing.T) {
	b := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
	addNumberTree(b, nil) // three leaves of 30 KB
	f, err := Open(b.Bytes(), Limits{ObjCacheBytes: 32 << 10})
	if err != nil {
		t.Fatal(err)
	}
	tree := NumberTree{Root: syntax.Value{Kind: syntax.Ref, N: 10}}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for k := range int64(60) {
				key := (k*11 + int64(i)) % 30
				v := f.View()
				if got := tree.Find(v, key); len(got.List) != 600 || got.List[599].N != 100+key {
					t.Errorf("key %d: %s", key, brief(got))
				}
				v.Apply()
			}
		})
	}
	wg.Wait()
	checkKept(t, f, &tree)
	if len(tree.long) != 3 || len(tree.texts) != 2 {
		t.Errorf("%d long leaves, and the arrays of %d are kept; want 3 and 2", len(tree.long), len(tree.texts))
	}
	for n := 11; n <= 13; n++ {
		if got := f.objs[n].parses.Load(); got != 1 {
			t.Errorf("leaf %d was parsed %d times; want once", n, got)
		}
	}
}

// The arrays of a leaf in an object stream are not kept as they are written
// while the file has the leaf whole, which a file of one page never lets go.
// Where there is no room for them then, the leaf is read whole, as before.
func TestPackedLeafWithoutRoom(t *testing.T) {
	b := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
	addNumberTree(b, nil)
	f, err := Open(b.Bytes(), Limits{ObjCacheBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	tree := NumberTree{Root: syntax.Value{Kind: syntax.Ref, N: 10}}
	before := f.pinned.Load()
	want := fmt.Sprint(noPlaces(tree.Find(f, 1)))
	tree.Find(f, 1)
	if len(tree.long) != 1 || len(tree.texts) != 0 {
		t.Errorf("%d long leaves, and the arrays of %d are kept; want 1 and 0", len(tree.long), len(tree.texts))
	}
	letGo(f, &tree)
	rest := pinTimes*f.limits.ObjCacheBytes - f.pinned.Load()
	if !f.pin(rest) {
		t.Fatal("there is no room to fill")
	}
	for range 2 {
		if got := fmt.Sprint(noPlaces(tree.Find(f, 1))); got != want {
			t.Error("the array is another one where there is no room")
		}
	}
	if len(tree.long) != 0 || !tree.plain.has(11) || f.pinned.Load() != before+rest {
		t.Errorf("%d long leaves are kept, and %d bytes are counted for them; want none", len(tree.long), f.pinned.Load()-rest-before)
	}
}
