// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// A closed object that the table leads to, and that holds what reads as
// a header in a string, is read whole, whatever the other objects of
// the file are. It was sent through a budget that the whole file shared
// in file order, unread objects included: after three objects never
// closed and 2,000 small ones, it lost /Author and /Key.
func TestSoundObjectIsNotCutByOthers(t *testing.T) {
	for _, dead := range []int{0, 1, 3} {
		var bodies []string
		for i := range dead {
			bodies = append(bodies, fmt.Sprintf("(dead %d never closed\n", i))
		}
		for i := range 2000 {
			bodies = append(bodies, fmt.Sprintf("<< /Pad %d >>\nendobj\n", i))
		}
		bodies = append(bodies, "<< /Title (as written in 9 0 obj of the old file) /Author (Kept) /Key 42 >>\nendobj\n")
		f, err := Open(byTable(bodies), Limits{})
		if err != nil {
			t.Fatal(err)
		}
		// The dead objects are read first: what they cost is theirs.
		for i := range dead {
			f.Object(int64(10 + i))
		}
		v := f.Object(int64(10 + len(bodies) - 1))
		key, _ := v.Get("Key").Integer()
		if got := fmt.Sprintf("%s|%s|%d", v.Get("Title").Data, v.Get("Author").Data, key); got != "as written in 9 0 obj of the old file|Kept|42" {
			t.Errorf("%d dead objects: the sound object is %s", dead, got)
		}
		if ws := append(warned(f, saidLost), warned(f, "bound on what is read past")...); len(ws) != 0 {
			t.Errorf("%d dead objects: said %v", dead, ws)
		}
	}
}

// However many objects hold what reads as a header, each is whole: past
// 4,096 of them the others were cut at the first such text.
func TestManyObjectsWithHeaderTextAreWhole(t *testing.T) {
	bodies := make([]string, 4200)
	for i := range bodies {
		bodies[i] = fmt.Sprintf("<< /T (see %d 0 obj) /Keep %d >>\nendobj\n", i+1, i)
	}
	f, err := Open(byTable(bodies), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	lost := 0
	for i := range bodies {
		if k, ok := f.Object(int64(10 + i)).Get("Keep").Integer(); !ok || k != int64(i) {
			lost++
		}
	}
	if lost != 0 || len(f.Warnings()) != 0 {
		t.Errorf("%d of %d objects lost /Keep; said %v", lost, len(bodies), f.Warnings())
	}
}

// tableFile is a one-page file whose body is body, written after the
// objects of the page, with a table that puts object num at at[num],
// counted from the start of body.
func tableFile(body string, at map[int]int) []byte {
	var b bytes.Buffer
	offs := map[int]int{}
	obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
	b.WriteString("%PDF-1.7\n")
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
	start := b.Len()
	b.WriteString(body)
	size := 4
	for n, o := range at {
		offs[n] = start + o
		size = max(size, n+1)
	}
	table := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
	for n := 1; n < size; n++ {
		if o, ok := offs[n]; ok {
			fmt.Fprintf(&b, "%010d 00000 n \n", o)
		} else {
			b.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", size, table)
	return b.Bytes()
}

// Reading every object that the table leads to parses the file twice
// at most, however the objects lie: objects nested in the strings of
// others, each closed, with the table leading into them; objects led to
// through a comment, never closed. Each object ends at the next place
// of the table. Putting the places in order looks at the file twice at
// most, also when many places of the table lie in the white space
// before one header (the objects there are not what the table says,
// and are looked for by a scan: that is not counted here).
func TestObjectsByTableCostTheSizeOfTheFile(t *testing.T) {
	nested := func(n int) (string, map[int]int) {
		var b strings.Builder
		at := map[int]int{}
		for i := range n {
			at[10+i] = b.Len()
			fmt.Fprintf(&b, "%d 0 obj\n(", 10+i)
		}
		for range n {
			b.WriteString(") endobj\n")
		}
		return b.String(), at
	}
	commented := func(n int) (string, map[int]int) {
		var b strings.Builder
		at := map[int]int{}
		for i := range n {
			at[10+i] = b.Len()
			fmt.Fprintf(&b, "%% a note\n%d 0 obj\n(never closed\n", 10+i)
		}
		return b.String(), at
	}
	spaces := func(n int) (string, map[int]int) {
		at := map[int]int{}
		for i := range n {
			at[10+i] = i // all in the white space before one header
		}
		return strings.Repeat(" ", n) + fmt.Sprintf("%d 0 obj\n(never closed\n", 10+n-1), at
	}
	for _, c := range []struct {
		name string
		make func(int) (string, map[int]int)
	}{{"nested", nested}, {"commented", commented}, {"spaces", spaces}} {
		for _, n := range []int{1000, 4000} {
			body, at := c.make(n)
			data := tableFile(body, at)
			f, err := Open(data, Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if c.name == "spaces" {
				f.bounds.build(f)
			} else {
				for num := range at {
					f.Object(int64(num))
				}
			}
			parsed := f.bounds.parsed.Load()
			if parsed > 2*int64(len(data)) || f.rec.scanned.Load() || !f.bounds.built.Load() {
				t.Errorf("%s, %d objects: %d bytes parsed for a file of %d (%.1f times); scanned %v; want twice its size at most",
					c.name, n, parsed, len(data), float64(parsed)/float64(len(data)), f.rec.scanned.Load())
			}
			if looked := f.bounds.looked.Load(); looked > 2*int64(len(data)) {
				t.Errorf("%s, %d objects: %d bytes looked at to put the places in order, for a file of %d", c.name, n, looked, len(data))
			}
		}
	}
}

// The places that the message of an object cut at a place of the table
// names are places of the input: bytes before the %PDF- header count.
func TestPlacesOfACutObjectAreOfTheInput(t *testing.T) {
	body := "10 0 obj\n<< /A (text 11 0 obj more) /B (x) >> endobj\n"
	for _, before := range []string{"", strings.Repeat("#", 100)} {
		data := append([]byte(before), tableFile(body, map[int]int{10: 0, 11: 21})...)
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		f.Object(10)
		at := bytes.Index(data, []byte(body))
		want := fmt.Sprintf("object 10 at byte %d, was read as far as byte %d)", at, at+21)
		if ws := warned(f, saidTableShort); len(ws) != 1 || !strings.HasSuffix(ws[0].Message, want) {
			t.Errorf("%d bytes before the header: said %v; want %q", len(before), f.Warnings(), want)
		}
	}
}
