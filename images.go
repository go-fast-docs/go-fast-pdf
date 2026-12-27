// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// imageSrc is an image: an image XObject, or an inline image, whose
// dictionary is v and whose data, from its content stream, is data.
type imageSrc struct {
	v      syntax.Value
	data   []byte
	inline bool
	// stop ends what is made of it while it is read; nil for never.
	stop *atomic.Bool
	// hold is told of the bytes that its samples, and those of its mask,
	// are about to take, and waits until there is memory for them; nil
	// where nobody counts them (pictureMaker.hold).
	hold func(n int64)
	// took, for an image that is a file of its own, is what reading it took
	// before, for another position (storedImage); nil where nobody asks.
	took *int64
	// jbig2 reads the JBIG2 data of the image and of its mask, and keeps
	// what the next image may use too; nil where nothing is kept.
	jbig2 *jbig2Reader
}

// maskedBy returns the mask m of the image, as an image.
func (src imageSrc) maskedBy(m syntax.Value) imageSrc {
	src.v, src.data, src.inline = m, nil, false
	return src
}

func (src imageSrc) reserve(n int64) {
	if src.hold != nil && n > 0 {
		src.hold(n)
	}
}

// decode returns the data of the image through its filters, up to the
// codec it ends with (file.File.DecodeImage), and what that took. The bytes
// are the caller's.
func (src imageSrc) decode(f *file.File, limit int64) ([]byte, string, int64, error) {
	if !src.inline {
		return f.DecodeImage(src.v, []byte{}, limit)
	}
	// The data runs to the white space before EI, which may be one byte
	// of it or not: a length the dictionary gives says, and the end of
	// JPEG data does. Samples are read for as many bytes as they need.
	raw := src.data
	if n, ok := src.v.Get("Length").Integer(); ok && n >= 0 && n <= int64(len(raw)) {
		raw = raw[:n]
	}
	data, codec, took, err := f.DecodeImageBytes(src.v, raw, []byte{}, limit)
	if codec == "DCTDecode" || codec == "DCT" {
		end := bytes.LastIndex(data, []byte{0xFF, 0xD9})
		if end >= 0 && len(bytes.TrimSpace(data[end+2:])) == 0 {
			data = data[:end+2]
		}
	}
	return data, codec, took, err
}

// pngEncoder writes the PNGs. Its buffers, a compressor's state of
// hundreds of kilobytes, are kept for the next image: a page can have
// thousands of small ones.
var pngEncoder = png.Encoder{BufferPool: &pngBuffers{}}

// maskedEncoder writes the JPEG pictures with a mask: at the fastest
// level. What a JPEG leaves of a photograph does not compress well at any
// (the 131 of a report of 2,410 pages take the same 52 MB), and drawings
// take 8 % more. Samples with a mask would take 20 % more.
var maskedEncoder = png.Encoder{BufferPool: &pngBuffers{}, CompressionLevel: png.BestSpeed}

// widePNG is the width from which a picture is encoded with buffers of its
// own: image/png keeps six rows of the widest it has written (pngRowsHeld).
const widePNG = 1 << 15

// encodePNG writes img, which is not used afterwards, to out, by enc. It
// ends with errStopped soon after stop holds true.
func encodePNG(enc *png.Encoder, out *bytes.Buffer, img image.Image, stop *atomic.Bool) error {
	w := &stopWriter{out, stop}
	if img.Bounds().Dx() > widePNG {
		return (&png.Encoder{CompressionLevel: enc.CompressionLevel}).Encode(w, img)
	}
	err := enc.Encode(w, img)
	// The buffers wait for the next picture with this one and what it was
	// written to: both are let go of here.
	w.w = nil
	switch m := img.(type) {
	case *image.Gray:
		m.Pix = nil
	case *image.Gray16:
		m.Pix = nil
	case *image.Paletted:
		m.Pix = nil
	case *image.RGBA:
		m.Pix = nil
	case *image.RGBA64:
		m.Pix = nil
	case *image.NRGBA:
		m.Pix = nil
	case *image.NRGBA64:
		m.Pix = nil
	case *sampleImage:
		m.s = nil
	}
	return err
}

type pngBuffers struct{ p sync.Pool }

func (b *pngBuffers) Get() *png.EncoderBuffer {
	buf, _ := b.p.Get().(*png.EncoderBuffer)
	return buf
}

func (b *pngBuffers) Put(buf *png.EncoderBuffer) { b.p.Put(buf) }

// The media types of the data that is made or looked into.
const (
	mimeJPEG = "image/jpeg"
	mimePNG  = "image/png"
)

// imageKind says how the data of an image can be delivered.
type imageKind struct {
	// mime is the media type of what is delivered, empty when the
	// image's encoding is not one this library delivers.
	mime string
	// samples is set for an image whose samples are written as PNG, jpeg
	// for a JPEG (jpeg.go), and jpx for JPEG 2000 (jpeg2000.go). All are
	// given as the page shows them.
	samples, jpeg, jpx bool
	why                string // why not, for the warning
	// width and height are the size the picture is made with, in the
	// position it is stored in, for one of these two (shownSize).
	width, height int
}

// shown reports whether the data of the image is made as the page shows
// it, in its position: that of the others is as it is stored.
func (k *imageKind) shown() bool { return k.samples || k.jpeg || k.jpx }

// kindOfImage reads from the image's dictionary how its data can be
// delivered, the functions of its colour space by fr, and with what size,
// where its dictionary gives it w by h pixels. Nothing is decoded.
//
// JPEG data is handed over as it is where it is the picture the page
// shows, and is otherwise written again: as PNG for an image with a mask
// that can be read, which the dictionaries say. JPEG 2000 data is decoded and written
// as JPEG, or as PNG where it has a mask or a table of colours (jpeg2000.go).
// Samples, and CCITT fax and JBIG2 data, are written as PNG (raster.go).
func kindOfImage(f *file.File, fr *function.Reader, src imageSrc, w, h int) imageKind {
	k := formOfImage(f, fr, src)
	if k.shown() {
		k.width, k.height = shownSize(f, src.v, w, h)
	}
	return k
}

// formOfImage is kindOfImage but for the size.
func formOfImage(f *file.File, fr *function.Reader, src imageSrc) imageKind {
	xobj := src.v
	if xobj.Kind != syntax.Stream && !(src.inline && xobj.Kind == syntax.Dict) {
		return imageKind{why: "the image is not a stream"}
	}
	codec := "" // of samples of one bit
	switch lastFilter(f, xobj).NameString() {
	case "DCTDecode", "DCT":
		if _, _, ok := maskSize(f, xobj); ok {
			return imageKind{mime: mimePNG, jpeg: true}
		}
		return imageKind{mime: mimeJPEG, jpeg: true}
	case "JPXDecode":
		return jpxKind(f, fr, xobj)
	case "CCITTFaxDecode", "CCF":
		codec = "CCITT fax"
	case "JBIG2Decode":
		if src.inline {
			return imageKind{why: "JBIG2 data inside a content stream, where the format does not allow it"}
		}
		codec = "JBIG2"
	}
	png := imageKind{mime: mimePNG, samples: true}
	if mask := f.Resolve(xobj.Get("ImageMask")); mask.Kind == syntax.Bool && mask.N != 0 {
		return png
	}
	cs, why := readColourSpace(f, fr, xobj.Get("ColorSpace"), 0, 0, nil)
	if cs.fam == famNone {
		return imageKind{why: why}
	}
	if codec != "" {
		if cs.n != 1 {
			return imageKind{why: codec + " data in a colour space of more than one component"}
		}
		return png
	}
	switch bpc, _ := f.Resolve(xobj.Get("BitsPerComponent")).Integer(); bpc {
	case 1, 2, 4, 8, 16:
	default:
		return imageKind{why: fmt.Sprintf("%d bits per component", bpc)}
	}
	return png
}

// What pictures may take, in one place. What a JPEG or PNG file counts for
// is the same in all the libraries and go-fast-core's to say
// (picture.Floor); it stands here once more, with what is of a PDF alone.
//
// The room, under a limit L on decoded bytes (pictureRoom):
//
//	work   8*L   what is decoded for pictures, and what making them counts for
//	files  L     the bytes of pictures that are files of their own, as read;
//	             a file read again, for another position, counts for work
//	             while there is enough of it
//	data   L     the data handed on, as it is in the file or made
//
// None of it is taken from what the pages have. Past work, a picture that
// is a file is given as it is stored (image.as_stored and limit.exceeded),
// and any other has no data. Past files or data, it has none, and for data
// nor has any after it.
//
// What a picture counts for against work, all known before it is made:
//
//	a JPEG that is decoded:
//	    1024 + file + max(blocks, made) + blocks*(scans-1)/4
//	a PNG that is decoded (XPS):
//	    1024 + 8*file + 16*rows + size*px, size 1 with a table of colours, 8
//	    of 16 bits, else 4
//	and either in an XPS document, for reading its header:
//	    1024 + file
//	samples:
//	    1024 + the bytes decoded + made
//	and for each, the bytes decoded for its mask and its colour space, and 4
//	for each colour of a table
//
//	decoded  what each filter of a stream put out, or took in where that is
//	         more, whatever came of it (file.File.DecodeCounted); then the
//	         samples of CCITT data, with each row rounded up to a byte, of a
//	         JPEG mask, w*h + w*h*(scans-1)/4, and of JBIG2 data the same as
//	         of CCITT, or an eighth of the pixels gone over where that is
//	         more, with 6 for each bit of its codes and 1 for each of an
//	         integer (jbig2.Result.Used); and as much for its globals, once
//	         for the images that follow each other with the same: 1.18 times
//	         the samples for scanned pages. With it, what the objects
//	         weigh that are read for a picture, where one has more than some
//	         1,000 values (file.File.Heavy), and what the object streams
//	         decode to that only its data uses, each once
//	file   the bytes of the file
//	px     its pixels
//	blocks the samples of the blocks of a JPEG: its width and its height
//	       each rounded up to whole blocks (8 times the greatest sampling
//	       factor), times its components
//	rows   of a PNG, its height, and the greater of its height and its width,
//	       as many as it can have as it is shown
//	made   the bytes of the pixels made, and 16 for each row of a PNG
//	       written, as it is shown:
//	       a JPEG  px in gray, 4*px in colour, 5*px with a mask; components*px
//	               for one that is only turned (XPS)
//	       samples 0 where they are written as they are, px for gray of 8
//	               and 16 bits and an ink of up to 8, 4*px for others, and
//	               5*px with a mask
//	       5*px + 4*(the pixels of the result) with a mask finer than the
//	       picture; 4 where that is of one colour
//	       and 12*px more in the colours of Lab, which are dear to make
//
// Beside it, the functions of colour spaces have a count of operations
// (maxFunctionWork), with those of a table of colours made by one.
//
// A picture that takes more than 1 GiB at once (picture.JPEG.Cost), has more
// than 2^28 pixels or 100 scans is not made either.

// rowBytes is what the rows of a PNG count for beside its pixels, of a
// picture stored with w by h pixels and shown in the position t: a row
// takes its own calls and its own filter, though it be of one pixel. It is
// what package picture counts for one.
func rowBytes(t corepicture.Turn, w, h int) int64 {
	_, rows := t.Size(w, h)
	return 16 * int64(rows)
}

// pngRowsHeld is what the encoders keep of the rows of a PNG of w pixels
// while they write it: image/png six of them of up to 4 bytes a pixel (8 of
// 16 bits, in XPS alone), writeSamplePNG eight of up to a byte a pixel.
func pngRowsHeld(w int) int64 { return 6 * 4 * (int64(w) + 1) }

// errNoRoom is a picture whose data is not given because the room for
// pictures is used up.
var errNoRoom = fmt.Errorf("the room for pictures is used up: %w", file.ErrTruncated)

// errNoFiles is the same where that for the files of pictures is
// (pictureRoom.files).
var errNoFiles = fmt.Errorf("the room for the files of pictures is used up: %w", file.ErrTruncated)

// readFile returns the file that an image is, a JPEG or JPEG 2000, and
// takes what reading it takes from what there is for that; most bounds one.
func readFile(f *file.File, src imageSrc, most int64, rooms *pictureRoom) ([]byte, error) {
	before := int64(0)
	if src.took != nil {
		before = *src.took
	}
	room := rooms.again(before)
	if *room <= 0 {
		return nil, errNoFiles // a limit of 0 is none
	}
	short := *room <= most
	data, codec, took, err := src.decode(f, min(*room, most))
	switch *room -= took; {
	case err == file.ErrTruncated && short:
		return nil, errNoFiles
	case err != nil:
		return nil, err
	case codec == "":
		return nil, errors.New("the image's filters do not end in the codec its dictionary names")
	}
	if src.took != nil {
		*src.took = took
	}
	return data, nil
}

// coarser is why a picture has not the pixels of its mask (layers.go).
const coarser = "its mask has more pixels than it and is brought down to its size: "

// imageData returns the picture of an image in the position t, as kind
// says it is delivered. The functions of its colour space are read by fr,
// and their work over the image taken from work. What is decoded for it,
// and what making it counts for, is taken from rooms; most bounds one
// stream. The error is errNoRoom or errNoFiles where there was too little
// of it, and file.ErrTruncated for a stream of more.
//
// Where the pixels have work left in them, the picture is not made yet,
// and todo is what makes it. All that is read of the file is read here,
// and all that counts against a limit is counted here.
func imageData(f *file.File, fr *function.Reader, src imageSrc, kind imageKind, t corepicture.Turn, most int64, rooms *pictureRoom, work *int) (pic picture, todo *making, err error) {
	xobj := src.v
	if !kind.samples {
		data, err := readFile(f, src, most, rooms)
		if err != nil {
			return pic, nil, err
		}
		if !kind.jpeg && !kind.jpx {
			return picture{data: data, mime: kind.mime}, nil, nil
		}
		limit := func() int64 { return min(rooms.work, most) }
		if kind.jpeg {
			pic, todo = jpegPicture(f, fr, src, data, t, limit, &rooms.work, work)
			return pic, todo, nil
		}
		pic, todo, err = jpxPicture(f, fr, src, kind, data, t, limit, &rooms.work, work)
		return pic, todo, err
	}
	room := &rooms.work
	// What the next stream may decode to. A limit of 0 is none where it is
	// used, and is not passed on.
	short := false // the room was the less
	limit := func() int64 {
		short = *room <= most
		return min(*room, most)
	}
	defer func() {
		if err == file.ErrTruncated && short {
			err = errNoRoom
		}
	}()
	if limit() <= 0 {
		return pic, nil, errNoRoom
	}
	stencil := false
	if mask := f.Resolve(xobj.Get("ImageMask")); mask.Kind == syntax.Bool && mask.N != 0 {
		stencil = true
	}
	*room -= corepicture.Floor
	if limit() <= 0 {
		return pic, nil, errNoRoom
	}
	cs := colourSpace{n: 1}
	if !stencil {
		var why string
		cs, why = readColourSpace(f, fr, xobj.Get("ColorSpace"), 0, limit(), work)
		*room -= cs.decoded
		switch {
		case cs.cut != nil:
			return pic, nil, cs.cut
		case cs.fam == famNone:
			return pic, nil, errors.New(why)
		case limit() <= 0:
			return pic, nil, errNoRoom
		}
	}
	s, decoded, err := readSamples(f, src, cs.n, false, limit())
	if *room -= decoded; err != nil {
		return pic, nil, err
	}
	pic.mime = mimePNG
	var m mask
	if !stencil {
		var cut bool
		m, decoded, pic.stored, cut = readMask(f, src, cs.n, s.bpc, limit())
		if *room -= decoded; cut {
			return pic, nil, file.ErrTruncated
		}
		pic.limit = m.limit
	}
	if pic.damaged = s.damaged; pic.damaged == nil {
		pic.damaged = m.s.damaged
	}
	// What is made beside the samples, and the size: that of the mask,
	// where it is finer and there is room.
	px := int64(s.width) * int64(s.height)
	ow, oh, ink := s.width, s.height, false
	made := pixelBytes(&s, &cs, stencil, !m.none()) * px
	if !m.none() {
		made += px // the alpha
	}
	if m.finer(s.width, s.height) {
		ow, oh = finest(s.width, s.height, m.s.width, m.s.height)
		ink = ow == m.s.width && oh == m.s.height && s.oneColour(src.stop)
		fine := layerBytes(s.width, s.height, ow, oh)
		switch {
		case ink:
			made = 4
		case (ow != s.width || oh != s.height) && fine+rowBytes(t, ow, oh) <= *room:
			made = fine
		default:
			ow, oh = s.width, s.height
			pic.stored, pic.limit = coarser+errPictureLimit.Error(), true
		}
	}
	made += rowBytes(t, ow, oh)
	counts := made + cs.labBytes(px)
	if counts > *room {
		return pic, nil, errNoRoom
	}
	*room -= counts
	pic.width, pic.height = t.Size(ow, oh)
	dec := decodeOf(f, xobj, s.n, s.bpc, &cs, stencil)
	draw := func(layer bool, work *int, stop *atomic.Bool) (image.Image, error) {
		if ink {
			one := samples{width: 1, height: 1, bpc: s.bpc, n: s.n, data: s.data}
			img, err := raster(dec, &one, &cs, false, []byte{255}, 0, work, stop)
			if err != nil {
				return nil, err
			}
			return inked(img.(*image.NRGBA).NRGBAAt(0, 0), &m, t), nil
		}
		return drawn(layer, dec, &s, &cs, stencil, &m, ow, oh, t, work, stop)
	}
	encode := func(img image.Image, stop *atomic.Bool) (picture, error) {
		var out bytes.Buffer
		var err error
		if m, ok := img.(*sampleImage); ok && m.rows() {
			err = writeSamplePNG(&out, m, stop)
		} else {
			err = encodePNG(&pngEncoder, &out, img, stop)
		}
		made := pic
		made.data = out.Bytes()
		return made, err
	}
	held := int64(len(s.data)) + int64(len(m.s.data)) + made + pngRowsHeld(pic.width)
	if cs.fam == famFunc && !stencil {
		// The work of the function is known when the colours are made.
		src.reserve(made)
		img, err := draw(false, work, src.stop)
		if err != nil {
			return pic, nil, err
		}
		return pic, &making{held: held, run: func(stop *atomic.Bool) (picture, error) {
			return encode(img, stop)
		}, draw: func(*atomic.Bool) (image.Image, error, error) { return img, pic.damaged, nil }}, nil
	}
	return pic, &making{held: held, run: func(stop *atomic.Bool) (picture, error) {
		img, err := draw(false, nil, stop)
		if err != nil {
			return picture{}, err
		}
		return encode(img, stop)
	}, draw: func(stop *atomic.Bool) (image.Image, error, error) {
		img, err := draw(true, nil, stop)
		return img, pic.damaged, err
	}}, nil
}

// drawn makes the picture of samples with their mask, of ow by oh pixels:
// as many as the samples have, or more (layered). layer says that it is for
// a layer of another picture, which may be one with no pixels made
// (seenThrough).
func drawn(layer bool, dec [][2]float64, s *samples, cs *colourSpace, stencil bool, m *mask, ow, oh int, t corepicture.Turn, work *int, stop *atomic.Bool) (image.Image, error) {
	if layer {
		if p := through(dec, s, cs, stencil, m, ow, oh, t); p != nil {
			return p, nil
		}
	}
	if ow == s.width && oh == s.height {
		alpha, err := m.over(s, stop)
		if err != nil {
			return nil, err
		}
		img, err := raster(dec, s, cs, stencil, alpha, t, work, stop)
		return img, err
	}
	// Opaque, so that it is of the one kind that has an alpha.
	alpha := bytes.Repeat([]byte{255}, s.width*s.height)
	img, err := raster(dec, s, cs, false, alpha, 0, work, stop)
	if err != nil {
		return nil, err
	}
	return layered(img.(*image.NRGBA), m, ow, oh, t, stop)
}

// damage counts the images of a part whose JBIG2 data is damaged and was
// read as far as it could be, with what is wrong with that of the first.
type damage struct {
	n   int
	why string
}

func (d *damage) add(why string) {
	if d.n++; d.n == 1 {
		d.why = why
	}
}

// warn says it on the part.
func (d *damage) warn(part *gofastcore.Part) {
	if d.n == 0 {
		return
	}
	what := "an image on the page is given as far as its data could be read: "
	if d.n > 1 {
		what = fmt.Sprintf("%d images on the page are given as far as their data could be read; of the first: ", d.n)
	}
	part.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged, what+printable(d.why))
}

// image completes one image block: its ID, its media type and size and,
// when data is asked for, its bytes on the first block that shows the
// image. inline counts the images of the page that have no object of
// their own.
//
// lay is set for an image that is a layer of a picture (merged.go): what is
// found of it is written there, and where it is fit to be one its picture
// is not made yet.
func (st *state) image(out *pageOut, ref imageRef, inline *int, lay *layerPart) {
	part, view := &out.part, out.view
	if st.f.x != nil {
		st.fixedImage(out, ref)
		return
	}
	// What the image is, is read through the view of its page
	// (pageOut.view), and what reading it does to the file is done with the
	// page's, whether data is asked for or not. Its data is read through a
	// view of its own (File.Record).
	f := view
	if f == nil {
		f = st.f.f
	}
	img := part.Blocks[ref.block].Image
	wantData := st.f.opts.Images == gofastcore.ImagesData && !out.held
	// What is found while the image is read is said when the part is
	// handed on (deliver).
	var given *givenImage
	defer func() {
		if r := recover(); r != nil {
			// A panic in the decoders, the colour spaces or the functions:
			// the image's block stays, without its data (internalError).
			if given != nil {
				given.pic, given.failed = picture{}, internalError(r)
				return
			}
			img.MIME, img.Data = "", nil
			imageFailed(part, internalError(r))
		}
	}()
	if panicHook != nil {
		panicHook("image")
	}
	var src imageSrc
	if ref.obj == 0 {
		// An image in the content stream, or one that is not an object
		// of its own: it has no number, and gets one by its page and its
		// place on it, so that a page's part does not depend on the
		// pages before it.
		*inline++
		img.ID = "inline-" + strconv.Itoa(part.Number) + "-" + strconv.Itoa(*inline)
		if !ref.inline {
			if wantData {
				out.shown = append(out.shown, shownImage{img: img, given: &givenImage{why: "the image is not an object of its own"}, first: true})
			}
			return
		}
		src = imageSrc{v: ref.dict, data: ref.data, inline: true}
	} else {
		img.ID = "obj-" + strconv.FormatInt(ref.obj, 10)
	}
	if st.funcs == nil {
		st.funcs, st.kindFuncs = function.NewReader(st.f.f), function.NewReader(st.f.f)
		st.funcWork, st.pictureStms = maxFunctionWorkAll, map[int64]bool{}
	}
	st.kindFuncs.Through(f)
	// An image shown again is not read again: its dictionary, which can be
	// of any size, is looked at once for each position.
	of := &storedImage{}
	if ref.obj != 0 {
		of = st.storedImage(img.ID)
	}
	if !of.known {
		heavy := f.Heavy()
		if ref.obj != 0 {
			src.v = f.Object(ref.obj)
		}
		of.kind, of.known = kindOfImage(f, st.kindFuncs, src, img.Width, img.Height), true
		if wantData {
			st.pictures.read(f.Heavy() - heavy)
		}
	}
	kind := of.kind
	img.MIME = kind.mime
	storedW, storedH := img.Width, img.Height
	// What the page's clip cuts off the picture, in the pixels it is
	// stored with: the size the picture is made in (kind.width, height)
	// where it is shown, and of the image itself otherwise. The picture is
	// given whole, as it is stored; the block states the cut.
	width, height := storedW, storedH
	if kind.shown() {
		width, height = kind.width, kind.height
	}
	_, img.Crop, _ = ref.cut.Of(width, height)
	// One drawing: the image in its position. The data of an image made
	// as the page shows it differs from one position to another, and its
	// ID with it: equal IDs are equal data. An image in the content
	// stream is drawn once for its ID.
	drawing := img.ID
	if ref.obj != 0 {
		drawing += ref.turn.Suffix()
	}
	if kind.shown() {
		img.ID = drawing
		img.Width, img.Height = ref.turn.Size(kind.width, kind.height)
	}
	if lay != nil {
		lay.img, lay.shows, lay.fill = img, kind.shown() && kind.why == "" && kind.mime != "image/jp2", ref.fill
		// By its dictionary, which is not read again here for an image
		// that was drawn before.
		lay.gray, lay.few = layerTones(f, f.Object(ref.obj), ref.fill)
	}
	if !wantData {
		return
	}
	was, ok := st.images[drawing]
	if ok && (lay == nil || !lay.shows || img.Crop != nil) {
		out.shown = append(out.shown, shownImage{img: img, given: was})
		return
	}
	given = &givenImage{why: kind.why}
	if ref.obj != 0 {
		given.of, src.took = of, &of.took
	}
	if ok {
		// A layer that was given on a page before, as a mark that is on all
		// pages can be: read once more, to be made with the others. Where it
		// is not, it is the one given before.
		lay.was = was
		defer func() {
			if !lay.ok {
				out.givenBefore(given, was)
			}
		}()
	} else {
		st.images[drawing] = given
	}
	shown := len(out.shown)
	out.shown = append(out.shown, shownImage{img: img, given: given, first: true})
	if kind.mime == "" {
		return
	}
	var pic picture
	var todo *making
	var err error
	read := false
	work := min(maxFunctionWork, st.funcWork)
	left := work
	given.notes = f.Record(func(f *file.File) {
		if ref.obj != 0 {
			src.v = f.Object(ref.obj)
		}
		st.funcs.Through(f)
		if lay != nil {
			lay.stencil = isStencil(f, src.v)
		}
		if !kind.shown() {
			// The same data in every position, and it is given once; what
			// the page does with it is said of each.
			given.pic = picture{mime: kind.mime}
		}
		if kind.shown() || of.reads(given) {
			if read = !st.making.next(given, *st.pictures); read {
				src.hold, src.stop, src.jbig2 = st.making.hold, st.stop, &st.jbig2
				st.making.work()
				defer st.making.leave()
				pic, todo, err = imageData(f, st.funcs, src, kind, ref.turn, st.f.imageStream, st.pictures, &left)
			}
		} else {
			out.shown[shown].first = false
		}
		st.pictures.read(f.Heavy())
	})
	st.funcWork -= work - left
	if cost := f.RecordCost(given.notes, st.pictureStms); cost > 0 {
		st.pictures.read(cost)
	}
	if !read {
		return
	}
	if err == nil {
		if pic.mime == mimeJPEG && pic.width == 0 {
			pic.width, pic.height = storedW, storedH // its header does not say
		}
		if pic.stored == "" {
			pic.stored = given.pic.stored
		}
		given.pic = pic
		if lay != nil && pic.stored == "" && !pic.limit && (todo != nil && todo.draw != nil && !todo.inTurn || todo == nil && pic.file && pic.mime == mimeJPEG) {
			// A layer: made with the others, or given as it is here, once
			// all of them are read (mergeLayers).
			lay.ok, lay.given, lay.pic, lay.todo = true, given, pic, todo
			return
		}
		st.givePicture(given, todo)
		return
	}
	given.pic = picture{}
	st.making.let()
	var bound boundError
	switch {
	case err == errStopped:
	case err == errNoRoom:
		given.bound = boundPictureRoom
	case err == errNoFiles:
		given.bound = boundPictureFiles
	case err == file.ErrTruncated:
		given.bound = boundPictureStream
	case errors.As(err, &bound):
		given.bound = bound.bound
	default:
		given.why = err.Error()
	}
}

// printable returns s for a message: a reason can quote a name of the
// file, which can hold any byte. Control characters, C0 and C1, are '?',
// and bytes that are no UTF-8 are U+FFFD.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7F && r <= 0x9F {
			return '?'
		}
		return r
	}, strings.ToValidUTF8(s, "\uFFFD"))
}
