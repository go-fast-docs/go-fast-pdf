// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// small are codestreams of a few hundred bytes of every kind, for what is
// tried at each of their bytes.
func small() map[string][]byte {
	out := map[string][]byte{}
	for name, change := range map[string]func(p *picture){
		"plain": func(p *picture) {},
		"irreversible": func(p *picture) {
			p.irreversible = true
		},
		"tiles": func(p *picture) { p.tdx, p.tdy, p.sop, p.eph, p.parts, p.layers = 9, 8, true, true, 2, 2 },
		"styles": func(p *picture) {
			p.style = styleBypass | styleReset | styleTermAll | styleCausal | stylePredictable | styleSegSym
		},
		"headers":   func(p *picture) { p.tdx, p.tdy, p.ppm, p.parts = 9, 8, true, 2 },
		"precincts": func(p *picture) { p.precincts, p.order, p.layers = []uint8{0x22}, 3, 2 },
	} {
		p := simple(16, 15, 1+len(out)%2, 8)
		p.levels = 2
		change(p)
		out[name] = p.encode()
	}
	return out
}

// Cut short anywhere, a picture comes with an error, or with none when
// all there was to it had come; what is decoded is then the whole.
func TestCut(t *testing.T) {
	for name, data := range small() {
		whole, err := Decode(data, Options{Limit: plain})
		if err != nil {
			t.Fatal(name, err)
		}
		some := 0
		for n := range data {
			img, err := Decode(data[:n:n], Options{Limit: plain})
			switch {
			case err == nil && n < len(data)-2:
				t.Errorf("%s: no error for %d of %d bytes", name, n, len(data))
			case err == nil && !bytes.Equal(img.Samples, whole.Samples):
				t.Errorf("%s: %d of %d bytes make another picture", name, n, len(data))
			case err != nil && !errors.Is(err, ErrDamaged):
				t.Errorf("%s: %d of %d bytes: %v", name, n, len(data), err)
			case img != nil:
				some++
				if len(img.Samples) != len(whole.Samples) {
					t.Errorf("%s: %d samples of %d", name, len(img.Samples), len(whole.Samples))
				}
			}
		}
		if some < len(data)/2 {
			t.Errorf("%s: a picture for %d of %d lengths", name, some, len(data))
		}
	}
}

// The tiles before a cut are whole.
func TestCutTiles(t *testing.T) {
	p := simple(32, 64, 1, 8)
	p.tdx, p.tdy = 32, 16
	data := p.encode()
	whole, _ := Decode(data, Options{Limit: plain})
	img, err := Decode(data[:len(data)*5/8], Options{Limit: plain})
	if !errors.Is(err, ErrDamaged) || img == nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Samples[:32*32], whole.Samples[:32*32]) {
		t.Error("the first two tiles of four are not as in the whole picture")
	}
	for _, v := range img.Samples[32*48:] {
		if v != 128 {
			t.Fatalf("a sample of a tile that is not there is %d", v)
		}
	}
}

// Whatever byte is changed, there is an error or a picture.
func TestChanged(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for name, data := range small() {
		for i := range data {
			for _, v := range []byte{0, 0xFF, data[i] ^ 1, data[i] ^ 0x80, byte(random.Int())} {
				b := bytes.Clone(data)
				b[i] = v
				watch(t, fmt.Sprint(name, ": byte ", i, " to ", v), 10*time.Second, func() {
					check(t, b, 1<<20)
				})
			}
		}
	}
}

// watch ends the tests when f does not end.
func watch(t *testing.T, name string, d time.Duration, f func()) time.Duration {
	t.Helper()
	timer := time.AfterFunc(d, func() { panic(name + ": still not done after " + d.String()) })
	defer timer.Stop()
	start := time.Now()
	f()
	return time.Since(start)
}

// check decodes data and says whether what is returned belongs together.
func check(t *testing.T, data []byte, limit int64) error {
	t.Helper()
	img, err := Decode(data, Options{Limit: limit, Alpha: true})
	known := false
	for _, e := range []error{nil, ErrDamaged, ErrUnsupported, ErrLimit} {
		known = known || errors.Is(err, e)
	}
	if !known || (err == nil || img != nil) != (img != nil && (err == nil || errors.Is(err, ErrDamaged))) {
		t.Fatalf("image %t, error %v", img != nil, err)
	}
	if img == nil {
		return err
	}
	pixels := img.Width * img.Height
	if len(img.Samples) != pixels*img.Colours*(1+btoi(img.Depth > 8)) || img.Opacity != nil && len(img.Opacity) != pixels {
		t.Fatalf("%+v with %d samples and %d of opacity", img.Info, len(img.Samples), len(img.Opacity))
	}
	return err
}

// claim is a header that says what it likes, and the data of its tiles.
type claim struct {
	side, tile, comps, levels, block int
	high, tall                       int // those of the other direction, 0 for the same
	irr                              bool
	yblock                           int  // 0 for block
	big                              bool // the first component is subsampled, the others are not
	precinct                         int  // exponent, 0 for none said
	layers                           int
	order                            uint8
	sub                              int // the components' subsampling
	guard, exp                       int
	poc                              int // volumes
	body                             func(i int) []byte
	tiles                            int // that have a body
}

func (c claim) bytes() []byte {
	var out, s buffer
	out.u16(markSOC)
	s.u16(0)
	for _, v := range []int{c.side, cmp.Or(c.high, c.side), 0, 0, c.tile, cmp.Or(c.tall, c.tile), 0, 0} {
		s.u32(v)
	}
	s.u16(c.comps)
	for i := range c.comps {
		sub := byte(max(c.sub, 1))
		if c.big && i == 0 {
			sub = 255
		}
		s = append(s, 7, sub, sub)
	}
	out.segment(markSIZ, s)
	s = buffer{byte(btoi(c.precinct > 0)), c.order, byte(max(c.layers, 1) >> 8), byte(max(c.layers, 1)), 0,
		byte(c.levels), byte(c.block - 2), byte(cmp.Or(c.yblock, c.block) - 2), 0, byte(btoi(!c.irr))}
	if c.precinct > 0 {
		for range c.levels + 1 {
			s.u8(c.precinct * 17)
		}
	}
	out.segment(markCOD, s)
	s = buffer{byte(max(c.guard, 2)<<5 | 2*btoi(c.irr))}
	for range 3*c.levels + 1 {
		s.u8(max(c.exp, 8) << 3)
		if c.irr {
			s.u8(0)
		}
	}
	out.segment(markQCD, s)
	if c.poc > 0 {
		s = nil
		for range c.poc {
			if c.comps > 256 {
				s = append(s, 0, 0, 0, 0xFF, 0xFF, 33, 0x3F, 0xFF, c.order)
			} else {
				s = append(s, 0, 0, 0xFF, 0xFF, 33, 0, c.order)
			}
		}
		out.segment(markPOC, s)
	}
	for i := range max(c.tiles, 1) {
		body := c.body(i)
		s = nil
		s.u16(i)
		s.u32(len(body) + 14)
		s.u16(1)
		out.segment(markSOT, s)
		out.u16(markSOD)
		out = append(out, body...)
	}
	out.u16(markEOC)
	return out
}

func zeros(n int) func(int) []byte { return func(int) []byte { return make([]byte, n) } }

// noise is of packets that say much: all ones but for the stuffed bits.
func noise(n int) func(int) []byte {
	return func(i int) []byte {
		random := rand.New(rand.NewPCG(uint64(i), 1))
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(random.Int())&0x7F | 0x80
		}
		return b
	}
}

// filling is data of a code-block as random as it can be: a coder never
// writes a byte above 0x8F after 0xFF.
func filling(n int) []byte {
	random := rand.New(rand.NewPCG(3, 1))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(random.Int())
		if i > 0 && b[i-1] == 0xFF {
			b[i] &= 0x7F
		}
	}
	return b
}

// A picture that says much and has little is refused, or done, in little
// time and within its limit.
func TestHostile(t *testing.T) {
	const limit = 16 << 20
	for name, c := range map[string]claim{
		"a side of 2^30":       {side: maxSide, tile: maxSide, comps: 1, levels: 5, block: 6, body: zeros(8)},
		"many tiles":           {side: 255 * 8, tile: 8, comps: 1, levels: 5, block: 6, tiles: 2000, body: zeros(8)},
		"tiles and components": {side: 255, tile: 1, comps: maxComponents, levels: 32, block: 6, sub: 255, body: zeros(8)},
		"precincts":            {side: 3000, tile: 3000, comps: 1, levels: 1, block: 6, precinct: 1, body: zeros(4000)},
		"code-blocks":          {side: 3000, tile: 3000, comps: 1, levels: 0, block: 2, body: noise(4000)},
		"layers":               {side: 512, tile: 512, comps: 4, levels: 5, block: 6, precinct: 4, layers: 65535, body: zeros(100000)},
		"changes of order":     {side: 512, tile: 512, comps: 4, levels: 5, block: 6, precinct: 4, layers: 65535, poc: 4000, body: zeros(1000)},
		"code-blocks of nothing": {side: 512, tile: 512, comps: 1, levels: 0, block: 2, layers: 65535, body: func(int) []byte {
			return bytes.Repeat([]byte{0x80}, 65535) // each says that the first of them all is yet to come
		}},
		"noise": {side: 2000, tile: 2000, comps: 1, levels: 5, block: 6, guard: 7, exp: 24, body: noise(200000)},
	} {
		for order := range uint8(5) {
			c.order = order
			data := c.bytes()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			var err error
			took := watch(t, name, time.Minute, func() { err = check(t, data, limit) })
			runtime.ReadMemStats(&after)
			if order == 0 {
				t.Logf("%s: %d bytes, %v, %v", name, len(data), took.Round(time.Millisecond), err)
			}
			if err == nil {
				t.Errorf("%s: no error", name)
			}
			// What a tile took is let go for the next one, and only those of
			// many tiles take more than the limit in all.
			if took := after.TotalAlloc - before.TotalAlloc; c.tile == c.side && took > limit+limit/8 {
				t.Errorf("%s: %d bytes taken, limit %d", name, took, limit)
			}
		}
	}
}

// Code-blocks of as many passes as can be, of random data of every
// length: what takes the most for a sample.
func TestHostileCodeBlocks(t *testing.T) {
	for _, n := range []int{0, 1, 50, 2000, 20000} {
		p := simple(256, 256, 1, 8)
		p.filled, p.guard = filling(n), 7
		data := p.encode()
		took := watch(t, fmt.Sprint("passes of ", n, " bytes"), time.Minute, func() { check(t, data, plain) })
		t.Logf("%d bytes for a code-block: %v for %d samples", n, took.Round(time.Millisecond), 256*256)
	}
}

// The limit is of what is taken in fact.
func TestLimit(t *testing.T) {
	for name, p := range map[string]*picture{
		"colour":     simple(200, 150, 3, 8),
		"deep":       simple(150, 150, 1, 16),
		"components": simple(20, 20, 200, 8),
		"blocks":     simple(200, 200, 1, 8),
		"precincts":  simple(200, 200, 1, 8),
	} {
		switch name {
		case "blocks":
			p.xcb, p.ycb = 2, 2
		case "precincts":
			p.precincts = []uint8{0x22}
		}
		data := p.encode()
		// The smallest limit that does.
		low, high := int64(0), int64(plain)
		for low+1 < high {
			mid := (low + high) / 2
			img, err := Decode(data, Options{Limit: mid})
			if err == nil {
				high = mid
				continue
			}
			if low = mid; !errors.Is(err, ErrLimit) || img != nil {
				t.Fatalf("%s: limit %d: %v", name, mid, err)
			}
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := Decode(data, Options{Limit: high}); err != nil {
			t.Fatal(name, err)
		}
		runtime.ReadMemStats(&after)
		took := int64(after.TotalAlloc - before.TotalAlloc)
		t.Logf("%s: limit %d, %d taken, %d bytes of samples", name, high, took, len(p.samples)*len(p.samples[0]))
		// What is the same for every picture is not counted.
		if took > high+high/8+128<<10 {
			t.Errorf("%s: %d bytes taken under a limit of %d", name, took, high)
		}
	}
}

func TestStop(t *testing.T) {
	var stop atomic.Bool
	stop.Store(true)
	if img, err := Decode(simple(50, 50, 1, 8).encode(), Options{Limit: plain, Stop: &stop}); !errors.Is(err, ErrStopped) || img != nil {
		t.Error(err)
	}
	// While it works: noise takes seconds.
	stop.Store(false)
	data := claim{side: 6000, tile: 6000, comps: 1, levels: 5, block: 6, guard: 7, exp: 24, body: noise(1 << 22)}.bytes()
	time.AfterFunc(20*time.Millisecond, func() { stop.Store(true) })
	watch(t, "stop", 20*time.Second, func() {
		if _, err := Decode(data, Options{Limit: 1 << 28, Stop: &stop}); !errors.Is(err, ErrStopped) {
			t.Error(err)
		}
	})
}

// Damage in the data of a code-block shows when its last pass ends well
// before the data does, or well after.
func TestDamageOfSegments(t *testing.T) {
	for _, c := range []struct {
		name  string
		style uint8
		seen  bool
		spoil func(data []byte, raw bool) []byte
	}{
		{"8 bytes more", 0, false, func(b []byte, _ bool) []byte { return append(b, make([]byte, 8)...) }},
		// A coder may leave out bytes that decide nothing, and the decoder
		// reads some ahead.
		{"8 bytes fewer", 0, false, func(b []byte, _ bool) []byte { return b[:len(b)-8] }},
		{"24 bytes fewer", 0, true, func(b []byte, _ bool) []byte { return b[:len(b)-24] }},
		{"12 bytes more", 0, true, func(b []byte, _ bool) []byte { return append(b, make([]byte, 12)...) }},
		{"half of it", 0, true, func(b []byte, _ bool) []byte { return b[:len(b)/2] }},
		{"a marker in it", 0, true, func(b []byte, _ bool) []byte { b[len(b)/2], b[len(b)/2+1] = 0xFF, 0xF0; return b }},
		{"raw, 8 bytes more", styleBypass, false, func(b []byte, raw bool) []byte { return append(b, make([]byte, 8*btoi(raw))...) }},
		{"raw, 12 bytes more", styleBypass, true, func(b []byte, raw bool) []byte { return append(b, make([]byte, 12*btoi(raw))...) }},
		{"raw, half of it", styleBypass, true, func(b []byte, raw bool) []byte { return b[:len(b)>>btoi(raw)] }},
		{"raw, a marker in it", styleBypass, true, func(b []byte, raw bool) []byte {
			if raw {
				b[len(b)/2], b[len(b)/2+1] = 0xFF, 0xF0
			}
			return b
		}},
	} {
		// Noise, so that each segment is long.
		p := simple(64, 64, 1, 12)
		random := rand.New(rand.NewPCG(1, 1))
		for i := range p.samples[0] {
			p.samples[0][i] = random.IntN(1 << 12)
		}
		p.style, p.levels, p.spoil = c.style, 0, c.spoil
		got, _, err := decodeOne(p.encode(), 0, plain)
		if errors.Is(err, ErrDamaged) != c.seen || !c.seen && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		// What is left over takes nothing from what was decoded.
		if strings.HasSuffix(c.name, "more") && !slices.Equal(got, p.samples[0]) {
			t.Errorf("%s: the samples are not those that were coded", c.name)
		}
	}
}

// Not all damage shows; most of it does in code-blocks of some length.
func TestDamageSeen(t *testing.T) {
	p := simple(256, 256, 1, 8)
	p.levels = 2
	data := p.encode()
	random := rand.New(rand.NewPCG(7, 7))
	from := bytes.Index(data, []byte{0xFF, markSOD & 0xFF}) + 2
	const flips = 200
	seen := 0
	for range flips {
		b := bytes.Clone(data)
		b[from+random.IntN(len(data)-from-2)] ^= 1 << random.IntN(8)
		if check(t, b, plain) != nil {
			seen++
		}
	}
	t.Logf("%d of %d wrong bits are seen", seen, flips)
	if seen < flips*6/10 {
		t.Errorf("only %d of %d wrong bits are seen", seen, flips)
	}
}

// Where the length of a tile-part is wrong, it ends where the next one
// begins, or with the data, and nothing is lost.
func TestWrongLength(t *testing.T) {
	p := simple(90, 30, 1, 8)
	p.tdx, p.tdy = 30, 30
	data := p.encode()
	sot := []byte{0xFF, markSOT & 0xFF, 0, 10}
	try := func(data []byte, at int, wrong uint32) {
		t.Helper()
		size := binary.BigEndian.Uint32(data[at+6:])
		b := bytes.Clone(data)
		binary.BigEndian.PutUint32(b[at+6:], wrong)
		got, _, err := decodeOne(b, 0, plain)
		if !errors.Is(err, ErrDamaged) {
			t.Errorf("the tile-part at %d, a length of %d for %d: %v", at, wrong, size, err)
		} else if !slices.Equal(got, p.samples[0]) {
			t.Errorf("the tile-part at %d, a length of %d for %d: the samples are not those that were coded", at, wrong, size)
		}
	}
	first := bytes.Index(data, sot)
	second := first + 4 + bytes.Index(data[first+4:], sot)
	last := bytes.LastIndex(data, sot)
	for _, at := range []int{first, second, last} {
		size := binary.BigEndian.Uint32(data[at+6:])
		for _, wrong := range []uint32{5, 14, size - 9, size - 3, size + 1, size + 9, 1 << 31} {
			try(data, at, wrong)
		}
	}
	// The next one is far from the header, over a MiB, and where the search
	// for it goes on in steps of as much.
	body := first + bytes.Index(data[first:], []byte{0xFF, markSOD & 0xFF}) + 2
	for _, far := range []int{1<<20 - 4, 1<<20 - 3, 1<<20 - 2, 1<<20 - 1, 1 << 20, 1<<20 + 5000} {
		try(slices.Concat(data[:second], make([]byte, body+far-second), data[second:]), first, 14)
	}
}

// A tile that has more tile-parts than it says is whole, and is not said to
// be damaged. One that has fewer is.
func TestNumberOfParts(t *testing.T) {
	p := simple(60, 40, 1, 8)
	p.parts, p.layers = 3, 2
	data := p.encode()
	at := bytes.Index(data, []byte{0xFF, markSOT & 0xFF, 0, 10}) + 11
	for _, n := range []byte{0, 1, 2, 3, 4} {
		data[at] = n
		got, _, err := decodeOne(data, 0, plain)
		if errors.Is(err, ErrDamaged) != (n > 3) || !slices.Equal(got, p.samples[0]) {
			t.Errorf("3 tile-parts that say they are %d: %v", n, err)
		}
	}
}

// A tile whose header cannot be read takes nothing from the others.
func TestBadTile(t *testing.T) {
	p := simple(60, 30, 1, 8)
	p.tdx, p.tdy = 30, 30
	p.tiles = map[[2]int]buffer{{0, 0}: changeOrder(progression{order: 0, layers: 1, res1: 4, comp1: 1})}
	data := p.encode()
	at := bytes.Index(data, []byte{0xFF, markPOC & 0xFF})
	data[at+1] = markQCD & 0xFF // that has the steps of 3 bands of 10
	data[at+4] = 2<<5 | 2
	got, _, err := decodeOne(data, 0, plain)
	if !errors.Is(err, ErrDamaged) || got == nil {
		t.Fatal(err)
	}
	for i, v := range got {
		if i%60 >= 30 && v != p.samples[0][i] {
			t.Fatalf("the sample %d is %d, want %d", i, v, p.samples[0][i])
		}
	}
}

// What no version of the standard's Part 1 has is refused, and not read
// as if it were something else.
func TestUnsupported(t *testing.T) {
	plainest := simple(8, 8, 1, 8).encode()
	cod := bytes.Index(plainest, []byte{0xFF, markCOD & 0xFF})
	change := func(at int, v byte) []byte {
		b := bytes.Clone(plainest)
		b[at] = v
		return b
	}
	deep := bytes.Clone(plainest)
	deep[bytes.Index(deep, []byte{0xFF, markSIZ & 0xFF})+40] = 16 // 17 bits
	wide := bytes.Clone(plainest)
	binary.BigEndian.PutUint32(wide[8:], 1<<31)
	for name, data := range map[string][]byte{
		"code-blocks of Part 15":       change(cod+12, 0x40),
		"another wavelet":              change(cod+13, 2),
		"another component transform":  change(cod+8, 2),
		"samples of 17 bits":           deep,
		"a side of 2^31":               wide,
		"more than 30 bit-planes":      claim{side: 64, tile: 64, comps: 1, levels: 0, block: 6, guard: 7, exp: 31, body: noise(64)}.bytes(),
		"a quantisation of kind 3":     change(bytes.Index(plainest, []byte{0xFF, markQCD & 0xFF})+4, 3),
		"a coding style of more parts": change(cod+4, 8),
		"capabilities of Part 2":       change(6, 0x80),
		"a transform of Part 2":        before(plainest, markCOD, []byte{0xFF, 0x74, 0, 3, 0}),
		"steps of Part 2":              before(plainest, markSOD, []byte{0xFF, 0x5A, 0, 3, 0}),
		"a row of more than 2^20":      claim{side: maxPixels + 1, high: 1, tile: maxPixels + 1, comps: 1, block: 6, body: zeros(8)}.bytes(),
		"a column of more than 2^20":   claim{side: 1, high: maxPixels + 1, tile: maxPixels + 1, comps: 1, block: 6, body: zeros(8)}.bytes(),
	} {
		if img, err := Decode(data, Options{Limit: plain}); !errors.Is(err, ErrUnsupported) || img != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, data := range small() {
		f.Add(data, true, false, 0)
	}
	names, _ := filepath.Glob("testdata/*.j*")
	more, _ := filepath.Glob("testdata/ref/*.j2k")
	names = append(names, more...)
	for _, name := range names {
		data, _ := os.ReadFile(name)
		f.Add(data, true, false, 0)
		f.Add(data, false, true, 1)
	}
	f.Fuzz(func(t *testing.T, data []byte, alpha, coded bool, colours int) {
		opt := Options{Limit: 1 << 20, Alpha: alpha, Coded: coded, Colours: colours}
		img, err := Decode(data, opt)
		info, infoErr := ReadInfo(data, opt)
		if img == nil {
			if err == nil {
				t.Fatal("neither an image nor an error")
			}
			return
		}
		if infoErr != nil || info != img.Info {
			t.Fatalf("%+v, %v; decoded %+v", info, infoErr, img.Info)
		}
		pixels := img.Width * img.Height
		if len(img.Samples) != pixels*img.Colours*(1+btoi(img.Depth > 8)) || img.Opacity != nil && len(img.Opacity) != pixels {
			t.Fatalf("%+v with %d samples and %d of opacity", img.Info, len(img.Samples), len(img.Opacity))
		}
		img.YCCToRGB()
	})
}
