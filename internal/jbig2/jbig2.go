// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package jbig2 decodes pictures of black and white coded as JBIG2, as
// the JBIG2Decode filter of a PDF gives them.
//
// It is written from the standard, ITU-T Recommendation T.88 (08/2018),
// which is ISO/IEC 14492:2019, and from what ISO 32000 says of the
// filter (7.4.7); the numbers in the comments are those of T.88. No code
// of another decoder was used or read for it.
//
// The data is a sequence of segments. Some hold what others use: symbols
// (the shapes of the characters on the page), patterns of a halftone,
// tables of Huffman codes. Others are regions of the page, each put on it
// with an operator: text (symbols and where they stand), halftones
// (patterns on a grid), generic regions (pixels, each coded by those
// around it, or as a fax machine codes them) and refinements of what is
// there. What a region is drawn from is coded arithmetically or with
// Huffman codes. A PDF keeps the segments that several pictures use in a
// stream of their own, JBIG2Globals; it has no file header.
//
// All of the standard is read but two things, which give ErrUnsupported,
// as does an extension that says it is necessary: its extensions for
// colour, which a picture of one bit a pixel does not have, and the
// template with 12 movable pixels (6.2.5.3, figure 3(b)).
//
// In JBIG2 1 is black; the filter gives the inverse, as images of PDF
// have it, and so does Decode.
//
// A segment that is damaged does not end the decoding: the regions after
// it are still put on the page, and of a region that is cut short the rows
// that were decoded before the end of its data. Decode returns the page with the first error it
// met, and whether to use it is for the caller to say.
package jbig2

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/go-fast-docs/go-fast-pdf/internal/ccitt"
)

// Params are what the PDF says of a picture, and the bounds on the work
// that is done for it.
type Params struct {
	// Globals are the segments of the JBIG2Globals stream, nil for none.
	Globals *Globals
	// Width and Height are those of the image dictionary. The page that
	// the data describes is put at the top left; what it does not cover
	// is white, and what of it lies outside is left out: a page of
	// another size is ErrDamaged, but for one that is wider by less than
	// what fills up the last byte of a row.
	Width, Height int
	// MaxBytes bounds the bytes of memory that are taken, and the pixels
	// that are decoded and put somewhere to 8 times as many. No number in
	// the data has memory taken for it before it is held against this.
	MaxBytes int64
	// Stop, if it is not nil, is asked every now and then whether the
	// decoding is given up. A context.Context is one.
	Stop interface{ Err() error }
}

// Result is a decoded picture.
type Result struct {
	// Pixels are the rows of the picture, each (Width+7)/8 bytes with its
	// first pixel in the high bit of its first byte, and 0 for black. It
	// is nil when no page was found in the data.
	Pixels []byte
	// Regions is how many regions were put on the page, whole or in part.
	Regions int
	// Used is what the picture cost, in bytes: those of Pixels, or an
	// eighth of the pixels gone over where that is more, with a pixel for
	// every 4 bytes of memory taken, which have to be cleared, 6 for each
	// bit of arithmetic codes (codeCost), and one for each bit of an
	// integer or of the number of a symbol that they say. A caller that
	// has several pictures decoded bounds their time with it. It can be a
	// little more than MaxBytes.
	Used int64
}

// MaxSide bounds the width and the height of a picture and of each of
// its regions, symbols and patterns, in pixels.
const MaxSide = 1 << 20

var (
	// ErrDamaged is returned for data that is cut short, or that does not
	// follow the standard.
	ErrDamaged = errors.New("damaged JBIG2 data")
	// ErrUnsupported is returned for data with parts that this package
	// does not read.
	ErrUnsupported = errors.New("unsupported JBIG2 data")
	// ErrTooLarge is returned when the data asks for more than
	// Params.MaxBytes allows.
	ErrTooLarge = errors.New("JBIG2 data that needs more than the limit allows")
)

func damaged(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrDamaged}, args...)...)
}

// Globals are the decoded segments of a JBIG2Globals stream, for the
// pictures that use them: they can be several, of several goroutines, and
// the shapes of the symbols of a whole document are decoded once.
type Globals struct {
	results map[uint32]any
	err     error
	// Used is what they cost, as Result.Used says it, or the memory that
	// was taken for them, which they may still hold, where that is more.
	Used int64
}

// ReadGlobals decodes the data of a JBIG2Globals stream. Of p it uses
// MaxBytes and Stop. An error in the data is returned by each Decode that
// uses the result, as that of data of its own is; the error here is
// ErrTooLarge or that of Params.Stop, and of the result only Used is to
// be read then.
func ReadGlobals(data []byte, p Params) (*Globals, error) {
	d := newDecoder(p)
	if err := d.segments(data, true); err != nil {
		d.note(err)
	}
	return &Globals{results: d.results, err: d.err, Used: max(d.taken, d.done/8)}, d.ended
}

// Decode decodes the picture in data. Where err is not nil the result
// still holds what was decoded: see ErrDamaged, ErrUnsupported and
// ErrTooLarge. Any other error is that of Params.Stop, and there are no
// pixels then.
func Decode(data []byte, p Params) (Result, error) {
	if p.Width <= 0 || p.Height <= 0 || p.Width > MaxSide || p.Height > MaxSide {
		return Result{}, damaged("a picture of %d by %d pixels", p.Width, p.Height)
	}
	d := newDecoder(p)
	if p.Globals != nil {
		d.err = p.Globals.err
	}
	if err := d.segments(data, false); err != nil {
		d.note(err)
	}
	if d.page == nil {
		d.note(damaged("no page in the data"))
	}
	pixels := d.picture()
	if d.ended != nil {
		d.err = d.ended // says more than any damage before it
	}
	return Result{Pixels: pixels, Regions: d.regions, Used: max(int64(len(pixels)), d.done/8)}, d.err
}

func newDecoder(p Params) *decoder {
	return &decoder{
		budget:  budget{max: min(p.MaxBytes, math.MaxInt64/8), stop: p.Stop},
		params:  p,
		results: map[uint32]any{},
	}
}

// decoder is the state of a decoding.
type decoder struct {
	budget
	params Params
	// results are what the segments made that others can refer to, by the
	// number of the segment: *symbolDict, *patternDict, *huffTable, and
	// *bitmap for an intermediate region. Those of the globals are not
	// among them (result).
	results map[uint32]any
	page    *bitmap
	// open says that the height of the page is not known: then its regions
	// say it.
	open bool
	// blank is the first row of the page from which on nothing was put on
	// it, and it is 0.
	blank   int
	regions int
	err     error // the first one

	generic contexts // of the generic regions, kept for the next one
	fax     ccitt.Blocks
	// faxLists is what was taken from the budget for what fax keeps.
	faxLists int64
}

// contexts are the contexts of the largest template.
type contexts = []byte

// note keeps the first error of the decoding, which goes on.
func (d *decoder) note(err error) {
	if d.err == nil {
		d.err = err
	}
}

// budget bounds what a decoding takes.
type budget struct {
	max   int64 // Params.MaxBytes
	taken int64 // bytes of memory, also those let go again
	done  int64 // pixels gone over
	stop  interface{ Err() error }
	asked int64 // what was taken and done when stop was last asked
	// ended is the error that ends the decoding: the budget is spent, or
	// the decoding is given up.
	ended error
}

// take takes n bytes of memory from the budget.
func (b *budget) take(n int64) error {
	if b.ended != nil {
		return b.ended
	}
	if n > b.max-b.taken || n > math.MaxInt32 {
		b.ended = fmt.Errorf("%w: %d bytes", ErrTooLarge, b.max)
		return b.ended
	}
	b.taken += n
	b.done += n / 4 // they are cleared
	return b.ask()
}

// stopEvery is how many pixels are gone over, or bytes taken, between two
// looks at Params.Stop: a few milliseconds.
const stopEvery = 1 << 20

// stopped asks Params.Stop now.
func (b *budget) stopped() error {
	if b.stop != nil && b.ended == nil {
		b.asked = b.done + b.taken
		b.ended = b.stop.Err()
	}
	return b.ended
}

// ask asks Params.Stop, if it is time to.
func (b *budget) ask() error {
	if b.done+b.taken-b.asked >= stopEvery {
		return b.stopped()
	}
	return b.ended
}

// work takes the work of going over n pixels from the budget.
func (b *budget) work(n int64) error {
	if b.ended != nil {
		return b.ended
	}
	if n > 8*b.max-b.done {
		// It is not done.
		b.done = max(b.done, 8*b.max)
		b.ended = fmt.Errorf("%w: %d pixels gone over", ErrTooLarge, b.done)
		return b.ended
	}
	b.done += n
	return b.ask()
}

// listCost is what 8 bytes take in a list that grows: themselves, those
// they are copied from and what is free after them.
const listCost = 24

// newBitmap makes a picture of w by h pixels, all 0.
func (b *budget) newBitmap(w, h int64) (*bitmap, error) {
	if w < 0 || h < 0 || w > MaxSide || h > MaxSide {
		return nil, damaged("a bitmap of %d by %d pixels", w, h)
	}
	stride := strideOf(int(w))
	// 64 bytes for the bitmap itself: there can be many without pixels.
	if err := b.take(int64(stride)*h + 64); err != nil {
		return nil, err
	}
	return &bitmap{w: int(w), h: int(h), stride: stride, pix: make([]byte, stride*int(h))}, nil
}

// picture makes the result of the page: its rows put together to the
// bytes of their pixels, and inverted. It is nil if the decoding was given
// up.
func (d *decoder) picture() []byte {
	if d.page == nil {
		return nil
	}
	// Not work that the limit holds: what was decoded before the limit is
	// still given.
	askEvery := stopEvery/d.page.stride + 1
	pix := d.page.pix
	stride := (d.params.Width + 7) / 8
	for y := 0; y < d.params.Height; y++ {
		if y%askEvery == 0 {
			if err := d.stopped(); err != nil && !errors.Is(err, ErrTooLarge) {
				return nil
			}
		}
		// Whole words: what is written after the end of the row is before
		// the next one, and written over by it.
		src, dst := pix[y*d.page.stride:][:d.page.stride], pix[y*stride:]
		for i := 0; i < len(src); i += 8 {
			binary.BigEndian.PutUint64(dst[i:], ^binary.BigEndian.Uint64(src[i:]))
		}
	}
	return pix[:stride*d.params.Height]
}
