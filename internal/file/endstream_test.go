package file

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// noEndDoc is a file of n streams, each with the dictionary entries
// dict and four bytes of data, and none with an endstream keyword. tail
// follows the last object's data, before its endobj.
func noEndDoc(t *testing.T, n int, dict, tail string) (*File, []int) {
	t.Helper()
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT (the page) Tj ET"})
	nums := make([]int, n)
	for i := range nums {
		nums[i] = b.Reserve()
	}
	for i, num := range nums {
		body := fmt.Sprintf("<< %s >>\nstream\n%04d\n", dict, i%10000)
		if i == n-1 {
			body += tail
		}
		b.Set(num, body)
	}
	return open(t, b.Bytes()), nums
}

// Every stream whose endstream keyword is not where its /Length says was
// searched for from the stream to the end of the file: a file of many
// such streams cost streams times size, and nothing bounded it. The
// keywords of a file are now found in one pass, whatever the number of
// streams that need them.
func TestEndstreamIsFoundInOnePass(t *testing.T) {
	for _, n := range []int{250, 1000, 4000} {
		// No endstream anywhere after the streams: each search ran to the
		// end of the file.
		f, nums := noEndDoc(t, n, "/Length 4", "")
		for i, num := range nums {
			got, err := f.Decode(f.Object(int64(num)), nil, 0)
			if want := fmt.Sprintf("%04d", i%10000); err != nil || string(got) != want {
				t.Fatalf("%d streams, stream %d: %q, %v; want %q", n, i, got, err, want)
			}
		}
		if got := f.ends.passes.Load(); got != 1 {
			t.Errorf("%d streams with no endstream: %d passes over the file to find the keywords, want 1", n, got)
		}

		// No /Length, and one endstream at the end of the file: every
		// stream ends there.
		f, nums = noEndDoc(t, n, "", "endstream\n")
		for i, num := range nums {
			got, err := f.Decode(f.Object(int64(num)), nil, 0)
			if want := fmt.Sprintf("%04d", i%10000); err != nil || !strings.HasPrefix(string(got), want) {
				t.Fatalf("%d streams, stream %d: %q, %v; want it to begin %q", n, i, got[:min(len(got), 8)], err, want)
			}
		}
		if got := f.ends.passes.Load(); got != 1 {
			t.Errorf("%d streams with no /Length: %d passes over the file to find the keywords, want 1", n, got)
		}
	}
	// A file whose lengths are right is not searched at all.
	f := open(t, pdftest.OnePage("BT (text) Tj ET"))
	if got := content(t, f, 0); got != "BT (text) Tj ET" || f.ends.passes.Load() != 0 {
		t.Errorf("content %q, %d passes; want none for a file with right lengths", got, f.ends.passes.Load())
	}
}

// The index gives what the search gave: the first keyword at or after a
// position.
func TestEndstreamIndex(t *testing.T) {
	data := []byte("endstream..endstreamendstream....endstrea endstream")
	var e endstreams
	for start := 0; start <= len(data)+1; start++ {
		want := int64(-1)
		if start <= len(data) {
			if i := strings.Index(string(data[start:]), "endstream"); i >= 0 {
				want = int64(start + i)
			}
		}
		if got := e.next(data, int64(start)); got != want {
			t.Errorf("from %d: %d, want %d", start, got, want)
		}
	}
	var none endstreams
	if got := none.next([]byte("no keyword here"), 0); got != -1 {
		t.Errorf("no keyword: %d", got)
	}
}
