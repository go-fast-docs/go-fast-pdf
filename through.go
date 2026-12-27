// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"image"
	"image/color"
	"sync/atomic"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
)

// seenThrough is the picture that drawn makes of samples of 8 bits, gray or
// of red, green and blue, with a mask of one bit a pixel that shows a pixel
// or leaves it out: with no pixels made, for one that is drawn as a layer of
// another (layerOver). The ink of a scanned page is such a picture, of as
// many pixels as the page, of which the mask shows few.
type seenThrough struct {
	s    *samples
	luts [][]uint8 // of each component, what each sample is (deviceTables)
	m    *mask
	w, h int // as many as the finer of the two has (finest)
}

// through returns the picture as a seenThrough, nil for one that is not of
// that kind.
func through(dec [][2]float64, s *samples, cs *colourSpace, stencil bool, m *mask, ow, oh int, t corepicture.Turn) *seenThrough {
	if t != 0 || stencil || pixelByPixel || s.bpc != 8 || !(cs.fam == famGray && s.n == 1 || cs.fam == famRGB && s.n == 3) ||
		m.lut == nil || m.s.bpc != 1 || m.s.n != 1 || len(m.lut) != 2 {
		return nil
	}
	for _, a := range m.lut {
		if a != 0 && a != 255 {
			return nil
		}
	}
	return &seenThrough{s: s, luts: deviceTables(sampleTables(dec, s.n, s.maxValue())), m: m, w: ow, h: oh}
}

func (p *seenThrough) ColorModel() color.Model { return color.NRGBAModel }

func (p *seenThrough) Bounds() image.Rectangle { return image.Rect(0, 0, p.w, p.h) }

func (p *seenThrough) At(x, y int) color.Color {
	at := p.s.data[scaled(y, p.s.height, p.h)*p.s.stride()+scaled(x, p.s.width, p.w)*p.s.n:]
	r, g, b := p.colour(at)
	return color.NRGBA{r, g, b, p.m.lut[p.m.s.at(scaled(x, p.m.s.width, p.w), scaled(y, p.m.s.height, p.h), 0)]}
}

// colour returns the colour of the pixel whose samples src begins with.
func (p *seenThrough) colour(src []byte) (r, g, b uint8) {
	if p.s.n == 1 {
		v := p.luts[0][src[0]]
		return v, v, v
	}
	return p.luts[0][src[0]], p.luts[1][src[1]], p.luts[2][src[2]]
}

// over draws the picture as layerOver does.
func (p *seenThrough) over(pix []byte, w, h, each int, r image.Rectangle, stop *atomic.Bool) bool {
	x0, x1 := max(r.Min.X, 0), min(r.Max.X, w)
	if x0 >= x1 {
		return true
	}
	rw, rh := r.Dx(), r.Dy()
	mask, flip := &p.m.s, byte(0)
	switch {
	case p.m.lut[0] == p.m.lut[1] && p.m.lut[0] == 0:
		return true // it shows nothing
	case p.m.lut[0] == 255:
		flip = 0xFF // a bit of 0 shows
	}
	always := p.m.lut[0] == p.m.lut[1]
	// Of each column drawn, where its colour is in a row of the samples and
	// its column of the mask.
	type column struct{ col, mask int32 }
	columns := make([]column, x1-x0)
	same := true // the mask has a column for each
	for i := range columns {
		x := scaled(x0+i-r.Min.X, p.w, rw)
		columns[i] = column{int32(scaled(x, p.s.width, p.w) * p.s.n), int32(scaled(x, mask.width, p.w))}
		same = same && columns[i].mask == columns[0].mask+int32(i)
	}
	for y := max(r.Min.Y, 0); y < min(r.Max.Y, h); y++ {
		if stopped(stop) {
			return false
		}
		sy := scaled(y-r.Min.Y, p.h, rh)
		src := p.s.data[scaled(sy, p.s.height, p.h)*p.s.stride():]
		bits := mask.data[scaled(sy, mask.height, p.h)*mask.stride():][:mask.stride()]
		row := pix[(y*w+x0)*each:][:len(columns)*each]
		for i := 0; i < len(columns); i++ {
			c := columns[i]
			b := bits[c.mask>>3] ^ flip
			if always {
				b = 0xFF
			}
			if b == 0 && same {
				i += 7 - int(c.mask&7) // to the next byte of the mask
				continue
			}
			if b>>(7-c.mask&7)&1 == 0 {
				continue
			}
			cr, cg, cb := p.colour(src[c.col:])
			if each == 1 {
				row[i] = brightness(cr, cg, cb)
				continue
			}
			d := row[4*i : 4*i+3 : 4*i+3]
			d[0], d[1], d[2] = cr, cg, cb
		}
	}
	return true
}

// brightness is that of a colour, for a gray picture.
func brightness(r, g, b uint8) uint8 {
	if r == g && g == b {
		return r
	}
	return uint8((299*uint32(r) + 587*uint32(g) + 114*uint32(b) + 500) / 1000)
}
