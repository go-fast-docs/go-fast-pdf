// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package jpx decodes JPEG 2000 pictures, as the JPXDecode filter of a
// PDF gives them: a codestream as it is, or in a JP2 or JPX file.
//
// It is written from the standard, ITU-T T.800 (ISO/IEC 15444-1), whose
// clauses and tables the comments name, and from ISO 32000 for what a
// PDF makes of such a picture.
//
// A picture is cut into tiles, and each tile into its components, which
// are gray pictures of their own: the red, the green and the blue, or a
// brightness and two differences. Each is halved in width and height, up
// to 32 times, by a wavelet transform, which keeps what each halving
// loses in three bands. The coefficients of the bands are cut into
// code-blocks of at most 4,096, each coded by itself, the highest bits of
// all its coefficients first, by an arithmetic coder. What is coded comes
// in packets: one for each component, resolution level, part of the
// picture (precinct) and layer of quality, in one of five orders.
//
// The decoder reads the headers of all the packets of a tile, which say
// where the data of each code-block is. Then it makes the picture row by
// row from the top: a row of the picture asks for the rows of the bands
// it is made of, and they for the code-blocks they are in. So it holds
// the picture that it returns and one row of code-blocks of each band,
// and not the coefficients of the whole.
//
// All of Part 1 of the standard is read but samples of more than 16 bits,
// code-blocks of more than 30 bit-planes and pictures of more than
// 1,048,576 pixels on a side. Of an ICC profile only the kind of its colour
// space is read. What Part 2 and the high-throughput coder of Part 15 add
// to the codestream is refused (ErrUnsupported).
package jpx

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
)

var (
	// ErrDamaged is for data that is not what the standard says, or that
	// ends early. With it, Decode returns what it could decode. Without
	// it, the data can be damaged all the same: see Decode.
	ErrDamaged = errors.New("jpx: damaged data")
	// ErrUnsupported is for data that needs more than this package reads.
	ErrUnsupported = errors.New("jpx: not supported")
	// ErrLimit is for a picture that takes more than Options.Limit, or
	// whose packets take more work than any that a program writes.
	ErrLimit = errors.New("jpx: the picture takes more than the limit")
	// ErrStopped is for a decoding that Options.Stop ended.
	ErrStopped = errors.New("jpx: stopped")

	errCut = fmt.Errorf("%w: it ends early", ErrDamaged)
)

// Space is the colour space of a picture.
type Space int

const (
	// SpaceUnknown is for a codestream without a file around it, and for
	// a file that names none of those below.
	SpaceUnknown Space = iota
	SpaceGray
	SpaceRGB
	// SpaceYCC is sYCC; see YCCToRGB.
	SpaceYCC
	SpaceCMYK
	// SpaceLab is CIE L*a*b*.
	SpaceLab
	// SpaceBlack is of one component whose highest value is black.
	SpaceBlack
)

// Info is what the headers of a picture say.
type Info struct {
	// Width and Height are those of its finest component.
	Width, Height int
	// Colours is how many channels of colour a pixel has.
	Colours int
	// Depth is the bits of a sample, those of the deepest channel of
	// colour.
	Depth int
	Space Space
	// Alpha says that there is one channel of opacity, for the whole
	// picture, and Premultiplied that the colours were multiplied by it.
	Alpha, Premultiplied bool
	// Components is how many components are coded; with a palette there
	// can be fewer than channels.
	Components int
	// Subsampled says that a channel of colour has fewer samples than the
	// picture has pixels; each is then given to the pixels from its own to
	// that of the next. Programs do that with the differences of a
	// brightness and two differences, also where Space does not say that
	// there are such.
	Subsampled bool
}

// Options say what is decoded of a picture.
type Options struct {
	// Limit bounds the bytes that the decoder takes, with those of the
	// picture it returns. 0 is none at all: nothing is decoded.
	Limit int64
	// Colours is how many channels of colour are wanted, the first ones;
	// 0 is for all.
	Colours int
	// Alpha asks for the channel of opacity.
	Alpha bool
	// Coded asks for the components as they are coded, whatever the file
	// says of a palette and of what each channel is for: for a PDF whose
	// own colour space is a table of colours.
	Coded bool
	// Bytes asks for samples of 8 bits, whatever their depth: Info.Depth is
	// then 8.
	Bytes bool
	// Stop, when not nil, ends the decoding once it holds true.
	Stop *atomic.Bool
}

// Image is a picture.
type Image struct {
	Info
	// Samples are the colours of the pixels, row after row: Colours
	// samples for each, of one byte, or of two, the high one first, when
	// Depth is above 8. The highest value of a sample is 2^Depth-1: a
	// channel of fewer bits than Depth is stretched to it, and one of
	// signed values is moved up by half of its range.
	Samples []byte
	// Opacity is one byte for each pixel, 255 for opaque; nil when it was
	// not asked for or there is none.
	Opacity []byte

	stop *atomic.Bool
}

// infoLimit is the Limit of ReadInfo: more than what the headers of the
// most components can say takes.
const infoLimit = 32 << 20

// ReadInfo reads the headers of a picture, as Decode would with the same
// options. It takes 32 MiB at the most, whatever their Limit.
func ReadInfo(data []byte, opt Options) (Info, error) {
	opt.Limit = infoLimit
	d, err := open(data, opt)
	if err != nil {
		return Info{}, err
	}
	return d.info, nil
}

// Decode decodes a picture. It returns an image and an error, ErrDamaged,
// when it finds that the data is damaged or ends early: what could not be
// decoded is then as if it were all alike, or less sharp than it would be,
// and what comes of damaged data is wrong. Every other error comes without
// an image.
//
// It cannot always find that. The data of a code-block has no checksum, and
// almost any bytes decode to something: a bit that is wrong there shows
// only when the decoder comes to the end of the data much too early or too
// late, or at a mark that some encoders write (TestDamageSeen measures how
// often). Damage in the headers of the packets nearly always shows.
func Decode(data []byte, opt Options) (*Image, error) {
	d, err := open(data, opt)
	if err != nil {
		return nil, err
	}
	img, err := d.decode()
	if err != nil {
		return nil, err
	}
	return img, d.damage
}

// channelCost is what the limit counts for a channel, in the lists that
// are made of them.
const channelCost = 192

// maxPixels bounds the width and the height of a picture, so that a row of
// it, between two looks at Options.Stop, is of some milliseconds.
const maxPixels = 1 << 20

// channel is a channel of the picture: a component as it is, or through
// a column of the palette.
type channel struct {
	comp, column int
	depth        int
}

type decoder struct {
	file     *file
	cs       *codestream
	stop     *atomic.Bool
	ticks    int   // see tick
	left     int64 // of the limit
	steps    int64 // of the work on packets
	info     Info
	channels []channel // of colour
	alpha    *channel
	damage   error // the first
	block    blockDecoder
}

// The work of finding the packets is counted in steps: one is a code-block
// looked at for a packet, or a place looked at for where a packet may be.
// The data alone does not bound it, as a packet of one byte can be of any
// number of code-blocks. It is bounded by what a picture can need: some
// steps for each pixel (one of three components, 20 layers and
// code-blocks of 32 by 32 takes a twentieth of one), for each byte, and
// for any picture, and by maxWork for them all.
const (
	pixelWork = 64
	byteWork  = 8
	anyWork   = 1 << 18
	maxWork   = 1 << 27

	// stepsPerLook is the steps, as a power of two, between two looks at
	// Options.Stop: some milliseconds.
	stepsPerLook = 18
)

func (d *decoder) take(n int64) error {
	if n > d.left {
		return ErrLimit
	}
	d.left -= n
	return nil
}

func (d *decoder) work(n int64) error {
	before := d.steps
	if d.steps -= n; d.steps < 0 {
		return fmt.Errorf("%w: the work of its packets", ErrLimit)
	}
	if before>>stepsPerLook != d.steps>>stepsPerLook && d.stopped() {
		return ErrStopped
	}
	return nil
}

// tick is for each turn of a loop that goes over the data, as marker
// segments and boxes, of which every one takes some bytes of it: such a
// loop is bounded by the data, and looks at Options.Stop here.
func (d *decoder) tick() error {
	if d.ticks++; d.ticks%(1<<12) == 0 && d.stopped() {
		return ErrStopped
	}
	return nil
}

func (d *decoder) stopped() bool { return d.stop != nil && d.stop.Load() }

func (d *decoder) damaged(err error) {
	if d.damage == nil {
		d.damage = err
	}
}

// open reads the headers, and finds which channels are wanted.
func open(data []byte, opt Options) (*decoder, error) {
	if int64(len(data)) > 1<<32-1 {
		return nil, errUnsupported("%d bytes of data", len(data))
	}
	d := &decoder{stop: opt.Stop, left: min(opt.Limit, math.MaxInt)}
	f, err := readFile(d, data)
	if err != nil {
		return nil, err
	}
	d.file, d.cs = f, &codestream{data: f.code}
	if err := d.cs.readMain(d); err != nil {
		return nil, err
	}
	if err := d.findChannels(opt); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *decoder) findChannels(opt Options) error {
	f, comps := d.file, d.cs.comps
	if err := d.take(int64(max(len(comps), len(f.mapping))) * channelCost); err != nil {
		return err
	}
	all := make([]channel, 0, max(len(comps), len(f.mapping)))
	if f.mapping == nil || opt.Coded {
		for i, c := range comps {
			all = append(all, channel{comp: i, column: -1, depth: c.depth})
		}
	} else {
		for _, m := range f.mapping {
			if m.comp >= len(comps) || m.column >= len(f.palette.depths) {
				return fmt.Errorf("%w: the mapping of the components", ErrDamaged)
			}
			c := channel{comp: m.comp, column: m.column, depth: comps[m.comp].depth}
			if m.column >= 0 {
				c.depth = f.palette.depths[m.column]
			}
			all = append(all, c)
		}
	}
	// Which channels are colours, by the colour they are.
	if f.defs == nil || opt.Coded {
		d.channels = all
	} else {
		colours := make([]*channel, len(all)+1)
		opacities, twice := 0, false
		defined := make([]bool, len(all))
		for _, def := range f.defs {
			if def.channel >= len(all) {
				continue
			}
			c := &all[def.channel]
			defined[def.channel] = true
			switch {
			case def.kind == 0 && def.assoc >= 1 && def.assoc <= len(all):
				twice = twice || colours[def.assoc] != nil
				colours[def.assoc] = c
			case (def.kind == 1 || def.kind == 2) && def.assoc == 0:
				d.alpha = c
				d.info.Premultiplied = def.kind == 2
				opacities++
			}
		}
		if opacities != 1 {
			d.alpha, d.info.Premultiplied = nil, false
		}
		d.channels = make([]channel, 0, len(all))
		for _, c := range colours[1:] {
			if c != nil {
				d.channels = append(d.channels, *c)
			}
		}
		for i, ok := range defined {
			if !ok {
				d.channels = append(d.channels, all[i])
			}
		}
		if len(d.channels) == 0 || twice {
			// Something has to be the picture: the channels as if the box
			// were not there.
			d.channels, d.alpha, d.info.Premultiplied = all, nil, false
			d.damaged(fmt.Errorf("%w: no channel is said to be a colour, or two to be the same", ErrDamaged))
		}
	}
	if opt.Colours > 0 && opt.Colours < len(d.channels) {
		d.channels = d.channels[:opt.Colours]
	}
	if len(d.channels) == 0 {
		return fmt.Errorf("%w: no channel of colour", ErrDamaged)
	}
	info := &d.info
	info.Alpha = d.alpha != nil
	if !opt.Alpha {
		d.alpha = nil
	}
	info.Space, info.Colours, info.Components = f.space, len(d.channels), len(comps)
	dx, dy := 255, 255
	for _, c := range d.wanted() {
		comp := comps[c.comp]
		dx, dy = min(dx, comp.dx), min(dy, comp.dy)
		if comp.depth > 16 {
			return errUnsupported("samples of %d bits", comp.depth)
		}
	}
	for _, c := range d.channels {
		info.Depth = max(info.Depth, c.depth)
		info.Subsampled = info.Subsampled || comps[c.comp].dx != dx || comps[c.comp].dy != dy
	}
	if opt.Bytes {
		info.Depth = 8
	}
	info.Width = ceilDiv(d.cs.x1, dx) - ceilDiv(d.cs.x0, dx)
	info.Height = ceilDiv(d.cs.y1, dy) - ceilDiv(d.cs.y0, dy)
	if info.Width <= 0 || info.Height <= 0 {
		return fmt.Errorf("%w: a picture without pixels", ErrDamaged)
	}
	if info.Width > maxPixels || info.Height > maxPixels {
		return errUnsupported("a picture of %d by %d pixels", info.Width, info.Height)
	}
	return nil
}

// wanted returns the channels that are decoded.
func (d *decoder) wanted() []channel {
	if d.alpha == nil {
		return d.channels
	}
	return append(d.channels[:len(d.channels):len(d.channels)], *d.alpha)
}
