// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// before puts bytes into a codestream before its first marker of a kind; for
// markSOD that is into the header of the first tile-part.
func before(data []byte, mark int, what []byte) []byte {
	i := bytes.Index(data, []byte{byte(mark >> 8), byte(mark)})
	out := slices.Concat(data[:i], what, data[i:])
	if mark == markSOD {
		// The tile-part is longer now: 0 is for one to the end.
		sot := bytes.Index(data, []byte{0xFF, markSOT & 0xFF, 0, 10})
		clear(out[sot+6:][:4])
	}
	return out
}

// nested is a stream of n tile-parts of which each is said to be in a
// comment in the header of the one before, and to go to the same end.
func nested(n int) []byte {
	b := claim{side: 64, tile: 64, comps: 1, block: 6, body: zeros(8)}.bytes()
	b = buffer(b[:bytes.Index(b, []byte{0xFF, markSOT & 0xFF})])
	end := len(b) + 16*n + 12
	for range n {
		b = append(b, 0xFF, markSOT&0xFF, 0, 10, 0, 0)
		b = binary.BigEndian.AppendUint32(b, uint32(end-len(b)+6))
		b = append(b, 0, 1, 0xFF, 0x64, 0, 14)
	}
	return append(b, make([]byte, 28)...)
}

// heavy are pictures of which each keeps the decoder at something else that
// the data only has to ask for: one or more for each loop and each list
// whose length comes from the file.
func heavy() map[string]func() []byte {
	tile := claim{side: 64, tile: 64, comps: 1, block: 6, body: zeros(8)}
	many := tile
	many.comps = 200
	all := func(s string, n int) []byte { return bytes.Repeat([]byte(s), n) }
	// Tile-parts of no data, after a tile.
	parts := func(s string) func() []byte {
		return func() []byte {
			b := tile.bytes()
			return append(b[:len(b)-2], all(s, 500000)...)
		}
	}
	out := map[string]func() []byte{
		"markers alone": func() []byte { return before(tile.bytes(), markCOD, all("\xFF\x30", 10000000)) },
		"comments":      func() []byte { return before(tile.bytes(), markCOD, all("\xFF\x64\x00\x02", 5000000)) },
		"COC again": func() []byte {
			return before(many.bytes(), markCOD, all("\xFF\x53\x00\x09\x07\x00\x00\x04\x04\x00\x01", 1000000))
		},
		"QCC again":                       func() []byte { return before(many.bytes(), markCOD, all("\xFF\x5D\x00\x05\x07\x40\x40", 1000000)) },
		"markers of tiles":                func() []byte { return before(tile.bytes(), markSOD, all("\xFF\x30", 10000000)) },
		"boxes":                           func() []byte { return append(all("\x00\x00\x00\x08free", 2000000), boxed(tile.bytes())...) },
		"boxes in header":                 func() []byte { return boxed(tile.bytes(), all("\x00\x00\x00\x08free", 2000000)) },
		"tile-parts":                      parts("\xFF\x90\x00\x0A\x00\x00\x00\x00\x00\x0E\x01\x00\xFF\x93"),
		"tile-parts longer than the file": parts("\xFF\x90\x00\x0A\x00\x00\xFF\x00\x00\x00\x01\x00\xFF\x93"),
		"tile-parts too short":            parts("\xFF\x90\x00\x0A\x00\x00\x00\x00\x00\x0F\x01\x00\xFF\x93\xFF\xFF"),
		"no tile-part to be found":        parts("\xFF\x90\x00\x09\xFF\x90\x00\x09\xFF\x90\x00\x09\xFF\x90\x00\x09"),
		"tile-parts in one another":       func() []byte { return nested(1 << 16) },
		"palette": func() []byte {
			const columns = 255
			p := []byte{4, 0, columns}
			p = append(p, bytes.Repeat([]byte{15}, columns)...)
			p = append(p, make([]byte, 2*columns*1024)...)
			var c []byte
			for comp := range 6 {
				for i := range columns {
					c = append(c, 0, byte(comp), 1, byte(i))
				}
			}
			return boxed(simple(8, 8, 6, 16).encode(), makeBox("pclr", p), makeBox("cmap", c))
		},
		"dense data": func() []byte {
			p := simple(1024, 512, 1, 8)
			p.filled, p.guard = filling(20000), 7
			return p.encode()
		},
		"YCC": func() []byte {
			return boxed(claim{side: 4096, tile: 4096, comps: 3, block: 6, body: zeros(8)}.bytes(), colour(0, 18))
		},
	}
	for name, c := range map[string]claim{
		"a row of 2^20":            {side: maxPixels, high: 2, tile: maxPixels, comps: 3, levels: 5, block: 2, body: zeros(8)},
		"a row of 2^20, with loss": {side: maxPixels, high: 2, tile: maxPixels, comps: 3, levels: 5, block: 2, irr: true, body: zeros(8)},
		"a column of 2^20":         {side: 1, high: maxPixels, tile: maxPixels, comps: 3, levels: 32, block: 6, body: zeros(8)},
		"rows of 200 components":   {side: 1 << 18, high: 2, tile: 1 << 18, comps: 200, block: 2, body: zeros(8)},
		"one band high":            {side: 1 << 16, high: 1024, tile: 1 << 16, comps: 1, block: 10, yblock: 2, body: zeros(8)},
		"tiles of one column":      {side: 65535, high: 256, tile: 1, tall: 256, comps: 3, block: 6, body: zeros(8)},
		"tiles":                    {side: 510, tile: 2, comps: 1, levels: 1, block: 6, body: zeros(8)},
		"components":               {side: 90, tile: 90, comps: maxComponents, block: 6, body: zeros(maxComponents)},
		"tiles of components":      {side: 100, tile: 1, comps: maxComponents, block: 6, tiles: 100, body: zeros(8)},
		"precincts":                {side: 4000, tile: 4000, comps: 1, block: 6, precinct: 1, body: zeros(1000000)},
		"precincts not asked for":  {side: 4080, tile: 255, comps: 3, block: 6, precinct: 1, big: true, tiles: 256, body: zeros(8)},
		"precincts by place":       {side: 4000, tile: 4000, comps: 1, levels: 5, block: 6, precinct: 1, order: 3, body: zeros(10000000)},
		"code-blocks":              {side: 8000, tile: 8000, comps: 1, block: 2, body: zeros(10)},
		"code-blocks of no passes": {side: 8000, tile: 8000, comps: 1, block: 2, body: func(int) []byte {
			return append([]byte{0x80}, bytes.Repeat([]byte{0x40}, 10000000)...)
		}},
		"layers": {side: 512, tile: 512, comps: 1, block: 6, layers: 65535, precinct: 1, order: 2, body: zeros(10000000)},
	} {
		out[name] = c.bytes
	}
	for o := range uint8(5) {
		c := claim{side: 64 * 64, tile: 64, comps: 1, levels: 5, block: 6, layers: 65535, poc: 4000, order: o, tiles: 64 * 64, body: zeros(8)}
		out[fmt.Sprint("changes of order to ", o)] = c.bytes
		c = claim{side: 64, tile: 64, comps: maxComponents, levels: 5, block: 6, sub: 64, layers: 65535, poc: 4000, order: o, body: zeros(8)}
		out[fmt.Sprint("changes of order to ", o, " of components")] = c.bytes
	}
	// Changes of the order that name no packet: of no level, of no
	// component, of none that there is.
	c := claim{side: 64 * 64, tile: 64, comps: 1, levels: 5, block: 6, layers: 65535, poc: 4000, tiles: 64 * 64, body: zeros(8)}
	for name, v := range map[string][]byte{"level": {7, 0, 33, 1}, "component": {0, 1, 33, 1}, "second component": {0, 1, 33, 2}} {
		out["changes of order without a "+name] = func() []byte {
			data := c.bytes()
			at := bytes.Index(data, []byte{0xFF, markPOC & 0xFF}) + 4
			for i := range c.poc {
				b := data[at+7*i:]
				b[0], b[1], b[4], b[5] = v[0], v[1], v[2], v[3]
			}
			return data
		}
	}
	return out
}

// Wherever the decoder is, it ends soon after Options.Stop holds true. And
// it ends by itself: none of these has the data for the work that it asks
// for.
func TestStopAnywhere(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("the race detector changes the times")
	}
	const moments = 6
	const soon = 50 * time.Millisecond
	for name, make := range heavy() {
		data := make()
		opt := Options{Limit: 1 << 27}
		if strings.HasSuffix(name, "components") || strings.HasSuffix(name, "asked for") {
			opt.Limit, opt.Colours = 1<<28, 1
		}
		run := func(stop *atomic.Bool) error {
			opt.Stop = stop
			img, err := Decode(data, opt)
			if img != nil {
				err = errors.Join(err, img.YCCToRGB())
			}
			return err
		}
		var err error
		whole := watch(t, name, time.Minute, func() { err = run(nil) })
		// The instrumentation that counts coverage slows the decoder, as the
		// race detector does: the time is held to without it.
		if most := 60 * soon; whole > most && testing.CoverMode() == "" {
			t.Errorf("%s: %d bytes take %v", name, len(data), whole)
		}
		worst := time.Duration(0)
		for i := range moments {
			// The best of some, for what else the machine does.
			best := time.Hour
			for range 5 {
				var stop atomic.Bool
				var at atomic.Int64
				start := time.Now()
				timer := time.AfterFunc(whole*time.Duration(i)/moments, func() {
					at.Store(int64(time.Since(start)))
					stop.Store(true)
				})
				err := run(&stop)
				took := time.Since(start)
				if timer.Stop() || !errors.Is(err, ErrStopped) {
					best = 0 // done before
				} else {
					best = min(best, took-time.Duration(at.Load()))
				}
				if best < soon/2 {
					break
				}
			}
			worst = max(worst, best)
		}
		t.Logf("%s: %d bytes, %v, at the most %v after Stop; %v", name, len(data), whole.Round(time.Millisecond), worst.Round(time.Millisecond/10), err)
		if worst > soon {
			t.Errorf("%s: %v after Stop", name, worst)
		}
	}
}

// The limit also holds for what is kept of the headers, and for
// ReadInfo, which has one of its own.
func TestLimitOfHeaders(t *testing.T) {
	const limit = 128 << 10
	tile := claim{side: 64, tile: 64, comps: maxComponents, block: 6, body: zeros(8)}
	one := tile
	one.comps = 1
	each := func(mark int, rest string) (b buffer) {
		for c := range maxComponents {
			b.u16(mark)
			b.u16(4 + len(rest))
			b.u16(c)
			b = append(b, rest...)
		}
		return b
	}
	// Code-blocks of 16 samples with 88 codeword segments each, and one whose
	// data comes in two packets.
	blocks := simple(128, 128, 1, 8)
	blocks.levels, blocks.xcb, blocks.ycb, blocks.style = 0, 2, 2, styleTermAll
	blocks.filled, blocks.guard = []byte{}, 7
	pieces := simple(64, 64, 1, 8)
	pieces.levels, pieces.layers, pieces.filled, pieces.guard = 0, 2, filling(4<<20), 7
	// The same in 88, of which none is large.
	many := *pieces
	many.layers = 88
	packed := func(mark int) []byte {
		return bytes.Repeat(slices.Concat([]byte{0xFF, byte(mark), 0xFF, 0xFF, 0}, make([]byte, 65532)), 256)
	}
	for name, data := range map[string][]byte{
		"code-blocks of 88 segments": blocks.encode(),
		"a segment in two packets":   pieces.encode(),
		"a segment in 88 packets":    many.encode(),
		"COC":                        before(tile.bytes(), markQCD, each(markCOC, "\x00\x00\x04\x04\x00\x01")),
		"QCC":                        before(tile.bytes(), markQCD, each(markQCC, "\x40\x40")),
		"RGN":                        before(tile.bytes(), markQCD, each(markRGN, "\x00\x01")),
		"components":                 tile.bytes(),
		"POC":                        claim{side: 64, tile: 64, comps: 1, block: 6, poc: 4000, body: zeros(8)}.bytes(),
		"PPM":                        before(one.bytes(), markQCD, packed(markPPM)),
		"PPT":                        before(one.bytes(), markSOD, packed(markPPT)),
		"PPT of no data":             before(one.bytes(), markSOD, bytes.Repeat([]byte{0xFF, markPPT & 0xFF, 0, 3, 0}, 1000000)),
		"a mapping":                  boxed(one.bytes(), makeBox("pclr", []byte{0, 1, 1, 7, 0}), makeBox("cmap", bytes.Repeat([]byte{0, 0, 1, 0}, 1000000))),
		"channels":                   boxed(one.bytes(), makeBox("cdef", append([]byte{0xFF, 0xFF}, bytes.Repeat([]byte{0, 0, 0, 0, 0, 1}, 1000000)...))),
		"a palette":                  boxed(one.bytes(), makeBox("pclr", append([]byte{4, 0, 255}, make([]byte, 255*1025)...))),
		"many header boxes":          boxed(one.bytes(), makeBox("pclr", []byte{0, 1, 1, 7, 0}), bytes.Repeat(makeBox("cmap", []byte{0, 0, 1, 0}), 1000000)),
	} {
		var before, between, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Decode(data, Options{Limit: limit})
		runtime.ReadMemStats(&between)
		_, err2 := ReadInfo(data, Options{})
		runtime.ReadMemStats(&after)
		took, info := between.TotalAlloc-before.TotalAlloc, after.TotalAlloc-between.TotalAlloc
		t.Logf("%s: %d bytes, %d taken, %v; by ReadInfo %d, %v", name, len(data), took, err, info, err2)
		// What is the same for every picture is not counted.
		if (err == nil) != (name == "many header boxes") || took > limit+limit/8+32<<10 {
			t.Errorf("%s: %d bytes taken under a limit of %d, error %v", name, took, limit, err)
		}
		if info > infoLimit {
			t.Errorf("%s: %d bytes taken by ReadInfo", name, info)
		}
	}
}

// What takes time and gives nothing is counted as work: a small file that
// asks for much of it is refused, and not only ended by Options.Stop.
func TestWorkIsCounted(t *testing.T) {
	volumes := func(tile, comps int, v ...byte) []byte {
		c := claim{side: 64, tile: tile, comps: comps, block: 6, layers: 65535, poc: 4000, body: zeros(8)}
		data := c.bytes()
		at := bytes.Index(data, []byte{0xFF, markPOC & 0xFF}) + 4
		size := len(v)
		for i := range c.poc {
			copy(data[at+i*size:], v)
		}
		return data
	}
	for name, data := range map[string][]byte{
		// Of a level, or a component, that no tile has.
		"volumes of no level":       volumes(1, 1, 33, 0, 0xFF, 0xFF, 33, 0, 0),
		"volumes of no component":   volumes(1, 1, 0, 1, 0xFF, 0xFF, 33, 1, 0),
		"volumes over components":   volumes(64, maxComponents, 33, 0, 0, 0xFF, 0xFF, 33, 0x3F, 0xFF, 4),
		"tile-parts in one another": nested(1 << 14),
		// A pixel with the same table of 65,536 entries 8,000 times.
		"tables":                   boxed(simple(1, 1, 1, 16).encode(), makeBox("pclr", []byte{0, 1, 1, 7, 9}), makeBox("cmap", bytes.Repeat([]byte{0, 0, 1, 0}, 8000))),
		"volumes of what was read": claim{side: 512, tile: 512, comps: 1, block: 6, precinct: 1, poc: 4000, body: zeros(1 << 16)}.bytes(),
		"precincts not asked for":  claim{side: 4080, tile: 255, comps: 3, block: 6, precinct: 1, big: true, body: zeros(8)}.bytes(),
	} {
		if img, err := Decode(data, Options{Limit: 1 << 30, Colours: 1 - btoi(name == "tables")}); !errors.Is(err, ErrLimit) || img != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What a tile took is let go for the next one.
func TestLimitOfTiles(t *testing.T) {
	p := simple(256, 256, 1, 8)
	p.tdx, p.tdy = 32, 32
	if _, err := Decode(p.encode(), Options{Limit: 400 << 10}); err != nil {
		t.Error(err)
	}
}
