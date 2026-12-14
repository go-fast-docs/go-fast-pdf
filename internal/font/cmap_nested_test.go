package font

import (
	"bytes"
	"fmt"
	"math"
	"math/bits"
	"math/rand"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
)

// outerBefore is the link that each entry had before the tree (cmap.over):
// the index of the nearest earlier entry that contains its first code,
// or -1.
func outerBefore(es []entry) []int32 {
	outer := make([]int32, len(es))
	var open []int32
	for i := range es {
		e := &es[i]
		for len(open) > 0 {
			top := &es[open[len(open)-1]]
			if top.n == e.n && top.hi >= e.lo {
				break
			}
			open = open[:len(open)-1]
		}
		outer[i] = -1
		if len(open) > 0 {
			outer[i] = open[len(open)-1]
		}
		open = append(open, int32(i))
	}
	return outer
}

// findBefore is find as it was: from the last entry that begins at the
// code or before it, through the links, to the first that holds it.
// steps, when given, counts the entries looked at.
func findBefore(c *cmap, outer []int32, code uint32, n int, steps ...*int) *entry {
	es := c.entries
	i := sort.Search(len(es), func(i int) bool {
		e := &es[i]
		return int(e.n) > n || int(e.n) == n && e.lo > code
	}) - 1
	for i >= 0 {
		for _, s := range steps {
			*s++
		}
		e := &es[i]
		if int(e.n) != n {
			return nil
		}
		if code <= e.hi {
			return e
		}
		i = int(outer[i])
	}
	return nil
}

// The entry found for a code is the one found before, whatever ranges
// lie inside each other, overlap, repeat or begin with the same code:
// over random CMaps of codes of one and two bytes, every code of the
// stretch they are in, at every length.
func TestRangesInsideOthersAreFoundAsBefore(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	nestedMaps, found, missed := 0, 0, 0
	for round := 0; round < 600; round++ {
		c := &cmap{}
		// A small stretch of codes makes the ranges meet.
		span := uint32(8 << rng.Intn(6))
		for k, count := 0, rng.Intn(60); k < count; k++ {
			lo := rng.Uint32() % span
			hi := lo
			switch rng.Intn(4) {
			case 0: // one code
			case 1:
				hi = lo + rng.Uint32()%4
			default:
				hi = lo + rng.Uint32()%span
			}
			n := 1 + rng.Intn(2)
			if round%5 == 0 {
				n = 1 + rng.Intn(4)
			}
			if rng.Intn(3) == 0 {
				c.add(entry{lo: lo, hi: hi, n: uint8(n), kind: kindCID, val: uint32(k)})
			} else {
				c.addText(lo, hi, n, []byte(fmt.Sprintf("t%d", k)), kindText)
			}
		}
		// Sometimes ranges each inside the one before, a chain.
		if rng.Intn(4) == 0 {
			for k := uint32(0); k < span/2; k++ {
				c.add(entry{lo: k, hi: 2*span - k, n: 2, kind: kindCID, val: 1000 + k})
			}
		}
		c.finish()
		if c.over != nil {
			nestedMaps++
		}
		outer := outerBefore(c.entries)
		for n := 1; n <= 4; n++ {
			for code := uint32(0); code < 2*span+8; code++ {
				got, want := c.find(code, n), findBefore(c, outer, code, n)
				if got != want {
					t.Fatalf("round %d, code %#x of %d bytes: entry %+v, was %+v", round, code, n, got, want)
				}
				if want != nil {
					found++
				} else {
					missed++
				}
				var a, b []byte
				a, okA := c.appendText(a, code, n)
				if e := findAnyBefore(c, outer, code, n); (e != nil && e.kind != kindCID) != okA {
					t.Fatalf("round %d, code %#x of %d bytes: text %q, %v", round, code, n, a, okA)
				} else if okA {
					if b = append(b, c.text[e.val:e.val+uint32(e.tlen)]...); !bytes.Equal(a, b) {
						t.Fatalf("round %d, code %#x of %d bytes: text %q, was %q", round, code, n, a, b)
					}
				}
			}
		}
	}
	if nestedMaps < 100 || nestedMaps > 590 || found < 10000 || missed < 10000 {
		t.Errorf("%d CMaps with a range inside another, %d codes found, %d not: the CMaps do not try all of it", nestedMaps, found, missed)
	}
}

// findAnyBefore is findAny over findBefore.
func findAnyBefore(c *cmap, outer []int32, code uint32, n int) *entry {
	if e := findBefore(c, outer, code, n); e != nil {
		return e
	}
	for other := 1; other <= 4; other++ {
		if other != n {
			if e := findBefore(c, outer, code, other); e != nil {
				return e
			}
		}
	}
	return nil
}

// nestedCMap is a CMap of ranges of two-byte codes, each inside the one
// before: k to 65535-k.
func nestedCMap(ranges int) []byte {
	var sb bytes.Buffer
	sb.WriteString("1 begincodespacerange <0000> <FFFF> endcodespacerange\n")
	for i := 0; i < ranges; i += 100 {
		m := min(100, ranges-i)
		fmt.Fprintf(&sb, "%d beginbfrange\n", m)
		for k := i; k < i+m; k++ {
			fmt.Fprintf(&sb, "<%04X> <%04X> <0041>\n", k, 65535-k)
		}
		sb.WriteString("endbfrange\n")
	}
	return sb.Bytes()
}

// A code in the outermost of many ranges that lie inside each other was
// found by going through every one of them: 30,000 entries looked at for
// each code shown. It is found through a tree, in a number of steps that
// grows with the logarithm of the ranges.
func TestCodeInTheOutermostRangeIsFoundWithoutAWalk(t *testing.T) {
	for _, ranges := range []int{2000, 8000, 30000} {
		c := parseCMap(nestedCMap(ranges))
		if len(c.entries) != ranges || c.over == nil {
			t.Fatalf("%d ranges: %d entries, tree %v", ranges, len(c.entries), c.over != nil)
		}
		outer := outerBefore(c.entries)
		// 65535 is in the outermost range only; ranges-1 begins the
		// innermost; 40000 is in all of them.
		for _, code := range []uint32{65535, 65535 - uint32(ranges)/2, uint32(ranges) - 1, 40000} {
			before := 0
			want := findBefore(c, outer, code, 2, &before)
			if got := c.find(code, 2); got != want || got == nil {
				t.Fatalf("%d ranges, code %#x: entry %+v, was %+v", ranges, code, got, want)
			}
			// What find does past the first entry.
			i := sort.Search(len(c.entries), func(i int) bool { return c.entries[i].lo > code }) - 1
			q := overQuery{c: c, from: 0, to: i, code: code}
			k := q.last(1, 0, c.leaves)
			if code > c.entries[i].hi && &c.entries[k] != want {
				t.Fatalf("%d ranges, code %#x: entry %d by the tree", ranges, code, k)
			}
			if most := 4*bits.Len(uint(c.leaves)) + 4; q.looked > most {
				t.Errorf("%d ranges, code %#x: %d nodes of the tree looked at, want at most %d (the walk looked at %d entries)", ranges, code, q.looked, most, before)
			}
		}
	}
	// A CMap with no range inside another has no tree: it costs what it
	// did.
	if c := parseCMap([]byte("2 beginbfrange <0000> <00FF> <0041> <0100> <01FF> <0061> endbfrange 1 beginbfchar <0200> <0062> endbfchar")); c.over != nil || len(c.entries) != 3 {
		t.Errorf("no range inside another: %d entries, tree %v", len(c.entries), c.over != nil)
	}
}

// A string of many codes ends when it is called off, and says so.
func TestShowingAStringOfManyCodesCanBeCalledOff(t *testing.T) {
	c := parseCMap(nestedCMap(100))
	f := &Font{Composite: true, toUni: c, cids: c, space: c.space, dw: 1}
	s := bytes.Repeat([]byte{0xFF, 0xFF}, 100000)
	out, sh := f.Append(nil, s)
	if sh.Glyphs != 100000 || len(out) < 100000 {
		t.Fatalf("not called off: %d glyphs, %d bytes of text", sh.Glyphs, len(out))
	}
	var stop atomic.Bool
	var stopped bool
	if again, sh := f.AppendUntil(nil, s, &stop, &stopped); stopped || sh.Glyphs != 100000 || !bytes.Equal(again, out) {
		t.Fatalf("not called off: %d glyphs, %d bytes of text, stopped %v", sh.Glyphs, len(again), stopped)
	}
	stop.Store(true)
	if _, sh = f.AppendUntil(nil, s, &stop, &stopped); !stopped || sh.Glyphs > StopEvery/2 {
		t.Fatalf("called off: %d glyphs, stopped %v", sh.Glyphs, stopped)
	}
	// A font of one byte a code is not looked up code by code, and is
	// not called off.
	stopped = false
	if _, sh = (&Font{}).AppendUntil(nil, s, &stop, &stopped); stopped || sh.Glyphs != len(s) {
		t.Fatalf("one byte a code: %d glyphs, stopped %v", sh.Glyphs, stopped)
	}
}

// AppendUntil repeats the loop of Append over the codes of a composite
// font (its comment says why), and the two must stay the same: the
// lines of the loop are compared, and what the two give for strings of
// random codes, in fonts that take each way to the text of a code.
func TestAppendUntilIsAppend(t *testing.T) {
	src, err := os.ReadFile("font.go")
	if err != nil {
		t.Fatal(err)
	}
	// A checkout may end its lines with CR LF.
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	// The loop of a function: from the line that takes the next code to
	// the line that adds the advance of a CID, without the indentation.
	loop := func(fn string) string {
		_, body, ok := strings.Cut(string(src), "\nfunc (f *Font) "+fn+"(")
		if !ok {
			t.Fatalf("no %s in font.go", fn)
		}
		body, _, _ = strings.Cut(body, "\n}\n")
		_, body, ok = strings.Cut(body, "code, n := f.space.next(s)\n")
		last := "sh.Advance += float64(f.cidWidth(cid))\n"
		at := strings.Index(body, last)
		if !ok || at < 0 {
			t.Fatalf("the loop of %s is not found", fn)
		}
		var b strings.Builder
		for _, line := range strings.Split(body[:at+len(last)], "\n") {
			b.WriteString(strings.TrimSpace(line))
			b.WriteByte('\n')
		}
		return b.String()
	}
	if a, b := loop("Append"), loop("AppendUntil"); a != b || strings.Count(a, "\n") < 40 {
		t.Errorf("the loop of AppendUntil is not that of Append:\n%s\n---\n%s", a, b)
	}

	rng := rand.New(rand.NewSource(11))
	var stop atomic.Bool
	for round := 0; round < 60; round++ {
		// Ranges of two-byte codes, some inside others, with text for
		// some codes and CIDs for some.
		var b strings.Builder
		b.WriteString("1 begincodespacerange <0000> <FFFF> endcodespacerange\n")
		for i, n := 0, 1+rng.Intn(6); i < n; i++ {
			lo := rng.Intn(0xF000)
			hi := lo + rng.Intn(0x800)
			fmt.Fprintf(&b, "1 beginbfrange <%04X> <%04X> <%04X> endbfrange\n", lo, hi, 0x20+rng.Intn(0x3000))
			lo = rng.Intn(0xF000)
			fmt.Fprintf(&b, "1 begincidrange <%04X> <%04X> %d endcidrange\n", lo, lo+rng.Intn(0x800), rng.Intn(500))
		}
		c := parseCMap([]byte(b.String()))
		f := &Font{Composite: true, space: c.space, dw: 0.5 + rng.Float32()}
		if rng.Intn(4) > 0 {
			f.toUni = c
		}
		switch rng.Intn(3) {
		case 0:
			f.cids = c
		case 1:
			f.cidsOK = true
		}
		if rng.Intn(3) == 0 {
			f.unicode = unicodeUCS2
		}
		f.noCIDs = rng.Intn(4) == 0
		// Widths of very different sizes: their sum depends on the order
		// they are added in, so a sum made stretch by stretch would show.
		for first := uint32(0); first < 600; first += 40 {
			f.w = append(f.w, cidWidth{first: first, last: first + 39, w: float32(math.Pow(10, float64(rng.Intn(14)-7))), arr: -1})
		}
		s := make([]byte, 2*(StopEvery+rng.Intn(3*StopEvery))+rng.Intn(2))
		for i := range s {
			s[i] = byte(rng.Intn(256))
		}
		want, wsh := f.Append([]byte("x"), s)
		stopped := false
		got, gsh := f.AppendUntil([]byte("x"), s, &stop, &stopped)
		if stopped || !bytes.Equal(got, want) || gsh != wsh || math.Float64bits(gsh.Advance) != math.Float64bits(wsh.Advance) {
			t.Fatalf("round %d: AppendUntil gives %d bytes and %+v, Append %d bytes and %+v", round, len(got), gsh, len(want), wsh)
		}
	}
}
