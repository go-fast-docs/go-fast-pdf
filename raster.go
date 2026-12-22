package gofastpdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"sync/atomic"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/ccitt"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/jbig2"
	"github.com/go-fast-docs/go-fast-pdf/internal/jpx"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// The pixels of an image whose data is its samples.
//
// The samples of an image are its colour components, one to four per
// pixel of 1, 2, 4, 8 or 16 bits each, row after row, each row starting
// on a byte. Its Decode array maps them onto the range of each
// component, and its colour space makes colours of them:
//
//   - DeviceGray, CalGray and ICC profiles of one component are gray;
//   - DeviceRGB, CalRGB and ICC profiles of three are RGB;
//   - DeviceCMYK and ICC profiles of four are CMYK, made RGB from the
//     measured colours of the inks of a common way of printing
//     (inkTable): an ICC profile is not read;
//   - Lab is made RGB through CIE XYZ, its white point made the white
//     of sRGB;
//   - Separation and DeviceN (and NChannel) are inks: the file gives a
//     function of their tints (internal/function) that makes a colour of
//     another of these spaces, its alternate, and that colour is
//     delivered. Separation's All and None are made so too;
//   - Indexed picks a colour of its table, of any of these.
//
// Pattern is not delivered.
//
// What the image's samples cannot say is said by its mask, which makes
// pixels transparent: a soft mask (SMask, an image of gray samples whose
// values are how opaque each pixel is), a mask image (Mask, a stencil
// whose 1 samples leave the image out), or ranges of colour (Mask as an
// array: a pixel whose every sample is in its range is left out). Of a
// picture and a mask of two sizes, the one with fewer pixels is brought
// to the size of the other (layers.go). A mask that cannot be
// read leaves the image without one.
//
// A stencil mask (ImageMask) has no colour of its own: it paints with
// the colour that is current when it is drawn. It is delivered black
// where it paints, white elsewhere.
//
// CCITT fax and JBIG2 data is decoded into samples of 1 bit
// (internal/ccitt, internal/jbig2).

const (
	// maxImagePixels bounds the images written as PNG; the bytes decoded
	// for them count against Limits.MaxDecodedBytes too.
	maxImagePixels = corepicture.MaxPixels
	// maxColourSpaceDepth bounds the colour spaces followed from one: an
	// ICC profile's alternate, the base of an indexed one.
	maxColourSpaceDepth = 8
	// maxColourants is the most inks of a DeviceN colour space.
	maxColourants = 32
)

// maxFunctionWork bounds the work of the functions of colour spaces
// over one image, in operations (function.Func.Cost): about a second;
// maxFunctionWorkAll bounds it over all the images of a reading of a
// document. They are variables for their tests.
var (
	maxFunctionWork    = 1 << 28
	maxFunctionWorkAll = 1 << 30
)

// family is the kind of a colour space, as far as its samples go.
type family int

const (
	famNone family = iota
	famGray
	famRGB
	famCMYK
	famLab
	famIndexed
	famFunc // Separation, DeviceN
)

// colourSpace is what is needed of a colour space to make colours of
// samples.
type colourSpace struct {
	fam family
	n   int // components per sample
	// Lab: the range of a and b.
	ab [4]float64
	// Indexed: the colours of the table, as RGB, and whether they are
	// all gray; hival is the highest index.
	palette []color.NRGBA
	gray    bool
	hival   int
	// Separation and DeviceN: the function of the tints, the colour space
	// it makes colours of, and room for its inputs and outputs.
	fn          *function.Func
	alt         *colourSpace
	fnIn, fnOut []float64
	// decoded is what was decoded for the table and the function, with four
	// bytes for each colour of the table; and cut is why there is none of
	// them, where that is a limit: file.ErrTruncated or errFunctionWork.
	decoded int64
	cut     error
}

// readColourSpace reads the colour space of an image, its functions by
// fr. why says what is not delivered, when fam is famNone. The table of
// an indexed colour space, and the samples and programs of functions,
// are read only when limit is not 0, up to limit bytes; with a limit of
// 0 the functions are only checked (function.Reader.Check). What a function
// takes to make the colours of a table is taken from work.
func readColourSpace(f *file.File, fr *function.Reader, v syntax.Value, depth int, limit int64, work *int) (cs colourSpace, why string) {
	if depth > maxColourSpaceDepth {
		return cs, "a colour space that refers to itself"
	}
	v, _ = f.ResolveSmall(v)
	name := v
	if v.Kind == syntax.Array && len(v.List) > 0 {
		name, _ = f.ResolveSmall(v.List[0])
	}
	arg := func(i int) syntax.Value {
		if v.Kind == syntax.Array && len(v.List) > i {
			a, _ := f.ResolveSmall(v.List[i])
			return a
		}
		return syntax.Value{}
	}
	switch name.NameString() {
	case "DeviceGray", "G", "CalGray":
		return colourSpace{fam: famGray, n: 1}, ""
	case "DeviceRGB", "RGB", "CalRGB":
		return colourSpace{fam: famRGB, n: 3}, ""
	case "DeviceCMYK", "CMYK":
		return colourSpace{fam: famCMYK, n: 4}, ""
	case "ICCBased":
		n, _ := f.Resolve(arg(1).Get("N")).Integer()
		switch n {
		case 1:
			return colourSpace{fam: famGray, n: 1}, ""
		case 3:
			return colourSpace{fam: famRGB, n: 3}, ""
		case 4:
			return colourSpace{fam: famCMYK, n: 4}, ""
		}
		if alt := arg(1).Get("Alternate"); !alt.IsNull() {
			return readColourSpace(f, fr, alt, depth+1, limit, work)
		}
		return cs, fmt.Sprintf("an ICC profile of %d components", n)
	case "Lab":
		cs = colourSpace{fam: famLab, n: 3, ab: [4]float64{-100, 100, -100, 100}}
		list := f.Resolve(arg(1).Get("Range")).Elems()
		for i, x := range list[:min(len(cs.ab), len(list))] {
			if v, ok := f.Resolve(x).Float(); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
				cs.ab[i] = v
			}
		}
		return cs, ""
	case "Indexed", "I":
		base, why := readColourSpace(f, fr, arg(1), depth+1, limit, work)
		if base.fam == famNone || base.fam == famIndexed {
			if why == "" {
				why = "an indexed colour space on an indexed one"
			}
			return colourSpace{decoded: base.decoded, cut: base.cut}, why
		}
		hival, ok := arg(2).Integer()
		if !ok || hival < 0 || hival > 255 {
			return cs, "an indexed colour space without a table of up to 256 colours"
		}
		cs = colourSpace{fam: famIndexed, n: 1, hival: int(hival), gray: true, decoded: base.decoded}
		if limit == 0 {
			return cs, ""
		}
		table := arg(3)
		var lookup []byte
		switch table.Kind {
		case syntax.String:
			lookup = table.Data
		case syntax.Stream:
			var took int64
			lookup, took, _ = f.DecodeCounted(table, nil, 4*256)
			// What is read for so little can be long.
			_, long, _ := f.StreamPlace(table)
			cs.decoded += max(took, long)
		}
		if base.fam == famFunc {
			takes := (int(hival) + 1) * max(base.fn.Cost(), 1)
			if takes > *work {
				return colourSpace{decoded: cs.decoded, cut: errFunctionWork}, errFunctionWork.Error()
			}
			*work -= takes
		}
		cs.decoded += 4 * (hival + 1)
		comps := make([]float64, base.n)
		for i := 0; i <= int(hival); i++ {
			for c := range comps {
				b := 0.0
				if k := i*base.n + c; k < len(lookup) {
					b = float64(lookup[k]) / 255
				}
				comps[c] = base.natural(c, b)
			}
			col := base.colour(comps)
			cs.palette = append(cs.palette, col)
			cs.gray = cs.gray && col.R == col.G && col.G == col.B
		}
		return cs, ""
	case "Separation", "DeviceN", "NChannel":
		kind := name.NameString()
		n := 1
		if kind != "Separation" {
			n = len(arg(1).Elems())
			if n == 0 || n > maxColourants {
				return cs, fmt.Sprintf("a colour space of type %s of %d inks", kind, n)
			}
		}
		alt, why := readColourSpace(f, fr, arg(2), depth+1, limit, work)
		switch alt.fam {
		case famNone:
			return cs, why
		case famIndexed, famFunc:
			return cs, "a colour space of type " + kind + " whose alternate is not a colour space of colours"
		}
		// An alternate of colours decodes nothing: the limit is the
		// function's.
		var fn *function.Func
		var decoded int64
		var err error
		if limit == 0 {
			fn, err = fr.Check(arg(3))
		} else {
			fn, decoded, err = fr.Read(arg(3), limit)
		}
		if err != nil {
			cs = colourSpace{decoded: decoded}
			if errors.Is(err, file.ErrTruncated) {
				cs.cut = file.ErrTruncated
			}
			return cs, fmt.Sprintf("a colour space of type %s: %v", kind, err)
		}
		if fn.In() != n || fn.Out() < alt.n {
			return cs, fmt.Sprintf("a colour space of type %s of %d inks and %d components, its function of %d inputs and %d outputs", kind, n, alt.n, fn.In(), fn.Out())
		}
		return colourSpace{fam: famFunc, n: n, fn: fn, alt: &alt, fnIn: make([]float64, n), fnOut: make([]float64, fn.Out()),
			decoded: decoded}, ""
	case "":
		return cs, "an image without a colour space"
	}
	return cs, "a colour space of type " + name.NameString()
}

// labBytes is what making the colours of px pixels counts for beside the
// bytes made, in Lab: each is three powers, ten times the work of another.
func (cs *colourSpace) labBytes(px int64) int64 {
	if cs.fam == famLab {
		return 12 * px
	}
	return 0
}

// natural maps a component from 0 to 1 onto its range in the colour
// space: L from 0 to 100, a and b over their ranges.
func (cs *colourSpace) natural(c int, v float64) float64 {
	if cs.fam == famLab {
		switch c {
		case 0:
			return 100 * v
		case 1:
			return cs.ab[0] + v*(cs.ab[1]-cs.ab[0])
		case 2:
			return cs.ab[2] + v*(cs.ab[3]-cs.ab[2])
		}
	}
	return v
}

// colour makes a colour of components in their ranges.
func (cs *colourSpace) colour(c []float64) color.NRGBA {
	b := func(v float64) uint8 { return uint8(math.Round(255 * min(max(v, 0), 1))) }
	switch cs.fam {
	case famGray:
		g := b(c[0])
		return color.NRGBA{g, g, g, 255}
	case famRGB:
		return color.NRGBA{b(c[0]), b(c[1]), b(c[2]), 255}
	case famCMYK:
		r, g, bl := corepicture.InkColours().RGB(b(c[0]), b(c[1]), b(c[2]), b(c[3]))
		return color.NRGBA{r, g, bl, 255}
	case famLab:
		r, g, bl := labToRGB(c[0], c[1], c[2])
		return color.NRGBA{b(r), b(g), b(bl), 255}
	case famFunc:
		copy(cs.fnIn, c)
		cs.fn.Eval(cs.fnIn, cs.fnOut)
		return cs.alt.colour(cs.fnOut[:cs.alt.n])
	}
	return color.NRGBA{A: 255}
}

// labToRGB makes sRGB of CIE L*a*b*: through XYZ relative to its white
// point, which is made the white of sRGB (D65), then the sRGB curve.
func labToRGB(l, a, b float64) (float64, float64, float64) {
	fy := (l + 16) / 116
	fx, fz := fy+a/500, fy-b/200
	g := func(t float64) float64 {
		if t > 6.0/29 {
			return t * t * t
		}
		return 3 * (6.0 / 29) * (6.0 / 29) * (t - 4.0/29)
	}
	x, y, z := g(fx)*0.9505, g(fy), g(fz)*1.089
	lin := [3]float64{
		3.2406*x - 1.5372*y - 0.4986*z,
		-0.9689*x + 1.8758*y + 0.0415*z,
		0.0557*x - 0.2040*y + 1.0570*z,
	}
	for i, v := range lin {
		if v <= 0.0031308 {
			lin[i] = 12.92 * v
		} else {
			lin[i] = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
	}
	return lin[0], lin[1], lin[2]
}

// samples are the decoded samples of an image.
type samples struct {
	data          []byte
	width, height int
	bpc, n        int // bits per component, components per pixel
	// damaged is the error of JBIG2 data that was read as far as it could
	// be.
	damaged error
}

// stride is the bytes of a row.
func (s *samples) stride() int { return (s.width*s.n*s.bpc + 7) / 8 }

// at returns component c of pixel x of row y, from 0 to 2^bpc-1; for 16
// bits, its high byte.
func (s *samples) at(x, y, c int) int {
	row := s.data[y*s.stride():]
	i := x*s.n + c
	switch s.bpc {
	case 8:
		return int(row[i])
	case 16:
		return int(row[2*i])
	case 1, 2, 4:
		bit := i * s.bpc
		return int(row[bit/8]>>(8-s.bpc-bit%8)) & (1<<s.bpc - 1)
	}
	return 0
}

// maxValue is the largest value at returns.
func (s *samples) maxValue() int {
	if s.bpc == 16 {
		return 255
	}
	return 1<<s.bpc - 1
}

var errNotSamples = errors.New("not samples")

// sampled reports whether readSamples decodes the data of an image whose
// last filter has this name, into samples; jpg is as for readSamples. A
// codec that it learns to read is to be added here too: what is said of an
// image without reading its data goes by it (maskSize).
func sampled(filter string, jpg bool) bool {
	switch filter {
	case "DCTDecode", "DCT":
		return jpg
	case "JPXDecode":
		return true
	}
	return true
}

// coded reports whether the last filter of an image is a codec, whose data
// is not its samples yet.
func coded(filter string) bool {
	switch filter {
	case "DCTDecode", "DCT", "JPXDecode", "JBIG2Decode", "CCITTFaxDecode", "CCF":
		return true
	}
	return false
}

// lastFilter returns the last filter of a stream, or of an image in a
// content stream.
func lastFilter(f *file.File, v syntax.Value) syntax.Value {
	filters, _ := f.ResolveSmall(v.Get("Filter"))
	if filters.Kind != syntax.Array {
		return filters
	}
	if n := len(filters.List); n > 0 {
		return f.Resolve(filters.List[n-1])
	}
	return syntax.Value{}
}

// readSamples decodes the samples of an image stream, of n components:
// its filters, and CCITT fax and JBIG2, whose samples are of 1 bit. JPEG data is
// decoded too when jpg is set, into 8-bit gray: for a soft mask. limit
// bounds the bytes decoded; decoded says how many were.
func readSamples(f *file.File, src imageSrc, n int, jpg bool, limit int64) (s samples, decoded int64, err error) {
	xobj := src.v
	w, _ := f.Resolve(xobj.Get("Width")).Integer()
	h, _ := f.Resolve(xobj.Get("Height")).Integer()
	bpc, _ := f.Resolve(xobj.Get("BitsPerComponent")).Integer()
	if im := f.Resolve(xobj.Get("ImageMask")); im.Kind == syntax.Bool && im.N != 0 {
		bpc, n = 1, 1
	}
	if w <= 0 || h <= 0 {
		return s, 0, fmt.Errorf("an image of %d by %d", w, h)
	}
	if w > 1<<20 || h > 1<<20 || w*h > maxImagePixels {
		return s, 0, boundError{boundImagePixels, fmt.Sprintf("an image of %d by %d pixels is larger than the images whose data is made", w, h)}
	}
	s = samples{width: int(w), height: int(h), bpc: int(bpc), n: n}
	waits := int64(0) // what is decoded, for the memory of the pictures being made
	if bpc > 0 && bpc <= 16 && !coded(f.Resolve(lastFilter(f, xobj)).NameString()) {
		waits = min(int64(s.stride())*h, limit)
		src.reserve(waits)
	}
	raw, codec, decoded, err := src.decode(f, limit)
	src.reserve(int64(len(raw)) - waits)
	if err != nil {
		return s, decoded, err
	}
	switch codec {
	case "":
		switch bpc {
		case 1, 2, 4, 8, 16:
		default:
			return s, decoded, fmt.Errorf("%d bits per component", bpc)
		}
		if need := int64(s.stride()) * h; int64(len(raw)) < need {
			return s, decoded, fmt.Errorf("the image has %d bytes of samples and its size needs %d", len(raw), need)
		}
		s.data = raw
	case "CCITTFaxDecode", "CCF":
		if n != 1 {
			return s, decoded, fmt.Errorf("CCITT fax data in a colour space of %d components", n)
		}
		s.bpc = 1
		need := int64(s.stride()) * h
		if need > limit-decoded {
			return s, decoded, file.ErrTruncated
		}
		src.reserve(need)
		p := faxParams(f, xobj, int(w))
		out, rows, err := ccitt.Decode(raw, p, int(h))
		decoded += int64(len(out))
		if err != nil && rows == 0 {
			return s, decoded, errors.New("the CCITT fax data is damaged")
		}
		s.data = out
	case "JBIG2Decode":
		if n != 1 {
			return s, decoded, fmt.Errorf("JBIG2 data in a colour space of %d components", n)
		}
		s.bpc = 1
		var took int64
		s.data, took, s.damaged, err = src.jbig2.read(f, src, raw, int(w), int(h), limit-decoded)
		if decoded += took; err != nil {
			return s, decoded, err
		}
	case "DCTDecode", "DCT":
		if !jpg {
			return s, decoded, errNotSamples
		}
		// The JPEG's own size, before anything is made of that size, and its
		// scans, each of which goes over all of it (corepicture.MaxScans).
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return s, decoded, err
		}
		if cfg.Width != int(w) || cfg.Height != int(h) || cfg.ColorModel != color.GrayModel {
			return s, decoded, errors.New("a JPEG mask that is not gray, or not of its size")
		}
		// Counted before it is decoded, for the decoder makes the pixels
		// first, also of data that turns out to be damaged. That of a
		// progressive JPEG holds four bytes more for each pixel until the
		// end: they are given back after a sound decode, for the decoder
		// has let them go. Its marker is looked for anywhere: the coded
		// pixels cannot hold it, and where a comment does too much is asked
		// for.
		take, scans := w*h, int64(bytes.Count(raw, []byte{0xFF, 0xDA}))
		if scans > corepicture.MaxScans {
			return s, decoded, errPictureLimit
		}
		if bytes.Contains(raw, []byte{0xFF, 0xC2}) {
			take *= 5
		}
		if again := w * h * max(scans-1, 0) / 4; take+again > limit-decoded {
			return s, decoded, file.ErrTruncated
		} else {
			decoded += take + again
		}
		src.reserve(take)
		img, err := jpeg.Decode(&stopReader{bytes.NewReader(raw), src.stop})
		if err != nil {
			return s, decoded, err
		}
		g, ok := img.(*image.Gray)
		if !ok || g.Rect.Dx() != int(w) || g.Rect.Dy() != int(h) {
			return s, decoded, errors.New("a JPEG mask that is not gray")
		}
		s.bpc, s.data = 8, g.Pix
		decoded -= take - w*h
		if g.Stride != int(w) { // the decoder's rows are of whole blocks
			for y := range int(h) {
				copy(g.Pix[y*int(w):(y+1)*int(w)], g.Pix[y*g.Stride:])
			}
			s.data = g.Pix[:w*h]
		}
	case "JPXDecode":
		if n != 1 {
			return s, decoded, fmt.Errorf("JPEG 2000 data in a colour space of %d components", n)
		}
		// The one component, as the mask is: gray of 8 bits for a soft
		// mask, packed into 1-bit samples for a stencil.
		info, err := jpx.ReadInfo(raw, jpx.Options{Stop: src.stop})
		if err != nil {
			if errors.Is(err, jpx.ErrStopped) {
				return s, decoded, errStopped
			}
			return s, decoded, err
		}
		if info.Width != int(w) || info.Height != int(h) || info.Colours == 0 {
			return s, decoded, errors.New("a JPEG 2000 mask that is not of its size")
		}
		need := int64(w) * int64(h)
		if need > limit-decoded {
			return s, decoded, file.ErrTruncated
		}
		src.reserve(need)
		img, damage := jpx.Decode(raw, jpx.Options{Stop: src.stop, Limit: max(limit-decoded, 0), Colours: 1, Bytes: true})
		decoded += need
		if img == nil {
			if errors.Is(damage, jpx.ErrStopped) {
				return s, decoded, errStopped
			}
			return s, decoded, damage
		}
		s.damaged = damage
		if jpg {
			s.bpc, s.data = 8, img.Samples
		} else {
			s.bpc, s.data = 1, packJPXStencil(img.Samples, int(w), int(h))
		}
	default:
		return s, decoded, errNotSamples
	}
	return s, decoded, nil
}

// packJPXStencil packs the 8-bit samples of a JPEG 2000 stencil mask into
// 1-bit ones, a pixel to a bit, where 255 is 1, each row padded to a byte
// as samples holds it.
func packJPXStencil(gray []byte, w, h int) []byte {
	stride := (w + 7) / 8
	out := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			if gray[y*w+x] >= 128 {
				out[y*stride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return out
}

// lastParms returns the parameters of the last of an image's filters.
func lastParms(f *file.File, xobj syntax.Value) syntax.Value {
	parms, _ := f.ResolveSmall(xobj.Get("DecodeParms"))
	if parms.Kind == syntax.Array {
		list := parms.List
		parms = syntax.Value{}
		if n := len(list); n > 0 {
			parms, _ = f.ResolveSmall(list[n-1])
		}
	}
	return parms
}

// faxParams reads the parameters of the CCITTFaxDecode filter, the last
// of the image's filters.
func faxParams(f *file.File, xobj syntax.Value, width int) ccitt.Params {
	parms := lastParms(f, xobj)
	// Rows are decoded at the image's width. The filter's Columns says
	// the same in any file that can be read, and where it is left out
	// it means 1728, a fax machine's width, which an image of another
	// width was not coded at.
	p := ccitt.Params{Columns: width, EndOfBlock: true}
	if k, ok := f.Resolve(parms.Get("K")).Integer(); ok {
		p.K = int(max(min(k, 1<<20), -1))
	}
	if v := f.Resolve(parms.Get("EncodedByteAlign")); v.Kind == syntax.Bool {
		p.EncodedByteAlign = v.N != 0
	}
	if v := f.Resolve(parms.Get("EndOfBlock")); v.Kind == syntax.Bool {
		p.EndOfBlock = v.N != 0
	}
	if v := f.Resolve(parms.Get("BlackIs1")); v.Kind == syntax.Bool {
		p.BlackIs1 = v.N != 0
	}
	return p
}

// jbig2Reader decodes the JBIG2 data of images, one after the other.
type jbig2Reader struct {
	// globals are the decoded JBIG2Globals that the last image used, and
	// stream the number of their object: the images of a scanned document
	// often share them.
	globals *jbig2.Globals
	stream  int64
}

// stopErr is stop as the decoder asks it.
type stopErr struct{ stop *atomic.Bool }

func (s stopErr) Err() error {
	if stopped(s.stop) {
		return errStopped
	}
	return nil
}

// read decodes the JBIG2 data of an image of w by h pixels into samples of
// 1 bit. limit bounds the bytes decoded; decoded says how many were, with
// those of the globals (jbig2.Result.Used). damage is the error of data of
// which a part could be read, which is given.
func (r *jbig2Reader) read(f *file.File, src imageSrc, raw []byte, w, h int, limit int64) (data []byte, decoded int64, damage, err error) {
	if r == nil {
		r = new(jbig2Reader)
	}
	p := jbig2.Params{Width: w, Height: h, Stop: stopErr{src.stop}}
	ref := lastParms(f, src.v).Get("JBIG2Globals")
	if g := f.Resolve(ref); g.Kind == syntax.Stream {
		if r.globals == nil || ref.Kind != syntax.Ref || ref.N != r.stream {
			if limit <= 0 {
				return nil, 0, nil, file.ErrTruncated
			}
			b, took, err := f.DecodeCounted(g, nil, limit)
			if decoded = took; err != nil {
				return nil, decoded, nil, err
			}
			p.MaxBytes = max(limit-decoded, 0)
			globals, err := jbig2.ReadGlobals(b, p)
			if decoded += globals.Used; err != nil {
				return nil, decoded, nil, jbig2Error(err)
			}
			r.globals, r.stream = globals, 0
			if ref.Kind == syntax.Ref {
				r.stream = ref.N
			}
		}
		p.Globals = r.globals
	}
	p.MaxBytes = max(limit-decoded, 0)
	src.reserve(min(int64(w+7)/8*int64(h), p.MaxBytes))
	res, err := jbig2.Decode(raw, p)
	decoded += res.Used
	switch {
	case err == nil:
	case res.Regions > 0 && (errors.Is(err, jbig2.ErrDamaged) || errors.Is(err, jbig2.ErrUnsupported)):
		damage = err
	default:
		return nil, decoded, nil, jbig2Error(err)
	}
	return res.Pixels, decoded, damage, nil
}

// jbig2Error is err, or that of the limit.
func jbig2Error(err error) error {
	if errors.Is(err, jbig2.ErrTooLarge) {
		return file.ErrTruncated
	}
	return err
}

// decodeArray reads the Decode array of an image of n components:
// the value of each component's 0 and of its largest sample. def gives
// those of a component when the array does not.
func decodeArray(f *file.File, xobj syntax.Value, n int, def func(c int) (float64, float64)) [][2]float64 {
	out := make([][2]float64, n)
	de, _ := f.ResolveSmall(xobj.Get("Decode"))
	list := de.Elems()
	for c := range out {
		lo, hi := def(c)
		if 2*c+1 < len(list) {
			a, ok1 := f.Resolve(list[2*c]).Float()
			b, ok2 := f.Resolve(list[2*c+1]).Float()
			if ok1 && ok2 && !math.IsNaN(a) && !math.IsNaN(b) && !math.IsInf(a, 0) && !math.IsInf(b, 0) {
				lo, hi = a, b
			}
		}
		out[c] = [2]float64{lo, hi}
	}
	return out
}

// pixelByPixel is a switch for tests: raster takes the samples one at a
// time, as before it took rows, so that the two can be compared.
var pixelByPixel bool

// pixelBytes is what raster takes for each pixel of an image, beside its
// samples, with a mask (alpha) or none. It is 0 where the samples are the
// image: one a pixel of up to 8 bits, the indices of a table of colours
// that PNG takes row by row (sampleImage). A colour space made by a
// function has its table made as the samples are read, a byte a pixel.
func pixelBytes(s *samples, cs *colourSpace, stencil, alpha bool) int64 {
	switch {
	case alpha || s.n != 1:
		return 4
	case pixelByPixel || s.bpc > 8:
	case stencil || cs.fam == famIndexed || cs.fam == famGray && s.bpc <= 4:
		return 0
	}
	if stencil || cs.fam == famGray || s.bpc <= 8 && (cs.fam == famIndexed || cs.fam == famFunc) {
		return 1
	}
	return 4
}

// decodeOf is decodeArray for samples of n components of bpc bits, of the
// colour space cs or a stencil mask.
func decodeOf(f *file.File, xobj syntax.Value, n, bpc int, cs *colourSpace, stencil bool) [][2]float64 {
	return decodeArray(f, xobj, n, func(c int) (float64, float64) {
		switch {
		case stencil:
			return 0, 1
		case cs.fam == famIndexed:
			return 0, float64(int(1)<<bpc - 1)
		case cs.fam == famLab:
			return cs.natural(c, 0), cs.natural(c, 1)
		}
		return 0, 1
	})
}

// raster makes an image of samples, in the position t: of the colour
// space cs, or a stencil mask, its samples decoded by dec (decodeOf),
// with alpha (nil for none) of one byte a
// pixel, as the samples are. It returns the image and the bytes it took
// for its pixels, beside the samples (pixelBytes). The work of a colour
// space's function is taken from work. It looks at nothing of the file,
// and ends with errStopped at the next row once stop holds true.
func raster(dec [][2]float64, s *samples, cs *colourSpace, stencil bool, alpha []byte, t corepicture.Turn, work *int, stop *atomic.Bool) (image.Image, int64, error) {
	w, h := s.width, s.height
	sw, sh := t.Size(w, h)
	rect := image.Rect(0, 0, sw, sh)
	// Where pixel x of row y goes: its rows have no bytes between them.
	first, right, down := t.Steps(w, h)
	maxv := s.maxValue()
	// The value of each sample of each component, by a table.
	tables := sampleTables(dec, s.n, maxv)
	var tint *tints
	if cs.fam == famFunc && !stencil {
		tint = newTints(cs, tables, work)
	}
	// One sample a pixel of up to 8 bits, and no mask: a palette, which
	// PNG writes at the depth of the samples. The colours of a function
	// are made for the samples there are.
	if alpha == nil && s.n == 1 && s.bpc <= 8 && (stencil || cs.fam == famIndexed || cs.fam == famFunc || cs.fam == famGray && s.bpc <= 4) {
		pal := make(color.Palette, maxv+1)
		for v := range pal {
			x := tables[0][v]
			switch {
			case stencil:
				// 0 paints (black), 1 leaves the page as it is (white).
				g := 255 * btou8(x >= 0.5)
				pal[v] = color.NRGBA{g, g, g, 255}
			case cs.fam == famIndexed:
				i := int(math.Round(x))
				pal[v] = cs.palette[min(max(i, 0), cs.hival)]
			case tint != nil:
				pal[v] = color.NRGBA{0, 0, 0, 255} // until a sample needs it
			default:
				pal[v] = cs.colour([]float64{x})
			}
		}
		if tint == nil && !pixelByPixel {
			// The samples are the indices: PNG takes their rows as they
			// are (writeSamplePNG), and no pixels are made.
			return &sampleImage{s: s, pal: pal, t: t}, 0, nil
		}
		img := image.NewPaletted(rect, pal)
		for y := 0; y < h; y++ {
			if stopped(stop) {
				return nil, 0, errStopped
			}
			at := first + y*down
			for x := 0; x < w; x++ {
				v := s.at(x, y, 0)
				if tint != nil && !tint.made[v] {
					col, ok := tint.at(s, x, y)
					if !ok {
						return nil, 0, errFunctionWork
					}
					pal[v] = col
				}
				img.Pix[at] = uint8(v)
				at += right
			}
		}
		return img, int64(len(img.Pix)), nil
	}
	if alpha == nil && cs.fam == famGray {
		img := image.NewGray(rect)
		lut := make([]uint8, maxv+1)
		for v := range lut {
			lut[v] = cs.colour([]float64{tables[0][v]}).R
		}
		for y := 0; y < h; y++ {
			if stopped(stop) {
				return nil, 0, errStopped
			}
			at := first + y*down
			if s.bpc == 8 && !pixelByPixel {
				// A byte a sample: the row as it is, as at reads it.
				for _, v := range s.data[y*s.stride():][:w] {
					img.Pix[at] = lut[v]
					at += right
				}
				continue
			}
			for x := 0; x < w; x++ {
				img.Pix[at] = lut[s.at(x, y, 0)]
				at += right
			}
		}
		return img, int64(len(img.Pix)), nil
	}
	img := image.NewNRGBA(rect)
	comps := make([]float64, s.n)
	// Device colours by a table of each component; Lab and indexed
	// colours pixel by pixel.
	var luts [][]uint8
	if cs.fam == famGray || cs.fam == famRGB || cs.fam == famCMYK || stencil {
		luts = deviceTables(tables)
	}
	if s.bpc == 8 && !pixelByPixel && !stencil && (cs.fam == famGray || cs.fam == famRGB || cs.fam == famCMYK) {
		if !deviceRows(img, s, cs.fam, luts, alpha, t, stop) {
			return nil, 0, errStopped
		}
		return img, int64(len(img.Pix)), nil
	}
	for y := 0; y < h; y++ {
		if stopped(stop) {
			return nil, 0, errStopped
		}
		for x := 0; x < w; x++ {
			at := 4 * (first + y*down + x*right)
			p := img.Pix[at : at+4]
			switch {
			case stencil:
				g := 255 * (luts[0][s.at(x, y, 0)] >> 7)
				p[0], p[1], p[2] = g, g, g
			case cs.fam == famGray:
				g := luts[0][s.at(x, y, 0)]
				p[0], p[1], p[2] = g, g, g
			case cs.fam == famRGB:
				p[0], p[1], p[2] = luts[0][s.at(x, y, 0)], luts[1][s.at(x, y, 1)], luts[2][s.at(x, y, 2)]
			case cs.fam == famCMYK:
				p[0], p[1], p[2] = corepicture.InkColours().RGB(luts[0][s.at(x, y, 0)], luts[1][s.at(x, y, 1)], luts[2][s.at(x, y, 2)], luts[3][s.at(x, y, 3)])
			case cs.fam == famIndexed:
				i := int(math.Round(tables[0][s.at(x, y, 0)]))
				col := cs.palette[min(max(i, 0), cs.hival)]
				p[0], p[1], p[2] = col.R, col.G, col.B
			case tint != nil:
				col, ok := tint.at(s, x, y)
				if !ok {
					return nil, 0, errFunctionWork
				}
				p[0], p[1], p[2] = col.R, col.G, col.B
			default:
				for c := range comps {
					comps[c] = tables[c][s.at(x, y, c)]
				}
				col := cs.colour(comps)
				p[0], p[1], p[2] = col.R, col.G, col.B
			}
			p[3] = 255
			if alpha != nil {
				p[3] = alpha[y*w+x]
			}
		}
	}
	return img, int64(len(img.Pix)), nil
}

// sampleTables returns the value of each sample, up to maxv, of each of n
// components, decoded by dec.
func sampleTables(dec [][2]float64, n, maxv int) [][]float64 {
	tables := make([][]float64, n)
	for c := range tables {
		tables[c] = make([]float64, maxv+1)
		for v := range tables[c] {
			tables[c][v] = dec[c][0] + float64(v)*(dec[c][1]-dec[c][0])/float64(maxv)
		}
	}
	return tables
}

// deviceTables returns the values of tables as those of a device colour
// space, a byte each.
func deviceTables(tables [][]float64) [][]uint8 {
	luts := make([][]uint8, len(tables))
	for c := range luts {
		luts[c] = make([]uint8, len(tables[c]))
		for v := range luts[c] {
			luts[c][v] = uint8(math.Round(255 * min(max(tables[c][v], 0), 1)))
		}
	}
	return luts
}

// deviceRows fills img, the picture in the position t, from samples of 8
// bits of a device colour space, a row at a time: the colours of the loop
// of raster for those spaces, which takes them a sample at a time. It
// returns false where stop ended it.
func deviceRows(img *image.NRGBA, s *samples, fam family, luts [][]uint8, alpha []byte, t corepicture.Turn, stop *atomic.Bool) bool {
	w, n, stride := s.width, s.n, s.stride()
	first, right, down := t.Steps(w, s.height)
	step := 4 * right
	for y := 0; y < s.height; y++ {
		if stopped(stop) {
			return false
		}
		src := s.data[y*stride:][:w*n]
		start := 4 * (first + y*down)
		at := start
		switch fam {
		case famGray:
			for _, v := range src {
				g, p := luts[0][v], img.Pix[at:at+4:at+4]
				p[0], p[1], p[2], p[3] = g, g, g, 255
				at += step
			}
		case famRGB:
			for ; len(src) >= 3; src = src[3:] {
				p := img.Pix[at : at+4 : at+4]
				p[0], p[1], p[2], p[3] = luts[0][src[0]], luts[1][src[1]], luts[2][src[2]], 255
				at += step
			}
		case famCMYK:
			// A run of one colour has it made once.
			inks := corepicture.InkColours()
			last := [4]byte(src)
			r, g, b := inks.RGB(luts[0][last[0]], luts[1][last[1]], luts[2][last[2]], luts[3][last[3]])
			for ; len(src) >= 4; src = src[4:] {
				if now := [4]byte(src); now != last {
					last = now
					r, g, b = inks.RGB(luts[0][now[0]], luts[1][now[1]], luts[2][now[2]], luts[3][now[3]])
				}
				p := img.Pix[at : at+4 : at+4]
				p[0], p[1], p[2], p[3] = r, g, b, 255
				at += step
			}
		}
		if alpha != nil {
			at = start
			for _, a := range alpha[y*w : (y+1)*w] {
				img.Pix[at+3] = a
				at += step
			}
		}
	}
	return true
}

var errFunctionWork error = boundError{boundImageWork, "the colour space's function would take more work over an image than is done for one"}

// boundError is an image's data not made because of a fixed bound of
// this library: counted as limit.exceeded by its bound, rather than
// reported as an encoding that is not delivered.
type boundError struct {
	bound *file.Bound
	msg   string
}

func (e boundError) Error() string { return e.msg }

// tints makes the colours of the samples of a colour space made by a
// function. Of one ink, the colour of each sample is made once, when it
// is first needed; of more, the colours last made are kept by their
// samples. Each colour made takes the work of the function from work.
type tints struct {
	cs     *colourSpace
	tables [][]float64 // the value of each sample of each ink
	// Of one ink: the colour of each sample, and whether it is made.
	one  []color.NRGBA
	made []bool
	// A cache of colours by their samples, a byte each, for up to eight
	// inks.
	keys  []uint64
	set   []bool
	cols  []color.NRGBA
	comps []float64
	work  *int
	cost  int
}

const tintCacheBits = 12

func newTints(cs *colourSpace, tables [][]float64, work *int) *tints {
	t := &tints{cs: cs, tables: tables, comps: make([]float64, cs.n), work: work, cost: max(cs.fn.Cost(), 1)}
	switch {
	case cs.n == 1:
		t.one = make([]color.NRGBA, len(tables[0]))
		t.made = make([]bool, len(tables[0]))
	case cs.n <= 8:
		t.keys = make([]uint64, 1<<tintCacheBits)
		t.set = make([]bool, 1<<tintCacheBits)
		t.cols = make([]color.NRGBA, 1<<tintCacheBits)
	}
	return t
}

// at returns the colour of pixel x of row y; ok is false when the work
// is spent.
func (t *tints) at(s *samples, x, y int) (col color.NRGBA, ok bool) {
	if t.one != nil {
		v := s.at(x, y, 0)
		if !t.made[v] {
			if *t.work < t.cost {
				return col, false
			}
			*t.work -= t.cost
			t.comps[0] = t.tables[0][v]
			t.one[v], t.made[v] = t.cs.colour(t.comps), true
		}
		return t.one[v], true
	}
	slot := -1
	if t.keys != nil {
		var key uint64
		for c := range t.comps {
			key = key<<8 | uint64(s.at(x, y, c))
		}
		slot = int(key * 0x9E3779B97F4A7C15 >> (64 - tintCacheBits))
		if t.set[slot] && t.keys[slot] == key {
			return t.cols[slot], true
		}
		t.keys[slot], t.set[slot] = key, true
	}
	if *t.work < t.cost {
		return col, false
	}
	*t.work -= t.cost
	for c := range t.comps {
		t.comps[c] = t.tables[c][s.at(x, y, c)]
	}
	col = t.cs.colour(t.comps)
	if slot >= 0 {
		t.cols[slot] = col
	}
	return col, true
}

// mask is what an image's dictionary leaves out of it, read and not yet
// laid over it: the samples of a mask, or ranges of colour.
type mask struct {
	s      samples  // of one component
	lut    []uint8  // how opaque each value of s makes a pixel
	ranges [][2]int // of the samples of a pixel that is left out
	// limit is set where there is none because reading it would take more
	// than the bounds on one picture.
	limit bool
}

// none reports whether there is no mask.
func (m *mask) none() bool { return m.lut == nil && m.ranges == nil }

// finer reports whether the mask has more columns or rows than a picture
// of w by h pixels.
func (m *mask) finer(w, h int) bool { return m.lut != nil && (m.s.width > w || m.s.height > h) }

// over returns the alpha of an image of samples s, one byte a pixel, nil
// for no mask. A mask of another size is scaled to it. It looks at nothing
// of the file, and ends with errStopped at the next row once stop holds
// true.
func (m *mask) over(s *samples, stop *atomic.Bool) ([]byte, error) {
	if m.none() {
		return nil, nil
	}
	w, h := s.width, s.height
	alpha := make([]byte, w*h)
	for y := range h {
		if stopped(stop) {
			return nil, errStopped
		}
		row := alpha[y*w:][:w]
		if m.lut != nil {
			my := scaled(y, m.s.height, h)
			for x := range row {
				row[x] = m.lut[m.s.at(scaled(x, m.s.width, w), my, 0)]
			}
			continue
		}
		for x := range row {
			for c, r := range m.ranges {
				if v := s.at(x, y, c); v < r[0] || v > r[1] {
					row[x] = 255
					break
				}
			}
		}
	}
	return alpha, nil
}

// maskOf returns the mask that the dictionary of an image gives it, which
// is a stream, a soft mask or a stencil, or an array of ranges of colour;
// ok is false for none. big is true where /Mask is a reference to a big
// object (of more elements than a colour key can have): such a mask is not
// read, and ok is true, for the image has one.
func maskOf(f *file.File, xobj syntax.Value) (m syntax.Value, soft, ok, big bool) {
	if m = f.Resolve(xobj.Get("SMask")); m.Kind == syntax.Stream {
		return m, true, true, false
	}
	m, big = f.ResolveSmall(xobj.Get("Mask"))
	if big {
		return syntax.Value{}, false, true, true
	}
	return m, false, m.Kind == syntax.Stream || m.Kind == syntax.Array && len(m.List) > 0, false
}

// maskSize reports whether an image has a mask that readMask can read, as
// far as the dictionaries say, and returns its size: 0 for ranges of
// colour.
func maskSize(f *file.File, xobj syntax.Value) (w, h int, ok bool) {
	m, soft, ok, _ := maskOf(f, xobj)
	if !ok || m.Kind != syntax.Stream {
		return 0, 0, ok
	}
	if !sampled(f.Resolve(lastFilter(f, m)).NameString(), soft) {
		return 0, 0, false
	}
	mw, _ := f.Resolve(m.Get("Width")).Integer()
	mh, _ := f.Resolve(m.Get("Height")).Integer()
	if mw <= 0 || mh <= 0 || mw > 1<<20 || mh > 1<<20 {
		return 0, 0, false
	}
	return int(mw), int(mh), true
}

// readMask reads the mask of an image of n components
// of bpc bits: none for an image without one, or with one that cannot be read. why says
// what is not done of the mask, "" for nothing. decoded says how many
// bytes were decoded for it. cut
// says that there is a mask and the limit left no room for it: the image
// is then not to be delivered, for without its mask it would show what
// the file leaves out.
func readMask(f *file.File, src imageSrc, n, bpc int, limit int64) (out mask, decoded int64, why string, cut bool) {
	m, soft, ok, big := maskOf(f, src.v)
	if big {
		// A colour key that is a big object is not read, and why says so,
		// as for one that cannot be read.
		return out, 0, maskReason(errMaskBig), false
	}
	if !ok {
		return out, 0, "", false
	}
	if m.Kind == syntax.Array {
		// Ranges of colour: a pixel whose every sample, as written, is
		// in its range is left out.
		list := m.List
		if len(list) < 2*n {
			return out, 0, maskReason(fmt.Errorf("%d numbers for the colours of %d components it leaves out", len(list), n)), false
		}
		out.ranges = make([][2]int, n)
		for c := range out.ranges {
			lo, _ := f.Resolve(list[2*c]).Integer()
			hi, _ := f.Resolve(list[2*c+1]).Integer()
			if bpc == 16 {
				lo, hi = lo>>8, hi>>8
			}
			out.ranges[c] = [2]int{int(lo), int(hi)}
		}
		return out, 0, "", false
	}
	if limit <= 0 {
		return out, 0, "", true // a limit of 0 is none
	}
	ms, decoded, err := readSamples(f, src.maskedBy(m), 1, soft, limit)
	if err == nil && !soft && ms.bpc != 1 {
		err = fmt.Errorf("a stencil of %d bits", ms.bpc)
	}
	if err != nil {
		out.limit = err == errPictureLimit
		return out, decoded, maskReason(err), err == file.ErrTruncated
	}
	dec := decodeArray(f, m, 1, func(int) (float64, float64) { return 0, 1 })
	out.s = ms
	if !soft {
		// A stencil: where its sample, decoded, is 1 the image is left
		// out.
		out.lut = []uint8{255 * btou8(dec[0][0] < 0.5), 255 * btou8(dec[0][1] < 0.5)}
		return out, decoded, "", false
	}
	maxv := ms.maxValue()
	out.lut = make([]uint8, maxv+1)
	for v := range out.lut {
		out.lut[v] = uint8(math.Round(255 * min(max(dec[0][0]+float64(v)*(dec[0][1]-dec[0][0])/float64(maxv), 0), 1)))
	}
	if !f.Resolve(m.Get("Matte")).IsNull() {
		why = "its colours are mixed with that of a matte, which is not taken out of them"
	}
	return out, decoded, why, false
}

const noMask = "without its mask, which is not read: "

// errMaskBig is why a colour key that is a big object is not read: a
// colour key has two numbers for each component of the image, so a big one
// is no colour key.
var errMaskBig = errors.New("its colour key has more elements than are read here")

// maskReason is why a mask was not read, "" for no error.
func maskReason(err error) string {
	switch {
	case err == nil:
		return ""
	case err == errNotSamples:
		return noMask + "its encoding is not decoded here"
	}
	return noMask + err.Error()
}

func btou8(v bool) uint8 {
	if v {
		return 1
	}
	return 0
}

// scaled returns i*n/d, the row or column of a mask of n for the row or
// column i of an image of d. The product is made in 64 bits: both can be
// 1<<20, and on a system of 32 bits their product is more than an int
// holds.
func scaled(i, n, d int) int {
	return int(int64(i) * int64(n) / int64(d))
}
