package font

import "encoding/binary"

// The outlines of the glyphs of a TrueType program, as numbers that say
// which glyph of a known font one is (glyphs.go).
//
// A program embedded in a PDF file is mostly a subset: its glyphs are
// numbered anew and lose their names, and their instructions may be
// dropped. Their outlines are those of the font they were taken from.
// The hash of a glyph is taken over what its outline is: the ends of its
// contours and each point, on the curve or not, where it is; for a glyph
// made of others, the hash of each part with where it is put and how it
// is scaled. Not over the bytes, which a subset can write otherwise.

const (
	// maxCompositeDepth bounds the nesting of glyphs made of others.
	maxCompositeDepth = 8
	// maxGlyphPoints bounds the points of one glyph.
	maxGlyphPoints = 1 << 16
)

// glyfTables is what is needed to read the outlines of a program.
type glyfTables struct {
	glyf, loca []byte
	long       bool // loca has 4-byte offsets
	n          int  // glyphs
	// memo holds the hash of each glyph hashed so far, made at the first
	// one: a glyph that is a part of many others is hashed once, so
	// hashing every glyph of a program costs its size, not the product
	// of the parts of its nested glyphs.
	memo []glyphHash
	// read counts the glyphs whose data was read to hash them.
	read int
}

// glyphHash is what is kept of the hash of one glyph.
type glyphHash struct {
	// sum is the hash of the outline, whatever the nesting it is asked
	// for at; 0 for an empty glyph, one that cannot be read, or one made
	// of itself.
	sum uint64
	// levels is how many glyphs made of others are nested in it: 0 for
	// a glyph with an outline of its own.
	levels int32
	// state says whether sum is known (hashDone) or being made
	// (hashOpen), which a glyph met among its own parts is.
	state uint8
}

const (
	hashOpen uint8 = iota + 1
	hashDone
)

func newGlyfTables(tables map[string][]byte) (glyfTables, bool) {
	head, maxp := tables["head"], tables["maxp"]
	t := glyfTables{glyf: tables["glyf"], loca: tables["loca"]}
	if len(head) < 54 || len(maxp) < 6 || t.glyf == nil || t.loca == nil {
		return t, false
	}
	t.long = binary.BigEndian.Uint16(head[50:]) == 1
	t.n = int(binary.BigEndian.Uint16(maxp[4:]))
	return t, true
}

// data returns the bytes of glyph g; nil for an empty glyph or one out
// of the tables.
func (t *glyfTables) data(g int) []byte {
	if g < 0 || g >= t.n {
		return nil
	}
	var lo, hi int
	if t.long {
		if 4*g+8 > len(t.loca) {
			return nil
		}
		lo, hi = int(binary.BigEndian.Uint32(t.loca[4*g:])), int(binary.BigEndian.Uint32(t.loca[4*g+4:]))
	} else {
		if 2*g+4 > len(t.loca) {
			return nil
		}
		lo, hi = 2*int(binary.BigEndian.Uint16(t.loca[2*g:])), 2*int(binary.BigEndian.Uint16(t.loca[2*g+2:]))
	}
	if lo < 0 || hi <= lo || hi > len(t.glyf) {
		return nil
	}
	return t.glyf[lo:hi]
}

// fnv is a 64-bit FNV-1a hash.
type fnv uint64

func newFNV() fnv { return 14695981039346656037 }

func (h *fnv) add(v int) {
	for i := 0; i < 4; i++ {
		*h ^= fnv(byte(v >> (8 * i)))
		*h *= 1099511628211
	}
}

// hash returns the hash of the outline of glyph g, asked for at depth
// levels of nesting; 0 for an empty glyph or one that cannot be read,
// which a glyph whose parts nest past maxCompositeDepth is.
func (t *glyfTables) hash(g, depth int) uint64 {
	if g < 0 || g >= t.n || depth > maxCompositeDepth {
		return 0
	}
	sum, levels := t.outline(g)
	if depth+levels > maxCompositeDepth {
		return 0
	}
	return sum
}

// outline returns the hash of the outline of glyph g of the program, and
// how many glyphs made of others are nested in it. Each glyph is hashed
// once (memo). A glyph that is among its own parts has the hash 0, as
// have the glyphs it is a part of.
func (t *glyfTables) outline(g int) (sum uint64, levels int) {
	if t.memo == nil {
		t.memo = make([]glyphHash, t.n)
	}
	switch m := &t.memo[g]; m.state {
	case hashDone:
		return m.sum, int(m.levels)
	case hashOpen:
		return 0, 0
	}
	t.memo[g].state = hashOpen
	sum, levels = t.outlineOf(g)
	t.memo[g] = glyphHash{sum: sum, levels: int32(levels), state: hashDone}
	return sum, levels
}

// outlineOf is outline for a glyph not hashed yet.
func (t *glyfTables) outlineOf(g int) (sum uint64, levels int) {
	t.read++
	d := t.data(g)
	if len(d) < 10 {
		return 0, 0
	}
	contours := int(int16(binary.BigEndian.Uint16(d)))
	h := newFNV()
	if contours >= 0 {
		h.add('S')
		h.add(contours)
		p := 10
		if contours == 0 || p+2*contours+2 > len(d) {
			return 0, 0
		}
		points := 0
		for i := 0; i < contours; i++ {
			end := int(binary.BigEndian.Uint16(d[p:]))
			p += 2
			h.add(end)
			points = end + 1
		}
		if points > maxGlyphPoints {
			return 0, 0
		}
		p += 2 + int(binary.BigEndian.Uint16(d[p:])) // the instructions
		// The flags, then the x coordinates, then the y ones.
		flags := make([]byte, 0, points)
		for len(flags) < points {
			if p >= len(d) {
				return 0, 0
			}
			f := d[p]
			p++
			n := 1
			if f&8 != 0 {
				if p >= len(d) {
					return 0, 0
				}
				n += int(d[p])
				p++
			}
			for ; n > 0 && len(flags) < points; n-- {
				flags = append(flags, f)
			}
		}
		xs := make([]int, points)
		for axis, short, same := 0, byte(2), byte(16); axis < 2; axis, short, same = axis+1, 4, 32 {
			v := 0
			for i, f := range flags {
				switch {
				case f&short != 0:
					if p >= len(d) {
						return 0, 0
					}
					if f&same != 0 {
						v += int(d[p])
					} else {
						v -= int(d[p])
					}
					p++
				case f&same == 0:
					if p+2 > len(d) {
						return 0, 0
					}
					v += int(int16(binary.BigEndian.Uint16(d[p:])))
					p += 2
				}
				if axis == 0 {
					xs[i] = v
				} else {
					h.add(int(f & 1))
					h.add(xs[i])
					h.add(v)
				}
			}
		}
	} else {
		h.add('C')
		p := 10
		for more := true; more; {
			if p+4 > len(d) {
				return 0, 0
			}
			flags := binary.BigEndian.Uint16(d[p:])
			part, below := uint64(0), 0
			if pg := int(binary.BigEndian.Uint16(d[p+2:])); pg < t.n {
				part, below = t.outline(pg)
			}
			if part == 0 {
				return 0, 0
			}
			levels = max(levels, below+1)
			p += 4
			h.add(int(part))
			h.add(int(part >> 32))
			h.add(int(flags & (0x0002 | 0x0800 | 0x1000))) // offsets or points; how offsets scale
			var a1, a2 int
			if flags&1 != 0 {
				if p+4 > len(d) {
					return 0, 0
				}
				a1, a2 = int(binary.BigEndian.Uint16(d[p:])), int(binary.BigEndian.Uint16(d[p+2:]))
				if flags&2 != 0 {
					a1, a2 = int(int16(a1)), int(int16(a2))
				}
				p += 4
			} else {
				if p+2 > len(d) {
					return 0, 0
				}
				a1, a2 = int(d[p]), int(d[p+1])
				if flags&2 != 0 {
					a1, a2 = int(int8(a1)), int(int8(a2))
				}
				p += 2
			}
			h.add(a1)
			h.add(a2)
			scales := 0
			switch {
			case flags&0x0008 != 0:
				scales = 1
			case flags&0x0040 != 0:
				scales = 2
			case flags&0x0080 != 0:
				scales = 4
			}
			h.add(scales)
			for ; scales > 0; scales-- {
				if p+2 > len(d) {
					return 0, 0
				}
				h.add(int(int16(binary.BigEndian.Uint16(d[p:]))))
				p += 2
			}
			more = flags&0x0020 != 0
		}
	}
	if h == 0 {
		h = 1
	}
	return uint64(h), levels
}

// OutlineHashes returns the hash of the outline of each glyph of a
// TrueType program, 0 for an empty glyph or one that cannot be read; nil
// when it is not a TrueType program. The generator of the table of known
// glyphs uses it (gen/glyphs.go).
func OutlineHashes(program []byte) []uint64 {
	t, ok := newGlyfTables(sfntTables(program))
	if !ok {
		return nil
	}
	out := make([]uint64, t.n)
	for g := range out {
		out[g] = t.hash(g, 0)
	}
	return out
}

// ProgramGlyphs returns what the generator of the table of known glyphs
// reads of a TrueType program: the character of each glyph by its cmap
// (glyphChars), the name of each by its post table, and its GSUB table.
func ProgramGlyphs(program []byte) (chars []rune, names []string, gsub []byte) {
	tables := sfntTables(program)
	chars = glyphChars(tables["cmap"])
	p := readPost(tables["post"])
	names = make([]string, p.n)
	for g := range names {
		names[g] = p.name(g)
	}
	return chars, names, tables["GSUB"]
}
