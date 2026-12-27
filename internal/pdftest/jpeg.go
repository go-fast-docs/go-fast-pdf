// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package pdftest

// JPEG describes a JPEG made for a test: baseline or progressive, of one
// to four components, each block of 8 by 8 pixels of one colour. What
// image/jpeg does not write: four components, three that are no YCbCr,
// any marker or none, more scans than are needed.
type JPEG struct {
	Width, Height int
	// Components is their number, and At the components of the pixel at
	// x, y, the first of its block, as the data is to hold them.
	Components int
	At         func(x, y int) [4]uint8
	// IDs names the components; "\x01\x02\x03\x04" if empty.
	IDs string
	// JFIF writes JFIF's marker and Adobe, when it is not nil, Adobe's
	// with the transformation it holds.
	JFIF  bool
	Adobe *byte
	// Progressive writes the DC coefficients in one scan and the AC
	// coefficients of the first component, all 0, in Scans more.
	Progressive bool
	Scans       int
	// NoEnd leaves out the marker of the end.
	NoEnd bool
}

// Adobe returns what JPEG.Adobe takes.
//
//go:fix inline
func Adobe(transform byte) *byte { return new(transform) }

// Bytes returns the JPEG.
func (j JPEG) Bytes() []byte {
	n := j.Components
	ids := j.IDs
	if ids == "" {
		ids = "\x01\x02\x03\x04"
	}
	out := []byte{0xFF, 0xD8}
	segment := func(marker byte, p ...byte) {
		out = append(out, 0xFF, marker, byte((len(p)+2)>>8), byte(len(p)+2))
		out = append(out, p...)
	}
	if j.JFIF {
		segment(0xE0, []byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")...)
	}
	if j.Adobe != nil {
		segment(0xEE, append([]byte("Adobe\x00\x64\x00\x00\x00\x00"), *j.Adobe)...)
	}
	quant := make([]byte, 65)
	for i := range quant[1:] {
		quant[1+i] = 1
	}
	segment(0xDB, quant...)
	sof := byte(0xC0)
	if j.Progressive {
		sof = 0xC2
	}
	frame := []byte{8, byte(j.Height >> 8), byte(j.Height), byte(j.Width >> 8), byte(j.Width), byte(n)}
	for c := range n {
		frame = append(frame, ids[c], 0x11, 0)
	}
	segment(sof, frame...)
	// The DC table: the twelve sizes, each a code of four bits, itself.
	// The AC table: the end of the block, a 0.
	dc := append([]byte{0x00, 0, 0, 0, 12}, make([]byte, 12)...)
	segment(0xC4, append(dc, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)...)
	ac := append([]byte{0x10, 1}, make([]byte, 15)...)
	segment(0xC4, append(ac, 0)...)

	var acc uint32
	var bits int
	put := func(v uint32, n int) {
		acc, bits = acc<<n|v&(1<<n-1), bits+n
		for bits >= 8 {
			b := byte(acc >> (bits - 8))
			if out = append(out, b); b == 0xFF {
				out = append(out, 0)
			}
			bits -= 8
		}
	}
	flush := func() {
		if bits > 0 {
			put(0xFF, 8-bits)
		}
	}
	sos := []byte{byte(n)}
	for c := range n {
		sos = append(sos, ids[c], 0)
	}
	if j.Progressive {
		segment(0xDA, append(sos, 0, 0, 0)...)
	} else {
		segment(0xDA, append(sos, 0, 63, 0)...)
	}
	var last [4]int
	for y := 0; y < j.Height; y += 8 {
		for x := 0; x < j.Width; x += 8 {
			at := j.At(x, y)
			for c := range n {
				v := 8 * (int(at[c]) - 128)
				d := v - last[c]
				last[c] = v
				size, m := 0, max(d, -d)
				for m>>size != 0 {
					size++
				}
				put(uint32(size), 4)
				if d < 0 {
					d += 1<<size - 1
				}
				put(uint32(d), size)
				if !j.Progressive {
					put(0, 1)
				}
			}
		}
	}
	flush()
	for range j.Scans {
		segment(0xDA, 1, ids[0], 0, 1, 63, 0)
		for range (j.Width + 7) / 8 * ((j.Height + 7) / 8) {
			put(0, 1)
		}
		flush()
	}
	if !j.NoEnd {
		out = append(out, 0xFF, 0xD9)
	}
	return out
}
