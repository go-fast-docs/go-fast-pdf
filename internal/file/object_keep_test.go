// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// sharedResources is a file of pages that all name one resource
// dictionary, object 4, with an array of vals values in it.
func sharedResources(pages, vals int) []byte { return sharedObjects(pages, 1, vals) }

// sharedObjects is a file of pages that all name objects 4 to 4+n-1 in
// their resources, each with an array of vals values in it.
func sharedObjects(pages, n, vals int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := map[int]int{}
	obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
	kids := make([]string, pages)
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 4+n+i)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] >>", strings.Join(kids, " "), pages))
	var named []string
	for i := range n {
		obj(4+i, "<< /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> /Big ["+strings.Repeat("0 ", vals)+"] >>")
		named = append(named, fmt.Sprintf("/R%d %d 0 R", i, 4+i))
	}
	first := 4 + n
	for i := range pages {
		res := "4 0 R"
		if n > 1 {
			res = "<< /Properties << " + strings.Join(named, " ") + " >> >>"
		}
		obj(first+i, "<< /Type /Page /Parent 2 0 R /Resources "+res+" >>")
	}
	size := first + pages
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

// An object heavier than what is kept of the objects read was let go as
// soon as it was kept: the resources that every page names were parsed
// again for every page, pages times their size. An object parsed for the
// keepAfter-th time is kept from then on, and is parsed that many times
// at most, however many pages there are.
func TestSharedObjectIsParsedABoundedNumberOfTimes(t *testing.T) {
	for _, pages := range []int{100, 400} {
		data := sharedResources(pages, 4000)
		f, err := Open(data, Limits{ObjCacheBytes: 64 << 10})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range f.Pages() {
			v := f.Object(4)
			if !v.IsDict() || len(v.Get("Big").List) != 4000 {
				t.Fatalf("%d pages: the resources of page %v are %.40v", pages, p, v)
			}
			f.Object(4).Get("Font") // read again, as a page does
		}
		if got := f.objs[4].parses.Load(); got > keepAfter {
			t.Errorf("%d pages: the shared resources were parsed %d times; want %d at most", pages, got, keepAfter)
		}
		if got, w := f.pinned.Load(), (&objSlot{v: f.Object(4)}).weigh(); got < w || got > 2*w {
			t.Errorf("%d pages: %d bytes kept for good; want those of the shared resources, %d", pages, got, w)
		}
	}
}

// What is kept for the rest of the reading is bounded: pinTimes times
// ObjCacheBytes. A file of many heavy objects that every page names
// keeps no more than that; those past it are kept as any object is, and
// read whole each time.
func TestObjectsKeptForGoodAreBounded(t *testing.T) {
	const n, vals = 40, 4000 // 40 objects of 256 KB each parsed
	data := sharedObjects(50, n, vals)
	limits := Limits{ObjCacheBytes: 128 << 10}
	f, err := Open(data, limits)
	if err != nil {
		t.Fatal(err)
	}
	for range f.Pages() {
		for i := range n {
			if v := f.Object(int64(4 + i)); len(v.Get("Big").List) != vals {
				t.Fatalf("object %d is %.40v", 4+i, v)
			}
		}
	}
	w := (&objSlot{v: f.Object(4)}).weigh()
	most := pinTimes * limits.ObjCacheBytes
	if got := f.pinned.Load(); got > most || got < most-w {
		t.Errorf("%d bytes kept for good; want at most %d, and all but less than one object of it (%d)", got, most, w)
	}
	pinned := 0
	for i := range n {
		if f.objs[4+i].parses.Load() <= keepAfter {
			pinned++
		}
	}
	if want := int(most / w); pinned != want {
		t.Errorf("%d objects parsed %d times at most; want the %d that fit", pinned, keepAfter, want)
	}
}
