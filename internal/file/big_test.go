// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

const (
	bigLen     = 6000 // the elements of the big arrays here
	bigReaders = 8
)

// fewBig makes objects of more than 5000 elements big ones for a test, which
// parses them many times: more than longNode, and than small keeps.
func fewBig(t *testing.T) {
	was := bigElems
	bigElems = 5000
	t.Cleanup(func() { bigElems = was })
}

// bigArray is an array of n elements, the last of them a string that says
// which array it is.
func bigArray(id, n int) string {
	return "[" + strings.Repeat("0 ", n-1) + fmt.Sprintf("(array %d)]", id)
}

// isBigArray checks an array of bigArray(id, n).
func isBigArray(v syntax.Value, id, n int) error {
	if len(v.List) != n || string(v.List[n-1].Data) != fmt.Sprintf("array %d", id) || v.List[0].Kind != syntax.Int {
		return fmt.Errorf("array %d is %s, of %d elements", id, brief(v), len(v.List))
	}
	return nil
}

// bigFile is a file with the bodies as objects from number 10 on, in an
// object stream of their own or as objects of the file.
func bigFile(packed bool, bodies ...string) []byte {
	b := doc(func(b *pdftest.Builder) { b.ObjStm = packed }, "BT ET")
	b.Update()
	for i, body := range bodies {
		b.Set(10+i, body)
	}
	return b.Bytes()
}

// watched counts the big objects that a file parses.
type watched struct {
	mu        sync.Mutex
	now, most int
	parsed    map[bigKey]int
	all       int
	// together is where the first parse waits until every reader has begun,
	// so that they would parse side by side if they could.
	together sync.WaitGroup
}

func watch(f *File, readers int) *watched {
	w := &watched{parsed: map[bigKey]int{}}
	w.together.Add(readers)
	f.bigTurn.watch = func(key bigKey, begins bool) {
		if begins {
			w.together.Wait()
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		if !begins {
			w.now--
			return
		}
		w.now++
		w.most = max(w.most, w.now)
		w.parsed[key]++
		w.all++
	}
	return w
}

// small keeps no big array in the cache of objects, nor for good.
var small = Limits{ObjCacheBytes: 64 << 10}

// Readers side by side parse one big object at a time, and one that they all
// need once: each parsed it, all at the same time.
func TestBigObjectsAreParsedOneAtATime(t *testing.T) {
	fewBig(t)
	const pages = 5 // that each reader reads
	var bodies []string
	for i := range bigReaders * pages {
		bodies = append(bodies, bigArray(i, bigLen))
	}
	for _, packed := range []bool{false, true} {
		data := bigFile(packed, bodies...)
		for _, c := range []struct {
			name        string
			object      func(reader, page int) int
			least, most int // how often a big object is parsed
		}{
			{"the same for all pages", func(_, _ int) int { return 0 }, 1, 1},
			{"two in turn", func(_, page int) int { return page % 2 }, 2, bigReaders * pages},
			{"one for each page", func(r, page int) int { return r*pages + page }, bigReaders * pages, bigReaders * pages},
		} {
			f, err := Open(data, small)
			if err != nil {
				t.Fatal(err)
			}
			w := watch(f, bigReaders)
			var wg sync.WaitGroup
			for r := range bigReaders {
				wg.Go(func() {
					w.together.Done()
					for page := range pages {
						v, i := f.View(), c.object(r, page)
						if err := isBigArray(v.Object(int64(10+i)), i, bigLen); err != nil {
							t.Errorf("%s, packed %v: %v", c.name, packed, err)
						}
						v.Apply()
					}
				})
			}
			wg.Wait()
			if w.most != 1 {
				t.Errorf("%s, packed %v: %d big objects were parsed at once", c.name, packed, w.most)
			}
			if w.all < c.least || w.all > c.most {
				t.Errorf("%s, packed %v: big objects were parsed %d times; want %d to %d", c.name, packed, w.all, c.least, c.most)
			}
		}
	}
}

// A big object that is cut at the limit on elements is the same for every
// reader: it is parsed once, and each reader is told that it is cut.
func TestBigObjectCutIsShared(t *testing.T) {
	const most, all = minElems + 1000, minElems + 5000 // the limit is no lower than minElems
	for _, packed := range []bool{false, true} {
		f, err := Open(bigFile(packed, bigArray(0, all)), Limits{ObjCacheBytes: 64 << 10, MaxDecodedBytes: most * int64(unsafe.Sizeof(syntax.Value{}))})
		if err != nil {
			t.Fatal(err)
		}
		w := watch(f, bigReaders)
		views := make([]*File, bigReaders)
		var wg sync.WaitGroup
		for r := range views {
			views[r] = f.View()
			wg.Go(func() {
				w.together.Done()
				if v := views[r].Object(10); len(v.List) != most {
					t.Errorf("packed %v: %d elements, want %d", packed, len(v.List), most)
				}
			})
		}
		wg.Wait()
		if w.all != 1 {
			t.Errorf("packed %v: parsed %d times, want once", packed, w.all)
		}
		for r, v := range views {
			said := 0
			for rec := range v.log.recs.all() {
				for _, w := range rec.cuts.Warnings() {
					if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, "Limits.MaxDecodedBytes") {
						said++
					}
				}
			}
			if said != 1 {
				t.Errorf("packed %v: reader %d is told %d times that the object is cut, want once", packed, r, said)
			}
		}
	}
}

// What a reader may not use of the document's limit is its own: a big object
// in an object stream that is past it is null for that reader, though it was
// parsed for another, and stays there for a third.
func TestBigObjectPastTheLimitOfItsReader(t *testing.T) {
	fewBig(t)
	f, err := Open(bigFile(true, bigArray(0, bigLen)), small)
	if err != nil {
		t.Fatal(err)
	}
	w := watch(f, 0)
	for i, left := range []int64{1000, 1 << 30, 1000, 1 << 30} {
		v := f.View()
		v.Within(left)
		got := v.Object(10)
		if left == 1000 && (!got.IsNull() || !v.Over()) {
			t.Errorf("reader %d, past its limit: %s, over %v", i, brief(got), v.Over())
		}
		if left != 1000 {
			if err := isBigArray(got, 0, bigLen); err != nil || v.Over() {
				t.Errorf("reader %d: %v, over %v", i, err, v.Over())
			}
		}
	}
	if w.all != 1 {
		t.Errorf("parsed %d times, want once", w.all)
	}
}

// A reader that waits for its turn stops when its reading is given up, and
// leaves the turn to the others.
func TestBigObjectGivenUpWhileWaiting(t *testing.T) {
	fewBig(t)
	f, err := Open(bigFile(false, bigArray(0, bigLen)), small)
	if err != nil {
		t.Fatal(err)
	}
	w := watch(f, 0)
	if err := f.takeBigTurn(); err != nil {
		t.Fatal(err)
	}
	v, calls := f.View(), 0
	v.StopBy(stopFunc(func() error {
		if calls++; calls > 1 { // once for the object, and then while it waits
			return errors.New("given up")
		}
		return nil
	}))
	if got := v.Object(10); !got.IsNull() || !v.GaveUp() {
		t.Errorf("%s, gave up %v", brief(got), v.GaveUp())
	}
	f.bigTurn.free <- struct{}{}
	if w.all != 0 || f.lastBig.Load() != nil || f.objs[10].slot.Load() != nil {
		t.Errorf("parsed %d times, kept %v, %v for a reading that was given up", w.all, f.lastBig.Load() != nil, f.objs[10].slot.Load() != nil)
	}
	// Given up once the turn is free: it is given back.
	v, calls = f.View(), 0
	v.StopBy(stopFunc(func() error {
		if calls++; calls > 1 {
			return errors.New("given up")
		}
		return nil
	}))
	if got := v.Object(10); !got.IsNull() || !v.GaveUp() || w.all != 0 {
		t.Errorf("%s, gave up %v, parsed %d times", brief(got), v.GaveUp(), w.all)
	}
	if err := isBigArray(f.View().Object(10), 0, bigLen); err != nil {
		t.Error("the next reader: ", err)
	}
}

// A parse that panics gives the turn back, and keeps nothing.
func TestBigObjectPanicGivesTheTurnBack(t *testing.T) {
	fewBig(t)
	f, err := Open(bigFile(false, bigArray(0, bigLen)), small)
	if err != nil {
		t.Fatal(err)
	}
	f.bigTurn.watch = func(_ bigKey, begins bool) {
		if begins {
			panic("in the turn")
		}
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic: the test shows nothing")
			}
		}()
		f.View().Object(10)
	}()
	f.bigTurn.watch = nil
	if f.lastBig.Load() != nil {
		t.Error("an object is kept of a parse that panicked")
	}
	if err := isBigArray(f.View().Object(10), 0, bigLen); err != nil {
		t.Error("the next reader: ", err)
	}
}

// Nothing is looked up in the file while an object is parsed in the turn: a
// big object that leads to itself or to another big one is read as any other,
// by readers that begin at either end.
func TestBigObjectsThatLeadToEachOther(t *testing.T) {
	fewBig(t)
	stream := func(length int) string {
		return fmt.Sprintf("<< /Big %s /Length %d 0 R >>\nstream\nabc\nendstream", bigArray(length, bigLen), length)
	}
	f, err := Open(bigFile(false, stream(10), stream(12), stream(11), "[ 13 0 R "+bigArray(13, bigLen)+" ]"), small)
	if err != nil {
		t.Fatal(err)
	}
	// The reader is asked for each object that is looked up.
	v, asked, at := f.View(), 0, 0
	v.StopBy(stopFunc(func() error { asked++; return nil }))
	parsed := 0
	f.bigTurn.watch = func(_ bigKey, begins bool) {
		if begins {
			at = asked
			return
		}
		if parsed++; asked != at {
			t.Errorf("%d objects are looked up while one is parsed in the turn", asked-at)
		}
	}
	for n := int64(10); n <= 13; n++ {
		v.Object(n)
	}
	if parsed < 4 {
		t.Errorf("%d big objects were parsed: the test shows nothing", parsed)
	}
	w := watch(f, bigReaders)
	var wg sync.WaitGroup
	for r := range bigReaders {
		wg.Go(func() {
			w.together.Done()
			v := f.View()
			for i := range 4 {
				n := int64(10 + (i+r)%4)
				got := v.Object(n)
				list, id := got.Get("Big"), map[int64]int{10: 10, 11: 12, 12: 11}[n]
				if n == 13 {
					if id = 13; len(got.List) == 2 {
						list = v.Resolve(got.List[1])
					}
				} else if data, err := v.Decode(got, nil, 100); err != nil || string(data) != "abc" {
					t.Errorf("the data of object %d: %q, %v", n, data, err)
				}
				if err := isBigArray(list, id, bigLen); err != nil {
					t.Errorf("object %d: %v", n, err)
				}
			}
		})
	}
	wg.Wait()
	if w.most != 1 {
		t.Errorf("%d big objects were parsed at once", w.most)
	}
}

// An object that is shared is as one that is parsed for its reader alone, and
// says the same: packed, encrypted, damaged and cut ones.
func TestBigObjectSharedIsAsParsed(t *testing.T) {
	fewBig(t)
	whole := bigArray(0, bigLen)
	zeros := strings.Repeat("0 ", bigLen)
	bodies := []string{
		whole,
		"<< /A " + whole + " /B (text) >>",
		"[" + zeros + ") ) (after bytes that are no value)]",
		"[" + zeros + "<< /Open [",
		"[" + zeros + "] ] (more)",
		"[" + zeros + "] endobj 11 0 obj",
		"<< /K [" + strings.Repeat("<</S/TD/A(x)>>", bigLen/5) + "] /K 1 >>",
	}
	enc := newEncDoc(stdCF, "StdCF", "StdCF", true)
	sealed := hexString(enc.seal(cipherAESV2, 10, "a secret"))
	files := map[string][]byte{
		"plain":  bigFile(false, bodies...),
		"packed": bigFile(true, bodies...),
		"encrypted": enc.layout(cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			b.Set(10, "["+zeros+sealed+"]")
			b.Set(11, "["+zeros+"<0102>]")
		}),
	}
	plain := files["plain"]
	files["by scanning"] = plain[:strings.LastIndex(string(plain), "startxref")]
	for name, data := range files {
		read := func(f *File, n int64) (_ syntax.Value, said string) {
			v := f.View()
			got := v.Object(n)
			for rec := range v.log.recs.all() {
				said += fmt.Sprint(rec.warns, rec.cuts.Warnings())
			}
			return got, said
		}
		shared, err := Open(data, small)
		if err != nil {
			t.Fatal(err)
		}
		alone, err := Open(data, small)
		if err != nil {
			t.Fatal(err)
		}
		alone.LetGo()
		w, each := watch(shared, 0), watch(alone, 0)
		for n := range int64(len(bodies)) {
			for i := range 3 {
				want, wantSaid := read(alone, 10+n)
				got, said := read(shared, 10+n)
				if !reflect.DeepEqual(got, want) || said != wantSaid {
					t.Errorf("%s, object %d, read %d times: %s, %s; want %s, %s", name, 10+n, i+1, brief(got), said, brief(want), wantSaid)
				}
			}
		}
		if alone.lastBig.Load() != nil {
			t.Errorf("%s: a big object is kept after LetGo", name)
		}
		if name == "encrypted" {
			if got := shared.Object(10); string(got.List[bigLen].Data) != "a secret" {
				t.Errorf("the string of the encrypted object is %q", got.List[bigLen].Data)
			}
			if shared.lastBig.Load() != nil {
				t.Error("an object whose strings are decrypted in place is shared")
			}
		} else if w.all < len(bodies) || w.all >= each.all {
			t.Errorf("%s: %d big objects, read 3 times each: %d parses, and %d where none is shared", name, len(bodies), w.all, each.all)
		}
	}
}

// The long leaves of a number tree are kept without their arrays, and are
// parsed once, also where every page has another big object to read between.
func TestBigObjectsBesideLongLeaves(t *testing.T) {
	fewBig(t)
	for _, packed := range []bool{false, true} {
		b := doc(func(b *pdftest.Builder) { b.ObjStm = packed }, "BT ET")
		b.Update()
		addNumberTree(b, map[int]string{
			11: leafOf("[0 9]", "0 "+longArray(100, bigLen)+" 1 "+longArray(101, 600)),
			12: leafOf("[10 19]", "10 "+longArray(110, bigLen)+" 11 "+longArray(111, 600)),
			14: bigArray(14, bigLen),
		})
		f, err := Open(b.Bytes(), small)
		if err != nil {
			t.Fatal(err)
		}
		tree, w := NumberTree{Root: syntax.Value{Kind: syntax.Ref, N: 10}}, watch(f, bigReaders)
		var wg sync.WaitGroup
		for range bigReaders {
			wg.Go(func() {
				w.together.Done()
				for i := range 6 {
					key := []int64{0, 11, 1, 10}[i%4]
					v := f.View()
					if got := tree.Find(v, key); len(got.List) == 0 || got.List[len(got.List)-1].N != 100+key {
						t.Errorf("packed %v, key %d: %s", packed, key, brief(got))
					}
					if err := isBigArray(v.Object(14), 14, bigLen); err != nil {
						t.Errorf("packed %v: %v", packed, err)
					}
					v.Apply()
				}
			})
		}
		wg.Wait()
		for _, n := range []int{11, 12} {
			if got := f.objs[n].parses.Load(); !packed && got != 1 {
				t.Errorf("leaf %d was parsed %d times, want once", n, got)
			}
		}
		if w.most != 1 {
			t.Errorf("packed %v: %d big objects were parsed at once", packed, w.most)
		}
	}
}
