package file

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// byTable is a one-page file with a cross-reference table that names
// every object: those of the page, numbered 1 to 5, and bodies, each
// written after its header as it is, numbered from 10.
func byTable(bodies []string) []byte { return byTableLed(bodies, "") }

// byTableLed is byTable with lead written before the header of each of
// the bodies, where the table says the object is.
func byTableLed(bodies []string, lead string) []byte {
	var b bytes.Buffer
	offs := map[int]int{}
	obj := func(n int, s string) {
		offs[n] = b.Len()
		if n >= 10 {
			b.WriteString(lead)
		}
		fmt.Fprintf(&b, "%d 0 obj\n%s", n, s)
	}
	b.WriteString("%PDF-1.7\n")
	const content = "BT /F1 12 Tf 72 720 Td (A file read by its table) Tj ET"
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	obj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content))
	obj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")
	for i, body := range bodies {
		obj(10+i, body)
	}
	table := b.Len()
	size := 10 + len(bodies)
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
	for n := 1; n < size; n++ {
		if off, ok := offs[n]; ok {
			fmt.Fprintf(&b, "%010d 00000 n \n", off)
		} else {
			b.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", size, table)
	return b.Bytes()
}

// Objects that a sound cross-reference table leads to, and that each
// open a string and never close it, were each read to the end of the
// file: 8,000 of them in 534 KB took 1.3 s, their number times the
// size of the file. An object ends where the next one begins, in a
// file read by its table as in one read by scanning: what reading all
// of them costs is a few times the size of the file, the scan that
// finds where the objects begin included.
func TestUnclosedObjectsByTableCostTheSizeOfTheFile(t *testing.T) {
	for _, n := range []int{2000, 8000, 32000} {
		bodies := make([]string, n)
		for i := range bodies {
			bodies[i] = fmt.Sprintf("(object %d is a string that is never closed\n", 10+i)
		}
		data := byTable(bodies)
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if rebuilt, _ := f.Rebuilt(); rebuilt || content(t, f, 0) != "BT /F1 12 Tf 72 720 Td (A file read by its table) Tj ET" {
			t.Fatalf("%d objects: rebuilt %v; the test is of a file read by its table", n, rebuilt)
		}
		for i := range bodies {
			want := bodies[i][1:]
			if i == n-1 {
				// The last runs into the table, where no header follows.
				want = want + string(data[bytes.Index(data, []byte("xref\n")):])
			}
			if got := string(f.Object(int64(10 + i)).Data); got != want {
				t.Fatalf("%d objects: object %d is %.60q (%d bytes), want %.60q (%d bytes)", n, 10+i, got, len(got), want, len(want))
			}
		}
		// The two passes for the headers; then each object as far as
		// the next header, once to look at it in file order and once to
		// read it; and twice the size of the file for the first of
		// them, which are looked at further (pastTimes).
		const most = 2 + 2 + pastTimes
		if work := f.rec.scan.work(); work > int64(most*len(data))+longObject {
			t.Errorf("%d objects: a file of %d bytes, and %d bytes parsed and searched; want at most %d times its size", n, len(data), work, most)
		}
		short, lost := warned(f, saidShort), warned(f, saidLost)
		if len(short) != 1 || len(lost) != 1 {
			t.Errorf("%d objects: said %v and %v; want both said once", n, short, lost)
		}
	}
}

// What an object is does not depend on which objects were read before
// it. A file read by its table is scanned for the headers of its
// objects when an object is first found not closed, or holding what
// reads as a header; the objects read before that were read as they
// stand, and those after it by where the next header begins. The two
// ways give the same.
func TestObjectsByTableEndAtTheNext(t *testing.T) {
	long := strings.Repeat("0123456789abcde\n", longObject/16+10)
	bodies := []string{
		"<< /Sound true >>\nendobj\n",
		"(a string that holds 5 0 obj in it)\nendobj\n",
		"<< /Title (as written in 9 0 obj of the old file) /Author (Someone) >>\nendobj\n",
		"(never closed\n",
		"<< /After (the unclosed string) >>\nendobj\n",
		"[ 1 2 3\n",
		"(" + long + ")\nendobj\n",
		"<< /A (closed, and then what is no end of an object 7 0 obj text) >> junk\nendobj\n",
		"12",
		"<< /Last true >>\nendobj\n",
	}
	data := byTable(bodies)
	type result struct {
		values   []string
		warnings string
	}
	read := func(order []int) result {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		r := result{values: make([]string, len(bodies))}
		for _, i := range order {
			r.values[i] = fmt.Sprint(f.Object(int64(10 + i)))
		}
		for i := range bodies {
			// Again, whatever is kept.
			if got := fmt.Sprint(f.Object(int64(10 + i))); got != r.values[i] {
				t.Errorf("order %v: object %d read again is not what it was", order, 10+i)
			}
		}
		r.warnings = fmt.Sprint(f.Warnings())
		return r
	}
	inOrder := make([]int, len(bodies))
	for i := range inOrder {
		inOrder[i] = i
	}
	first := read(inOrder)
	rng := rand.New(rand.NewSource(3))
	for round := range 40 {
		order := rng.Perm(len(bodies))
		if got := read(order); fmt.Sprint(got.values) != fmt.Sprint(first.values) || got.warnings != first.warnings {
			for i := range bodies {
				if got.values[i] != first.values[i] {
					t.Errorf("round %d, order %v: object %d is %.80s, and %.80s read in file order", round, order, 10+i, got.values[i], first.values[i])
				}
			}
			if got.warnings != first.warnings {
				t.Errorf("round %d, order %v: said\n%s\nand in file order\n%s", round, order, got.warnings, first.warnings)
			}
		}
	}

	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	text := func(i int, key string) string {
		v := f.Object(int64(10 + i))
		if key != "" {
			v = v.Get(key)
		}
		return string(v.Data)
	}
	// Sound objects, and objects that hold what reads as a header and
	// end as an object does, are what they were.
	if got := text(1, ""); got != "a string that holds 5 0 obj in it" {
		t.Errorf("object 11 is %q", got)
	}
	if got := text(2, "Title") + "|" + text(2, "Author"); got != "as written in 9 0 obj of the old file|Someone" {
		t.Errorf("object 12 is %q", got)
	}
	if got := text(6, ""); got != long {
		t.Errorf("object 16, longer than is read at first, has %d bytes; want %d", len(got), len(long))
	}
	if !f.Object(10).Has("Sound") || !f.Object(19).Has("Last") {
		t.Errorf("objects 10 and 19 are %v and %v", f.Object(10), f.Object(19))
	}
	// Objects that are not closed end where the next begins: they were
	// read on through the objects after them.
	if got := text(3, ""); got != "never closed\n" {
		t.Errorf("object 13 is %q", got)
	}
	if got := text(4, "After"); got != "the unclosed string" {
		t.Errorf("object 14 /After is %q", got)
	}
	if v := f.Object(15); v.Kind != syntax.Array || len(v.List) != 3 {
		t.Errorf("object 15 is %v", v)
	}
	// One that closes, and does not end there as an object does, is
	// read as far as what reads as a header in it.
	if got := text(7, "A"); got != "closed, and then what is no end of an object " {
		t.Errorf("object 17 /A is %q", got)
	}
	// A number that is the first of a header is no number of the
	// object before.
	if v := f.Object(18); !v.IsNull() {
		t.Errorf("object 18 is %v", v)
	}
	if ws := warned(f, saidShort); len(ws) != 1 || !strings.HasSuffix(ws[0].Message, "(3 objects)") {
		t.Errorf("said %v; want 3 objects not closed where the next begins", ws)
	}
}

// The cross-reference data can lead to a comment or to white space
// before the header of an object, as some writers make it: the object
// is the one the parser reads there, and ends where the header after
// its own begins, whatever the comment says.
func TestObjectsByTableAfterAComment(t *testing.T) {
	bodies := []string{
		"<< /Sound true >>\nendobj\n",
		"(never closed\n",
		"<< /Title (as written in 9 0 obj of the old file) >>\nendobj\n",
		"[ 1 2 3\n",
		"<< /Last true >>\nendobj\n",
	}
	for _, lead := range []string{"% a writer's note\n", "  \n", "% 77 0 obj in a comment\n"} {
		f, err := Open(byTableLed(bodies, lead), Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if rebuilt, _ := f.Rebuilt(); rebuilt {
			t.Fatalf("lead %q: the file is read by scanning", lead)
		}
		got := fmt.Sprintf("%v|%q|%q|%d|%v", f.Object(10).Has("Sound"), f.Object(11).Data, f.Object(12).Get("Title").Data, len(f.Object(13).List), f.Object(14).Has("Last"))
		// What reads as a header ends the object before, in a comment
		// too: the scan does not know comments.
		rest, _, _ := strings.Cut(lead, "77 0 obj")
		if want := `true|"never closed\n` + strings.ReplaceAll(rest, "\n", `\n`) + `"|"as written in 9 0 obj of the old file"|3|true`; got != want {
			t.Errorf("lead %q: the objects are %s, want %s", lead, got, want)
		}
		if ws := warned(f, "the cross-reference data is wrong about some objects"); len(ws) != 0 {
			t.Errorf("lead %q: said %v of objects that are where the table says", lead, ws)
		}
		if ws := warned(f, saidShort); len(ws) != 1 || !strings.HasSuffix(ws[0].Message, "(2 objects)") {
			t.Errorf("lead %q: said %v; want 2 objects not closed where the next begins", lead, f.Warnings())
		}
	}
}

// The scan for where the objects of a file read by its table begin is
// given up when the reader's function says so: the object is not kept,
// nor the scan, and it is not looked for as one that the table is wrong
// about. The next reader makes the scan and has the object.
func TestHeadsOfAFileByTableGivenUp(t *testing.T) {
	bodies := make([]string, 3000)
	for i := range bodies {
		bodies[i] = fmt.Sprintf("(object %d is a string that is never closed\n", 10+i)
	}
	data := byTable(bodies)
	gone := fmt.Errorf("given up")
	for _, after := range []int{0, 1, 3} {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		v, calls := f.View(), 0
		v.StopBy(stopFunc(func() error {
			if calls++; calls > after {
				return gone
			}
			return nil
		}))
		if got := v.Object(500); !got.IsNull() || !v.GaveUp() {
			t.Errorf("given up at call %d: the reader has %.40v, gave up: %v", after+1, got, v.GaveUp())
		}
		if f.objs[500].Load() != nil || f.rec.built.Load() {
			t.Errorf("given up at call %d: the object is kept: %v; the file was scanned for an object the table is wrong about: %v",
				after+1, f.objs[500].Load() != nil, f.rec.built.Load())
		}
		if ws := warned(f, "the cross-reference data is wrong"); len(ws) != 0 {
			t.Errorf("given up at call %d: said %v", after+1, ws)
		}
		next := f.View()
		if got := string(next.Object(500).Data); next.GaveUp() || got != bodies[490][1:] {
			t.Errorf("given up at call %d: the next reader has %q, gave up: %v", after+1, got, next.GaveUp())
		}
	}
}
