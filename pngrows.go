// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"math/bits"
	"sync"
	"sync/atomic"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
)

// sampleImage is an image of one component of up to 8 bits and no mask
// whose samples are the indices of its palette, as they are: the PNG
// rows of a palette image are packed as the samples of a PDF image are.
// writeSamplePNG writes it from the rows; png.Encoder, through
// ColorIndexAt, writes the same bytes pixel by pixel.
type sampleImage struct {
	s   *samples
	pal color.Palette
	t   corepicture.Turn // the position it is shown in
}

func (m *sampleImage) ColorModel() color.Model { return m.pal }

func (m *sampleImage) Bounds() image.Rectangle {
	w, h := m.t.Size(m.s.width, m.s.height)
	return image.Rect(0, 0, w, h)
}

func (m *sampleImage) At(x, y int) color.Color { return m.pal[m.ColorIndexAt(x, y)] }

func (m *sampleImage) ColorIndexAt(x, y int) uint8 {
	x, y = m.t.From(x, y, m.s.width, m.s.height)
	return uint8(m.s.at(x, y, 0))
}

// rowsAtOnce is how many rows of a picture are made, and compressed, at a
// time: where they are columns of the file's, its rows are gone through once
// for all of them.
const rowsAtOnce = 8

// fill writes rows of the image shown, from y on, into dst: each of size
// bytes, of which the first is left as it is, with the samples packed as the
// file's are. The bits after the last are not cleared.
func (m *sampleImage) fill(dst []byte, size, y int) {
	if m.t&corepicture.Swap == 0 {
		for ; len(dst) > 0; dst, y = dst[size:], y+1 {
			m.row(dst[1:size], y)
		}
		return
	}
	// Columns of the file's: the same bits of a byte of each row.
	s, n := m.s, len(dst)/size
	_, r := m.t.From(0, y, s.width, s.height)
	_, end := m.t.From(s.height-1, y, s.width, s.height)
	at, step := r*s.stride(), s.stride()
	if end < r {
		step = -step
	}
	var col, shift [rowsAtOnce]int
	for i := range n {
		c, _ := m.t.From(0, y+i, s.width, s.height)
		col[i], shift[i] = c*s.bpc/8, 8-s.bpc-c*s.bpc%8
	}
	mask, over := byte(1<<s.bpc-1), 0
	var acc [rowsAtOnce]byte
	for x := range s.height {
		for i := range n {
			acc[i] = acc[i]<<s.bpc | s.data[at+col[i]]>>(shift[i]&7)&mask
		}
		at += step
		if over = (x + 1) * s.bpc % 8; over == 0 {
			for i := range n {
				dst[i*size+1+x*s.bpc/8] = acc[i]
			}
		}
	}
	if over > 0 {
		for i := range n {
			dst[i*size+size-1] = acc[i] << (8 - over)
		}
	}
}

// row is fill for one row of a picture whose rows are the file's.
func (m *sampleImage) row(dst []byte, y int) {
	s := m.s
	if m.t&corepicture.Up != 0 {
		y = s.height - 1 - y
	}
	stride := s.stride()
	src := s.data[y*stride : (y+1)*stride]
	if m.t&corepicture.Left == 0 {
		copy(dst, src)
		return
	}
	// Backwards: the bytes, and the samples in each. The bits that came
	// after the last sample are then before the first.
	for i, b := range src {
		switch s.bpc {
		case 1:
			b = bits.Reverse8(b)
		case 2:
			b = b<<6 | b<<2&0x30 | b>>2&0x0C | b>>6
		case 4:
			b = b<<4 | b>>4
		}
		dst[stride-1-i] = b
	}
	if over := 8*stride - s.width*s.bpc; over > 0 {
		for i := range dst {
			dst[i] <<= over
			if i+1 < len(dst) {
				dst[i] |= dst[i+1] >> (8 - over)
			}
		}
	}
}

// rows reports whether the samples are rows that writeSamplePNG can
// write without making pixels of them: of the depth at which png.Encoder writes the
// palette, and all there.
func (m *sampleImage) rows() bool {
	s := m.s
	depth := 8
	switch n := len(m.pal); {
	case n <= 2:
		depth = 1
	case n <= 4:
		depth = 2
	case n <= 16:
		depth = 4
	}
	return s.n == 1 && s.bpc == depth && len(m.pal) <= 256 && s.width > 0 && s.height > 0 &&
		int64(len(s.data)) >= int64(s.stride())*int64(s.height)
}

// pngRows are the buffers of writeSamplePNG, kept for the next image as
// png.Encoder keeps its own.
type pngRows struct {
	zw  *zlib.Writer
	bw  *bufio.Writer
	row []byte
}

var pngRowsPool sync.Pool

// writeSamplePNG writes m to out as png.Encoder writes it: the header,
// the palette (and its transparency), the rows of the samples behind a
// filter byte of none, compressed at the default level
// into IDAT chunks of up to 32 KiB, and the end. m.rows() must be true. It
// ends with errStopped within rowsAtOnce rows once stop holds true.
func writeSamplePNG(out *bytes.Buffer, m *sampleImage, stop *atomic.Bool) error {
	s := m.s
	w, h := m.t.Size(s.width, s.height)
	out.WriteString("\x89PNG\r\n\x1a\n")
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(h))
	ihdr[8] = byte(s.bpc)
	ihdr[9] = 3 // a palette
	writePNGChunk(out, "IHDR", ihdr[:])
	var plte [3 * 256]byte
	var trns [256]byte
	last := -1
	for i, c := range m.pal {
		c1 := color.NRGBAModel.Convert(c).(color.NRGBA)
		plte[3*i], plte[3*i+1], plte[3*i+2] = c1.R, c1.G, c1.B
		if c1.A != 0xff {
			last = i
		}
		trns[i] = c1.A
	}
	writePNGChunk(out, "PLTE", plte[:3*len(m.pal)])
	if last != -1 {
		writePNGChunk(out, "tRNS", trns[:1+last])
	}

	b, _ := pngRowsPool.Get().(*pngRows)
	if b == nil {
		b = &pngRows{bw: bufio.NewWriterSize(idatWriter{out}, 1<<15)}
		b.zw, _ = zlib.NewWriterLevel(b.bw, zlib.DefaultCompression)
	} else {
		b.bw.Reset(idatWriter{out})
		b.zw.Reset(b.bw)
	}
	defer func() {
		b.bw.Reset(nil) // it would keep out, the image's PNG, while it waits
		if w > widePNG {
			b.row = nil
		}
		pngRowsPool.Put(b)
	}()
	size := 1 + (w*s.bpc+7)/8
	if cap(b.row) < rowsAtOnce*size {
		b.row = make([]byte, rowsAtOnce*size)
	}
	rows := b.row[:rowsAtOnce*size]
	for y := range rowsAtOnce {
		rows[y*size] = 0 // the filter: none
	}
	// The bits after the last pixel of a row are 0, whatever the PDF
	// has there.
	pad := byte(0xff)
	if r := w * s.bpc % 8; r != 0 {
		pad = 0xff << (8 - r)
	}
	for y := 0; y < h; y += rowsAtOnce {
		if stopped(stop) {
			return errStopped
		}
		rows := rows[:min(rowsAtOnce, h-y)*size]
		m.fill(rows, size, y)
		for end := size - 1; end < len(rows); end += size {
			rows[end] &= pad
		}
		if _, err := b.zw.Write(rows); err != nil {
			return err
		}
	}
	if err := b.zw.Close(); err != nil {
		return err
	}
	if err := b.bw.Flush(); err != nil {
		return err
	}
	writePNGChunk(out, "IEND", nil)
	return nil
}

// idatWriter writes each write as an IDAT chunk.
type idatWriter struct{ out *bytes.Buffer }

func (w idatWriter) Write(p []byte) (int, error) {
	writePNGChunk(w.out, "IDAT", p)
	return len(p), nil
}

func writePNGChunk(out *bytes.Buffer, name string, data []byte) {
	var head [8]byte
	binary.BigEndian.PutUint32(head[:4], uint32(len(data)))
	copy(head[4:], name)
	out.Write(head[:])
	out.Write(data)
	crc := crc32.Update(crc32.ChecksumIEEE(head[4:8]), crc32.IEEETable, data)
	var foot [4]byte
	binary.BigEndian.PutUint32(foot[:], crc)
	out.Write(foot[:])
}
