// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// cases are pictures that between them have every form of coding.
func cases() map[string]*picture {
	all := map[string]*picture{}
	add := func(name string, w, h, n, depth int, change func(p *picture)) {
		p := simple(w, h, n, depth)
		if change != nil {
			change(p)
			p.fill()
		}
		all[name] = p
	}
	add("gray", 70, 51, 1, 8, nil)
	add("irreversible", 70, 51, 1, 8, func(p *picture) { p.irreversible = true })
	for d := 1; d <= 16; d++ {
		add(fmt.Sprint("depth ", d), 40, 37, 1, d, nil)
		add(fmt.Sprint("depth ", d, " irreversible"), 40, 37, 1, d, func(p *picture) { p.irreversible = true })
	}
	for l := range 9 {
		add(fmt.Sprint("levels ", l), 45, 38, 1, 8, func(p *picture) { p.levels = l })
		add(fmt.Sprint("levels ", l, " irreversible"), 45, 38, 1, 8, func(p *picture) { p.levels, p.irreversible = l, true })
	}
	add("levels 32", 9, 5, 1, 8, func(p *picture) { p.levels = 32 })
	for style := range uint8(64) {
		add(fmt.Sprintf("style %06b", style), 66, 66, 1, 12, func(p *picture) { p.style, p.layers = style, 3 })
	}
	for _, s := range [][2]int{{2, 2}, {2, 10}, {10, 2}, {6, 6}, {3, 5}} {
		add(fmt.Sprint("blocks ", s), 130, 70, 1, 8, func(p *picture) { p.xcb, p.ycb = s[0], s[1] })
	}
	add("signed", 40, 40, 2, 8, func(p *picture) { p.comps[0].signed = true })
	add("colour", 65, 40, 3, 8, func(p *picture) { p.transform = true })
	add("colour irreversible", 65, 40, 3, 8, func(p *picture) { p.transform, p.irreversible = true, true })
	add("colour and opacity", 65, 40, 4, 8, func(p *picture) { p.transform = true })
	add("derived steps", 65, 40, 1, 8, func(p *picture) { p.irreversible, p.derived, p.mant = true, true, 1234 })
	add("steps", 65, 40, 1, 8, func(p *picture) { p.irreversible, p.mant = true, 2047 })
	add("region", 65, 40, 2, 8, func(p *picture) { p.roi = 1 })
	add("region irreversible", 65, 40, 2, 6, func(p *picture) { p.roi, p.irreversible = 2, true })
	add("tiles", 100, 90, 1, 8, func(p *picture) { p.tdx, p.tdy, p.levels = 33, 27, 2 })
	for o := range uint8(5) {
		add(fmt.Sprint("order ", o), 130, 110, 3, 8, func(p *picture) {
			p.x0, p.y0, p.tx0, p.ty0, p.tdx, p.tdy = 5, 3, 2, 1, 61, 47
			p.order, p.layers, p.precincts = o, 3, []uint8{0x32, 0x44, 0x35}
			p.comps[1].dx, p.comps[2].dy, p.comps[2].dx = 2, 3, 2
			p.sop, p.eph, p.parts = o%2 == 0, o%3 == 0, 1+int(o)
		})
	}
	changes := []progression{
		{order: 0, layers: 1, res1: 2, comp1: 3},
		{order: 2, layers: 3, res1: 3, comp0: 1, comp1: 2},
		{order: 3, layers: 2, res1: 33, comp1: 3},
		{order: 4, layers: 3, res0: 1, res1: 4, comp1: 3},
		{order: 1, layers: 3, res1: 4, comp1: 3},
	}
	for _, in := range []bool{false, true} {
		add(fmt.Sprint("changes of order ", in), 90, 80, 3, 8, func(p *picture) {
			p.layers, p.poc, p.pocInTile, p.precincts = 3, changes, in, []uint8{0x44}
			p.tdx, p.tdy = 50, 50
		})
	}
	for name, change := range map[string]func(p *picture){
		"headers in PPM": func(p *picture) { p.ppm = true },
		"headers in PPT": func(p *picture) { p.ppt = true },
	} {
		add(name, 90, 80, 3, 8, func(p *picture) {
			p.tdx, p.tdy, p.parts, p.layers, p.eph, p.sop = 50, 50, 3, 2, true, true
			change(p)
		})
	}
	add("headers backwards", 90, 80, 2, 8, func(p *picture) { p.ppm, p.backwards = true, true })
	add("headers of tiles backwards", 90, 80, 2, 8, func(p *picture) { p.ppt, p.backwards = true, true })
	// In a POC marker segment 0 for the end of the components is all.
	add("changes to the last component", 40, 40, 3, 8, func(p *picture) {
		p.more = changeOrder(progression{order: 4, layers: 1, res1: 33, comp1: 0})
	})
	add("a style of its own", 70, 60, 3, 8, func(p *picture) { p.coc = true })
	add("components", 9, 7, 300, 4, func(p *picture) { p.levels, p.coc = 1, true })
	add("no end", 40, 40, 1, 8, func(p *picture) { p.noEnd, p.tdx, p.tdy = true, 25, 25 })
	for _, at := range []int{0, 1} {
		for _, s := range [][2]int{{1, 1}, {1, 9}, {9, 1}, {2, 2}, {3, 2}, {8, 5}, {9, 10}, {10, 9}, {11, 11}} {
			for _, irr := range []bool{false, true} {
				add(fmt.Sprint("sides ", s, " at ", at, " ", irr), 1, 1, 1, 8, func(p *picture) {
					p.x0, p.y0, p.x1, p.y1, p.irreversible = at, at, at+s[0], at+s[1], irr
				})
			}
		}
	}
	return all
}

// plain is a limit that no picture of the tests comes near.
const plain = 1 << 26

// decodeOne decodes one component of a codestream, by making it the only
// channel.
func decodeOne(data []byte, c int, limit int64) (samples []int, img *Image, err error) {
	d, err := open(data, Options{Limit: limit, Coded: true})
	if err != nil {
		return nil, nil, err
	}
	comp := d.cs.comps[c]
	d.channels = []channel{{comp: c, column: -1, depth: comp.depth}}
	d.info.Colours, d.info.Depth = 1, comp.depth
	d.info.Width = ceilDiv(d.cs.x1, comp.dx) - ceilDiv(d.cs.x0, comp.dx)
	d.info.Height = ceilDiv(d.cs.y1, comp.dy) - ceilDiv(d.cs.y0, comp.dy)
	img, err = d.decode()
	if err != nil {
		return nil, nil, err
	}
	for i := range img.Width * img.Height {
		if comp.depth > 8 {
			samples = append(samples, int(binary.BigEndian.Uint16(img.Samples[2*i:])))
		} else {
			samples = append(samples, int(img.Samples[i]))
		}
	}
	return samples, img, d.damage
}

func TestDecode(t *testing.T) {
	for name, p := range cases() {
		t.Run(name, func(t *testing.T) {
			data := p.encode()
			for c, want := range p.samples {
				if c > 3 && c < len(p.samples)-2 {
					continue
				}
				got, _, err := decodeOne(data, c, plain)
				if err != nil {
					t.Fatalf("component %d: %v", c, err)
				}
				if len(got) != len(want) {
					t.Fatalf("component %d: %d samples, want %d", c, len(got), len(want))
				}
				worst := 0
				for i := range want {
					worst = max(worst, got[i]-want[i], want[i]-got[i])
				}
				// The steps are of at most an eighth.
				if worst > btoi(p.irreversible) {
					t.Errorf("component %d: a sample is off by %d", c, worst)
				}
			}
		})
	}
}

// netpbm reads a picture of testdata: its samples, as Image has them.
func netpbm(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data[len(data)-len(data)/(45*37)*45*37:]
}

// The files of testdata are of other encoders (testdata/gen.py).
func TestOtherEncoders(t *testing.T) {
	for _, c := range []struct {
		name, want string
		space      Space
		worst      int
	}{
		{"colour.jp2", "image.ppm", SpaceRGB, 0},
		{"colour-loss.jp2", "colour-loss.ppm", SpaceRGB, 1},
		{"gray16.jp2", "image16.pgm", SpaceGray, 0},
		{"opacity.jp2", "image.ppm", SpaceRGB, 0},
		{"jasper.jp2", "image.ppm", SpaceRGB, 0},
		{"lrcp.j2k", "image.ppm", SpaceUnknown, 0},
		{"rlcp.j2k", "image.ppm", SpaceUnknown, 0},
		{"rpcl.j2k", "image.ppm", SpaceUnknown, 0},
		{"pcrl.j2k", "image.ppm", SpaceUnknown, 0},
		{"cprl.j2k", "image.ppm", SpaceUnknown, 0},
		{"changes.j2k", "image.ppm", SpaceUnknown, 0},
		{"styles.j2k", "image.pgm", SpaceUnknown, 0},
		{"bypass.j2k", "image16.pgm", SpaceUnknown, 0},
		{"region.j2k", "image.pgm", SpaceUnknown, 0},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", c.name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := Decode(data, Options{Limit: plain, Alpha: true})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		want := netpbm(t, c.want)
		if img.Width != 45 || img.Height != 37 || img.Space != c.space || len(img.Samples) != len(want) {
			t.Errorf("%s: %+v, %d samples, want %d", c.name, img.Info, len(img.Samples), len(want))
			continue
		}
		worst := 0
		for i, v := range want {
			worst = max(worst, int(v)-int(img.Samples[i]), int(img.Samples[i])-int(v))
		}
		if worst > c.worst {
			t.Errorf("%s: a sample is off by %d", c.name, worst)
		}
		if has := c.name == "opacity.jp2"; img.Alpha != has || has && !bytes.Equal(img.Opacity, netpbm(t, "alpha.pgm")) {
			t.Errorf("%s: the opacity is not as it was coded", c.name)
		}
	}
}

// boxed puts a codestream into a JP2 file with the boxes given in its
// header.
func boxed(code []byte, boxes ...[]byte) []byte {
	out := makeBox("jP  ", []byte("\r\n\x87\n"))
	out = append(out, makeBox("ftyp", []byte("jp2 \x00\x00\x00\x00jp2 "))...)
	out = append(out, makeBox("jp2h", bytes.Join(boxes, nil))...)
	return append(out, makeBox("jp2c", code)...)
}

func makeBox(kind string, body []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8)), kind...), body...)
}

// colour is a Colour Specification box of an enumerated colour space.
func colour(precedence, space int) []byte {
	return makeBox("colr", binary.BigEndian.AppendUint32([]byte{1, byte(precedence), 0}, uint32(space)))
}

// profile is one of an ICC profile of the space.
func profile(space string) []byte {
	return makeBox("colr", append([]byte{2, 0, 0}, "----------------"+space+"-----"...))
}

// flat returns a codestream of one pixel for each of the values, in
// components of 8 bits.
func flat(pixels ...[]int) []byte {
	p := simple(len(pixels), 1, len(pixels[0]), 8)
	for c := range p.comps {
		for i := range pixels {
			p.samples[c][i] = pixels[i][c]
		}
	}
	return p.encode()
}

func TestSpaces(t *testing.T) {
	code := flat([]int{1, 2, 3})
	for _, c := range []struct {
		boxes [][]byte
		want  Space
	}{
		{nil, SpaceUnknown},
		{[][]byte{colour(0, 0)}, SpaceBlack},
		{[][]byte{colour(0, 12)}, SpaceCMYK},
		{[][]byte{colour(0, 14)}, SpaceLab},
		{[][]byte{colour(0, 15)}, SpaceGray}, // of another gamma
		{[][]byte{colour(0, 16)}, SpaceRGB},
		{[][]byte{colour(0, 17)}, SpaceGray},
		{[][]byte{colour(0, 18)}, SpaceYCC},
		{[][]byte{colour(0, 99)}, SpaceUnknown},
		{[][]byte{profile("RGB ")}, SpaceRGB},
		{[][]byte{profile("GRAY")}, SpaceGray},
		{[][]byte{profile("CMYK")}, SpaceCMYK},
		{[][]byte{profile("Lab ")}, SpaceLab},
		{[][]byte{profile("XYZ ")}, SpaceUnknown},
		{[][]byte{colour(0, 16), colour(0, 18)}, SpaceRGB},    // the first
		{[][]byte{colour(0, 16), colour(1, 18)}, SpaceYCC},    // the highest precedence
		{[][]byte{colour(0, 16), colour(0xFF, 18)}, SpaceRGB}, // which has a sign
		{[][]byte{colour(9, 99), colour(1, 18)}, SpaceYCC},    // the one that is known
		{[][]byte{makeBox("colr", []byte{1, 0}), makeBox("colr", []byte{2, 0, 0, 1})}, SpaceUnknown},
	} {
		info, err := ReadInfo(boxed(code, c.boxes...), Options{})
		if err != nil || info.Space != c.want || info.Colours != 3 {
			t.Errorf("%q: %+v, %v, want space %d", c.boxes, info, err, c.want)
		}
	}
}

func TestChannels(t *testing.T) {
	be := func(v ...int) []byte {
		var b buffer
		for _, x := range v {
			b.u16(x)
		}
		return b
	}
	palette := makeBox("pclr", append([]byte{0, 3, 3, 7, 7, 3}, 10, 20, 0, 30, 40, 7, 50, 60, 15))
	mapping := makeBox("cmap", []byte{0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 1, 2})
	code := flat([]int{0, 100, 200, 250}, []int{1, 101, 201, 251}, []int{2, 102, 202, 252}, []int{3, 103, 203, 253})
	for _, c := range []struct {
		name    string
		boxes   [][]byte
		opt     Options
		want    []byte
		opacity []byte
		alpha   bool
		pre     bool
	}{
		{name: "as they are", want: []byte{0, 100, 200, 250, 1, 101, 201, 251, 2, 102, 202, 252, 3, 103, 203, 253}},
		{name: "the first", opt: Options{Colours: 2}, want: []byte{0, 100, 1, 101, 2, 102, 3, 103}},
		{name: "a palette of signed entries", boxes: [][]byte{makeBox("pclr", []byte{0, 2, 1, 0x87, 0x80, 0x7F}), makeBox("cmap", []byte{0, 0, 1, 0})},
			want: []byte{0, 255, 255, 255}},
		// An index past the palette is its last entry; its third column
		// has 4 bits.
		{name: "a palette", boxes: [][]byte{palette, mapping},
			want: []byte{10, 20, 0, 30, 40, 7 * 17, 50, 60, 255, 50, 60, 255}},
		{name: "a palette as coded", boxes: [][]byte{palette, mapping}, opt: Options{Coded: true, Colours: 1}, want: []byte{0, 1, 2, 3}},
		{name: "a mapping without a palette", boxes: [][]byte{mapping}, opt: Options{Colours: 1}, want: []byte{0, 1, 2, 3}},
		{name: "a palette and opacity", boxes: [][]byte{palette, makeBox("cmap", []byte{0, 0, 1, 0, 0, 1, 0, 0}),
			makeBox("cdef", be(2, 0, 0, 1, 1, 1, 0))}, opt: Options{Alpha: true},
			want: []byte{10, 30, 50, 50}, opacity: []byte{100, 101, 102, 103}, alpha: true},
		{name: "another order", boxes: [][]byte{makeBox("cdef", be(4, 0, 0, 3, 1, 0, 2, 2, 0, 1, 3, 1, 0))}, opt: Options{Alpha: true},
			want:    []byte{200, 100, 0, 201, 101, 1, 202, 102, 2, 203, 103, 3},
			opacity: []byte{250, 251, 252, 253}, alpha: true},
		{name: "opacity not asked for", boxes: [][]byte{makeBox("cdef", be(1, 3, 2, 0))}, opt: Options{Colours: 1},
			want: []byte{0, 1, 2, 3}, alpha: true, pre: true},
		{name: "opacity multiplied", boxes: [][]byte{makeBox("cdef", be(1, 3, 2, 0))}, opt: Options{Colours: 1, Alpha: true},
			want: []byte{0, 1, 2, 3}, opacity: []byte{250, 251, 252, 253}, alpha: true, pre: true},
		{name: "two opacities", boxes: [][]byte{makeBox("cdef", be(4, 0, 0, 1, 1, 0, 2, 2, 1, 0, 3, 1, 0))}, opt: Options{Alpha: true},
			want: []byte{0, 100, 1, 101, 2, 102, 3, 103}},
		// One for a single colour, and one of no known kind.
		{name: "other channels", boxes: [][]byte{makeBox("cdef", be(4, 0, 0, 1, 1, 0, 2, 2, 1, 1, 3, 0xFFFF, 0xFFFF))}, opt: Options{Alpha: true},
			want: []byte{0, 100, 1, 101, 2, 102, 3, 103}},
	} {
		c.opt.Limit = plain
		img, err := Decode(boxed(code, c.boxes...), c.opt)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !bytes.Equal(img.Samples, c.want) || !bytes.Equal(img.Opacity, c.opacity) ||
			img.Alpha != c.alpha || img.Premultiplied != c.pre {
			t.Errorf("%s: %v %v, %+v\nwant %v %v", c.name, img.Samples, img.Opacity, img.Info, c.want, c.opacity)
		}
	}
	for name, boxes := range map[string][][]byte{
		"a palette of no entry":   {makeBox("pclr", []byte{0, 0, 1, 7}), mapping},
		"a palette cut short":     {makeBox("pclr", []byte{0, 3, 1, 7, 1, 2}), mapping},
		"a column that is not":    {makeBox("pclr", []byte{0, 1, 1, 7, 1}), mapping},
		"a component that is not": {palette, makeBox("cmap", []byte{0, 9, 1, 0})},
	} {
		if img, err := Decode(boxed(code, boxes...), Options{Limit: plain}); !errors.Is(err, ErrDamaged) || img != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Where nothing is said to be a colour, or two channels to be the same
	// one, the channels are, in order, and the file is damaged.
	for name, defs := range map[string][]byte{
		"no colour but the opacity": be(4, 0, 1, 0, 1, 1, 1, 2, 1, 1, 3, 1, 1),
		"no channel that is there":  be(4, 0, 0, 0, 1, 0xFFFF, 0xFFFF, 2, 0xFFFF, 0xFFFF, 3, 0, 9),
		"one colour three times":    be(4, 0, 0, 1, 1, 0, 1, 2, 0, 1, 3, 1, 0),
	} {
		img, err := Decode(boxed(code, makeBox("cdef", defs)), Options{Limit: plain, Alpha: true, Colours: 3})
		if !errors.Is(err, ErrDamaged) || img == nil || img.Alpha || !bytes.Equal(img.Samples[:6], []byte{0, 100, 200, 1, 101, 201}) {
			t.Errorf("%s: %+v, %v", name, img, err)
		}
	}
}

// Components of fewer samples are as large as the picture, and those of
// fewer bits as bright.
func TestUnlikeComponents(t *testing.T) {
	p := &picture{x0: 3, y0: 1, x1: 20, y1: 14, levels: 2, comps: []component{{depth: 8, dx: 2, dy: 1}, {depth: 4, dx: 4, dy: 3}, {depth: 10, dx: 2, dy: 2}}}
	p.tdx, p.tdy = 9, 5
	p.fill()
	img, err := Decode(p.encode(), Options{Limit: plain})
	if err != nil {
		t.Fatal(err)
	}
	if img.Width != 8 || img.Height != 13 || img.Depth != 10 || !img.Subsampled {
		t.Fatalf("%+v", img.Info)
	}
	at := 0
	for y := 1; y < 14; y++ {
		for x := 2; x < 10; x++ {
			for c, comp := range p.comps {
				x0, y0 := ceilDiv(p.x0, comp.dx), ceilDiv(p.y0, comp.dy)
				w := ceilDiv(p.x1, comp.dx) - x0
				// The sample at the pixel or before it, if its tile has one.
				cx, cy := 2*x/comp.dx, y/comp.dy
				tx, ty := 2*x/9*9, y/5*5
				cx = max(cx, ceilDiv(max(tx, p.x0), comp.dx))
				cy = max(cy, ceilDiv(max(ty, p.y0), comp.dy))
				if cx >= ceilDiv(min(tx+9, p.x1), comp.dx) {
					cx-- // a tile without any: it is in the one before
				}
				v := p.samples[c][(cy-y0)*w+cx-x0]
				top := 1<<comp.depth - 1
				want := (v*1023 + top/2) / top
				if got := be16(img.Samples[at:]); got != want {
					t.Fatalf("component %d at %d, %d: %d, want %d", c, x, y, got, want)
				}
				at += 2
			}
		}
	}
}

// Asked for as bytes, samples of any depth are of 8 bits.
func TestBytes(t *testing.T) {
	for depth := 1; depth <= 16; depth++ {
		p := simple(4, 1, 1, depth)
		top := 1<<depth - 1
		p.samples[0] = []int{0, top / 3, top / 2, top}
		img, err := Decode(p.encode(), Options{Limit: plain, Bytes: true})
		if err != nil || img.Depth != 8 || len(img.Samples) != 4 {
			t.Fatalf("depth %d: %+v, %v", depth, img, err)
		}
		for i, v := range p.samples[0] {
			if want := (v*255 + top/2) / top; int(img.Samples[i]) != want {
				t.Errorf("depth %d: %d becomes %d, want %d", depth, v, img.Samples[i], want)
			}
		}
	}
}

func TestYCCToRGB(t *testing.T) {
	img, err := Decode(boxed(flat([]int{100, 128, 128}, []int{76, 85, 255}, []int{255, 255, 255}), colour(0, 18)), Options{Limit: plain})
	if err != nil {
		t.Fatal(err)
	}
	img.YCCToRGB()
	if want := []byte{100, 100, 100, 254, 0, 0, 255, 121, 255}; !bytes.Equal(img.Samples, want) || img.Space != SpaceRGB {
		t.Errorf("%v, want %v", img.Samples, want)
	}
	deep := &Image{Info: Info{Width: 1, Height: 1, Colours: 3, Depth: 12, Space: SpaceYCC}, Samples: []byte{8, 0, 8, 0, 15, 255}}
	deep.YCCToRGB()
	if want := []byte{15, 255, 2, 74, 8, 0}; !bytes.Equal(deep.Samples, want) {
		t.Errorf("12 bits: %v, want %v", deep.Samples, want)
	}
}

// The irreversible pictures are the same on every system: a processor
// that multiplies and adds in one step is not let do so (sample).
func TestSameEverywhere(t *testing.T) {
	for name, want := range map[string]string{
		"colour-loss.jp2": "716e0548059ec6e0",
		"deep-loss.j2k":   "9885ab1f2a083c3b",
	} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := Decode(data, Options{Limit: plain})
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(img.Samples))[:16]; got != want {
			t.Errorf("%s: the samples have the digest %s, want %s", name, got, want)
		}
	}
}

// A region of interest moved up by no more than it has to be: the largest
// of the other coefficients stand right below it.
func TestRegionOfNoBitToSpare(t *testing.T) {
	p := simple(40, 40, 1, 8)
	p.levels, p.more = 0, region(0, 7)
	for i, v := range p.samples[0] {
		p.samples[0][i] = max(v, 1) // 127 from the middle at the most
	}
	got, _, err := decodeOne(p.encode(), 0, plain)
	if err != nil || !slices.Equal(got, p.samples[0]) {
		t.Errorf("the samples are not those that were coded; %v", err)
	}
}

// A component transform of components that are not alike is damage, seen
// before anything is taken for those that are not asked for.
func TestUnlikeTransform(t *testing.T) {
	data := claim{side: 2000, tile: 2000, comps: 3, block: 6, big: true, body: zeros(8)}.bytes()
	data[bytes.Index(data, []byte{0xFF, markCOD & 0xFF})+8] = 1
	img, err := Decode(data, Options{Limit: 1 << 20, Colours: 1})
	if !errors.Is(err, ErrDamaged) || img == nil {
		t.Errorf("image %t, %v", img != nil, err)
	}
	// One with loss between two without.
	p := simple(40, 30, 3, 8)
	p.more = segments(coc(1, codeOf(2, 4, 4, 0, false)), steps(1, 2, 2, 11, 100, false))
	data = p.encode()
	data[bytes.Index(data, []byte{0xFF, markCOD & 0xFF})+8] = 1
	if img, err := Decode(data, Options{Limit: plain}); !errors.Is(err, ErrDamaged) || img == nil {
		t.Errorf("one with loss: image %t, %v", img != nil, err)
	}
	for _, half := range []component{{depth: 8, dx: 2, dy: 1}, {depth: 8, dx: 1, dy: 2}} {
		p := simple(9, 9, 2, 8)
		p.comps[1] = half
		p.fill()
		if img, err := Decode(p.encode(), Options{Limit: plain}); err != nil || !img.Subsampled {
			t.Errorf("%+v: %+v, %v", half, img, err)
		}
	}
	if img, err := Decode(simple(9, 9, 3, 8).encode(), Options{Limit: plain}); err != nil || img.Subsampled {
		t.Errorf("components alike: %+v, %v", img, err)
	}
}
