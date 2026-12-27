// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The memory budgets: what reading a
// document may allocate, counted and in bytes, per page. A change that
// goes over a budget either gives the memory back or raises the number
// here, with the reason, in the same change.
//
// The number of allocations is the same from run to run; its budget is
// what was measured when it was set, plus an eighth. The bytes moved by a
// quarter with what the collector did to the tables and buffers that are
// kept between pages; their budget is the most that was seen, plus a
// quarter. Both are measured with the collector off (measured), so that
// what it does between runs changes neither: with it on, GOGC=5 added an
// allocation and went over the bytes of layout-cols2-firefox. They are
// those of a 64-bit build, and the test is skipped on any other.
//
// For comparison: v0.1.1 made 975 allocations for each of the hundred
// pages of 40 lines, where this makes 20.
// The three fixtures of one page are tagged PDFs: the elements of
// their structure tree that their content refers to are read for each
// page, one allocation or more for each element (24 to 34 on these
// pages). They were raised by that when the tree was first read, and
// again by 7 to 9 when the order of the tree and its lists were: where
// each element stands among its parent's kids, and the hooks that give
// the layout what the tree says.
var budgets = []struct {
	name          string
	data          func(t *testing.T) []byte
	allocsPerPage float64
	bytesPerPage  float64
}{
	// Measured: 69 allocations and 26.5 KB for each of 3 pages.
	{name: "english", data: fixtureBytes("english"), allocsPerPage: 78, bytesPerPage: 34000},
	// 448 and 92.7 KB: one page in five scripts, with as many fonts.
	{name: "multilingual", data: fixtureBytes("multilingual"), allocsPerPage: 550, bytesPerPage: 128000},
	// 277 and 104 KB when the budget was set. A document of one page also
	// carries what is done once for a document: since then, its metadata
	// packet read for the stored part, and the window in which pages are
	// compared for headers, footers and headings. 315 allocations then.
	{name: "layout-justified-libreoffice", data: fixtureBytes("layout-justified-libreoffice"), allocsPerPage: 395, bytesPerPage: 150000},
	// 196 and 81.1 KB.
	// go-fast-core v0.4.0's Location holds a page, a path and character
	// positions (source traceability): 40 bytes a block, 110.8 KB to
	// 111.1 KB here.
	// 266 since the output stopped depending on the number of workers:
	// a page is read through a view of the file that notes what it
	// reads, so that it is charged only if the page is kept, and a font
	// is parsed through another, so that what it read is charged to the
	// first page that uses it, whichever worker parsed it; one
	// allocation each, which a document of one page does not spread.
	// 265 since a page is read into the one pageOut of the document,
	// where the page and the loop over the pages had one each.
	{name: "layout-cols2-firefox", data: fixtureBytes("layout-cols2-firefox"), allocsPerPage: 268, bytesPerPage: 111500},
	// 20 and 10.0 KB.
	{name: "100 pages of 40 lines", data: func(*testing.T) []byte { return benchPages(100) }, allocsPerPage: 23, bytesPerPage: 13000},
}

func fixtureBytes(name string) func(t *testing.T) []byte {
	return func(t *testing.T) []byte {
		data, err := os.ReadFile(fixture(name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
}

func TestBudgets(t *testing.T) {
	if pdftest.RaceEnabled || strconv.IntSize != 64 {
		t.Skip("the budgets are those of a 64-bit build without the race detector")
	}
	for _, b := range budgets {
		t.Run(b.name, func(t *testing.T) {
			data := b.data(t)
			opts := &gofastcore.Options{Workers: 1, Images: gofastcore.ImagesMeta}
			pages := 0
			run := func() {
				doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
				if err != nil {
					t.Fatal(err)
				}
				pages = len(doc.Parts)
			}
			run() // what is made once, such as tables, is not a page's
			var allocs float64
			// Bytes: the growth of the total allocated, over as many runs.
			const runs = 10
			var before, after runtime.MemStats
			measured(func() {
				allocs = testing.AllocsPerRun(10, run) / float64(pages)
				runtime.ReadMemStats(&before)
				for range runs {
					run()
				}
				runtime.ReadMemStats(&after)
			})
			perPage := float64(after.TotalAlloc-before.TotalAlloc) / runs / float64(pages)
			t.Logf("%d pages: %.0f allocations and %.0f bytes per page (budget %.0f and %.0f)", pages, allocs, perPage, b.allocsPerPage, b.bytesPerPage)
			if allocs > b.allocsPerPage {
				t.Errorf("%.0f allocations per page, over the budget of %.0f", allocs, b.allocsPerPage)
			}
			// Coverage changes what the compiler inlines and what escapes
			// to the heap, and so the bytes; not the number of allocations
			// enough to matter. Bytes are held to their budget only in a
			// build without it.
			if perPage > b.bytesPerPage && testing.CoverMode() == "" {
				t.Errorf("%.0f bytes per page, over the budget of %.0f", perPage, b.bytesPerPage)
			}
		})
	}
}

// measured runs fn with the collector off, and turns it back on as it
// was: a collection empties the pools that keep buffers between runs,
// and what it then allocates again depends on when it ran.
func measured(fn func()) {
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fn()
}
