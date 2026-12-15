package file

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

const saidReads = "the bound on what reading the objects of the file takes was reached"

// What stands where the header of an object should be is read no further
// than it takes to tell that it is none: a number, a word or a string of
// any length that a thousand entries of the table lead into was read by
// each of them to its end. White space and comments can be of any
// length, and are charged to the reader.
func TestHeaderIsReadNoFurtherThanNeeded(t *testing.T) {
	const n, long = 1000, 400 << 10
	for _, fill := range []string{"a", "1", "(", "<41", "/", "[ ] ", "[1 ", "(a)", "0.5", "-", "1 ", "1 1 1 ", "12 0 ob", "%\n1", "%%%%", " ", "\x00", "% a\n"} {
		f := open(t, ledInto(n, fill, long))
		v := f.View()
		for i := range n {
			if got := v.Object(int64(10 + i)); !got.IsNull() {
				t.Fatalf("fill %q: object %d is %v", fill, 10+i, got)
			}
		}
		each := v.reads.spent / n
		switch fill {
		case " ", "\x00", "% a\n", "%%%%":
			if !v.Spent() && each < long/4 {
				t.Errorf("fill %q: an entry that leads into white space or a comment is charged %d bytes", fill, each)
			}
		default:
			if most := int64(noteCost + valueSize + 3*longNumber); each > most {
				t.Errorf("fill %q: an entry is charged %d bytes; want %d at most", fill, each, most)
			}
		}
	}
}

// The header of an object is read as the parser reads its parts.
func TestHeaderForms(t *testing.T) {
	for at, want := range map[string]string{
		"12 0 obj 5":                           "12 0 true",
		"  \n% c\n12 %d\n 3\r\nobj<<>>":        "12 3 true",
		"+12 -0 obj[":                          "12 0 true",
		"12 70000 obj 1":                       "12 65535 true",
		"0000000012 00000 obj 1":               "12 0 true",
		"12 0 obj":                             "12 0 true",
		"12 0 objx":                            "false",
		"12 0 R obj":                           "false",
		"12 0.0 obj":                           "false",
		"12. 0 obj":                            "false",
		"(12) 0 obj":                           "false",
		"12 0":                                 "false",
		"12":                                   "false",
		"":                                     "false",
		" ":                                    "false",
		"12 0 % obj":                           "false",
		strings.Repeat("1", 65) + " 0 obj":     "false",
		strings.Repeat("0", 60) + "12 0 obj 1": "12 0 true",
	} {
		data := "x" + at
		f := &File{core: &core{data: []byte(data), limits: DefaultLimits()}, reads: &reads{}}
		h, err := f.header(1, -1, len(data))
		got := fmt.Sprint(h.num, h.gen, true)
		if err != nil {
			got = "false"
		}
		if got != want {
			t.Errorf("%q: %s (%v), want %s", at, got, err, want)
		}
	}
}

// heavyObjects is a file read by its table with n objects, from 10 on, of
// vals values each.
func heavyObjects(t *testing.T, n, vals int, limits Limits) *File {
	t.Helper()
	bodies := make([]string, n)
	for i := range bodies {
		bodies[i] = "[" + strings.Repeat("0 ", vals) + "]\nendobj\n"
	}
	f, err := Open(byTable(bodies), limits)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A page holds the objects it reads, and no more than the bound on what
// reading them takes. Past it nothing is read, and that is said.
func TestPageReadsWithinItsBound(t *testing.T) {
	const n, vals = 40, 20000
	f := heavyObjects(t, n, vals, Limits{ObjCacheBytes: 64 << 10})
	size := int64(len(f.data))
	f.limits.PageReadBytes = 8*vals*(valueSize+2) - pageTimes*size // eight objects of the 40
	v := f.View()
	read := 0
	for i := range n {
		if len(v.Object(int64(10+i)).List) == vals {
			read++
		}
	}
	if read != 7 || !v.Spent() {
		t.Errorf("%d objects of %d were read, spent: %v; want the 7 that fit with their headers", read, n, v.Spent())
	}
	held := int64(0)
	for _, s := range v.reads.slots {
		held += s.cost
	}
	if held > v.reads.limit {
		t.Errorf("the page holds %d bytes; want %d at most", held, v.reads.limit)
	}
	v.Release()
	for num, s := range v.reads.slots {
		if s != nil {
			t.Errorf("object %d is held by a page that was read", num)
		}
	}
	if ws := warned(f, saidReads); len(ws) != 0 {
		t.Errorf("said of the file before the page is put in the document: %v", ws)
	}
	v.Apply()
	if ws := warned(f, saidReads); len(ws) != 1 {
		t.Errorf("said %v; want the bound, once", f.Warnings())
	}
	if f.Spent() {
		t.Error("the file itself has spent its bound")
	}
}

// The bound on a page grows with the size of the file, and not past the
// limit on decoded bytes.
func TestBoundOfAPage(t *testing.T) {
	for _, c := range []struct{ page, decoded, want int64 }{
		{1000, 0, 1000 + pageTimes*50}, {1000, 1 << 30, 1000 + pageTimes*50}, {1000, 5000, 5000}, {1000, 10, 1000},
	} {
		f := &File{core: &core{data: make([]byte, 50), limits: Limits{PageReadBytes: c.page, MaxDecodedBytes: c.decoded}}}
		if got := f.pageMost(); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

// What reading an object costs is the same whoever reads it, and
// whether or not it was kept.
func TestCostDoesNotDependOnWhatIsKept(t *testing.T) {
	bodies := []string{"(never closed\n", "<< /T (as 9 0 obj was) /K [1 2 3] >>\nendobj\n", "[" + strings.Repeat("0 ", 5000) + "]\nendobj\n", "", "endobj\n"}
	for _, lead := range []string{"", "  % a comment\n"} {
		data := byTableLed(bodies, lead)
		costs := func(order []int64, limits Limits) string {
			f, err := Open(data, limits)
			if err != nil {
				t.Fatal(err)
			}
			got := map[int64]int64{}
			for _, num := range order {
				v := f.View()
				v.Object(num)
				if was, ok := got[num]; ok && was != v.reads.spent {
					t.Errorf("object %d costs %d, and %d read again", num, was, v.reads.spent)
				}
				got[num] = v.reads.spent
			}
			return fmt.Sprint(got)
		}
		up := costs([]int64{10, 11, 12, 13, 14, 99, 10, 11, 12, 13, 14, 99}, Limits{})
		if down := costs([]int64{99, 14, 13, 12, 11, 10, 14, 10}, Limits{ObjCacheBytes: 1}); up != down {
			t.Errorf("lead %q: the objects cost %s, and %s in another order with nothing kept", lead, up, down)
		}
	}
}

// Each page is charged for the heavy objects it reads until two pages
// have used one: it is then held for the reading, parsed for no page,
// and no page is charged for it. Past what is held, every page is.
func TestSharedObjectsAreChargedUntilTheyAreHeld(t *testing.T) {
	const vals = 20000
	f := heavyObjects(t, 2, vals, Limits{ObjCacheBytes: 400 << 10})
	var own Reading
	r := own.Of(f)
	page := func(nums ...int64) int64 {
		v := r.View()
		for _, num := range nums {
			if len(v.Object(num).List) != vals {
				t.Fatalf("object %d is not read", num)
			}
			v.Object(num) // held by the page: not read again
		}
		v.Release()
		before := r.reads.spent
		if !r.Fits(v) {
			t.Fatal("the page does not fit")
		}
		r.Take(v)
		return r.reads.spent - before
	}
	one := page(10)
	if one < vals*valueSize {
		t.Fatalf("an object of %d values costs %d", vals, one)
	}
	if got := page(10); got != one {
		t.Errorf("the second page is charged %d; want %d", got, one)
	}
	parses := func() uint32 { return f.objs[10].parses.Load() }
	page(10) // hands it over
	was := parses()
	for range 10 {
		if got := page(10); got != 0 {
			t.Errorf("a page is charged %d for an object that is held", got)
		}
	}
	if got := parses(); got != was {
		t.Errorf("an object that is held was parsed %d times more", got-was)
	}
	// There is no room for the other beside it.
	for range 4 {
		if got := page(10, 11); got < one || got > one+16 {
			t.Errorf("a page is charged %d for the object that is not held; want %d", got, one)
		}
	}
	// Another reading begins anew.
	var next Reading
	if got := next.Of(f).reads.spent; got != 0 {
		t.Errorf("a new reading has spent %d", got)
	}
}

// What is read once for the file is charged to a reading once, whichever
// page uses it first, and to each page for its own bound. A font can be
// let go and read again: past the number of fonts that are kept, every
// page that uses one is charged for it.
func TestRecordsAreChargedOnce(t *testing.T) {
	const vals = 20000
	f := heavyObjects(t, 1, vals, Limits{})
	rec := f.Record(func(v *File) { v.Object(10) })
	if rec == nil || rec.cost < vals*valueSize {
		t.Fatalf("the record is %+v", rec)
	}
	if light := f.Record(func(v *File) { v.Object(3) }); light != nil {
		t.Errorf("a record of %+v is made for an object of a few values", light)
	}
	var own Reading
	r := own.Of(f)
	use := func(recs ...*Record) int64 {
		v := r.View()
		for _, rec := range recs {
			v.Use(rec)
			v.Use(rec)
		}
		if want := int64(len(recs)) * rec.cost; v.reads.spent != want {
			t.Errorf("a page has spent %d; want %d", v.reads.spent, want)
		}
		before := r.reads.spent
		r.Take(v)
		return r.reads.spent - before
	}
	if a, b := use(rec), use(rec); a != rec.cost || b != 0 {
		t.Errorf("the pages are charged %d and %d; want %d and nothing", a, b, rec.cost)
	}
	fontOf := func(num int64) *Record { return &Record{cost: rec.cost, font: num} }
	if a, b := use(fontOf(1)), use(fontOf(1)); a != rec.cost || b != 0 {
		t.Errorf("the pages are charged %d and %d for a font; want %d and nothing", a, b, rec.cost)
	}
	for num := int64(2); num <= MaxFonts; num++ {
		use(fontOf(num))
	}
	if got := use(fontOf(1)); got != 0 {
		t.Errorf("with %d fonts, a page is charged %d for one used before", MaxFonts, got)
	}
	use(fontOf(MaxFonts + 1))
	if got := use(fontOf(1)); got != rec.cost {
		t.Errorf("with %d fonts, a page is charged %d for one used before; want %d", MaxFonts+1, got, rec.cost)
	}
}

// The objects of an object stream that begin at its start and are never
// closed are each read to its end: that is charged, and ends at the
// bound.
func TestUnclosedObjectsOfAStreamAreBounded(t *testing.T) {
	const n, long = 400, 64 << 10
	f, err := Open(packed([]string{strings.Repeat("[ ", n) + strings.Repeat(" ", long)}, leading(n, 2)), Limits{PageReadBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	v := f.View()
	most, read := v.reads.limit, 0
	for i := range n {
		if !v.Object(int64(100+i)).IsNull() || v.Spent() {
			read++
		}
		if v.Spent() {
			break
		}
	}
	if most >= n*long || !v.Spent() || v.reads.spent > most+2*long {
		t.Errorf("%d objects of %d, each read as far as %d bytes: spent %d of %d", read, n, long, v.reads.spent, most)
	}
}

// A document embedded in another takes what it reads from what that has
// left, as it is opened and as it is read.
func TestEmbeddedReadsAreTakenFromTheOuter(t *testing.T) {
	const vals = 20000
	var left atomic.Int64
	left.Store(3 * vals * valueSize)
	f := heavyObjects(t, 4, vals, Limits{ReadsLeft: &left})
	opened := 3*vals*valueSize - left.Load()
	if opened <= 0 || opened != f.reads.spent {
		t.Errorf("the opening spent %d, and took %d", f.reads.spent, opened)
	}
	var own Reading
	r := own.Of(f)
	fits := 0
	for i := range 4 {
		v := r.View()
		v.Object(int64(10 + i))
		if !r.Fits(v) {
			break
		}
		r.Take(v)
		fits++
	}
	if fits != 2 || r.ReadsLeft() != left.Load() || left.Load() < 0 {
		t.Errorf("%d pages fit, with %d left (%d); want 2", fits, r.ReadsLeft(), left.Load())
	}
	r.SpendReads(left.Load() + 1)
	if !r.Spent() || r.ReadsLeft() != 0 || !r.Object(1).IsNull() {
		t.Error("past the bound of the outer document, objects are read")
	}
}
