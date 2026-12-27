// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// allCovers is cellLinks as it was: with a list of every cell and link that
// lie over one another, which took 16 bytes for each pair.
func allCovers(links []Link, cells [][]gofastcore.Rect) []string {
	type cover struct {
		cell, link int
		area       float64
	}
	var covers []cover
	for k, words := range cells {
		for i, l := range links {
			area, on := 0.0, false
			for _, w := range words {
				for _, r := range l.Boxes {
					if Linked(w, r) {
						area += (min(w.X1, r.X1) - max(w.X0, r.X0)) * (min(w.Y1, r.Y1) - max(w.Y0, r.Y0))
						on = true
						break
					}
				}
			}
			if on {
				covers = append(covers, cover{k, i, area})
			}
		}
	}
	if len(covers) == 0 {
		return nil
	}
	best, most := make([]int, len(links)), make([]float64, len(links))
	for _, c := range covers {
		if c.area > most[c.link] {
			most[c.link], best[c.link] = c.area, c.cell
		}
	}
	hrefs, took := make([]string, len(cells)), make([]float64, len(cells))
	for _, c := range covers {
		if best[c.link] == c.cell && c.area > took[c.cell] {
			took[c.cell], hrefs[c.cell] = c.area, links[c.link].Href
		}
	}
	return hrefs
}

// The links of cells are those that a list of every pair gives, also where
// links cover as much of a cell, and cells as much of a link, as others.
func TestCellLinksAsFromAllPairs(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	linked, ties := 0, 0
	for range 4000 {
		// Few places and sizes: most boxes have equals.
		box := func(size int) gofastcore.Rect {
			x, y := float64(r.Intn(6)), float64(r.Intn(6))
			return gofastcore.Rect{X0: x, Y0: y, X1: x + float64(r.Intn(size)), Y1: y + float64(r.Intn(size))}
		}
		links := make([]Link, r.Intn(8))
		for i := range links {
			links[i].Href = strconv.Itoa(i)
			for range 1 + r.Intn(3) {
				links[i].Boxes = append(links[i].Boxes, box(6))
			}
		}
		cells := make([][]gofastcore.Rect, r.Intn(8))
		for k := range cells {
			for range r.Intn(4) {
				cells[k] = append(cells[k], box(4))
			}
		}
		b := &builder{opts: Options{Links: links}}
		got := b.cellLinks(len(cells), func(k int, fn func(gofastcore.Rect)) {
			for _, w := range cells[k] {
				fn(w)
			}
		})
		want := allCovers(links, cells)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("links %v over cells %v: %q, want %q", links, cells, got, want)
		}
		for _, h := range got {
			linked += btoi(h != "")
		}
		// In the other order another of equals is the first.
		slices.Reverse(links)
		if !reflect.DeepEqual(allCovers(links, cells), want) {
			ties++
		}
	}
	if linked < 1000 || ties < 100 {
		t.Errorf("%d cells linked, %d cases of equals: the test shows little", linked, ties)
	}
}

// A page that is called off compares no further word with its links: they
// are asked for each word, in cells and in blocks.
func TestLinksOfAPageCalledOff(t *testing.T) {
	word := gofastcore.Rect{X1: 10, Y1: 10}
	links := []Link{{Href: "a", Boxes: []gofastcore.Rect{word}}}
	for _, after := range []int{0, 1, 5, 12} {
		var stop atomic.Bool
		stop.Store(after == 0)
		b := &builder{opts: Options{Links: links, Stop: &stop}}
		n := 0
		b.cellLinks(4, func(k int, fn func(gofastcore.Rect)) {
			for range 3 {
				fn(word)
				if n++; n == after {
					stop.Store(true)
				}
			}
		})
		if b.stats.LinkWords != after {
			t.Errorf("called off after %d words, %d were compared with the links", after, b.stats.LinkWords)
		}
	}
}
