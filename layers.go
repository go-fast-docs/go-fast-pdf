// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"image"
	"image/color"
	"sync/atomic"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Pictures whose mask has more pixels than they have.
//
// A scanned page is often stored in layers: the paper, and the ink as a
// picture of few pixels, or of one colour, whose mask holds the letters at
// the full resolution of the scan. Other programs write text so too, as a
// picture of two by two pixels with a mask of a thousand. What is to be
// read there is in the mask. So the picture is made with as many columns
// as the finer of the two has, and as many rows; its colours are
// repeated, and its mask is as it is.
//
// The mask is samples, whatever they were decoded from (readMask).

// finest returns the size that a picture of w by h pixels is given with a
// mask of mw by mh: w and h where the mask has no more of either, or where
// the pixels made would pass the bounds on one picture. It follows from
// the dictionaries.
func finest(w, h, mw, mh int) (int, int) {
	ow, oh := max(w, mw), max(h, mh)
	if px := int64(ow) * int64(oh); px > maxImagePixels || layerBytes(w, h, ow, oh) > corepicture.MaxBytes {
		return w, h
	}
	return ow, oh
}

// shownSize returns the size of the picture that is made of an image of w
// by h pixels, with its mask (finest).
func shownSize(f *file.File, xobj syntax.Value, w, h int) (int, int) {
	if v := f.Resolve(xobj.Get("ImageMask")); v.Kind == syntax.Bool && v.N != 0 {
		return w, h // a stencil has no mask
	}
	if mw, mh, ok := maskSize(f, xobj); ok && w > 0 && h > 0 {
		return finest(w, h, mw, mh)
	}
	return w, h
}

// layerBytes is what layered takes: the colours of w by h pixels, with
// their alpha, and the picture.
func layerBytes(w, h, ow, oh int) int64 {
	return 5*int64(w)*int64(h) + 4*int64(ow)*int64(oh)
}

// oneColour reports whether all the pixels of an image have the same
// samples, by the bytes of its rows; stop ends it at the next row.
func (s *samples) oneColour(stop *atomic.Bool) bool {
	// Eight pixels take as many bytes as one takes bits, so the bytes of a
	// row repeat after that many, and end where the last pixel does.
	size, stride := s.n*s.bpc, s.stride()
	whole, last := s.width*size/8, byte(0)
	if over := s.width * size % 8; over > 0 {
		last = 0xFF << (8 - over)
	}
	first := s.data[:stride]
	eight := make([]byte, size)
	for i := range 8 * size {
		from := i % size
		eight[i/8] |= first[from/8] << (from % 8) >> 7 << (7 - i%8)
	}
	n := min(size, whole)
	if !bytes.Equal(first[:n], eight[:n]) || !bytes.Equal(first[n:whole], first[:whole-n]) ||
		last != 0 && (first[whole]^eight[whole%size])&last != 0 {
		return false
	}
	for y := 1; y < s.height; y++ {
		row := s.data[y*stride:][:stride]
		if stopped(stop) || !bytes.Equal(row[:whole], first[:whole]) || last != 0 && (row[whole]^first[whole])&last != 0 {
			return false
		}
	}
	return true
}

// inked is the picture of one colour with the mask m, in the position t:
// the samples of the mask, whose values are the colour, more and less
// opaque (a palette). No pixels are made.
func inked(c color.NRGBA, m *mask, t corepicture.Turn) *sampleImage {
	pal := make(color.Palette, len(m.lut))
	for v, a := range m.lut {
		pal[v] = color.NRGBA{c.R, c.G, c.B, a}
	}
	return &sampleImage{s: &m.s, pal: pal, t: t}
}

// layered returns the picture of the colours col, as they are stored, with
// the mask m, of ow by oh pixels (finest), in the position t. Each pixel
// has the colour of the one of col that it lies in: between the colours
// the letters of scans look the same, and the PNG is two and a half times
// as large. It looks at nothing of the file, and ends with errStopped at
// the next row once stop holds true.
func layered(col *image.NRGBA, m *mask, ow, oh int, t corepicture.Turn, stop *atomic.Bool) (*image.NRGBA, error) {
	w, h := col.Rect.Dx(), col.Rect.Dy()
	sw, sh := t.Size(ow, oh)
	img := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	first, right, down := t.Steps(ow, oh)
	step := 4 * right
	// Of each column of the picture, where its colour is in a row of col,
	// and its column of the mask.
	type column struct{ col, mask int }
	columns := make([]column, ow)
	for x := range columns {
		columns[x] = column{4 * scaled(x, w, ow), scaled(x, m.s.width, ow)}
	}
	for y := range oh {
		if stopped(stop) {
			return nil, errStopped
		}
		src := col.Pix[scaled(y, h, oh)*col.Stride:][:4*w]
		my := scaled(y, m.s.height, oh)
		at := 4 * (first + y*down)
		for _, c := range columns {
			p, d := src[c.col:][:3], img.Pix[at:at+4:at+4]
			d[0], d[1], d[2], d[3] = p[0], p[1], p[2], m.lut[m.s.at(c.mask, my, 0)]
			at += step
		}
	}
	return img, nil
}
