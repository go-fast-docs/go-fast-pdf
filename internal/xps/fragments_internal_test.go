// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// TestMarksOfNoFragmentsNotByPackageSize: in a package whose table of
// content types declares no story fragments, asking for the fragments of
// a page takes the same work whatever the package holds. Whether any
// part is story fragments was asked of the package for every page, and
// the answer looks at every part: a document of many pages took time
// that grew with the square of their number.
func TestMarksOfNoFragmentsNotByPackageSize(t *testing.T) {
	open := func(parts int) *Document {
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "A page.", "")))
		for i := range parts {
			pkg.Add(fmt.Sprintf("Resources/Notes/n%d.txt", i), []byte("x"))
		}
		data := pkg.Bytes()
		d, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 30})
		if err != nil {
			t.Fatal(err)
		}
		if !d.pkg.Typed() || len(d.Pages) != 1 {
			t.Fatalf("the package: typed %v, %d pages", d.pkg.Typed(), len(d.Pages))
		}
		return d
	}
	// The least of several rounds, which other work on the machine
	// disturbed least. A round is long enough for a clock that counts
	// in steps of some 16 ms, as that of Windows may: by the parts, a
	// round in the large package took over a second.
	const calls = 50000
	cost := func(d *Document) time.Duration {
		best := time.Duration(1 << 62)
		for range 9 {
			// A round is timed with the collector off, which then
			// cannot add to it; it runs between the rounds.
			runtime.GC()
			gc := debug.SetGCPercent(-1)
			start := time.Now()
			for range calls {
				var info PageInfo
				if m, damaged, relsDamaged := d.marks(d.Pages[0].Part, nil, &info, nil); m != nil || damaged || relsDamaged {
					debug.SetGCPercent(gc)
					t.Fatal("story fragments in a package that has none")
				}
			}
			best = min(best, time.Since(start))
			debug.SetGCPercent(gc)
		}
		return best
	}
	small, large := open(16), open(4096)
	a, b := cost(small), cost(large)
	t.Logf("%d pages asked: %v in a package of 16 parts more, %v in one of 4096", calls, a, b)
	// 256 times the parts: by the parts it was over 100 times the time.
	// Two steps of a coarse clock are allowed for, which a time of 0
	// for the small package and of one step for the large one need.
	if b > 8*a+40*time.Millisecond {
		t.Errorf("asking a page of a package of 4096 parts for its story fragments takes %v for %d pages, and %v in a package of 16", b, calls, a)
	}
}
