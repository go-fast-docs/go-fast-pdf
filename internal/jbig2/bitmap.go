// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import "encoding/binary"

// bitmap is a picture of one bit a pixel, 1 for black: rows of whole
// words of 64 bits, the first pixel in the high bit of the first byte.
// The bits after the last pixel of a row are 0.
type bitmap struct {
	w, h   int
	stride int // the bytes of a row
	pix    []byte
}

// strideOf is the bytes of a row of w pixels.
func strideOf(w int) int { return (w + 63) / 64 * 8 }

// row returns row y, nil for one above or below the picture.
func (b *bitmap) row(y int) []byte {
	if y < 0 || y >= b.h {
		return nil
	}
	return b.pix[y*b.stride : (y+1)*b.stride]
}

// at returns the 64 pixels of a row from pixel x on, the first in the
// high bit. Those outside the row are 0.
func at(row []byte, x int) uint64 {
	if x < 0 {
		if x <= -64 || len(row) < 8 {
			return 0
		}
		return binary.BigEndian.Uint64(row) >> uint(-x)
	}
	i, s := x/64*8, uint(x%64)
	if i+8 > len(row) {
		return 0
	}
	v := binary.BigEndian.Uint64(row[i:]) << s
	if i+16 <= len(row) {
		v |= binary.BigEndian.Uint64(row[i+8:]) >> (64 - s)
	}
	return v
}

// fill sets every pixel to 1. A page that is smaller than its picture has
// bytes to the right of it and below it, which stay as they are.
func (d *budget) fill(b *bitmap) error {
	if b.w == 0 {
		return nil
	}
	for y := 0; y < b.h; y++ {
		if err := d.work(int64(b.stride)/8 + 4); err != nil {
			return err
		}
		row := b.row(y)
		for i := 0; i < (b.w+63)/64; i++ {
			v := ^uint64(0)
			if left := b.w - 64*i; left < 64 {
				v <<= 64 - left
			}
			binary.BigEndian.PutUint64(row[8*i:], v)
		}
	}
	return nil
}

// clear sets the rows from y0 to y1 to 0.
func (b *bitmap) clear(y0, y1 int) { clear(b.pix[y0*b.stride : y1*b.stride]) }

// operator is how the pixels of a picture are put on those of another.
type operator byte

const (
	opOr operator = iota
	opAnd
	opXor
	opXnor
	opReplace
)

// draw puts the first rows rows of src on dst, its top left pixel at
// x, y. What falls outside dst is left out.
func (b *budget) draw(dst, src *bitmap, x, y int64, rows int, op operator) error {
	x0, x1 := max(x, 0), min(x+int64(src.w), int64(dst.w))
	y0, y1 := max(y, 0), min(y+int64(rows), int64(dst.h))
	if x0 >= x1 || y0 >= y1 {
		return nil
	}
	// Within dst, which an int counts; and so is what is taken off x and
	// y to have a place in src.
	first, last := int(x0/64), int((x1-1)/64)
	head := ^uint64(0) >> uint(x0%64)
	tail := ^uint64(0) << uint(63-(x1-1)%64)
	// Paid for in steps of many rows or one long one.
	words := last - first + 1
	step := max(1<<14/words, 1)
	for dy := int(y0); dy < int(y1); dy++ {
		if done := dy - int(y0); done%step == 0 {
			if err := b.work(int64(min(step, int(y1)-dy)) * int64(2*words+2)); err != nil {
				return err
			}
		}
		d := dst.row(dy)
		s := src.row(int(int64(dy) - y))
		for i := first; i <= last; i++ {
			mask := ^uint64(0)
			if i == first {
				mask = head
			}
			if i == last {
				mask &= tail
			}
			w := d[8*i : 8*i+8]
			old := binary.BigEndian.Uint64(w)
			v := at(s, int(int64(i)*64-x))
			switch op {
			case opOr:
				v |= old
			case opAnd:
				v &= old
			case opXor:
				v ^= old
			case opXnor:
				v = ^(v ^ old)
			}
			binary.BigEndian.PutUint64(w, old&^mask|v&mask)
		}
	}
	return nil
}

// columns copies the columns of src from x on into dst, which is as high.
func (b *budget) columns(dst, src *bitmap, x int) error {
	if dst.stride == 0 {
		return nil // rows without pixels, of which there can be many
	}
	for y := 0; y < dst.h; y++ {
		if err := b.work(int64(dst.stride)/4 + 2); err != nil {
			return err
		}
		d, s := dst.row(y), src.row(y)
		for i := 0; i < dst.stride; i += 8 {
			v := at(s, x+8*i)
			if left := dst.w - 8*i; left < 64 {
				v &= ^uint64(0) << (64 - left)
			}
			binary.BigEndian.PutUint64(d[i:], v)
		}
	}
	return nil
}
