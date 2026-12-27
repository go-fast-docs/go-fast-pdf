// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"sync/atomic"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/jpx"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// JPEG 2000 images (JPXDecode, ISO 32000-1, 7.4.9), which few programs
// open: they are decoded (internal/jpx) and written again, as JPEG, or as
// PNG where the picture has a mask, opacity of its own (SMaskInData), a
// table of colours or is a stencil. The picture is made as the page shows
// it, like that of any other image (raster.go, layers.go).
//
// A colour space in the image's dictionary is used in place of the one in
// the data, and so are the dictionary's masks. The dictionary's
// BitsPerComponent is not used: the depth is the data's. Its Decode array
// is applied, as for the other images.

// maxJPXBytes bounds the memory that decoding one picture takes, with its
// samples.
const maxJPXBytes = 1 << 30

// jpxKind is formOfImage for JPEG 2000 data: its media type, from the
// dictionaries alone, nothing decoded. Where the data's own colour space
// is the only one and it cannot be read, the type is that of the file's
// bytes.
func jpxKind(f *file.File, fr *function.Reader, xobj syntax.Value) imageKind {
	png, jpg := imageKind{mime: mimePNG, jpx: true}, imageKind{mime: mimeJPEG, jpx: true}
	if v := f.Resolve(xobj.Get("ImageMask")); v.Kind == syntax.Bool && v.N != 0 {
		return png
	}
	if v := f.Resolve(xobj.Get("ColorSpace")); !v.IsNull() {
		cs, _ := readColourSpace(f, fr, v, 0, 0, nil)
		switch cs.fam {
		case famNone:
			return imageKind{mime: "image/jp2", jpx: true}
		case famIndexed:
			return png
		}
	}
	if in, _ := f.Resolve(xobj.Get("SMaskInData")).Integer(); in == 1 || in == 2 {
		return png
	}
	if _, _, ok := maskSize(f, xobj); ok {
		return png
	}
	return jpg
}

// jpxPicture makes the picture of the JPEG 2000 data of src, in the
// position t, as kind says it is delivered. What it takes is taken from
// room; most bounds one stream. Where no picture can be made, the data is
// given as the file holds it (image/jp2), with why in stored.
func jpxPicture(f *file.File, fr *function.Reader, src imageSrc, kind imageKind, data []byte, t corepicture.Turn, limit func() int64, room *int64, work *int) (pic picture, todo *making, err error) {
	xobj := src.v
	w, _ := f.Resolve(xobj.Get("Width")).Integer()
	h, _ := f.Resolve(xobj.Get("Height")).Integer()
	stored := func(why string) picture {
		return picture{data: data, mime: "image/jp2", file: true, width: int(w), height: int(h), stored: why}
	}
	// Where a limit stops the conversion, the picture is the file's bytes,
	// as for a JPEG (jpegPicture's limited).
	limited := func() (picture, *making, error) {
		p := stored(jpxNotDecoded(errPictureLimit))
		p.limit = true
		return p, nil, nil
	}
	if limit() <= 0 {
		return limited() // a limit of 0 is none
	}
	stencil := false
	if v := f.Resolve(xobj.Get("ImageMask")); v.Kind == syntax.Bool && v.N != 0 {
		stencil = true
	}
	// The colour space of the PDF, in place of the one the data says.
	var cs colourSpace
	opt := jpx.Options{Stop: src.stop}
	fromData := false
	if stencil {
		opt.Colours = 1
	} else if v := f.Resolve(xobj.Get("ColorSpace")); !v.IsNull() {
		var why string
		cs, why = readColourSpace(f, fr, v, 0, limit(), work)
		*room -= cs.decoded
		switch {
		case cs.cut != nil:
			return limited()
		case cs.fam == famNone:
			return stored("its colours are not known, " + why), nil, nil
		case limit() <= 0:
			return limited()
		}
		opt.Colours, opt.Coded = cs.n, cs.fam == famIndexed
	} else {
		fromData = true
	}
	info, err := jpx.ReadInfo(data, opt)
	if err != nil {
		switch {
		case errors.Is(err, jpx.ErrStopped):
			return picture{}, nil, errStopped
		case errors.Is(err, jpx.ErrLimit):
			return limited()
		default:
			return stored(jpxNotDecoded(err)), nil, nil
		}
	}
	if fromData && !stencil {
		if cs = jpxSpace(info); cs.fam == famNone {
			return stored(fmt.Sprintf("%d channels in no colour space that is read", info.Colours)), nil, nil
		}
		opt.Colours = cs.n
	}
	n := max(opt.Colours, 1)
	inData := int64(0)
	if !stencil {
		inData, _ = f.Resolve(xobj.Get("SMaskInData")).Integer()
	}
	switch {
	case info.Colours < n:
		return stored(fmt.Sprintf("%d channels in a colour space of %d components", info.Colours, n)), nil, nil
	case cs.fam == famIndexed && info.Depth > 8:
		return stored(fmt.Sprintf("a table of colours for samples of %d bits", info.Depth)), nil, nil
	case f.Resolve(xobj.Get("Mask")).Kind == syntax.Array && info.Depth != 8:
		return stored(fmt.Sprintf("a range of colours left out, of samples of %d bits", info.Depth)), nil, nil
	case int64(info.Width)*int64(info.Height) > maxImagePixels:
		return limited()
	}
	if !stencil {
		opt.Alpha = info.Alpha && (inData == 1 || inData == 2)
		info.Premultiplied = inData == 2
	}
	opt.Bytes = !opt.Coded
	opt.Limit = min(*room, maxJPXBytes)

	// The mask, read now so that what it takes is counted; the picture is
	// made of its pixels where they are finer (layers.go).
	var m mask
	if !stencil && !opt.Alpha {
		var decoded int64
		var why string
		var cut bool
		m, decoded, why, cut = readMask(f, src, n, 8, limit())
		if *room -= decoded; cut {
			return limited()
		}
		if why != "" {
			pic.stored, pic.limit = why, m.limit
		}
	}
	// What is made of the samples, and the size: that of the mask, where it
	// is finer and there is room.
	s := samples{width: info.Width, height: info.Height, bpc: 8, n: n}
	px := int64(s.width) * int64(s.height)
	ow, oh := s.width, s.height
	masked := opt.Alpha || !m.none()
	made := pixelBytes(&s, &cs, stencil, masked) * px
	if masked {
		made += px // the alpha
	}
	coarse := false
	if m.finer(s.width, s.height) {
		ow, oh = finest(s.width, s.height, m.s.width, m.s.height)
		fine := layerBytes(s.width, s.height, ow, oh)
		if (ow != s.width || oh != s.height) && fine+rowBytes(t, ow, oh) <= *room {
			made = fine
		} else {
			ow, oh, coarse = s.width, s.height, true
			pic.stored = coarser + errPictureLimit.Error()
		}
	}
	made += rowBytes(t, ow, oh)
	samples := px * int64(n)
	if opt.Alpha {
		samples += px // the opacity
	}
	counts := samples + made + cs.labBytes(px)
	if counts > *room {
		return limited()
	}
	*room -= counts
	pic.mime = kind.mime
	pic.width, pic.height = t.Size(ow, oh)
	dec := decodeOf(f, xobj, s.n, s.bpc, &cs, stencil)
	held := int64(len(data)) + int64(len(m.s.data)) + samples + made + pngRowsHeld(pic.width)
	// instead is the file's bytes, given where the picture cannot be made.
	instead := func(err error) (*picture, error) {
		var bound boundError
		switch {
		case errors.Is(err, errStopped), errors.Is(err, jpx.ErrStopped):
			return nil, errStopped
		case errors.As(err, &bound), errors.Is(err, jpx.ErrLimit):
			p := stored(jpxNotDecoded(errPictureLimit))
			p.limit = true
			return &p, nil
		}
		p := stored(jpxNotDecoded(err))
		return &p, nil
	}
	// decode makes the picture, not yet written as a file: or says what
	// is given in its place. layer says that it is for a layer of another
	// picture, which may be one that has no pixels made (seenThrough).
	decode := func(layer bool, stop *atomic.Bool) (rastered image.Image, damaged error, in *picture, err error) {
		img, damage := jpx.Decode(data, opt)
		if img == nil {
			in, err = instead(damage)
			return nil, nil, in, err
		}
		if fromData && !stencil {
			switch img.Space {
			case jpx.SpaceYCC:
				if err := img.YCCToRGB(); err != nil {
					in, err = instead(err)
					return nil, nil, in, err
				}
			case jpx.SpaceBlack:
				for i, v := range img.Samples {
					img.Samples[i] = 255 - v
				}
			}
		}
		s := s
		s.data = img.Samples
		alpha := img.Opacity
		if alpha != nil && info.Premultiplied {
			divide(s.data, alpha, n)
		}
		if alpha != nil {
			rastered, err = raster(dec, &s, &cs, false, alpha, t, work, stop)
		} else {
			rastered, err = drawn(layer, dec, &s, &cs, stencil, &m, ow, oh, t, work, stop)
		}
		if err != nil {
			in, err = instead(err)
			return nil, nil, in, err
		}
		if damaged = damage; damaged == nil {
			damaged = m.s.damaged
		}
		return rastered, damaged, nil, nil
	}
	return pic, &making{held: held, inTurn: cs.fam == famFunc && !stencil, coarse: coarse, run: func(stop *atomic.Bool) (picture, error) {
		out := pic
		rastered, damaged, in, err := decode(false, stop)
		if err != nil {
			return picture{}, err
		}
		if in != nil {
			return *in, nil
		}
		out.damaged = damaged
		var buf bytes.Buffer
		if kind.mime == mimeJPEG {
			err = corepicture.WriteJPEG(&stopWriter{&buf, stop}, opaqueImage(rastered))
		} else if sm, ok := rastered.(*sampleImage); ok && sm.rows() {
			err = writeSamplePNG(&buf, sm, stop)
		} else {
			err = encodePNG(&pngEncoder, &buf, rastered, stop)
		}
		if err != nil {
			if in, err = instead(err); err != nil {
				return picture{}, err
			}
			return *in, nil
		}
		out.data = buf.Bytes()
		return out, nil
	}, draw: func(stop *atomic.Bool) (image.Image, error, error) {
		rastered, damaged, in, err := decode(true, stop)
		if err == nil && in != nil {
			err = errors.New(in.stored)
		}
		return rastered, damaged, err
	}}, nil
}

// jpxSpace is the colour space of a picture whose dictionary has none:
// the one its data names, or by the number of its channels.
func jpxSpace(info jpx.Info) colourSpace {
	switch {
	case info.Space == jpx.SpaceLab && info.Colours >= 3:
		// The ranges that JP2 gives CIELab where it names none: a of 170
		// with its 0 at 128 of 255, b of 200 with its 0 at 96.
		return colourSpace{fam: famLab, n: 3, ab: [4]float64{-170 * 128. / 255, 170 * 127. / 255, -200 * 96. / 255, 200 * 159. / 255}}
	case info.Space == jpx.SpaceCMYK && info.Colours >= 4:
		return colourSpace{fam: famCMYK, n: 4}
	case (info.Space == jpx.SpaceRGB || info.Space == jpx.SpaceYCC) && info.Colours >= 3:
		return colourSpace{fam: famRGB, n: 3}
	case info.Space == jpx.SpaceGray || info.Space == jpx.SpaceBlack:
		return colourSpace{fam: famGray, n: 1}
	}
	switch info.Colours {
	case 1:
		return colourSpace{fam: famGray, n: 1}
	case 3:
		return colourSpace{fam: famRGB, n: 3}
	case 4:
		return colourSpace{fam: famCMYK, n: 4}
	}
	return colourSpace{}
}

// jpxNotDecoded is why a JPEG 2000 image is given as it is in the file.
func jpxNotDecoded(err error) string {
	return "a JPEG 2000 image that is not decoded: " + err.Error()
}

// divide takes the opacity out of samples that were multiplied by it.
func divide(data, alpha []byte, n int) {
	for i, a := range alpha {
		if a == 0 || a == 255 {
			continue
		}
		for c, v := range data[i*n : (i+1)*n] {
			data[i*n+c] = uint8(min((int(v)*255+int(a)/2)/int(a), 255))
		}
	}
}
