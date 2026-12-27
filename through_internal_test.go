// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"image"
	"math/rand/v2"
	"sync/atomic"
	"testing"
)

// TestSeenThrough: ink drawn through its mask with no pixels made gives the
// page the pixels that it has where the ink is made a picture first, for ink
// and masks of any sizes, wherever they lie, on paper in colour and in gray.
func TestSeenThrough(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var stop atomic.Bool
	noise := func(n int, empty bool) []byte {
		out := make([]byte, n)
		for i := range out {
			if !empty || r.IntN(4) == 0 {
				out[i] = byte(r.Uint32())
			}
		}
		return out
	}
	luts := [][]uint8{{0, 255}, {255, 0}, {0, 0}, {255, 255}}
	drew := 0
	for i := range 3000 {
		cs, n := colourSpace{fam: famGray, n: 1}, 1
		if i%2 == 0 {
			cs, n = colourSpace{fam: famRGB, n: 3}, 3
		}
		s := samples{width: 1 + r.IntN(40), height: 1 + r.IntN(20), bpc: 8, n: n}
		s.data = noise(s.stride()*s.height, false)
		m := mask{s: samples{width: 1 + r.IntN(70), height: 1 + r.IntN(30), bpc: 1, n: 1}, lut: luts[r.IntN(2)]}
		if i%50 == 0 {
			m.lut = luts[2+r.IntN(2)]
		}
		if i%3 == 0 {
			m.s.width, m.s.height = s.width, s.height
		}
		m.s.data = noise(m.s.stride()*m.s.height, m.lut[0] == 0)
		dec := [][2]float64{{0, 1}, {1, 0}, {0.1, 0.8}}[:n]
		ow, oh := finest(s.width, s.height, m.s.width, m.s.height)
		w, h, each := 1+r.IntN(90), 1+r.IntN(50), 1+3*r.IntN(2)
		at := image.Rect(0, 0, ow, oh)
		if i%4 != 0 {
			at = image.Rect(0, 0, 1+r.IntN(100), 1+r.IntN(60))
		}
		at = at.Add(image.Pt(r.IntN(30)-15, r.IntN(30)-15))
		got := noise(w*h*each, false)
		for k := 3; k < len(got) && each == 4; k += 4 {
			got[k] = 255 // a page is opaque
		}
		want := bytes.Clone(got)
		for layer, pix := range map[bool][]byte{true: got, false: want} {
			img, err := drawn(layer, dec, &s, &cs, false, &m, ow, oh, 0, nil, &stop)
			if err != nil {
				t.Fatal(err)
			}
			if p, ok := img.(*seenThrough); ok != layer {
				t.Fatalf("%d: a layer: %v, and it is a %T", i, layer, img)
			} else if ok && i%10 == 0 {
				other, err := drawn(false, dec, &s, &cs, false, &m, ow, oh, 0, nil, &stop)
				if err != nil {
					t.Fatal(err)
				}
				for y := range oh {
					for x := range ow {
						if p.At(x, y) != other.At(x, y) {
							t.Fatalf("%d: pixel %d, %d is %v, want %v", i, x, y, p.At(x, y), other.At(x, y))
						}
					}
				}
			}
			before := bytes.Clone(pix)
			if !layerOver(pix, w, h, each, at, img, false, [3]uint8{}, &stop) {
				t.Fatal("stopped")
			}
			if !bytes.Equal(before, pix) {
				drew++
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%d: %d by %d samples of %d, mask %d by %d %v, %d by %d, at %v on %d by %d of %d: other pixels", i, s.width, s.height, n, m.s.width, m.s.height, m.lut, ow, oh, at, w, h, each)
		}
	}
	if drew < 3000 {
		t.Errorf("only %d of 6000 drew anything", drew)
	}
	stop.Store(true)
	p := &seenThrough{s: &samples{data: []byte{1}, width: 1, height: 1, bpc: 8, n: 1}, luts: [][]uint8{make([]uint8, 256)},
		m: &mask{s: samples{data: []byte{0}, width: 1, height: 1, bpc: 1, n: 1}, lut: []uint8{255, 0}}, w: 1, h: 1}
	if p.over(make([]byte, 1), 1, 1, 1, image.Rect(0, 0, 1, 1), &stop) {
		t.Error("it is drawn after it was stopped")
	}
}
