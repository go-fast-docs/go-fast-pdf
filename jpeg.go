package gofastpdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"sync/atomic"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// JPEG pictures, as the page shows them.
//
// The bytes of a JPEG are handed on as they are in the file where any
// reader of JPEG makes of them the picture on the page. Where the PDF
// says more of the picture than its bytes do, they are decoded and the
// picture is written again (jpegPicture):
//
//   - the page shows it turned or mirrored (turn.go);
//   - its colours are not gray, RGB or the YCbCr that stands for RGB:
//     four components are inks, which programs that know nothing of the
//     PDF take for their opposite, or for nothing; a Separation is the
//     tint of an ink; a Decode array can turn every sample round;
//   - it has a mask.
//
// With a mask it is written as PNG, for JPEG has no transparency, else
// as JPEG. Its samples become colours as those of any image do
// (raster.go). What cannot be decoded is handed on as it is in the file,
// and the page says so (warnImageAsStored).

const (
	// jpegQuality is the quality JPEG is written at.
	jpegQuality = 92
	// maxJPEGScans bounds the scans of a JPEG that is decoded. Each goes
	// over the whole picture however few bytes it has; a progressive JPEG
	// has about 10.
	maxJPEGScans = 100
	// maxPictureBytes bounds the memory one JPEG is decoded in.
	maxPictureBytes = 1 << 30
)

// errPictureLimit is a picture not made as the page shows it because of
// the bounds on that (boundPictures).
var errPictureLimit = errors.New("decoding it would take more than the limits allow")

// picture is the data of an image, ready to be handed on.
type picture struct {
	data []byte
	mime string
	// width and height are its size in pixels, 0 where the image's
	// dictionary says it.
	width, height int
	// stored says why the picture is not as the page shows it, or not in
	// all things; "" when it is. limit is set when that is for a limit.
	stored string
	limit  bool
	// file is set for the bytes of a file that the page shows otherwise,
	// or may: the image as it is stored.
	file bool
	// damaged is what is wrong with JBIG2 data that was read as far as it
	// could be, that of the picture or of its mask; nil for nothing.
	damaged error
}

// jpegHeader is what a JPEG says of itself before its first scan.
type jpegHeader struct {
	width, height int
	n             int // components
	ids           [4]byte
	maxH, maxV    int // the greatest sampling factors
	progressive   bool
	jfif          bool
	adobe         int // the transformation of Adobe's marker, -1 for none
	scan          int // where the first scan is
	scans         int
}

// readJPEGHeader reads the header of a JPEG; ok is false where it has
// none that can be read.
func readJPEGHeader(data []byte) (h jpegHeader, ok bool) {
	h.adobe = -1
	h.scan = jpegSegments(data, func(marker byte, p []byte) {
		switch {
		case marker == 0xE0 && bytes.HasPrefix(p, []byte("JFIF\x00")):
			h.jfif = true
		case marker == 0xEE && len(p) >= 12 && bytes.HasPrefix(p, []byte("Adobe")):
			h.adobe = int(p[11])
		case isSOF(marker) && h.n == 0 && len(p) >= 6 && int(p[5]) <= 4 && len(p) >= 6+3*int(p[5]):
			h.height, h.width, h.n = int(p[1])<<8|int(p[2]), int(p[3])<<8|int(p[4]), int(p[5])
			h.progressive = marker == 0xC2
			for c := range h.n {
				h.ids[c] = p[6+3*c]
				h.maxH, h.maxV = max(h.maxH, int(p[7+3*c]>>4)), max(h.maxV, int(p[7+3*c]&15))
			}
		}
	})
	if h.scan == 0 || h.n == 0 || h.width == 0 || h.height == 0 || h.maxH == 0 || h.maxV == 0 {
		return h, false
	}
	// The coded pixels cannot hold the marker of a scan.
	h.scans = bytes.Count(data[h.scan:], []byte{0xFF, 0xDA})
	return h, true
}

// isSOF reports whether a marker begins a frame: SOF0 to SOF15, but for
// DHT, JPG and DAC.
func isSOF(m byte) bool { return m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC }

// jpegSegments calls each with the segments of a JPEG before its first
// scan, and returns where that is, 0 for none.
func jpegSegments(data []byte, each func(marker byte, p []byte)) (scan int) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return 0
	}
	for i := 2; i+4 <= len(data); {
		m := data[i+1]
		switch {
		case data[i] != 0xFF, m == 0xFF:
			i++ // not a marker, which decoders pass over, or a fill byte
			continue
		case m == 0, m == 1, m >= 0xD0 && m <= 0xD8:
			i += 2 // no segment
			continue
		case m == 0xD9:
			return 0
		case m == 0xDA:
			return i
		}
		n := int(data[i+2])<<8 | int(data[i+3])
		if n < 2 || i+2+n > len(data) {
			return 0
		}
		each(m, data[i+4:i+2+n])
		i += 2 + n
	}
	return 0
}

// transformed reports whether the first three components are luminance
// and chrominance. In a PDF (ISO 32000-1, table 13) Adobe's marker says
// it, else the ColorTransform of the filter's parameters, -1 for none,
// else the number of components: three are, unless they are named R, G
// and B in a file without the marker of JFIF, whose three are always, and
// four are not.
func (h *jpegHeader) transformed(param int) bool {
	switch {
	case h.adobe >= 0:
		return h.adobe != 0
	case param == 0 || h.n == 3 && h.namedRGB() && !h.jfif:
		return false
	}
	return h.n == 3 || param > 0
}

func (h *jpegHeader) namedRGB() bool { return string(h.ids[:3]) == "RGB" }

// asRead reports whether a reader that has only the JPEG takes its three
// components for what transformed says: such readers go by JFIF's marker
// first, and know nothing of the filter's parameters.
func (h *jpegHeader) asRead(transformed bool) bool {
	return transformed == (h.jfif || h.adobe > 0 || h.adobe < 0 && !h.namedRGB())
}

// reader returns the JPEG without what its header says of its colours,
// and with markers that make image/jpeg take the first three components
// as transformed says. An end is put after it: a JPEG that has all its
// pixels and no end is whole.
func (h *jpegHeader) reader(data []byte, transformed bool, stop *atomic.Bool) io.Reader {
	head := []byte{0xFF, 0xD8}
	switch {
	case h.n == 3:
		// With JFIF's marker the components are always taken for YCbCr,
		// and left as they are (image.YCbCr).
		head = append(head, "\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"...)
	case h.n == 4:
		head = append(head, "\xFF\xEE\x00\x0EAdobe\x00\x64\x00\x00\x00\x00"...)
		head = append(head, 2*btou8(transformed))
	}
	jpegSegments(data, func(m byte, p []byte) {
		if m >= 0xE0 && m <= 0xEF || m == 0xFE {
			return // an application's, or a comment
		}
		n := len(p) + 2
		head = append(append(head, 0xFF, m, byte(n>>8), byte(n)), p...)
	})
	return io.MultiReader(bytes.NewReader(head), &stopReader{bytes.NewReader(data[h.scan:]), stop}, bytes.NewReader([]byte{0xFF, 0xD9}))
}

// errStopped ends the decoding and the writing of a picture when the
// context of the reading ends. What was read of the page is thrown away.
var errStopped = errors.New("the reading was ended")

type stopReader struct {
	r    io.Reader
	stop *atomic.Bool
}

func (r *stopReader) Read(p []byte) (int, error) {
	if stopped(r.stop) {
		return 0, errStopped
	}
	return r.r.Read(p)
}

type stopWriter struct {
	w    io.Writer
	stop *atomic.Bool
}

func (w *stopWriter) Write(p []byte) (int, error) {
	if stopped(w.stop) {
		return 0, errStopped
	}
	return w.w.Write(p)
}

// cost returns what decoding the JPEG takes, and making of it a picture of
// made bytes of pixels, with what its mask takes: need is the most memory
// at once, and counts what it counts for (pictureFloor): what one scan and
// the encoder take, and a quarter of it for every scan after the first. All
// follows from the header, so what is left for the pictures after it is
// known before it is decoded, and is the same whether it can be or not.
func (h *jpegHeader) cost(made int64) (need, counts int64) {
	mw, mh := 8*h.maxH, 8*h.maxV
	// The decoder makes whole blocks, of each component as if none had
	// fewer samples than another.
	blocks := int64((h.width+mw-1)/mw*mw) * int64((h.height+mh-1)/mh*mh) * int64(h.n)
	planes := blocks
	if h.progressive {
		planes *= 5 // four bytes more for each coefficient, until the end
	}
	px := int64(h.width) * int64(h.height)
	counts = pictureFloor + max(blocks, made) + blocks*int64(max(h.scans-1, 0))/4
	// The samples side by side, and the picture.
	return max(planes+px*int64(h.n)+made, counts), counts
}

// fits reports whether the JPEG may be decoded, for a picture of made
// bytes: room is what is left for the pictures.
func (h *jpegHeader) fits(made, room int64) bool {
	need, _ := h.cost(made)
	return int64(h.width)*int64(h.height) <= maxImagePixels && h.scans <= maxJPEGScans && need <= min(room, maxPictureBytes)
}

// samples decodes the JPEG, one that fits, into samples of 8 bits.
func (h *jpegHeader) samples(data []byte, transformed bool, stop *atomic.Bool) (s samples, err error) {
	img, err := jpeg.Decode(h.reader(data, transformed, stop))
	if err != nil {
		return s, err
	}
	w, ht := h.width, h.height
	s = samples{width: w, height: ht, bpc: 8, n: h.n}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != ht {
		return s, errors.New("a JPEG of another size than it says")
	}
	switch img := img.(type) {
	case *image.Gray:
		s.data = packRows(img.Pix, img.Stride, w, ht)
	case *image.YCbCr:
		s.data = make([]byte, 3*w*ht)
		if !fillRGB(s.data, img, w, ht, transformed, stop) {
			return s, errStopped
		}
	case *image.CMYK:
		// The decoder gives the opposite of each ink, as Adobe's programs
		// write them: the PDF says by its Decode array where they do.
		for i, v := range img.Pix {
			img.Pix[i] = 255 - v
		}
		s.data = img.Pix
	default:
		return s, errors.New("a JPEG of colours that are not known")
	}
	return s, nil
}

// packRows takes the bytes between the rows of w out of pix, where the
// rows are stride bytes apart.
func packRows(pix []byte, stride, w, h int) []byte {
	if stride != w {
		for y := range h {
			copy(pix[y*w:(y+1)*w], pix[y*stride:])
		}
	}
	return pix[:w*h]
}

// fillRGB writes the three components of each pixel of img side by side:
// made RGB, or as they are. It returns false where stop ended it.
func fillRGB(dst []byte, img *image.YCbCr, w, h int, transformed bool, stop *atomic.Bool) bool {
	wide := sharing(img)
	for y := range h {
		if stopped(stop) {
			return false
		}
		ys := img.Y[img.YOffset(0, y):][:w]
		c := img.COffset(0, y)
		cb, cr := img.Cb[c:], img.Cr[c:]
		row := dst[3*w*y:][:3*w]
		for x, v := range ys {
			p := row[3*x : 3*x+3 : 3*x+3]
			if transformed {
				p[0], p[1], p[2] = color.YCbCrToRGB(v, cb[x/wide], cr[x/wide])
			} else {
				p[0], p[1], p[2] = v, cb[x/wide], cr[x/wide]
			}
		}
	}
	return true
}

// deviceSpace is the colour space of n components that says nothing
// more.
func deviceSpace(n int) colourSpace {
	switch n {
	case 1:
		return colourSpace{fam: famGray, n: 1}
	case 3:
		return colourSpace{fam: famRGB, n: 3}
	case 4:
		return colourSpace{fam: famCMYK, n: 4}
	}
	return colourSpace{}
}

// jpegColours reads the colour space of a JPEG of n components, as
// readColourSpace does. One that has another number of components than
// the JPEG, or is left out, is that of the JPEG's components, and so is
// one that cannot be read, of which why says what it is.
func jpegColours(f *file.File, fr *function.Reader, xobj syntax.Value, n int, limit int64, work *int) (cs colourSpace, why string) {
	v := f.Resolve(xobj.Get("ColorSpace"))
	if !v.IsNull() {
		if cs, why = readColourSpace(f, fr, v, 0, limit, work); cs.cut != nil {
			return cs, why
		}
	}
	if cs.fam == famNone || cs.n != n {
		decoded := cs.decoded
		cs = deviceSpace(n)
		cs.decoded = decoded
	}
	return cs, why
}

// decodes reports whether an image's Decode array changes the samples of
// a colour space of n components that go from 0 to 1: it has two numbers
// for each, and what follows them says nothing.
func decodes(f *file.File, xobj syntax.Value, n int) bool {
	list := f.Resolve(xobj.Get("Decode")).Elems()
	for i, v := range list[:min(2*n, len(list))] {
		if x, ok := f.Resolve(v).Float(); ok && x != float64(i%2) {
			return true
		}
	}
	return false
}

// jpegPicture returns the picture of a JPEG image in the position t: its
// bytes as they are in the file where they are that picture, else
// decoded, and written again. Those bytes, which are data, count for
// nothing here. limit bounds each stream read, and what is
// decoded, and what decoding the JPEG takes, is taken from
// room: where there is too little left of it, the file's bytes are given.
// Where the picture is still to be made, todo is what makes it
// (imageData).
func jpegPicture(f *file.File, fr *function.Reader, src imageSrc, data []byte, t turn, limit func() int64, room *int64, work *int) (pic picture, todo *making) {
	uprightEXIF(data)
	pic = picture{data: data, mime: mimeJPEG, file: true}
	_, _, masked := maskOf(f, src.v)
	h, ok := readJPEGHeader(data)
	if !ok {
		v := f.Resolve(src.v.Get("ColorSpace"))
		cs, _ := readColourSpace(f, fr, v, 0, 0, nil)
		if t != 0 || masked || decodes(f, src.v, 4) || !v.IsNull() && cs.fam != famGray && cs.fam != famRGB {
			pic.stored = "a JPEG whose header cannot be read"
		}
		return pic, nil
	}
	pic.width, pic.height = h.width, h.height
	changed := decodes(f, src.v, h.n)
	param := -1
	if v, ok := f.Resolve(lastParms(f, src.v).Get("ColorTransform")).Integer(); ok {
		param = int(btou8(v != 0))
	}
	cs, why := jpegColours(f, fr, src.v, h.n, 0, nil)
	transformed := h.transformed(param)
	if why != "" {
		pic.stored = "its colours are not known, " + why
	}
	// The mask is read first: the JPEG is not written again for one that
	// cannot be.
	limited := func() (picture, *making) {
		pic.limit, pic.stored = true, notDecoded+errPictureLimit.Error()
		return pic, nil
	}
	var m mask
	if masked {
		if limit() <= 0 {
			return limited() // a limit of 0 is none
		}
		var decoded int64
		var cut bool
		m, decoded, why, cut = readMask(f, src, h.n, 8, limit())
		if *room -= decoded; cut {
			return limited()
		}
		if why != "" {
			pic.stored, pic.limit = why, m.limit
		}
	}
	gray := cs.fam == famGray && h.n == 1
	same := !changed && (gray || cs.fam == famRGB && h.n == 3)
	if t == 0 && m.none() && same && (gray || h.asRead(transformed)) {
		return pic, nil
	}
	if todo = convertJPEG(f, fr, src, &h, pic, &m, t, gray, same, transformed, limit, room, work); todo == nil {
		return limited()
	}
	return pic, todo
}

const notDecoded = "a JPEG that is not decoded: "

// convertJPEG returns what decodes the JPEG raw and writes the picture
// that the page shows, with the mask m: raw itself where it proves damaged. What that
// takes is taken from room here, and nil is returned where there is too
// little. gray says that it is made of gray pixels, and same that it has
// the colours of the JPEG, whose profile then goes with it.
func convertJPEG(f *file.File, fr *function.Reader, src imageSrc, h *jpegHeader, raw picture, m *mask, t turn, gray, same, transformed bool, limit func() int64, room *int64, work *int) *making {
	pic := picture{stored: raw.stored, limit: raw.limit, damaged: m.s.damaged}
	px := int64(h.width) * int64(h.height)
	made := 4 * px
	if gray {
		made = px
	}
	ow, oh := h.width, h.height
	coarse := false
	if !m.none() {
		made = 5*px + rowBytes(t, ow, oh) // the alpha
		if m.finer(ow, oh) {
			ow, oh = finest(ow, oh, m.s.width, m.s.height)
			if fine := layerBytes(h.width, h.height, ow, oh) + rowBytes(t, ow, oh); (ow != h.width || oh != h.height) && h.fits(fine, *room) {
				made = fine
			} else {
				ow, oh, coarse = h.width, h.height, true
				pic.stored = coarser + errPictureLimit.Error()
			}
		}
	}
	if !h.fits(made, *room) {
		return nil
	}
	need, counts := h.cost(made)
	*room -= counts
	if limit() <= 0 {
		return nil // a limit of 0 is none
	}
	cs, _ := jpegColours(f, fr, src.v, h.n, limit(), work)
	if *room -= cs.decoded + cs.labBytes(px); cs.cut != nil || *room < 0 {
		return nil
	}
	dec := decodeOf(f, src.v, h.n, 8, &cs, false)
	pic.width, pic.height = t.size(ow, oh)
	return &making{
		held:   need + int64(len(raw.data)) + int64(len(m.s.data)) + pngRowsHeld(pic.width),
		inTurn: cs.fam == famFunc,
		coarse: coarse,
		run: func(stop *atomic.Bool) (picture, error) {
			notMade := func(err error) (picture, error) {
				var bound boundError
				if errors.Is(err, errStopped) {
					return picture{}, err
				}
				if errors.As(err, &bound) {
					raw.limit, err = true, errPictureLimit
				}
				raw.stored = notDecoded + err.Error()
				return raw, nil
			}
			s, err := h.samples(raw.data, transformed, stop)
			if err != nil {
				return notMade(err)
			}
			img, err := drawn(dec, &s, &cs, false, m, ow, oh, t, work, stop)
			if err != nil {
				return notMade(err)
			}
			var out bytes.Buffer
			if !m.none() {
				pic.mime = mimePNG
				err = encodePNG(&maskedEncoder, &out, img, stop)
				pic.data = out.Bytes()
				return pic, err
			}
			pic.mime = mimeJPEG
			err = jpeg.Encode(&stopWriter{&out, stop}, opaqueImage(img), &jpeg.Options{Quality: jpegQuality})
			pic.data = out.Bytes()
			if err == nil && same {
				pic.data = withProfile(pic.data, raw.data)
			}
			return pic, err
		},
	}
}

// withProfile returns the JPEG out with the colour profile of the JPEG
// from, where that has one.
func withProfile(out, from []byte) []byte {
	var profile []byte
	jpegSegments(from, func(m byte, p []byte) {
		if m == 0xE2 && bytes.HasPrefix(p, []byte("ICC_PROFILE\x00")) {
			n := len(p) + 2
			profile = append(append(profile, 0xFF, m, byte(n>>8), byte(n)), p...)
		}
	})
	if profile == nil {
		return out
	}
	return bytes.Join([][]byte{out[:2], profile, out[2:]}, nil)
}

// uprightEXIF makes the orientation that the EXIF data of a JPEG states 1,
// upright, in data itself. What shows a PDF or an XPS document does not
// look at it, and a program that is given the JPEG alone may turn the
// picture by it.
func uprightEXIF(data []byte) {
	jpegSegments(data, func(m byte, p []byte) {
		if m != 0xE1 || len(p) < 14 || string(p[:6]) != "Exif\x00\x00" {
			return
		}
		p = p[6:] // a TIFF file, whose first directory has it
		var order binary.ByteOrder = binary.BigEndian
		if p[0] == 'I' {
			order = binary.LittleEndian
		}
		at := int64(order.Uint32(p[4:]))
		if at+2 > int64(len(p)) {
			return
		}
		p = p[at:]
		for n := order.Uint16(p); n > 0 && len(p) >= 14; n, p = n-1, p[12:] {
			if e := p[2:14]; order.Uint16(e) == 0x0112 && order.Uint16(e[2:]) == 3 {
				order.PutUint16(e[8:], 1)
			}
		}
	})
}

// opaqueImage returns an image of raster that has no alpha as one of the
// kinds that image/jpeg writes fast, and gray as gray.
func opaqueImage(img image.Image) image.Image {
	switch m := img.(type) {
	case *image.NRGBA:
		return &image.RGBA{Pix: m.Pix, Stride: m.Stride, Rect: m.Rect} // opaque: the same bytes
	case image.PalettedImage:
		pal, ok := m.ColorModel().(color.Palette)
		if !ok {
			return img
		}
		b := m.Bounds()
		var cols [256]color.NRGBA
		gray := true
		for i, c := range pal {
			c := c.(color.NRGBA)
			cols[i] = c
			gray = gray && c.R == c.G && c.G == c.B
		}
		if gray {
			out := image.NewGray(b)
			for i := range out.Pix {
				out.Pix[i] = cols[m.ColorIndexAt(i%b.Dx(), i/b.Dx())].R
			}
			return out
		}
		out := image.NewRGBA(b)
		for i := range len(out.Pix) / 4 {
			c := cols[m.ColorIndexAt(i%b.Dx(), i/b.Dx())]
			p := out.Pix[4*i : 4*i+4]
			p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		}
		return out
	}
	return img
}
