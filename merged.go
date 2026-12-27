// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Scanned pages stored in layers.
//
// A scanner that keeps files small stores a page as a picture of the
// paper, coarse and in colour, and over it the ink: pictures seen through
// a mask of one bit a pixel, which holds the letters at the full
// resolution of the scan. None of them alone is the page: the paper has no
// letters, and the ink is letters on nothing. Together they are one
// picture, and that is what is given (merge), with the IDs of all of them
// and how many they are (gofastcore.AttrLayers).
//
// Which images are such layers is read off the page as it is drawn, and
// off their dictionaries; nothing is decoded for it (layerGroups):
//
//   - the first is an image that covers half of the page or more;
//   - each of the others is drawn after it with nothing between that could
//     show, text with ink, a path or a shading, lies within it, to half a
//     percent of the page, the same way up, and is seen through a mask of
//     one bit a pixel.
//
// On 243 scanned documents that rule found 7,905 pages in 41 when it was
// studied, with no page put together wrongly among 188 looked at, and none
// on 4,805 pages of 185 brochures; as it is here it finds 7,903 pages in 41
// of 175 of those documents, and none in the brochures or in 1,089 other
// PDF files.

const (
	// layerShare is how much of the page the first layer covers at least.
	layerShare = 0.5
	// layerEdge is how far past the first layer another may reach, as a
	// share of the side of the page.
	layerEdge = 0.005
	// maxLayers bounds the images that are put together as one: a page
	// with more is left as it is.
	maxLayers = 64
)

// layerGroups returns the images of the page that are the layers of one
// picture, by their index in c.Images: of each group the first is the
// paper, and the others follow in the order they are drawn. turn says
// which way up an image is.
func layerGroups(f *file.File, c *extract.Content, page *layout.Page, turn func(i int) corepicture.Turn) [][]int32 {
	if len(c.Images) < 2 || !(page.Width > 0 && page.Height > 0) {
		return nil
	}
	// Where text with ink begins, in the order it is drawn.
	var ink []int32
	for i := range c.Runs {
		if r := &c.Runs[i]; r.Len > 0 && !r.NoInk() {
			ink = append(ink, r.Off)
		}
	}
	inked := func(from, to int32) bool {
		at := sort.Search(len(ink), func(k int) bool { return ink[k] >= from })
		return at < len(ink) && ink[at] < to
	}
	m := &page.M
	box := func(img *extract.Image) (b [4]float64) {
		b = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for k := 0; k < len(img.Quad); k += 2 {
			x, y := m[0]*img.Quad[k]+m[2]*img.Quad[k+1]+m[4], m[1]*img.Quad[k]+m[3]*img.Quad[k+1]+m[5]
			b[0], b[1], b[2], b[3] = min(b[0], x), min(b[1], y), max(b[2], x), max(b[3], y)
		}
		return b
	}
	var groups [][]int32
	var group []int32
	var paper [4]float64
	prev := -1 // the image that shows before this one
	end := func() {
		if len(group) > 1 && len(group) <= maxLayers {
			groups = append(groups, group)
		}
		group = nil
	}
	for i := range c.Images {
		img := &c.Images[i]
		b := box(img)
		if img.OptionalOff || img.NoPaint || !(b[2] > b[0] && b[3] > b[1]) {
			continue
		}
		between := prev >= 0 && (c.Images[prev].Paints != img.Paints || inked(c.Images[prev].After, img.After))
		prev = i
		own := img.Obj != 0 && !img.Inline && !img.Tiled && !img.ClipShape
		if group != nil && !between && own && len(group) <= maxLayers &&
			b[0] >= paper[0]-layerEdge*page.Width && b[2] <= paper[2]+layerEdge*page.Width &&
			b[1] >= paper[1]-layerEdge*page.Height && b[3] <= paper[3]+layerEdge*page.Height &&
			turn(i) == turn(int(group[0])) && throughBits(f, img) {
			group = append(group, int32(i))
			continue
		}
		end()
		on := max(min(b[2], page.Width)-max(b[0], 0), 0) * max(min(b[3], page.Height)-max(b[1], 0), 0)
		if own && on >= layerShare*page.Width*page.Height {
			group, paper = []int32{int32(i)}, b
		}
	}
	end()
	return groups
}

// throughBits reports whether the image is seen through a mask of one bit
// a pixel that is a picture: a stencil, which is such a mask itself and is
// painted in a colour that is known, or an image whose /Mask or /SMask is
// one.
func throughBits(f *file.File, img *extract.Image) bool {
	v := f.Object(img.Obj)
	if v.Kind != syntax.Stream {
		return false
	}
	if isStencil(f, v) {
		return !img.FillUnknown
	}
	m, _, ok, big := maskOf(f, v)
	if !ok || big || m.Kind != syntax.Stream {
		return false
	}
	bpc, _ := f.Resolve(m.Get("BitsPerComponent")).Integer()
	return isStencil(f, m) || bpc == 1
}

// isStencil reports whether the dictionary of an image says that it is a
// stencil mask.
func isStencil(f *file.File, v syntax.Value) bool {
	mask := f.Resolve(v.Get("ImageMask"))
	return mask.Kind == syntax.Bool && mask.N != 0
}

// layerPart is one image of a picture made of layers, as it is read
// (state.image).
type layerPart struct {
	block int32
	img   *gofastcore.Image
	// shows is set where the image is one whose picture is made as the
	// page shows it, and whole.
	shows bool
	// What is known once its data is read, where data is asked for: ok is
	// set where it can be a layer, and it is then not yet made.
	ok      bool
	given   *givenImage
	pic     picture
	todo    *making
	stencil bool
	fill    [3]uint8
	// gray is set where its dictionary says that it has no colour, and
	// few where it has few tones besides: one bit a pixel, or one pixel.
	gray, few bool
	// was is the same image where it was given before as it is alone.
	was *givenImage
}

// givenBefore makes the image that was read as g the one that was given
// before.
func (out *pageOut) givenBefore(g, was *givenImage) {
	for i := range out.shown {
		if out.shown[i].given == g {
			out.shown[i].given, out.shown[i].first = was, false
		}
	}
}

// layerTones reads from the dictionary v of an image, which as a stencil
// is painted in the colour fill, whether it is gray, and whether it has few
// tones. Nothing is decoded.
func layerTones(f *file.File, v syntax.Value, fill [3]uint8) (gray, few bool) {
	if v.Kind != syntax.Stream {
		return false, false
	}
	if isStencil(f, v) {
		return fill[0] == fill[1] && fill[1] == fill[2], true
	}
	cs := f.Resolve(v.Get("ColorSpace"))
	name := cs.NameString()
	if cs.Kind == syntax.Array && len(cs.List) > 0 {
		name = f.Resolve(cs.List[0]).NameString()
		if name == "ICCBased" && len(cs.List) > 1 {
			if n, ok := f.Resolve(f.Resolve(cs.List[1]).Get("N")).Integer(); ok && n == 1 {
				name = "DeviceGray"
			}
		}
	}
	gray = name == "DeviceGray" || name == "CalGray" || name == "G"
	bpc, _ := f.Resolve(v.Get("BitsPerComponent")).Integer()
	w, _ := f.Resolve(v.Get("Width")).Integer()
	h, _ := f.Resolve(v.Get("Height")).Integer()
	return gray, bpc == 1 || w == 1 && h == 1
}

// layerPlan is a picture that is to be made of layers.
type layerPlan struct {
	parts []layerPart // the paper first
}

// planLayers returns, for the image blocks that are layers, what is found
// out of each as the images of the page are read.
func planLayers(out *pageOut) (plans []*layerPlan, of map[int32]*layerPart) {
	if len(out.layers) == 0 {
		return nil, nil
	}
	of = map[int32]*layerPart{}
	for _, blocks := range out.layers {
		p := &layerPlan{parts: make([]layerPart, len(blocks))}
		for i, b := range blocks {
			p.parts[i].block = b
			of[b] = &p.parts[i]
		}
		plans = append(plans, p)
	}
	return plans, of
}

// size returns the size of the picture of the layers, as the page shows
// it: that of the paper, with as many pixels as the finest layer has where
// it lies, and where each layer lies in it. ok is false for boxes that are
// none.
func (p *layerPlan) size(blocks []gofastcore.Block) (w, h int, at []image.Rectangle, ok bool) {
	paper := blocks[p.parts[0].block].Loc.BBox
	pw, ph := paper.X1-paper.X0, paper.Y1-paper.Y0
	if !(pw > 0 && ph > 0) {
		return 0, 0, nil, false
	}
	fx, fy := 0.0, 0.0 // pixels for a unit of the page
	for i := range p.parts {
		part := &p.parts[i]
		b := blocks[part.block].Loc.BBox
		bw, bh := b.X1-b.X0, b.Y1-b.Y0
		if !(bw > 0 && bh > 0) || part.img.Width <= 0 || part.img.Height <= 0 {
			return 0, 0, nil, false
		}
		fx, fy = max(fx, float64(part.img.Width)/bw), max(fy, float64(part.img.Height)/bh)
	}
	fw, fh := math.Round(pw*fx), math.Round(ph*fy)
	if !(fw >= 1 && fh >= 1) {
		return 0, 0, nil, false
	}
	if most := float64(maxImagePixels); fw*fh > most {
		// As many as a picture may have, in the same shape.
		k := math.Sqrt(most / (fw * fh))
		fw, fh = max(math.Floor(fw*k), 1), max(math.Floor(fh*k), 1)
	}
	w, h = int(fw), int(fh)
	at = make([]image.Rectangle, len(p.parts))
	for i := range p.parts {
		b := blocks[p.parts[i].block].Loc.BBox
		at[i] = image.Rect(int(math.Round((b.X0-paper.X0)/pw*fw)), int(math.Round((b.Y0-paper.Y0)/ph*fh)),
			int(math.Round((b.X1-paper.X0)/pw*fw)), int(math.Round((b.Y1-paper.Y0)/ph*fh)))
		if at[i].Empty() {
			return 0, 0, nil, false
		}
	}
	return w, h, at, true
}

// mergeLayers makes one picture of each group of layers of the page whose
// images were all found fit for it, and one block: the paper's, with the
// IDs of all of them and their number; the blocks of the others are taken
// out. Where data is asked for and one of the layers is not fit, or there
// is no room for the picture, each is given as it would be alone.
func (st *state) mergeLayers(out *pageOut, plans []*layerPlan) {
	wantData := st.f.opts.Images == gofastcore.ImagesData && !out.held
	var drop map[int32]bool
	for _, p := range plans {
		apart := func() {
			for i := range p.parts {
				switch part := &p.parts[i]; {
				case part.ok && part.was != nil:
					part.given.pic = picture{}
					out.givenBefore(part.given, part.was)
				case part.ok:
					st.givePicture(part.given, part.todo)
				}
			}
		}
		// A picture of gray layers is gray, with a byte a pixel; one whose
		// layers have few tones besides is black and white, and a PNG.
		fit, gray, few := true, true, true
		for i := range p.parts {
			part := &p.parts[i]
			fit = fit && part.img != nil && part.shows && part.img.Crop == nil && (part.ok || !wantData)
			gray, few = gray && part.gray, few && part.few
		}
		few = few && gray
		each, mime := int64(4), mimeJPEG
		if gray {
			each = 1
		}
		if few {
			mime = mimePNG
		}
		var w, h int
		var at []image.Rectangle
		if fit {
			w, h, at, fit = p.size(out.part.Blocks)
		}
		// What the picture counts for, of the room for such pictures
		// (pictureRoom.layers): its pixels.
		counts := each*int64(w)*int64(h) + rowBytes(0, w, h)
		if fit && wantData {
			for i := range p.parts {
				if part := &p.parts[i]; part.todo == nil {
					// A JPEG that is the picture as it is, decoded for this.
					counts += 4 * int64(part.pic.width) * int64(part.pic.height)
					fit = fit && part.pic.width > 0 && int64(part.pic.width)*int64(part.pic.height) <= maxImagePixels
				}
			}
			fit = fit && counts <= st.pictures.layers
		}
		if !fit {
			if wantData {
				apart()
			}
			continue
		}
		paper := p.parts[0].img
		var id strings.Builder
		id.WriteString(paper.ID)
		for i := range p.parts[1:] {
			id.WriteString("+" + p.parts[i+1].img.ID)
		}
		if wantData {
			st.pictures.layers -= counts
			held := each*int64(w)*int64(h) + pngRowsHeld(w)
			for i := range p.parts {
				part := &p.parts[i]
				if part.todo != nil {
					held += part.todo.held
				} else {
					held += int64(len(part.pic.data)) + 4*int64(part.pic.width)*int64(part.pic.height)
				}
				// Its picture is the merged one's: one drawn again elsewhere
				// is made for that place.
				if part.was == nil {
					delete(st.images, part.img.ID)
				}
				part.given.pic = picture{}
			}
			merged := &givenImage{}
			out.shown = append(out.shown, shownImage{img: paper, given: merged, first: true})
			if !st.making.next(merged, *st.pictures) {
				parts := p.parts
				st.making.start(merged, &making{held: held, run: func(stop *atomic.Bool) (picture, error) {
					pic, err := drawLayers(parts, w, h, at, gray, few, stop)
					if err != nil && err != errStopped {
						merged.why = "its layers are not put together: " + err.Error()
					}
					return pic, err
				}})
			}
			st.making.let()
		}
		paper.ID, paper.Width, paper.Height, paper.MIME = id.String(), w, h, mime
		setAttr(&out.part.Blocks[p.parts[0].block], gofastcore.AttrLayers, strconv.Itoa(len(p.parts)))
		if drop == nil {
			drop = map[int32]bool{}
		}
		for i := range p.parts[1:] {
			drop[p.parts[i+1].block] = true
		}
	}
	if drop != nil {
		out.dropBlocks(drop)
	}
}

// dropBlocks takes the blocks drop out of the part, with what goes by the
// number of a block.
func (out *pageOut) dropBlocks(drop map[int32]bool) {
	blocks := out.part.Blocks
	n := len(blocks)
	moved := make([]int32, n) // where each block is now, -1 for one taken out
	kept := blocks[:0]
	styled := len(out.styles) == n
	for k := range blocks {
		if drop[int32(k)] {
			moved[k] = -1
			continue
		}
		moved[k] = int32(len(kept))
		if styled {
			out.styles[len(kept)] = out.styles[k]
		}
		kept = append(kept, blocks[k])
	}
	clear(blocks[len(kept):])
	out.part.Blocks = kept
	if styled {
		out.styles = out.styles[:len(kept)]
	}
	images := out.images[:0]
	for _, ref := range out.images {
		if ref.block = moved[ref.block]; ref.block >= 0 {
			images = append(images, ref)
		}
	}
	out.images = images
	lines := out.lines[:0]
	for _, l := range out.lines {
		if l.Block >= 0 && l.Block < n {
			if l.Block = int(moved[l.Block]); l.Block < 0 {
				continue
			}
		}
		lines = append(lines, l)
	}
	out.lines = lines
}

// drawLayers makes the picture of w by h pixels of the layers parts, each
// drawn where at says, in their order: gray where gray is set, and written
// as a PNG where few is, else as a JPEG.
func drawLayers(parts []layerPart, w, h int, at []image.Rectangle, gray, few bool, stop *atomic.Bool) (picture, error) {
	each := 4
	if gray {
		each = 1
	}
	pix := make([]byte, each*w*h)
	pix[0] = 255 // paper, where no layer is
	for n := 1; n < len(pix); n *= 2 {
		copy(pix[n:], pix[:n])
	}
	out := picture{mime: mimeJPEG, width: w, height: h}
	for i := range parts {
		part := &parts[i]
		var img image.Image
		var damaged, err error
		if part.todo != nil {
			img, damaged, err = part.todo.draw(stop)
		} else {
			img, err = jpeg.Decode(&stopReader{bytes.NewReader(part.pic.data), stop})
		}
		if stopped(stop) {
			return picture{}, errStopped
		}
		if err != nil {
			return picture{}, err
		}
		if out.damaged == nil {
			out.damaged = damaged
		}
		if !layerOver(pix, w, h, each, at[i], img, part.stencil, part.fill, stop) {
			return picture{}, errStopped
		}
		parts[i].todo, parts[i].pic = nil, picture{} // let go of what it was made of
	}
	var canvas image.Image = &image.RGBA{Pix: pix, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)} // opaque
	if gray {
		canvas = &image.Gray{Pix: pix, Stride: w, Rect: image.Rect(0, 0, w, h)}
	}
	var buf bytes.Buffer
	var err error
	if few {
		out.mime = mimePNG
		if m := fewTones(pix, w, h); m != nil {
			err = writeSamplePNG(&buf, m, stop)
		} else {
			err = encodePNG(&pngEncoder, &buf, canvas, stop)
		}
	} else {
		err = corepicture.WriteJPEG(&stopWriter{&buf, stop}, canvas)
	}
	if err != nil {
		if stopped(stop) {
			err = errStopped
		}
		return picture{}, err
	}
	out.data = buf.Bytes()
	return out, nil
}

// fewTones returns the gray picture pix of w by h pixels as an image of a
// table of its tones, with its rows packed as a PNG has them, where it has
// 16 tones or fewer; and nil where it has more. It writes over pix.
func fewTones(pix []byte, w, h int) *sampleImage {
	var index [256]int16
	for i := range index {
		index[i] = -1
	}
	var pal color.Palette
	// Eight pixels at a time where they are those before them, as most of
	// a page are.
	last := ^binary.LittleEndian.Uint64(pix[:min(len(pix), 8):8])
	for rest := pix; len(rest) > 0; {
		n := min(len(rest), 8)
		if n == 8 {
			eight := binary.LittleEndian.Uint64(rest)
			if eight == last {
				rest = rest[8:]
				continue
			}
			last = eight
		}
		for _, v := range rest[:n] {
			if index[v] < 0 {
				if len(pal) == 16 {
					return nil
				}
				index[v] = int16(len(pal))
				pal = append(pal, color.Gray{Y: v})
			}
		}
		rest = rest[n:]
	}
	depth := 4
	switch n := len(pal); {
	case n <= 2:
		depth = 1
	case n <= 4:
		depth = 2
	}
	// Packed over the pixels themselves: a row ends before the pixels of
	// the next begin.
	stride := (w*depth + 7) / 8
	for y := range h {
		row, dst := pix[y*w:(y+1)*w], pix[y*stride:]
		for x := 0; x < w; {
			if depth == 1 && x+8 <= w {
				// Eight of one tone are a byte of one bit.
				if eight := binary.LittleEndian.Uint64(row[x:]); eight == uint64(row[x])*0x0101010101010101 {
					dst[0], dst, x = -byte(index[row[x]]), dst[1:], x+8
					continue
				}
			}
			var v byte
			n := 0
			for ; n < 8 && x < w; n, x = n+depth, x+1 {
				v = v<<depth | byte(index[row[x]])
			}
			dst[0], dst = v<<(8-n), dst[1:]
		}
	}
	return &sampleImage{s: &samples{data: pix[:stride*h], width: w, height: h, bpc: depth, n: 1}, pal: pal}
}

// layerRows returns what writes row y of img into line, with four bytes a
// pixel: its colour, not multiplied by its opacity, and that.
func layerRows(img image.Image) func(y int, line []byte) {
	b := img.Bounds()
	switch m := img.(type) {
	case *image.NRGBA:
		return func(y int, line []byte) {
			copy(line, m.Pix[(y-m.Rect.Min.Y)*m.Stride:])
		}
	case *image.Gray:
		return func(y int, line []byte) {
			for x, v := range m.Pix[(y-m.Rect.Min.Y)*m.Stride:][:b.Dx()] {
				line[4*x], line[4*x+1], line[4*x+2], line[4*x+3] = v, v, v, 255
			}
		}
	case *image.YCbCr:
		return func(y int, line []byte) {
			for x := range b.Dx() {
				c := m.YCbCrAt(b.Min.X+x, y)
				line[4*x], line[4*x+1], line[4*x+2] = color.YCbCrToRGB(c.Y, c.Cb, c.Cr)
				line[4*x+3] = 255
			}
		}
	case *sampleImage:
		var cols [256]color.NRGBA
		for i, c := range m.pal {
			if i < len(cols) {
				cols[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
			}
		}
		if s := m.s; m.t == 0 && s.bpc == 1 && s.n == 1 {
			// The commonest layer, a mask as it is stored: by its bits.
			return func(y int, line []byte) {
				row := s.data[y*s.stride():]
				for x := range s.width {
					c := cols[row[x>>3]>>(7-x&7)&1]
					line[4*x], line[4*x+1], line[4*x+2], line[4*x+3] = c.R, c.G, c.B, c.A
				}
			}
		}
		return func(y int, line []byte) {
			for x := range b.Dx() {
				c := cols[m.ColorIndexAt(x, y)]
				line[4*x], line[4*x+1], line[4*x+2], line[4*x+3] = c.R, c.G, c.B, c.A
			}
		}
	}
	return func(y int, line []byte) {
		for x := range b.Dx() {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, y)).(color.NRGBA)
			line[4*x], line[4*x+1], line[4*x+2], line[4*x+3] = c.R, c.G, c.B, c.A
		}
	}
}

// layerOver draws the layer img over the picture pix of w by h pixels, of
// each bytes a pixel (4 with colour, 1 gray), in the rectangle r: each
// pixel with the colour of the one of img that it lies in. A stencil paints
// its colour fill where its sample is black. It reports false when stop
// held true.
func layerOver(pix []byte, w, h, each int, r image.Rectangle, img image.Image, stencil bool, fill [3]uint8, stop *atomic.Bool) bool {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return true
	}
	if p, ok := img.(*seenThrough); ok {
		return p.over(pix, w, h, each, r, stop)
	}
	rw, rh := r.Dx(), r.Dy()
	x0, x1 := max(r.Min.X, 0), min(r.Max.X, w)
	if x0 >= x1 {
		return true
	}
	// set paints the pixels from x to end of row with one colour.
	set := func(row []byte, x, end int, cr, cg, cb uint8) {
		if each == 1 {
			d := row[x:end]
			d[0] = brightness(cr, cg, cb)
			for n := 1; n < len(d); n *= 2 {
				copy(d[n:], d[:n])
			}
			return
		}
		for d := row[4*x : 4*end]; len(d) > 0; d = d[4:] {
			d[0], d[1], d[2] = cr, cg, cb
		}
	}
	if m, ok := img.(*sampleImage); ok && stencil && m.t == 0 && m.s.bpc == 1 && m.s.n == 1 && len(m.pal) <= 2 {
		// The commonest layer of ink, a mask as it is stored: by its bits,
		// and past the bytes in which nothing is painted, which are most.
		var of [2]bool // whether a bit of that value paints: black does
		for i, c := range m.pal {
			p := color.NRGBAModel.Convert(c).(color.NRGBA)
			of[i] = p.R == 0 && p.A != 0
		}
		s := m.s
		for y := max(r.Min.Y, 0); y < min(r.Max.Y, h); y++ {
			if stopped(stop) {
				return false
			}
			src := s.data[scaled(y-r.Min.Y, sh, rh)*s.stride():]
			row := pix[y*w*each:]
			if rw != sw {
				for x := x0; x < x1; x++ {
					if sx := scaled(x-r.Min.X, sw, rw); of[src[sx>>3]>>(7-sx&7)&1] {
						set(row, x, x+1, fill[0], fill[1], fill[2])
					}
				}
				continue
			}
			for i := (x0 - r.Min.X) >> 3; i <= (x1-1-r.Min.X)>>3; i++ {
				v := src[i]
				switch {
				case of[0] && of[1]:
					v = 0xFF
				case of[0]:
					v = ^v
				case !of[1]:
					v = 0
				}
				if v == 0 {
					continue
				}
				for bit := range 8 {
					if x := r.Min.X + i<<3 + bit; v>>(7-bit)&1 != 0 && x >= x0 && x < x1 {
						set(row, x, x+1, fill[0], fill[1], fill[2])
					}
				}
			}
		}
		return true
	}
	columns := make([]int, rw)
	for x := range columns {
		columns[x] = 4 * scaled(x, sw, rw)
	}
	read, line, had := layerRows(img), make([]byte, 4*sw), -1
	if sw == 1 && sh == 1 && !stencil {
		// One pixel, as the paper of a page in black and white is.
		if read(b.Min.Y, line); line[3] == 255 {
			for y := max(r.Min.Y, 0); y < min(r.Max.Y, h); y++ {
				set(pix[y*w*each:], x0, x1, line[0], line[1], line[2])
			}
			return true
		}
	}
	whole := false // no pixel of line lets any through
	over := func(d *byte, c, a uint32) {
		*d = uint8((c*a + uint32(*d)*(255-a) + 127) / 255)
	}
	for y := max(r.Min.Y, 0); y < min(r.Max.Y, h); y++ {
		if stopped(stop) {
			return false
		}
		row := pix[y*w*each:]
		if sy := b.Min.Y + scaled(y-r.Min.Y, sh, rh); sy != had {
			read(sy, line)
			had, whole = sy, !stencil
			for i := 3; i < len(line) && whole; i += 4 {
				whole = line[i] == 255
			}
		} else if whole {
			// The same row of a layer that covers what is under it, as the
			// paper is, which has few rows: as it was drawn before.
			copy(row[x0*each:x1*each], pix[((y-1)*w+x0)*each:])
			continue
		}
		if whole && each == 4 {
			for x, c := range columns[x0-r.Min.X : x1-r.Min.X] {
				binary.LittleEndian.PutUint32(row[4*(x0+x):], binary.LittleEndian.Uint32(line[c:]))
			}
			continue
		}
		for x := x0; x < x1; x++ {
			c := line[columns[x-r.Min.X]:][:4]
			cr, cg, cb, ca := c[0], c[1], c[2], c[3]
			if stencil {
				// Black paints, in the colour of the fill.
				if cr != 0 || ca == 0 {
					continue
				}
				cr, cg, cb, ca = fill[0], fill[1], fill[2], 255
			}
			if ca == 0 {
				continue
			}
			if each == 1 {
				// Gray layers: one of a colour all the same counts by its
				// brightness.
				v := brightness(cr, cg, cb)
				if ca == 255 {
					row[x] = v
				} else {
					over(&row[x], uint32(v), uint32(ca))
				}
				continue
			}
			d := row[4*x : 4*x+4 : 4*x+4]
			if ca == 255 {
				d[0], d[1], d[2] = cr, cg, cb
			} else {
				over(&d[0], uint32(cr), uint32(ca))
				over(&d[1], uint32(cg), uint32(ca))
				over(&d[2], uint32(cb), uint32(ca))
			}
		}
	}
	return true
}
