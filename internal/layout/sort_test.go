// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// sortStable gives the order that slices.SortStableFunc gives with a cmp
// that asks less both ways, for orders that are consistent and for ones
// that are not (geometry can make a less that is not transitive): the
// sort asks only whether cmp(a, b) < 0. Were that to change, this fails.
func TestSortStableAsksLessOnce(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	for round := range 3000 {
		n := r.IntN(120)
		keys := make([]int, n)
		for i := range keys {
			keys[i] = r.IntN(1 + n/3)
		}
		var less func(a, b int32) bool
		switch round % 3 {
		case 0: // by key, with ties
			less = func(a, b int32) bool { return keys[a] < keys[b] }
		case 1: // not transitive: within a distance only
			less = func(a, b int32) bool { return keys[a] < keys[b] && keys[b]-keys[a] < 3 }
		default: // no order at all
			seed := r.Uint64()
			less = func(a, b int32) bool { return (uint64(a)*31+uint64(b)*17+seed)%5 < 2 }
		}
		s := make([]int32, n)
		for i := range s {
			s[i] = int32(r.IntN(n))
		}
		want := slices.Clone(s)
		slices.SortStableFunc(want, func(a, b int32) int {
			switch {
			case less(a, b):
				return -1
			case less(b, a):
				return 1
			}
			return 0
		})
		sortStable(s, less)
		if !slices.Equal(s, want) {
			t.Fatalf("round %d: %v, want %v", round, s, want)
		}
	}
}

// sortKeyed gives the order that sortStable gives with the less that
// compares the first keys and then the second: for keys with ties, for
// already sorted and reversed runs, and for keys with NaN, with which
// that less is not transitive.
func TestSortKeyed(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	values := []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1, -1, 2.5}
	var b builder
	for round := range 6000 {
		n := r.IntN(300)
		k, k2 := make([]float64, n), make([]float64, n)
		for i := range k {
			switch round % 4 {
			case 0: // few values, many ties
				k[i], k2[i] = float64(r.IntN(1+n/8)), float64(r.IntN(3))
			case 1: // nearly in order
				k[i], k2[i] = float64(i)+float64(r.IntN(3))-1, 0
			case 2: // in reverse
				k[i], k2[i] = float64(n-i), float64(r.IntN(2))
			default: // the odd values, NaN among them now and then
				k[i], k2[i] = values[r.IntN(len(values))], values[r.IntN(len(values))]
				if r.IntN(4) > 0 && k[i] != k[i] {
					k[i] = 3
				}
				if r.IntN(4) > 0 && k2[i] != k2[i] {
					k2[i] = 3
				}
			}
		}
		s := make([]int32, n)
		for i := range s {
			s[i] = int32(i)
		}
		r.Shuffle(n, func(i, j int) {
			if round%4 == 0 || round%4 == 3 {
				s[i], s[j] = s[j], s[i]
			}
		})
		want := slices.Clone(s)
		sortStable(want, func(a, c int32) bool {
			if k[a] != k[c] {
				return k[a] < k[c]
			}
			return k2[a] < k2[c]
		})
		b.sortKeyed(s, func(e int32) (float64, float64) { return k[e], k2[e] })
		if !slices.Equal(s, want) {
			t.Fatalf("round %d: %v, want %v", round, s, want)
		}
	}
}
