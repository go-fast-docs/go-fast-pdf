// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The boxes of a JP2 or JPX file around the codestream (Annex I, and
// Annex M of ITU-T T.801 for the colour spaces that only JPX has).

// file is what the boxes say.
type file struct {
	code    []byte // the codestream
	space   Space
	palette *palette
	mapping []mapped  // nil when each component is a channel
	defs    []chanDef // nil when all channels are colours, in order
}

// palette is of the Palette box: n entries of some columns.
type palette struct {
	n       int
	depths  []int
	signed  []bool
	entries []int32 // entry after entry
}

// mapped is a channel of the Component Mapping box: a component, as it
// is (column -1) or through a column of the palette.
type mapped struct{ comp, column int }

// chanDef is a description of the Channel Definition box.
type chanDef struct{ channel, kind, assoc int }

// What the limit counts for a mapped and for a chanDef.
const (
	mappedCost = 16
	defCost    = 24
)

// box reads the header of the box that data begins with.
func box(data []byte) (kind, body, rest []byte, ok bool) {
	if len(data) < 8 {
		return nil, nil, nil, false
	}
	size, head := uint64(binary.BigEndian.Uint32(data)), 8
	kind = data[4:8]
	switch {
	case size == 1 && len(data) >= 16:
		size, head = binary.BigEndian.Uint64(data[8:]), 16
	case size == 0:
		size = uint64(len(data))
	}
	if size < uint64(head) {
		return nil, nil, nil, false
	}
	// A box cut short is read as far as it goes.
	end := int(min(size, uint64(len(data))))
	return kind, data[head:end], data[end:], true
}

// readFile finds the codestream, and reads the first JP2 Header box before
// it.
func readFile(d *decoder, data []byte) (*file, error) {
	f := &file{}
	if len(data) >= 4 && be16(data) == markSOC && be16(data[2:]) == markSIZ {
		f.code = data
		return f, nil
	}
	header := false
	for rest := data; ; {
		if err := d.tick(); err != nil {
			return nil, err
		}
		kind, body, next, ok := box(rest)
		if !ok {
			return nil, fmt.Errorf("%w: no codestream", ErrDamaged)
		}
		rest = next
		switch string(kind) {
		case "jp2h":
			if header {
				break // there is to be one
			}
			header = true
			if err := f.readHeader(d, body); err != nil {
				return nil, err
			}
		case "jp2c":
			f.code = body
			return f, nil
		}
	}
}

// readHeader reads the JP2 Header box.
func (f *file) readHeader(d *decoder, data []byte) error {
	best := 0
	for len(data) > 0 {
		if err := d.tick(); err != nil {
			return err
		}
		kind, body, next, ok := box(data)
		if !ok {
			break
		}
		data = next
		switch string(kind) {
		case "colr":
			f.readColour(body, &best)
		case "pclr":
			if f.palette != nil {
				break
			}
			if err := f.readPalette(d, body); err != nil {
				return err
			}
		case "cmap":
			n := min(len(body)/4, maxComponents)
			if f.mapping != nil || n == 0 {
				break
			}
			if err := d.take(int64(n) * mappedCost); err != nil {
				return err
			}
			f.mapping = make([]mapped, 0, n)
			for ; len(f.mapping) < n; body = body[4:] {
				m := mapped{comp: be16(body), column: -1}
				if body[2] == 1 {
					m.column = int(body[3])
				}
				f.mapping = append(f.mapping, m)
			}
		case "cdef":
			n := min((len(body)-2)/6, maxComponents)
			if f.defs != nil || n <= 0 {
				break
			}
			if err := d.take(int64(n) * defCost); err != nil {
				return err
			}
			f.defs = make([]chanDef, 0, n)
			for body = body[2:]; len(f.defs) < n; body = body[6:] {
				f.defs = append(f.defs, chanDef{be16(body), be16(body[2:]), be16(body[4:])})
			}
		}
	}
	if f.palette == nil {
		f.mapping = nil // the one is not to be there without the other
	}
	return nil
}

// readColour reads a Colour Specification box. Of several, the one is
// taken that this package knows, with the highest precedence, of those
// with the best approximation, and of those the first; best is the one so
// far.
func (f *file) readColour(b []byte, best *int) {
	if len(b) < 3 {
		return
	}
	rank := (int(int8(b[1]))+128)<<8 | 255 - int(b[2]) + 1
	if rank <= *best {
		return
	}
	space := SpaceUnknown
	switch b[0] {
	case 1:
		if len(b) < 7 {
			return
		}
		switch binary.BigEndian.Uint32(b[3:]) {
		case 0:
			space = SpaceBlack
		case 12:
			space = SpaceCMYK
		case 14:
			space = SpaceLab
		case 15, 17:
			space = SpaceGray
		case 16:
			space = SpaceRGB
		case 18:
			space = SpaceYCC
		}
	case 2, 3:
		// Of an ICC profile, the colour space of the data is read.
		if len(b) < 3+20 {
			return
		}
		switch string(b[3+16 : 3+20]) {
		case "GRAY":
			space = SpaceGray
		case "RGB ":
			space = SpaceRGB
		case "CMYK":
			space = SpaceCMYK
		case "Lab ":
			space = SpaceLab
		}
	}
	if space != SpaceUnknown {
		f.space, *best = space, rank
	}
}

func (f *file) readPalette(d *decoder, b []byte) error {
	bad := fmt.Errorf("%w: the palette", ErrDamaged)
	if len(b) < 3 {
		return bad
	}
	p := &palette{n: be16(b)}
	columns := int(b[2])
	if p.n == 0 || p.n > 1024 || columns == 0 || len(b) < 3+columns {
		return bad
	}
	size := 0
	for _, v := range b[3:][:columns] {
		depth := int(v&0x7F) + 1
		if depth > 16 {
			return errUnsupported("a palette of %d bits", depth)
		}
		p.depths, p.signed = append(p.depths, depth), append(p.signed, v&0x80 != 0)
		size += (depth + 7) / 8
	}
	b = b[3+columns:]
	if len(b) < size*p.n {
		return bad
	}
	if err := d.take(int64(p.n*columns) * 4); err != nil {
		return err
	}
	p.entries = make([]int32, 0, p.n*columns)
	r := bytes.NewReader(b)
	for range p.n {
		for c, depth := range p.depths {
			v := int32(0)
			for range (depth + 7) / 8 {
				x, _ := r.ReadByte()
				v = v<<8 | int32(x)
			}
			v &= 1<<depth - 1
			if p.signed[c] {
				v ^= 1 << (depth - 1) // moved up by half of the range
			}
			p.entries = append(p.entries, v)
		}
	}
	f.palette = p
	return nil
}
