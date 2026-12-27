// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The streams of testdata/ref are of the encoder of these tests, and beside
// each is what another decoder makes of it, OpenJPEG but for one. That tests what the encoder has from
// the decoder, where both would be wrong alike: the places of tiles, bands
// and precincts, the order of the packets, and which header holds.

// A coding style of a component, as COD and COC have it, for the tiles of
// references.
func codeOf(levels, xcb, ycb int, style uint8, reversible bool, precincts ...byte) buffer {
	b := buffer{byte(levels), byte(xcb - 2), byte(ycb - 2), style, byte(btoi(reversible))}
	return append(b, precincts...)
}

// cod is a COD marker segment, and coc a COC one.
func cod(order, layers int, transform bool, style buffer) (b buffer) {
	b.segment(markCOD, append(buffer{byte(btoi(len(style) > 5)), byte(order), 0, byte(layers), byte(btoi(transform))}, style...))
	return b
}

func coc(c int, style buffer) (b buffer) {
	b.segment(markCOC, append(buffer{byte(c), byte(btoi(len(style) > 5))}, style...))
	return b
}

// quant is a QCD marker segment, or the QCC one of component c: reversible
// steps, with exponents for that many levels from exp.
func quant(c, guard, levels, exp int) (b buffer) {
	s := buffer{byte(guard << 5), byte(exp << 3)}
	for range levels {
		s = append(s, byte((exp+1)<<3), byte((exp+1)<<3), byte((exp+2)<<3))
	}
	if c < 0 {
		b.segment(markQCD, s)
	} else {
		b.segment(markQCC, append(buffer{byte(c)}, s...))
	}
	return b
}

// steps is the same of irreversible ones, all alike or derived from one.
func steps(c, guard, levels, exp, mant int, derived bool) (b buffer) {
	s := buffer{byte(guard<<5 | 2 - btoi(derived))}
	for range 1 + 3*levels*btoi(!derived) {
		s.u16(exp<<11 | mant)
	}
	if c < 0 {
		b.segment(markQCD, s)
	} else {
		b.segment(markQCC, append(buffer{byte(c)}, s...))
	}
	return b
}

func region(c, shift int) (b buffer) {
	b.segment(markRGN, buffer{byte(c), 0, byte(shift)})
	return b
}

func changeOrder(list ...progression) (b buffer) {
	p := &picture{poc: list}
	b.segment(markPOC, p.pocSegment())
	return b
}

func segments(list ...buffer) (b buffer) {
	for _, s := range list {
		b = append(b, s...)
	}
	return b
}

// references are the pictures of testdata/ref.
func references() map[string]*picture {
	all := map[string]*picture{}
	add := func(name string, w, h, n int, change func(p *picture)) {
		p := simple(w, h, n, 8)
		change(p)
		p.fill()
		all[name] = p
	}
	// Tiles at odd places, with precincts so small that many begin before
	// their tile does, in every order.
	for o, name := range []string{"lrcp", "rlcp", "rpcl", "pcrl", "cprl"} {
		add("offset-"+name, 47, 43, 2, func(p *picture) {
			p.x0, p.y0, p.tx0, p.ty0, p.tdx, p.tdy = 7, 5, 3, 2, 19, 17
			p.order, p.layers, p.precincts = uint8(o), 2, []uint8{0x11, 0x22, 0x21, 0x32}
			p.comps[1].dx, p.comps[1].dy = 2, 1+o%2
		})
	}
	// Bands of one sample and of none.
	add("thin", 12, 11, 2, func(p *picture) {
		p.x0, p.y0, p.tdx, p.tdy, p.levels, p.order = 3, 1, 5, 3, 4, 2
		p.precincts = []uint8{0x00, 0x11, 0x21, 0x12, 0x33}
	})
	add("derived", 40, 33, 1, func(p *picture) { p.irreversible, p.derived, p.mant, p.levels = true, true, 700, 4 })
	add("steps", 40, 33, 2, func(p *picture) {
		p.irreversible, p.mant, p.tdx, p.tdy = true, 1500, 25, 33
		p.tiles = map[[2]int]buffer{{1, 0}: segments(steps(-1, 3, 3, 10, 300, false), steps(1, 2, 3, 11, 900, true))}
	})
	// A region of interest in one component, in one tile of another, and
	// in one where it is taken back.
	add("region", 60, 30, 2, func(p *picture) {
		p.tdx, p.tdy, p.roi = 20, 30, 1
		p.tiles = map[[2]int]buffer{{1, 0}: region(1, 12), {2, 0}: region(0, 0)}
	})
	// Which of the styles and steps holds: of the main header and of that
	// of a tile, for all components and for one.
	add("styles", 80, 30, 4, func(p *picture) {
		p.tdx, p.tdy = 20, 30
		p.more = segments(
			coc(1, codeOf(2, 3, 4, styleReset, true)), quant(1, 2, 2, 9),
			coc(2, codeOf(1, 4, 3, styleTermAll|styleCausal, true, 0x44, 0x55)), quant(2, 3, 1, 9))
		p.tiles = map[[2]int]buffer{
			{1, 0}: segments(cod(1, 2, false, codeOf(2, 4, 4, styleSegSym, true)), quant(-1, 1, 2, 11)),
			{2, 0}: segments(coc(1, codeOf(1, 5, 2, styleCausal, true)), quant(1, 4, 1, 10), quant(3, 1, 3, 12)),
			{3, 0}: segments(cod(2, 3, true, codeOf(1, 3, 3, 0, true, 0x33, 0x44)), coc(3, codeOf(3, 4, 4, styleBypass, true)),
				quant(-1, 2, 1, 10), quant(3, 2, 3, 10)),
		}
	})
	// A component with loss beside one without.
	add("mixed", 33, 31, 2, func(p *picture) {
		p.more = segments(coc(1, codeOf(2, 4, 4, 0, false)), steps(1, 2, 2, 11, 100, false))
	})
	// Changes of the order: in the main header, in that of a tile, and in
	// those of its later parts.
	inMain := changeOrder(progression{order: 1, layers: 1, res1: 2, comp1: 3}, progression{order: 4, layers: 2, res1: 3, comp1: 3})
	inTile := map[[2]int]buffer{
		{1, 0}: changeOrder(progression{order: 2, layers: 1, res1: 1, comp1: 2}),
		{1, 1}: changeOrder(progression{order: 0, layers: 2, res1: 2, comp1: 3}),
		{1, 2}: changeOrder(progression{order: 3, layers: 2, res1: 3, comp1: 3}),
	}
	change := func(p *picture) {
		p.tdx, p.tdy, p.layers, p.parts, p.levels, p.precincts = 30, 34, 2, 3, 2, []uint8{0x33}
	}
	add("changes-main", 60, 34, 3, func(p *picture) { change(p); p.more = inMain })
	add("changes-tile", 60, 34, 3, func(p *picture) { change(p); p.tiles = inTile })
	// That of a tile takes the place of the one in the main header (A.6.6).
	// OpenJPEG 2.5 goes through both, and cannot decode it; JasPer can.
	add("changes-both", 60, 34, 3, func(p *picture) {
		change(p)
		p.more = inMain
		p.tiles = map[[2]int]buffer{{1, 0}: changeOrder(
			progression{order: 2, layers: 1, res1: 1, comp1: 2},
			progression{order: 0, layers: 2, res1: 2, comp1: 3},
			progression{order: 3, layers: 2, res1: 3, comp1: 3})}
	})
	// The headers of the packets in the main header, and in those of the
	// tiles. OpenJPEG reads the first only when the parts of a tile come
	// together, and the second when their index goes on from part to part.
	for name, change := range map[string]func(p *picture){
		"main-headers": func(p *picture) { p.ppm, p.parts = true, 1 },
		"tile-headers": func(p *picture) { p.ppt = true },
	} {
		add(name, 50, 40, 2, func(p *picture) {
			p.tdx, p.tdy, p.parts, p.layers, p.eph, p.sop, p.precincts = 30, 25, 2, 2, true, true, []uint8{0x22, 0x33}
			change(p)
		})
	}
	add("bypass", 40, 40, 1, func(p *picture) {
		p.comps[0].depth, p.style, p.layers = 12, styleBypass|styleCausal|styleSegSym, 3
	})
	add("bypass-ended", 40, 40, 1, func(p *picture) {
		p.comps[0].depth, p.style, p.layers = 12, styleBypass|styleTermAll|styleReset, 2
	})
	return all
}

// With JPX_WRITE=1 the files are made again; that needs opj_decompress
// and jasper. The
// .raw ones hold the components one after the other, samples of more than 8
// bits with the high byte first.
func TestReferences(t *testing.T) {
	for name, p := range references() {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join("testdata", "ref", name)
			if os.Getenv("JPX_WRITE") != "" {
				if err := os.WriteFile(file+".j2k", p.encode(), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file+".raw", otherDecoder(t, p, file+".j2k", name == "changes-both"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			data, err := os.ReadFile(file + ".j2k")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(file + ".raw")
			if err != nil {
				t.Fatal(err)
			}
			for c := range p.comps {
				got, img, err := decodeOne(data, c, plain)
				if err != nil {
					t.Fatalf("component %d: %v", c, err)
				}
				size := 1 + btoi(img.Depth > 8)
				if len(want) < len(got)*size {
					t.Fatalf("component %d: the reference is too short", c)
				}
				worst := 0
				for i, v := range got {
					ref := int(want[i*size])
					if size == 2 {
						ref = be16(want[2*i:])
					}
					worst = max(worst, v-ref, ref-v)
				}
				want = want[len(got)*size:]
				// Those with loss may be rounded otherwise.
				if lossy := p.irreversible || name == "mixed" && c == 1; worst > btoi(lossy) {
					t.Errorf("component %d: a sample is off by %d", c, worst)
				}
			}
			if len(want) > 0 {
				t.Errorf("the reference has %d bytes more", len(want))
			}
		})
	}
}

// otherDecoder has a stream decoded by OpenJPEG, or by JasPer.
func otherDecoder(t *testing.T, p *picture, file string, jasper bool) (raw buffer) {
	tmp := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command("opj_decompress", "-i", file, "-o", tmp+".pgx")
	if jasper {
		cmd = exec.Command("jasper", "-f", file, "-F", tmp+".ppm", "-T", "pnm")
	}
	out, err := cmd.CombinedOutput()
	if err != nil || bytes.Contains(out, []byte("WARNING")) {
		t.Fatalf("%v\n%s", err, out)
	}
	if jasper {
		all, err := os.ReadFile(tmp + ".ppm") // of 3 components of 8 bits
		if err != nil {
			t.Fatal(err)
		}
		all = all[len(all)-3*p.x1*p.y1:]
		for c := range 3 {
			for i := c; i < len(all); i += 3 {
				raw = append(raw, all[i])
			}
		}
		return raw
	}
	for c, comp := range p.comps {
		for _, v := range readPGX(t, fmt.Sprintf("%s_%d.pgx", tmp, c)).samples {
			if comp.depth > 8 {
				raw.u8(v >> 8)
			}
			raw.u8(v)
		}
	}
	return raw
}

// What the streams are made from is a picture that is known, so the
// encoder has to agree as well.
func TestReferencesEncode(t *testing.T) {
	for name, p := range references() {
		want, err := os.ReadFile(filepath.Join("testdata", "ref", name+".j2k"))
		if errors.Is(err, os.ErrNotExist) || !bytes.Equal(p.encode(), want) {
			t.Errorf("%s: the encoder writes another stream than the file has", name)
		}
	}
}
