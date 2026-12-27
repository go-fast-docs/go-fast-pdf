// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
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
	// With blocks of every size: of one byte, shorter than the keyword,
	// as long as it, longer than the data.
	for _, block := range []int{0, 1, 2, 3, 7, 8, 9, 10, 16, 31, len(data) - 1, len(data), len(data) + 1} {
		e := endstreams{block: block}
		for start := 0; start <= len(data)+1; start++ {
			want := int64(-1)
			if start <= len(data) {
				if i := strings.Index(string(data[start:]), "endstream"); i >= 0 {
					want = int64(start + i)
				}
			}
			if got := e.next(data, int64(start)); got != want {
				t.Errorf("blocks of %d, from %d: %d, want %d", block, start, got, want)
			}
		}
		if got := e.passes.Load(); got != 1 {
			t.Errorf("blocks of %d: %d passes", block, got)
		}
	}
	var none endstreams
	if got := none.next([]byte("no keyword here"), 0); got != -1 {
		t.Errorf("no keyword: %d", got)
	}
}

// The index is as large as the file has blocks, whatever the file
// holds, and is made at that size at once: a file of nothing but
// keywords took four bytes for each nine of its own, in a list that
// grew by doubling. What is searched once it is made is less than a
// block and a keyword for each stream.
func TestEndstreamIndexIsBounded(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"nothing but keywords", bytes.Repeat([]byte("endstream"), 20000)},
		{"no keyword", bytes.Repeat([]byte("stream\n"), 20000)},
		{"one keyword at the end", append(bytes.Repeat([]byte("stream\n"), 20000), "endstream"...)},
		{"keywords and room", bytes.Repeat([]byte("endstream"+strings.Repeat(" ", 100)), 2000)},
	} {
		var e endstreams
		const asked = 5000
		for i := range asked {
			start := int64(i) * int64(len(c.data)) / asked
			want := int64(bytes.Index(c.data[start:], endstreamKeyword))
			if want >= 0 {
				want += start
			}
			if got := e.next(c.data, start); got != want {
				t.Fatalf("%s: from %d: %d, want %d", c.name, start, got, want)
			}
		}
		if got, want := len(e.small), len(c.data)/endstreamBlock+1; got != want || cap(e.small) != want || e.large != nil {
			t.Errorf("%s: %d entries with room for %d, want %d for a file of %d bytes", c.name, got, cap(e.small), want, len(c.data))
		}
		if got, most := e.searched.Load(), int64(asked*(endstreamBlock+len(endstreamKeyword))); got > most {
			t.Errorf("%s: %d bytes searched for %d streams, want at most %d", c.name, got, asked, most)
		}
		if got := e.passes.Load(); got != 1 {
			t.Errorf("%s: %d passes", c.name, got)
		}
	}
}
