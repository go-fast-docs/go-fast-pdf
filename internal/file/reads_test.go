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
		strings.Repeat("0", 62) + "12 0 obj 1": "12 0 true",
		strings.Repeat("0", 63) + "12 0 obj 1": "false",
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

// A page reads no more than the bound on what that takes. Past it nothing
// is read, and the caller, who knows the page, says so; and the pages
// after it are read as if it were not there.
func TestPageReadsWithinItsBound(t *testing.T) {
	const n, vals = 40, 20000
	f := heavyObjects(t, n, vals, Limits{ObjCacheBytes: 64 << 10})
	f.limits.PageReadBytes = 8*vals*(valueSize+2) - pageTimes*int64(len(f.data)) // eight objects of the 40
	for range 2 {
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
		v.Release()
		if v.reads.objs.weight != 0 || v.reads.objs.any.Load() {
			t.Error("a page that was read holds objects")
		}
		f.Take(v)
		v.Apply()
	}
	if ws := warned(f, saidReads); len(ws) != 0 {
		t.Errorf("said of the file: %v", ws)
	}
	if f.Spent() {
		t.Error("the file itself has spent its bound")
	}
}

// The bound on a page grows with the size of the file, as far as
// maxPageReads.
func TestBoundOfAPage(t *testing.T) {
	for _, c := range []struct{ page, size, want int64 }{
		{1000, 50, 1000 + pageTimes*50}, {1000, 5 << 20, maxPageReads}, {2 << 30, 5 << 20, 2 << 30},
	} {
		f := &File{core: &core{data: make([]byte, c.size), limits: Limits{PageReadBytes: c.page}}}
		if got := f.pageMost(); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

// A holding has what was used last, as far back as gen and no further
// than twice that, whatever the order.
func TestHolding(t *testing.T) {
	const gen = 10 * (100 + valueSize)
	var h holding[int]
	use := func(key int64) bool {
		if _, ok := h.get(key, gen); ok {
			return true
		}
		v := int(key)
		h.put(held[int]{key, 100, &v}, gen)
		return false
	}
	for round := range 5 {
		for key := range int64(9) {
			if got := use(key); got != (round > 0) {
				t.Errorf("round %d: %d is held: %v", round, key, got)
			}
		}
	}
	// Thirty in turn are more than are held.
	for range 5 {
		for key := range int64(30) {
			if use(100 + key) {
				t.Fatalf("%d is held", key)
			}
			if n := h.n + len(h.young) + len(h.old); n > 22 {
				t.Fatalf("%d are held", n)
			}
		}
	}
	// One that is used between others stays, also when it weighs more
	// than all that is held.
	h.put(held[int]{1, 5 * gen, new(int)}, gen)
	for key := range int64(100) {
		use(1000 + key)
		if !use(1) {
			t.Fatalf("what is used each time is not held after %d others", key)
		}
	}
	if h.peek(1) == nil || h.peek(2) != nil {
		t.Error("peek does not say what is held")
	}
	h.put(held[int]{key: 3}, gen)
	if v := new(int); h.peek(3) != nil {
		t.Error("what is charged and not there is said to be there")
	} else if h.fill(3, v); h.peek(3) != v {
		t.Error("it is not put there")
	}
	h.clear()
	if h.any.Load() || h.peek(1) != nil || h.weight != 0 {
		t.Error("what was let go is held")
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

// A reader is charged once for an object that it looks up again and
// again, of any size, and not again for one it holds, whether or not the
// file kept it. The parent of a thousand elements is looked up for each.
func TestObjectsLookedUpAgainAreChargedOnce(t *testing.T) {
	const n, times = 60, 3000
	var bodies []string
	for i := range n {
		bodies = append(bodies, "["+strings.Repeat("0 ", 50+100*(i%7))+"]\nendobj\n")
	}
	for _, limits := range []Limits{{}, {ObjCacheBytes: 400 << 10}} {
		f, err := Open(byTable(bodies), limits)
		if err != nil {
			t.Fatal(err)
		}
		var once int64
		for i := range n {
			once += f.slotOf(int64(10+i), 0).cost
		}
		var own Reading
		for name, r := range map[string]*File{"a page": f.View(), "a reading": own.Of(f)} {
			was, holdAfter := r.reads.spent, r.reads.holdsAfter()
			for i := range times {
				r.Object(int64(10 + i%n))
			}
			if got, most := r.reads.spent-was, holdAfter+2*once+times*hitCost; got > most {
				t.Errorf("%s is charged %d for %d objects of %d looked up %d times; want %d at most", name, got, n, once, times, most)
			}
		}
	}
}

// What a reader is charged as held is there: it is parsed no more, when
// the file has let it go.
func TestWhatIsHeldIsNotParsedAgain(t *testing.T) {
	const vals = 3000 // 198 KB
	f := heavyObjects(t, 12, vals, Limits{ObjCacheBytes: 1 << 20, ObjStmCacheBytes: 1})
	parses := func() (n uint32) {
		for num := int64(10); num < 22; num++ {
			n += f.objs[num].parses.Load()
		}
		return n
	}
	v := f.View()
	for range 100 {
		for num := int64(10); num < 22; num++ {
			if len(v.Object(num).List) != vals {
				t.Fatalf("object %d is not read", num)
			}
		}
	}
	if got := parses(); got != 12 {
		t.Errorf("12 objects are parsed %d times for one page", got)
	}
}

// A reading is charged for an object that its pages share once, and it is
// held for them: the first page to parse it after that hands it over.
func TestSharedObjectsAreChargedOnce(t *testing.T) {
	const vals = 20000
	f := heavyObjects(t, 4, vals, Limits{ObjCacheBytes: 400 << 10}) // of 1.3 MB each; 1.6 MB are held
	var own Reading
	r := own.Of(f)
	page := func(nums ...int64) int64 {
		v := r.View()
		for _, num := range nums {
			if len(v.Object(num).List) != vals {
				t.Fatalf("object %d is not read", num)
			}
			v.Object(num)
		}
		v.Release()
		before := r.reads.spent
		r.Take(v)
		return r.reads.spent - before
	}
	one := page(10)
	if one < vals*valueSize {
		t.Fatalf("an object of %d values costs %d", vals, one)
	}
	page(10) // hands it over
	was := f.objs[10].parses.Load()
	for range 10 {
		if got := page(10); got != hitCost {
			t.Errorf("a page is charged %d for an object that is held", got)
		}
	}
	if got := f.objs[10].parses.Load(); got != was {
		t.Errorf("an object that is held was parsed %d times more", got-was)
	}
	// Four in turn are more than is held.
	page(10, 11, 12, 13)
	if got := page(10, 11, 12, 13); got < 4*one || got > 4*one+4*hitCost {
		t.Errorf("a page is charged %d for four objects that are not held; want four times %d", got, one)
	}
	// Another reading begins anew.
	var next Reading
	if got := next.Of(f).reads.spent; got != 0 {
		t.Errorf("a new reading has spent %d", got)
	}
}

// What is read once for the file is charged to a reading once, whichever
// page uses it first, and to each page for its own bound; an object that
// many records read is charged as one that the page looks up again. A
// font can be let go and read again: past the number of fonts that are
// kept, every page that uses one is charged for it.
func TestRecordsAreChargedOnce(t *testing.T) {
	const vals = 20000
	f := heavyObjects(t, 1, vals, Limits{})
	read := func(r *File) *Record { return r.Record(func(v *File) { v.Object(10) }) }
	rec := read(f)
	if rec == nil || rec.cost() < vals*valueSize {
		t.Fatalf("the record is %+v", rec)
	}
	if light := f.Record(func(v *File) { v.Object(3) }); light != nil {
		t.Errorf("a record of %+v is made for an object of a few values", light)
	}
	var own Reading
	r := own.Of(f)
	cost := rec.cost()
	v := r.View()
	for range 50 {
		v.Use(read(v))
	}
	if v.reads.spent != cost {
		t.Errorf("a page is charged %d for 50 records that read one object of %d", v.reads.spent, cost)
	}
	plain := func(font int64) *Record { return &Record{tally: tally{light: 1000}, font: font} }
	use := func(rec *Record) int64 {
		v := r.View()
		v.Use(rec)
		v.Use(rec)
		if v.reads.spent != rec.cost() {
			t.Errorf("a page has spent %d; want %d", v.reads.spent, rec.cost())
		}
		before := r.reads.spent
		r.Take(v)
		return r.reads.spent - before
	}
	for _, rec := range []*Record{rec, plain(0), plain(1)} {
		if a, b := use(rec), use(rec); a != rec.cost() || b != 0 {
			t.Errorf("the pages are charged %d and %d; want %d and nothing", a, b, rec.cost())
		}
	}
	for num := int64(2); num <= MaxFonts; num++ {
		use(plain(num))
	}
	if got := use(plain(1)); got != 0 {
		t.Errorf("with %d fonts, a page is charged %d for one used before", MaxFonts, got)
	}
	use(plain(MaxFonts + 1))
	if got := use(plain(1)); got != 1000 {
		t.Errorf("with %d fonts, a page is charged %d for one used before; want 1000", MaxFonts+1, got)
	}
}

// Object streams whose objects are needed in turn, and that together are
// more than is kept, are decoded again for each: a reader is charged for
// that, and it ends at the bound. Those that fit what a reader holds are
// charged once, and decoded no more for it.
func TestObjectStreamsDecodedAgainAreCounted(t *testing.T) {
	const n, streams = 600, 3
	file := func(pad int, limits Limits) *File {
		bodies := make([]strings.Builder, streams)
		var places []place
		for i := range n {
			b := &bodies[i%streams]
			places = append(places, place{num: 100 + i, stm: i % streams, at: b.Len()})
			fmt.Fprintf(b, "(s%d) ", i)
		}
		var all []string
		for i := range bodies {
			all = append(all, bodies[i].String()+strings.Repeat(" ", pad))
		}
		f, err := Open(packed(all, places), limits)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	const pad = 1 << 20
	f := file(pad, Limits{ObjStmCacheBytes: pad, PageReadBytes: 1 << 20}) // half a stream held, and one thing more
	v := f.View()
	for i := range n {
		v.Object(int64(100 + i))
	}
	if most := v.reads.limit + 2*pad; !v.Spent() || v.reads.decoded > most {
		t.Errorf("%d bytes are decoded for a page, spent %v; want %d at most", v.reads.decoded, v.Spent(), most)
	}
	// And by pages that need one object each.
	var own Reading
	r := own.Of(f)
	r.reads.limit = 20 * pad
	pages := 0
	for i := 0; i < n && !r.Spent(); i++ {
		v := r.View()
		v.Object(int64(100 + i))
		r.Take(v)
		pages++
	}
	if pages > 25 {
		t.Errorf("%d pages that each decode a stream of 1 MB again are within a bound of 20 MB", pages)
	}

	f = file(pad, Limits{ObjStmCacheBytes: 8 * pad, PageReadBytes: 1 << 20})
	v = f.View()
	f.stms.mu.Lock()
	f.stms.stms, f.stms.order, f.stms.bytes = nil, nil, 0
	f.stms.mu.Unlock()
	for i := range n {
		if v.Object(int64(100 + i)).IsNull() {
			t.Fatalf("object %d is not read", 100+i)
		}
	}
	if v.reads.decoded > 2*streams*(pad+64<<10) || v.reads.spent > streams*(pad+64<<10)+n*1000 {
		t.Errorf("three streams that are held: %d bytes decoded, %d charged", v.reads.decoded, v.reads.spent)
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
	pages := 0
	for i := 0; i < 4 && !r.Spent(); i++ {
		v := r.View()
		v.Object(int64(10 + i))
		r.Take(v)
		pages++
	}
	if pages != 3 || r.ReadsLeft() != 0 || left.Load() > 0 {
		t.Errorf("%d pages are read, with %d left (%d); want 3, the last past the bound", pages, r.ReadsLeft(), left.Load())
	}
	left.Store(1000)
	r = new(Reading).Of(f)
	r.SpendReads(1001)
	if !r.Spent() || r.ReadsLeft() != 0 || !r.Object(1).IsNull() {
		t.Error("past the bound of the outer document, objects are read")
	}
}
