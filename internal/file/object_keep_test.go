package file

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// sharedResources is a file of pages that all name one resource
// dictionary, object 4, with an array of vals values in it.
func sharedResources(pages, vals int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := map[int]int{}
	obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
	kids := make([]string, pages)
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 10+i)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] >>", strings.Join(kids, " "), pages))
	obj(4, "<< /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> /Big ["+strings.Repeat("0 ", vals)+"] >>")
	for i := range pages {
		obj(10+i, "<< /Type /Page /Parent 2 0 R /Resources 4 0 R >>")
	}
	size := 10 + pages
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
		if got, w := f.pinned.Load(), weigh(new(f.Object(4)), 0); got < w || got > 2*w {
			t.Errorf("%d pages: %d bytes kept for good; want those of the shared resources, %d", pages, got, w)
		}
	}
}
