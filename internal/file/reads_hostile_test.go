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
	if got := f.kept.Load() - before; got < n*64 {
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
	// The first time each is decoded it is charged to the limit on
	// decoded bytes.
	if holds > 2 {
		t.Errorf("%d of %d objects hold the decoded stream they were read from; want the first of each of the 2", holds, 2*n)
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
	f.Release() // what is left is kept by the file
	if got, most := live()-before, int64((1+pinTimes)*cache+vals*64); got > most {
		t.Errorf("%d objects of %d bytes hold %d bytes; want %d at most", n, vals*64, got, most)
	}
	runtime.KeepAlive(f)
}

// A reader that is given up gives up between the objects it reads, when
// those take long. A thousand entries of the table that lead into one
// run of white space were all read, and the reader was never asked.
func TestReadingObjectsIsStopped(t *testing.T) {
	const n, long = 1000, 400 << 10
	f := open(t, ledInto(n, " ", long))
	gaveUp := errors.New("given up")
	v, calls := f.View(), 0
	v.StopBy(stopFunc(func() error { calls++; return gaveUp }))
	for i := range n {
		v.Object(int64(10 + i))
	}
	if !v.GaveUp() || calls == 0 {
		t.Errorf("given up: %v, asked %d times", v.GaveUp(), calls)
	}
}

// So is one for which an object stream is decoded again for each object:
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
