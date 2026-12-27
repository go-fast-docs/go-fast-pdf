// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// place is where packed puts an object: after the header of the object
// stream stm, at byte at of its body.
type place struct{ num, stm, at int }

// packed is a file with its catalog, page tree and one page, and with
// object streams numbered 10 and on, of the bodies, that hold the
// objects of places. All but the streams is in a cross-reference stream.
func packed(bodies []string, places []place) []byte {
	flate := func(s string) string {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		w.Write([]byte(s))
		w.Close()
		return z.String()
	}
	type row struct {
		kind byte
		a    uint32
		b    uint16
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	rows := map[int]row{}
	obj := func(n int, s string) {
		rows[n] = row{1, uint32(b.Len()), 0}
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
	size := 10 + len(bodies)
	for i, body := range bodies {
		var head strings.Builder
		n := 0
		for _, p := range places {
			if p.stm == i {
				fmt.Fprintf(&head, "%d %d ", p.num, p.at)
				rows[p.num] = row{2, uint32(10 + i), uint16(n)}
				n++
			}
			size = max(size, p.num+1)
		}
		z := flate(head.String() + body)
		obj(10+i, fmt.Sprintf("<< /Type /ObjStm /N %d /First %d /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", n, head.Len(), len(z), z))
	}
	at := b.Len()
	rows[size] = row{1, uint32(at), 0}
	var raw []byte
	for n := 0; n <= size; n++ {
		r := rows[n]
		raw = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint32(append(raw, r.kind), r.a), r.b)
	}
	z := flate(string(raw))
	fmt.Fprintf(&b, "%d 0 obj\n<< /Type /XRef /Size %d /W [1 4 2] /Root 1 0 R /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", size, size+1, len(z), z, at)
	return b.Bytes()
}

// leading gives n objects, from 100 on, of one object stream, each
// begun step bytes after the one before.
func leading(n, step int) []place {
	out := make([]place, n)
	for i := range out {
		out[i] = place{num: 100 + i, at: i * step}
	}
	return out
}

// dataKept is the size of the names and strings of the objects kept.
func dataKept(f *File) int64 {
	var size func(v *syntax.Value) int64
	size = func(v *syntax.Value) int64 {
		n := int64(len(v.Data))
		for i := range v.List {
			n += size(&v.List[i])
		}
		return n
	}
	n := int64(0)
	for i := range f.objs {
		if s := f.objs[i].slot.Load(); s != nil {
			n += size(&s.v)
		}
	}
	return n
}

// What is kept of the objects read is bounded with their strings. Their
// values were weighed and not their strings: a hundred objects that lead
// into one string of a megabyte, in a file of 3 KB, each with a copy of
// it, were all kept, 100 MB of them.
func TestStringsOfObjectsKeptAreBounded(t *testing.T) {
	const n, long, cache = 40, 256 << 10, 1 << 20
	for name, s := range map[string]struct{ open, body, end string }{
		"escaped, closed": {`(\(`, strings.Repeat("a", long), `)`},
		"escaped, open":   {`(\(`, strings.Repeat("a", long), ``},
		"hexadecimal":     {`<4`, strings.Repeat("41", long), `>`},
	} {
		// The opening of each object is in the string of those before it.
		f, err := Open(packed([]string{strings.Repeat(s.open, n) + s.body + s.end}, leading(n, len(s.open))), Limits{ObjCacheBytes: cache})
		if err != nil {
			t.Fatal(err)
		}
		for range keepAfter + 1 {
			for i := range n {
				if v := f.Object(int64(100 + i)); len(v.Data) < long {
					t.Fatalf("%s: object %d has %d bytes", name, 100+i, len(v.Data))
				}
			}
		}
		if got, most := dataKept(f), int64((1+pinTimes)*cache+long+n*8); got > most {
			t.Errorf("%s: the strings of the objects kept are %d bytes; want %d at most", name, got, most)
		}
	}
}

// The values of an object are weighed however deep they are nested.
// Those more than 64 deep were not: 20,000 of them weighed as 67.
func TestDeepValuesAreWeighed(t *testing.T) {
	const deep, n = 70, 20000
	f := open(t, byTable([]string{strings.Repeat("[", deep) + strings.Repeat("0 ", n) + strings.Repeat("]", deep) + "\nendobj\n"}))
	before := f.kept.Load()
	v := f.Object(10)
	for range deep - 1 {
		v = v.List[0]
	}
	if len(v.List) != n {
		t.Fatalf("the innermost array has %d values", len(v.List))
	}
	if got := f.kept.Load() - before; got < n*int64(unsafe.Sizeof(v)) {
		t.Errorf("an object of %d values is weighed as %d bytes", n+deep, got)
	}
}

// An object kept does not keep the object stream it is in: a stream that
// is decoded again for each of its objects was held once for each, by
// the names and strings that lie in it. 40 objects of two streams of 4
// MB, in a file of 17 KB, held 249 MB.
func TestObjectKeptDoesNotKeepItsStream(t *testing.T) {
	const n, pad = 6, 1 << 20
	var bodies [2]strings.Builder
	var places []place
	for i := range 2 * n {
		b := &bodies[i%2]
		places = append(places, place{num: 100 + i, stm: i % 2, at: b.Len()})
		fmt.Fprintf(b, "<< /N%d (s%d) >> ", i, i)
	}
	data := packed([]string{bodies[0].String() + strings.Repeat(" ", pad), bodies[1].String() + strings.Repeat(" ", pad)}, places)
	f, err := Open(data, Limits{ObjStmCacheBytes: pad + pad/2})
	if err != nil {
		t.Fatal(err)
	}
	holds := 0
	for i := range 2 * n {
		v := f.Object(int64(100 + i))
		s := v.Get(fmt.Sprintf("N%d", i))
		if want := fmt.Sprintf("s%d", i); string(s.Data) != want {
			t.Fatalf("object %d holds %q, want %q", 100+i, s.Data, want)
		}
		if cap(s.Data) >= pad || cap(v.List[0].Data) >= pad {
			holds++
		}
	}
	if holds > 0 {
		t.Errorf("%d of %d objects hold the decoded stream they were read from", holds, 2*n)
	}
}

// Nor does an object whose strings and names are empty: they are places in
// the stream as well. 40 objects of as many streams of 1 MiB held 67 MiB.
func TestEmptyStringDoesNotKeepTheStream(t *testing.T) {
	const n, pad = 8, 1 << 20
	for _, body := range []string{"<< /E () >>", "[ () ]", "()", "<< /E <> >>", "<< /E / >>", "[ 1 [ () ] ]", "[ (a) () ]"} {
		var bodies []string
		var places []place
		for i := range n {
			bodies = append(bodies, body+strings.Repeat(" ", pad))
			places = append(places, place{num: 100 + i, stm: i})
		}
		data := packed(bodies, places)
		live := func() int64 {
			runtime.GC()
			runtime.GC() // what a sync.Pool holds goes with the second
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return int64(m.HeapAlloc)
		}
		before := live()
		f, err := Open(data, Limits{ObjStmCacheBytes: pad + pad/2})
		if err != nil {
			t.Fatal(err)
		}
		for i := range n {
			if f.Object(int64(100 + i)).IsNull() {
				t.Fatalf("%s: object %d is null", body, 100+i)
			}
		}
		// One stream is kept for itself.
		if held := live() - before; held > 4*pad {
			t.Errorf("%s: %d objects of %d streams of %d bytes hold %d bytes", body, n, n, pad, held)
		}
		runtime.KeepAlive(f)
		runtime.KeepAlive(data)
	}
}

// Objects that only a scan of the file finds are kept within the same
// bound as the others. They were all kept, for as long as the file was
// open, and not weighed.
func TestRecoveredObjectsKeptAreBounded(t *testing.T) {
	const n, vals, cache = 60, 4000, 256 << 10
	var b bytes.Buffer
	b.Write(byTable([]string{"(the last that the table names)\nendobj\n"}))
	for i := range n {
		// Past the end of the file that the table is of, as an update
		// whose cross-reference data was lost.
		fmt.Fprintf(&b, "%d 0 obj\n[%s]\nendobj\n", 1000+i, strings.Repeat("0 ", vals))
	}
	f, err := Open(b.Bytes(), Limits{ObjCacheBytes: cache})
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt, _ := f.Rebuilt(); rebuilt {
		t.Fatal("the file is read by scanning")
	}
	f.Object(999) // makes the index, which is held
	live := func() int64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := live()
	for range keepAfter + 1 {
		for i := range n {
			if v := f.Object(int64(1000 + i)); len(v.List) != vals {
				t.Fatalf("object %d has %d values", 1000+i, len(v.List))
			}
		}
	}
	if got, most := live()-before, int64((1+pinTimes)*cache+vals*64); got > most {
		t.Errorf("%d objects of %d bytes hold %d bytes; want %d at most", n, vals*64, got, most)
	}
	runtime.KeepAlive(f)
}

// A reader that is given up gives up between the objects it reads: it is
// asked for each, kept or not, and reads nothing after. A view made from
// it gives up with it.
func TestReadingObjectsIsStopped(t *testing.T) {
	const n = 100
	f := open(t, ledInto(n, "(a)", 4<<10))
	f.Object(3) // kept
	v, calls := f.View(), 0
	v.StopBy(stopFunc(func() error {
		if calls++; calls > 5 {
			return errors.New("given up")
		}
		return nil
	}))
	for range n {
		v.Object(3)
	}
	if !v.GaveUp() || calls != 6 || !v.Object(3).IsNull() {
		t.Errorf("given up: %v, asked %d times", v.GaveUp(), calls)
	}
	calls = 5
	v = f.View()
	v.StopBy(stopFunc(func() error { calls++; return errors.New("given up") }))
	v.Record(func(in *File) { in.Object(3) })
	if !v.GaveUp() {
		t.Error("a view goes on after a part of its reading was given up")
	}
	if f.Object(3).IsNull() {
		t.Error("the object is lost for the next reader")
	}
}

// What is read once for all is read again after a reading that was given
// up, and not after one that panicked, as with a sync.Once.
func TestOnce(t *testing.T) {
	var o Once
	calls := 0
	for _, whole := range []bool{false, false, true, true} {
		o.Do(func() bool { calls++; return whole })
	}
	if calls != 3 {
		t.Errorf("read %d times; want 3", calls)
	}
	var p Once
	func() {
		defer func() { recover() }()
		p.Do(func() bool { panic("in the reading") })
	}()
	p.Do(func() bool { t.Error("read again after a panic"); return true })
}

// What stands where the header of an object should be is read no further
// than longHeader: a number, a word, a string, a comment or white space
// of any length that a thousand entries of the table lead into was read by
// each of them to its end. An object after more than that is found by
// scanning.
func TestHeaderIsReadNoFurtherThanNeeded(t *testing.T) {
	for _, fill := range []string{"a", "1", "(", "<41", "/", "[ ] ", "[1 ", "(a)", "0.5", "-", "1 ", "1 1 1 ", "12 0 ob", "%\n1", "%%%%", " ", "\x00", "% a\n"} {
		data := []byte(strings.Repeat(fill, 1<<20/len(fill)) + "\n12 0 obj 5")
		f := &File{core: &core{data: data, limits: DefaultLimits()}}
		if _, _, pos, ok := f.parseHeader(data, 10); ok || pos > 10+longHeader {
			t.Errorf("fill %q: read as far as %d: %v", fill, pos, ok)
		}
	}
	lead := strings.Repeat(" ", longHeader+10)
	f := open(t, byTableLed([]string{"(a)\nendobj\n", "(after white space)\nendobj\n"}, lead))
	if got := string(f.Object(11).Data); got != "after white space" {
		t.Errorf("the object after %d spaces is %q", len(lead), got)
	}
	if ws := warned(f, "some objects could not be read where the cross-reference data says"); len(ws) != 1 {
		t.Errorf("said %v of an object that is found by scanning", f.Warnings())
	}
}

// The header of an object is read as the parser reads its parts, and not
// where it is cut at the end of what is read for it.
func TestHeaderForms(t *testing.T) {
	for at, want := range map[string]bool{
		"12 0 obj 5":                    true,
		"  \n% c\n12 %d\n 3\r\nobj<<>>": true,
		"+12 -0 obj[":                   true,
		"12 70000 obj 1":                true,
		"12 0 obj":                      true,
		"12 0 objx":                     false,
		"12 0 R obj":                    false,
		"12 0.0 obj":                    false,
		"12. 0 obj":                     false,
		"(12) 0 obj":                    false,
		"12 0":                          false,
		"12":                            false,
		"":                              false,
		" ":                             false,
		"12 0 % obj":                    false,
		strings.Repeat(" ", longHeader-9) + "12 0 obj 5": true,
		strings.Repeat(" ", longHeader-8) + "12 0 objx":  false,
		strings.Repeat(" ", longHeader-8) + "12 0 obj":   true,
	} {
		data := "x" + at
		f := &File{core: &core{data: []byte(data), limits: DefaultLimits()}}
		_, num, _, _, err := f.parseTo(1, -1, len(data), false)
		if got := err == nil; got != want || got && num != 12 {
			t.Errorf("%q: object %d, %v; want one: %v", at, num, err, want)
		}
	}
}

// A reader is given up too where an object stream is decoded again for each object:
// 40 objects of two streams of 40 MB, in a file of 166 KB, took 0.7
// seconds, whatever the deadline.
func TestDecodingObjectStreamsAgainIsStopped(t *testing.T) {
	const n, pad = 40, 2 << 20
	var bodies [2]strings.Builder
	var places []place
	for i := range n {
		b := &bodies[i%2]
		places = append(places, place{num: 100 + i, stm: i % 2, at: b.Len()})
		fmt.Fprintf(b, "(s%d) ", i)
	}
	f, err := Open(packed([]string{bodies[0].String() + strings.Repeat(" ", pad), bodies[1].String() + strings.Repeat(" ", pad)}, places), Limits{ObjStmCacheBytes: pad + pad/2})
	if err != nil {
		t.Fatal(err)
	}
	v, calls := f.View(), 0
	v.StopBy(stopFunc(func() error {
		if calls++; calls > 3 {
			return errors.New("given up")
		}
		return nil
	}))
	read := 0
	for i := range n {
		if !v.Object(int64(100 + i)).IsNull() {
			read++
		}
	}
	if !v.GaveUp() || read > 5 {
		t.Errorf("given up: %v, with %d objects of %d read", v.GaveUp(), read, n)
	}
}

// ledInto is a file whose table puts n objects, from 10 on, at evenly
// spaced places in long bytes of fill.
func ledInto(n int, fill string, long int) []byte {
	var b bytes.Buffer
	offs := map[int]int{}
	b.WriteString("%PDF-1.7\n")
	obj := func(k int, s string) { offs[k] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", k, s) }
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
	step := long / n / len(fill) * len(fill)
	for i := range n {
		offs[10+i] = b.Len() + i*step
	}
	b.WriteString(strings.Repeat(fill, long/len(fill)))
	b.WriteString("\n")
	table := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", 10+n)
	for k := range 10 + n {
		if o, ok := offs[k]; ok {
			fmt.Fprintf(&b, "%010d 00000 n \n", o)
		} else {
			b.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", 10+n, table)
	return b.Bytes()
}

// An object stream whose reading was given up, at its count of objects, which is an
// object of its own, is read again and whole by the next reader.
func TestObjectStreamGivenUpIsReadAgain(t *testing.T) {
	const body = "20 0 (held)"
	for after := range 6 {
		f := open(t, noXRef(fmt.Sprintf("9 0 obj\n1\nendobj\n10 0 obj\n<< /Type /ObjStm /N 9 0 R /First 5 /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(body), body)))
		f.stms.stms, f.stms.recs = nil, nil // as if it was not read before
		for i := range f.objs {
			f.objs[i].slot.Store(nil)
		}
		v, calls := f.View(), 0
		v.StopBy(stopFunc(func() error {
			if calls++; calls > after {
				return errors.New("given up")
			}
			return nil
		}))
		if got := v.Object(20); !v.GaveUp() && string(got.Data) != "held" {
			t.Errorf("given up after %d: the object is %v, and the reading was not given up", after, got)
		}
		if after == 0 && !v.GaveUp() || after == 5 && v.GaveUp() {
			t.Errorf("given up after %d: %v", after, v.GaveUp())
		}
		if got := f.Object(20); string(got.Data) != "held" {
			t.Errorf("given up after %d: the next reader has %v", after, got)
		}
	}
}
