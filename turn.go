package gofastpdf

import (
	"errors"
	"image"
	"math"
	"sync/atomic"
)

// Which way up a picture is shown.
//
// A file stores the pixels of a picture row after row, and the matrix in
// force where the picture is drawn places them: a scanner that writes
// its page from the bottom up writes a matrix that turns it over, and a
// page can be turned as a whole (/Rotate). The data of an image block is
// the picture as the page shows it, so its pixels are put in the order
// in which the page shows them.
//
// Only the eight positions that keep rows and columns along the edges of
// the page are made: the right angles, each also mirrored. They move the
// pixels and change none. A picture drawn at another angle is given in
// the nearest of them (turnOf).

// go-fast-core will have the same for all the libraries, in its package
// picture: the arithmetic of the positions and the names they add to an
// ID, what is read of a JPEG's header and what decoding it counts for
// (jpeg.go), and the turning of whole PNG and JPEG files (turnFile). What
// is here of those, and the code of the warning (warnImageAsStored), goes
// when a version of it that has them is pinned; until then the two are to
// do the same.

// turn is one of the eight positions, 0 for the picture as it is stored.
type turn uint8

const (
	// turnLeft: the picture shown has its columns from right to left, as
	// turnUp has its rows from the bottom to the top, of the picture
	// stored or, with turnSwap, of that with its rows made its columns.
	turnLeft turn = 1 << iota
	turnUp
	turnSwap
)

// turnNames is what each position adds to the ID of a picture that is an
// object of the file: r and the degrees for one that the page shows
// turned clockwise, m for one mirrored left to right and then turned.
var turnNames = [8]string{
	0:                            "",
	turnSwap | turnLeft:          "-r90",
	turnLeft | turnUp:            "-r180",
	turnSwap | turnUp:            "-r270",
	turnLeft:                     "-m",
	turnSwap | turnLeft | turnUp: "-m90",
	turnUp:                       "-m180",
	turnSwap:                     "-m270",
}

// turnOf returns the position nearest to how a picture is drawn: axes
// are the directions of its rows and of its columns (extract.Image.Axes)
// and m takes them to the page as displayed, where y runs down.
//
// Each direction is measured by itself, for a picture is often drawn
// wider or higher than it is stored, and the rows go along the page or
// down it, whichever the two together are nearer to. That never mirrors
// a picture that the page does not: with a and b the parts of the rows
// along and of the columns down the page, a+b >= sqrt(1-a*a)+sqrt(1-b*b)
// only where a*a+b*b >= 1, and there a*b, the sign of the position, is
// no less than the other product of the determinant.
func turnOf(axes [4]float64, m [6]float64) turn {
	unit := func(x, y float64) (float64, float64) {
		x, y = m[0]*x+m[2]*y, m[1]*x+m[3]*y
		if l := math.Hypot(x, y); l > 0 && !math.IsInf(l, 0) {
			return x / l, y / l
		}
		return 0, 0 // drawn with no size that way: it says nothing
	}
	rx, ry := unit(axes[0], axes[1])
	cx, cy := unit(axes[2], axes[3])
	// Halfway, the picture is as it is stored, on every processor: the
	// products above are not rounded the same on all.
	if math.Abs(ry)+math.Abs(cx) > math.Abs(rx)+math.Abs(cy)+1e-9 {
		return turnSwap | turn(btou8(cx < 0))*turnLeft | turn(btou8(ry < 0))*turnUp
	}
	return turn(btou8(rx < 0))*turnLeft | turn(btou8(cy < 0))*turnUp
}

// size returns the size of a picture of w by h pixels as it is shown.
func (t turn) size(w, h int) (int, int) {
	if t&turnSwap != 0 {
		return h, w
	}
	return w, h
}

// steps returns where the pixels of a picture stored as w by h are in
// the rows of the picture shown, one after the other: pixel x of row y
// is at first + x*right + y*down.
func (t turn) steps(w, h int) (first, right, down int) {
	row, _ := t.size(w, h)
	right, down = 1, row
	if t&turnLeft != 0 {
		first, right = first+row-1, -1
	}
	_, rows := t.size(w, h)
	if t&turnUp != 0 {
		first, down = first+(rows-1)*row, -row
	}
	if t&turnSwap != 0 {
		return first, down, right
	}
	return first, right, down
}

// from returns the pixel of the picture stored, w by h, that is shown at
// x, y.
func (t turn) from(x, y, w, h int) (int, int) {
	sw, sh := t.size(w, h)
	if t&turnLeft != 0 {
		x = sw - 1 - x
	}
	if t&turnUp != 0 {
		y = sh - 1 - y
	}
	if t&turnSwap != 0 {
		return y, x
	}
	return x, y
}

// file turns the picture of a PNG or JPEG file, of one of the kinds that
// image/png and image/jpeg make: of the same kind, so that the encoders
// write it as it was. It ends with errStopped at the next row once stop
// holds true.
func (t turn) file(img image.Image, stop *atomic.Bool) (image.Image, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	tw, th := t.size(w, h)
	r := image.Rect(0, 0, tw, th)
	pixels := func(pix []byte, stride, size int) []byte { return t.pixels(pix, stride, size, w, h, stop) }
	var out image.Image
	switch m := img.(type) {
	case *image.Gray:
		out = &image.Gray{Pix: pixels(m.Pix, m.Stride, 1), Stride: tw, Rect: r}
	case *image.Gray16:
		out = &image.Gray16{Pix: pixels(m.Pix, m.Stride, 2), Stride: 2 * tw, Rect: r}
	case *image.Paletted:
		out = &image.Paletted{Pix: pixels(m.Pix, m.Stride, 1), Stride: tw, Rect: r, Palette: m.Palette}
	case *image.RGBA:
		out = &image.RGBA{Pix: pixels(m.Pix, m.Stride, 4), Stride: 4 * tw, Rect: r}
	case *image.NRGBA:
		out = &image.NRGBA{Pix: pixels(m.Pix, m.Stride, 4), Stride: 4 * tw, Rect: r}
	case *image.RGBA64:
		out = &image.RGBA64{Pix: pixels(m.Pix, m.Stride, 8), Stride: 8 * tw, Rect: r}
	case *image.NRGBA64:
		out = &image.NRGBA64{Pix: pixels(m.Pix, m.Stride, 8), Stride: 8 * tw, Rect: r}
	case *image.YCbCr:
		out = t.ycbcr(m, pixels(m.Y, m.YStride, 1), stop)
	default:
		return nil, errors.New("a picture of pixels that are not known")
	}
	if stopped(stop) {
		return nil, errStopped
	}
	return out, nil
}

// pixels returns the pixels of a picture of w by h, of size bytes each, in
// the position t.
func (t turn) pixels(pix []byte, stride, size, w, h int, stop *atomic.Bool) []byte {
	out := make([]byte, w*h*size)
	first, right, down := t.steps(w, h)
	for y := range h {
		if stopped(stop) {
			break
		}
		row, at := pix[y*stride:][:w*size], (first+y*down)*size
		if size == 1 {
			for _, v := range row {
				out[at] = v
				at += right
			}
			continue
		}
		for ; len(row) >= size; row = row[size:] {
			copy(out[at:at+size], row)
			at += right * size
		}
	}
	return out
}

// ycbcr turns a picture of luminance and chrominance, whose luminance
// turned is luma, without making colours of them. Each pixel gets its own
// chrominance: pixels that share one stored side by side can be shown one
// above the other.
func (t turn) ycbcr(m *image.YCbCr, luma []byte, stop *atomic.Bool) *image.YCbCr {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	tw, th := t.size(w, h)
	out := &image.YCbCr{
		Y: luma, Cb: make([]byte, w*h), Cr: make([]byte, w*h),
		YStride: tw, CStride: tw, SubsampleRatio: image.YCbCrSubsampleRatio444, Rect: image.Rect(0, 0, tw, th),
	}
	wide := sharing(m)
	first, right, down := t.steps(w, h)
	for y := range h {
		if stopped(stop) {
			break
		}
		c, at := m.COffset(0, y), first+y*down
		cb, cr := m.Cb[c:], m.Cr[c:]
		for x := range w {
			out.Cb[at], out.Cr[at] = cb[x/wide], cr[x/wide]
			at += right
		}
	}
	return out
}

// sharing returns how many pixels along a row share their chrominance.
func sharing(m *image.YCbCr) int {
	switch m.SubsampleRatio {
	case image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420:
		return 2
	case image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410:
		return 4
	}
	return 1
}
