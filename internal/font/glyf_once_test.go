package font

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

// fanProgram is a program of tops glyphs that are each made of fan parts,
// all the next level's glyph, through levels of such glyphs down to one
// triangle: glyph 0 is empty, glyphs 1 to tops the top level.
func fanProgram(tops, levels, fan int) []byte {
	glyphs := [][]byte{nil}
	comp := func(target int) []byte {
		g := u16s(0xFFFF, 0, 0, 0, 0)
		for k := 0; k < fan; k++ {
			flags := 0x0001 | 0x0002
			if k < fan-1 {
				flags |= 0x0020
			}
			g = append(g, u16s(flags, target, k, 0)...)
		}
		return g
	}
	for i := 0; i < tops; i++ {
		glyphs = append(glyphs, comp(tops+1))
	}
	for l := 2; l <= levels; l++ {
		glyphs = append(glyphs, comp(tops+l))
	}
	glyphs = append(glyphs, triangleShort)
	return glyfProgram(glyphs, true)
}

// A glyph made of others was hashed again for each glyph it is a part
// of, through eight levels: a program of ten glyphs whose glyphs have
// eight parts each read its one outline 8^8 times, and one of many
// glyphs that share their parts did the like for every glyph. Each glyph
// is read once.
func TestCompositeGlyphsAreHashedOnce(t *testing.T) {
	for _, c := range []struct {
		name              string
		tops, levels, fan int
	}{
		{"ten glyphs, four parts each", 1, 8, 4},
		{"ten glyphs, eight parts each", 1, 8, 8},
		{"250 glyphs that share their parts", 250, 8, 3},
		{"1000 glyphs that share their parts", 1000, 8, 3},
	} {
		g, ok := newGlyfTables(sfntTables(fanProgram(c.tops, c.levels, c.fan)))
		if !ok {
			t.Fatal("no tables")
		}
		h := make([]uint64, g.n)
		for gid := range h {
			h[gid] = g.hash(gid, 0)
		}
		if g.n != c.tops+c.levels+1 || h[1] == 0 || h[c.tops] != h[1] || h[len(h)-1] == 0 {
			t.Errorf("%s: %d hashes, the first %x, the last top one %x, the outline %x", c.name, len(h), h[1], h[c.tops], h[len(h)-1])
		}
		if g.read > g.n {
			t.Errorf("%s: %d glyphs were read for the hashes of %d: a glyph is hashed more than once", c.name, g.read, g.n)
		}
	}
	// Nine levels are one too many, as before: the glyph at the top has
	// no hash, the one below it has.
	if h := OutlineHashes(fanProgram(1, 9, 2)); h[1] != 0 || h[2] == 0 {
		t.Errorf("nine levels: %x, eight: %x", h[1], h[2])
	}
}

// hashBefore is the hash as it was made before glyphs were hashed once:
// every part again, to maxCompositeDepth. The hashes must not change:
// the table of known glyphs holds them.
func hashBefore(t *glyfTables, g, depth int) uint64 {
	d := t.data(g)
	if len(d) < 10 || depth > maxCompositeDepth {
		return 0
	}
	contours := int(int16(binary.BigEndian.Uint16(d)))
	h := newFNV()
	if contours >= 0 {
		t2 := glyfTables{glyf: t.glyf, loca: t.loca, long: t.long, n: t.n}
		sum, _ := t2.outlineOf(g) // an outline of its own: no part is asked for
		return sum
	}
	h.add('C')
	p := 10
	for more := true; more; {
		if p+4 > len(d) {
			return 0
		}
		flags := binary.BigEndian.Uint16(d[p:])
		part := hashBefore(t, int(binary.BigEndian.Uint16(d[p+2:])), depth+1)
		if part == 0 {
			return 0
		}
		p += 4
		h.add(int(part))
		h.add(int(part >> 32))
		h.add(int(flags & (0x0002 | 0x0800 | 0x1000)))
		var a1, a2 int
		if flags&1 != 0 {
			if p+4 > len(d) {
				return 0
			}
			a1, a2 = int(binary.BigEndian.Uint16(d[p:])), int(binary.BigEndian.Uint16(d[p+2:]))
			if flags&2 != 0 {
				a1, a2 = int(int16(a1)), int(int16(a2))
			}
			p += 4
		} else {
			if p+2 > len(d) {
				return 0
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
				return 0
			}
			h.add(int(int16(binary.BigEndian.Uint16(d[p:]))))
			p += 2
		}
		more = flags&0x0020 != 0
	}
	if h == 0 {
		h = 1
	}
	return uint64(h)
}

// The hash of every glyph is what it was, in whatever order the glyphs
// are asked for: over programs of random glyphs made of each other, of
// themselves, of glyphs that are not there, of empty and cut ones, and
// nested past the eight levels.
func TestGlyphHashesAreWhatTheyWere(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	simple := [][]byte{nil, triangleLong, triangleShort, triangleOther, triangleLong[:13]}
	nonzero, zero := 0, 0
	for round := 0; round < 400; round++ {
		n := 2 + rng.Intn(40)
		glyphs := make([][]byte, n)
		for i := range glyphs {
			if rng.Intn(3) == 0 {
				glyphs[i] = simple[rng.Intn(len(simple))]
				continue
			}
			g := u16s(0xFFFF, 0, 0, 0, 0)
			parts := 1 + rng.Intn(3)
			for k := 0; k < parts; k++ {
				flags := 0x0001 | 0x0002
				if k < parts-1 {
					flags |= 0x0020
				}
				// Mostly a later glyph, so that chains of many levels
				// form; sometimes any glyph, or one past the last.
				part := i + 1 + rng.Intn(3)
				switch rng.Intn(12) {
				case 0:
					part = rng.Intn(n + 2)
				case 1:
					part = i
				}
				g = append(g, u16s(flags, part, rng.Intn(4), k)...)
			}
			if rng.Intn(20) == 0 {
				g = g[:len(g)-3]
			}
			glyphs[i] = g
		}
		p := glyfProgram(glyphs, round%2 == 0)
		ref, ok := newGlyfTables(sfntTables(p))
		if !ok {
			t.Fatal("no tables")
		}
		want := make([]uint64, n)
		for g := range want {
			want[g] = hashBefore(&ref, g, 0)
			if want[g] != 0 {
				nonzero++
			} else {
				zero++
			}
		}
		got := OutlineHashes(p)
		down, _ := newGlyfTables(sfntTables(p))
		any, _ := newGlyfTables(sfntTables(p))
		order := rng.Perm(n)
		for i := 0; i < n; i++ {
			if got[i] != want[i] {
				t.Fatalf("round %d, glyph %d of %d: %x, was %x", round, i, n, got[i], want[i])
			}
			if g := n - 1 - i; down.hash(g, 0) != want[g] {
				t.Fatalf("round %d, glyph %d of %d, asked for from the last: %x, was %x", round, g, n, down.hash(g, 0), want[g])
			}
			if g := order[i]; any.hash(g, 0) != want[g] {
				t.Fatalf("round %d, glyph %d of %d, asked for in no order: %x, was %x", round, g, n, any.hash(g, 0), want[g])
			}
		}
	}
	if nonzero < 1000 || zero < 1000 {
		t.Errorf("%d glyphs with a hash and %d without: the programs do not try both", nonzero, zero)
	}
}
