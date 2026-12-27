// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The search for a table compares the columns of a page with each other, and
// ends soon after the page is called off, wherever it is then: each loop over
// the columns or the rows that looks at all of them again asks for each.
func TestTableSearchOfAPageCalledOff(t *testing.T) {
	every := stopEvery
	t.Cleanup(func() { stopHook, stopEvery = nil, every })
	stopEvery = 0 // at each question
	// rows writes rows of n cells, one point down from each other.
	rows := func(from, to, n int, step float64, cell func(r, k int) string) string {
		var c strings.Builder
		for r := from; r < to; r++ {
			fmt.Fprintf(&c, "BT /F1 1 Tf 10 %d Td ", 700-r)
			for k := range n {
				fmt.Fprintf(&c, "(%s) Tj %g 0 Td ", cell(r, k), step)
			}
			c.WriteString("ET\n")
		}
		return c.String()
	}
	number := func(_, k int) string { return fmt.Sprint(k % 10) }
	rules := func(at ...int) string {
		var c strings.Builder
		for _, r := range at {
			fmt.Fprintf(&c, "5 %g m 700 %g l S\n", 700.85-float64(r), 700.85-float64(r))
		}
		return c.String()
	}
	// drawn writes a grid of cols columns with level rules at at, and
	// columnsOf the rows of its text, of each column at once.
	drawn := func(cols int, at ...int) string {
		var c strings.Builder
		end := at[len(at)-1]
		for _, r := range at {
			fmt.Fprintf(&c, "8 %g m %d %g l S\n", 700.85-float64(r), 8+10*cols, 700.85-float64(r))
		}
		for k := range cols + 1 {
			fmt.Fprintf(&c, "%d 700.85 m %d %g l S\n", 8+10*k, 8+10*k, 700.85-float64(end))
		}
		return c.String()
	}
	columnsOf := func(from, to, every, cols int, cell func(r, k int) string) string {
		var c strings.Builder
		for k := range cols {
			for r := from; r < to; r += every {
				fmt.Fprintf(&c, "BT /F1 1 Tf %d %d Td (%s) Tj ET\n", 10+10*k, 700-r, cell(r, k))
			}
		}
		return c.String()
	}
	const n, columns = 40, 40
	for _, c := range []struct {
		name, content string
		// asked is functions that ask, and how often at the least: as often as
		// they do, where a loop fewer would show in nothing else.
		asked map[string]int
	}{
		{"numbers in columns", rows(0, 5, n, 4.5, number),
			map[string]int{"findTables": 1, "tableRegion": 4 * n, "crosses": n, "makeTable": 5 * n}},
		{"columns of prose, each row a line", rows(0, 8, n, 9, func(int, int) string { return "of the big" }),
			map[string]int{"findTables": 1, "tableRegion": 7 * n, "cutAcross": 8*(n-1) + 8*n}},
		{"pairs side by side", rows(0, 8, n, 9, func(r, k int) string {
			if k%2 == 1 {
				return "12"
			}
			return fmt.Sprintf("abcdef%d", r)
		}) + rows(8, 11, 2, 9, func(r, k int) string { return []string{"abcdefg", "12"}[k] }),
			map[string]int{"findTables": n / 2}},
		{"rules between the rows", rules(0, 1, 2, 3, 4, 5, 6, 7, 8) + rows(0, 8, n, 4.5, number),
			map[string]int{"eachBand": 2, "bandTables": 8 * n, "bandGutters": 8 * n, "bandGrid": n - 1}},
		{"rules around the rows", rules(0, 1, 8) + rows(0, 8, n, 4.5, number),
			map[string]int{"eachBand": 2, "bandTables": 8 * n, "slabsAreRows": 7 * n * n}},
		// Tables drawn with upright rules, by their rows.
		{"rows of text between two rules", drawn(3, 0, 4, n) + columnsOf(0, n, 1, 3, number),
			map[string]int{"ruledTable": 1 + n, "splitRows": 2*2 + 2*3 + 3*3*n}},
		{"entries of several lines", drawn(3, 0, 4, n) + columnsOf(0, n, 4, 1, number) + columnsOf(0, n, 1, 3, func(r, k int) string {
			if k == 0 {
				return ""
			}
			return fmt.Sprint("ab", r)
		}), map[string]int{"keyRows": n}},
		{"strings across upright rules", drawn(n, 0, 20, n) + "BT /F1 1 Tf 10.4 690 Td " + strings.Repeat("(w ) Tj 2 0 Td ", n/2) + "ET ",
			map[string]int{"runCuts": n/2 - 1}},
		{"grounds of cells", func() string {
			var c strings.Builder
			for r := range n {
				for k := range 4 {
					fmt.Fprintf(&c, "%d %d 20 7 re f\n", 10+20*k, 690-10*r)
				}
			}
			return c.String()
		}() + rows(0, n, 4, 20, number), map[string]int{"tileEdges": n - 1}},
	} {
		data := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "0.1 w " + c.content}).Bytes()
		f, err := file.Open(data, file.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		lay := func(stop *atomic.Bool) (res Result) {
			extract.Page(f, &f.Pages()[0], extract.Options{Rules: true, Use: func(c *extract.Content) {
				res = Build(Page{M: [6]float64{1, 0, 0, -1, 0, 792}, Width: 612, Height: 792}, c, Options{Stop: stop})
			}})
			return res
		}
		stopHook = nil
		whole := lay(nil)

		var stop atomic.Bool
		asked, all := map[string]int{}, 0
		stopHook = func() {
			var pc [4]uintptr
			runtime.Callers(4, pc[:])
			frame, _ := runtime.CallersFrames(pc[:]).Next()
			asked[frame.Function[strings.LastIndexByte(frame.Function, '.')+1:]]++
			all++
		}
		if got := lay(&stop); !reflect.DeepEqual(got, whole) {
			t.Errorf("%s: a page that can be called off is laid out otherwise", c.name)
		}
		for fn, least := range c.asked {
			if asked[fn] < least {
				t.Errorf("%s: %s asked %d times, want %d at least (all: %v)", c.name, fn, asked[fn], least, asked)
			}
		}

		// However far it was, a few loops are left, each as it asks: fewer
		// questions than one loop over the columns.
		for at := 1; at <= all; at += 1 + all/150 {
			stop.Store(false)
			n := 0
			stopHook = func() {
				if n++; n == at {
					stop.Store(true)
				}
			}
			lay(&stop)
			if n >= at+columns {
				t.Errorf("%s: called off at question %d of %d, and %d more were asked", c.name, at, all, n-at)
			}
		}
	}
}

// Whether a line is in two cells of a row is asked of each cell, against all
// those before it.
func TestAcrossCellsOfAPageCalledOff(t *testing.T) {
	every := stopEvery
	t.Cleanup(func() { stopHook, stopEvery = nil, every })
	stopEvery = 0 // at each question
	cells := make([]tcell, 100)
	for k := range cells {
		cells[k].segs = []seg{{line: int32(k)}}
	}
	for _, at := range []int{1, 50, 1000} {
		var stop atomic.Bool
		n := 0
		stopHook = func() {
			if n++; n == at {
				stop.Store(true)
			}
		}
		b := &builder{opts: Options{Stop: &stop}}
		if b.acrossCells([]tgrow{{cells: cells}}) || n != min(at, 99) {
			t.Errorf("called off at question %d: %d asked", at, n)
		}
	}
}
