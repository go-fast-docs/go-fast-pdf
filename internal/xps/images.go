// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	_ "image/png" // the sizes of PNG images
	"io"
	"math"
)

// ImageInfo is what is known of an image part without decoding it.
type ImageInfo struct {
	// ID identifies the image in the document: the name of its part, as
	// the archive writes it.
	ID string
	// MIME is the media type of the image: what its first bytes say it
	// is, or else what the package says.
	MIME string
	// Width and Height are its size in pixels, 0 when it is not known:
	// the format does not say it where it is read (JPEG XR), or the
	// beginning of the image, where the size is written, was not read
	// (Unsized says why).
	Width, Height int
	// Unsized says why the size of an image whose format writes it was
	// not read: SizeRead (0) when it was, or there is none to read.
	Unsized Unsized
}

// Unsized says why the size of an image was not read.
type Unsized uint8

const (
	// SizeRead: the size was read, or the format writes none that is
	// read (JPEG XR, a format not known by its first bytes).
	SizeRead Unsized = iota
	// SizeDamaged: the part breaks off before the size, or the bytes
	// where the format writes it do not say one.
	SizeDamaged
	// SizeLimit: the limit on decompressed bytes was reached in it.
	SizeLimit
	// SizeTooFar: the size is not in the first maxImageHeader bytes of
	// the image, all that is read to find it.
	SizeTooFar
	// SizeHeadersCap: MaxImageHeaders bytes had been read of the images
	// of the document to find their sizes, and no more is read.
	SizeHeadersCap
)

// The media types of the images an XPS document may hold.
const (
	mimePNG  = "image/png"
	mimeJPEG = "image/jpeg"
	mimeTIFF = "image/tiff"
	mimeJXR  = "image/vnd.ms-photo"
)

// MaxImageHeader bounds what is read of an image to find its size.
const MaxImageHeader = 1 << 20

// maxImages bounds the images of a document whose sizes are kept.
const maxImages = 1 << 16

// MaxImageHeaders bounds the bytes read of all the images of a document
// together to find their sizes: past it, the sizes of the other images
// are not read (SizeHeadersCap). It is a variable only so that a test
// may lower it.
var MaxImageHeaders int64 = 64 << 20

// failed reads through r and keeps its first error that is not io.EOF.
type failed struct {
	r   io.Reader
	err error
}

func (f *failed) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	if err != nil && err != io.EOF && f.err == nil {
		f.err = err
	}
	return n, err
}

// counting counts the bytes read through it.
type counting struct {
	r io.Reader
	n int64
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Image returns what is known of the image that is the part name. Its
// size is read once for the document, and what is read of the image for
// it is counted against what is left for the parts that belong to no page
// (openRest).
func (d *Document) Image(name string) ImageInfo {
	d.mu.Lock()
	info, ok := d.images[name]
	d.mu.Unlock()
	if ok {
		return info
	}
	info = ImageInfo{ID: d.pkg.Label(d.pkg.Written(name)), MIME: d.pkg.Label(d.pkg.ContentType(name))}
	d.mu.Lock()
	room := d.imageBytes < MaxImageHeaders
	d.mu.Unlock()
	// Pages are put together in their order, one at a time, and the
	// images of each in the order of the page: where the bound and what
	// the limit on decompressed bytes leaves for them (openRest) cut does
	// not depend on the number of workers.
	if !room {
		// No more is read to find the sizes of images.
		if info.MIME != mimeJXR {
			info.Unsized = SizeHeadersCap
		}
		return d.keepImage(name, info)
	}
	switch part, err := d.openRest(name); {
	case err != nil:
		info.Unsized = SizeDamaged
		if limitCut(err) {
			info.Unsized = SizeLimit
		}
	default:
		rc := &counting{r: part}
		read := &failed{r: rc}
		head := make([]byte, 16)
		n, _ := io.ReadFull(read, head)
		head = head[:n]
		within := &io.LimitedReader{R: read, N: MaxImageHeader}
		rest := io.MultiReader(bytes.NewReader(head), within)
		sized := true // a format whose size is read
		switch {
		case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
			info.MIME = mimePNG
			if cfg, _, err := image.DecodeConfig(rest); err == nil {
				info.Width, info.Height = cfg.Width, cfg.Height
			}
		case bytes.HasPrefix(head, []byte{0xFF, 0xD8}):
			info.MIME = mimeJPEG
			info.Width, info.Height = jpegSize(bufio.NewReader(rest))
		case bytes.HasPrefix(head, []byte("II\xBC")):
			info.MIME, sized = mimeJXR, false
		case bytes.HasPrefix(head, []byte("II*\x00")), bytes.HasPrefix(head, []byte("MM\x00*")):
			info.MIME = mimeTIFF
			data, _ := io.ReadAll(rest)
			info.Width, info.Height = tiffSize(data)
		default:
			// Not known by its first bytes: nothing says where a size
			// would be, unless reading them failed.
			sized = read.err != nil
		}
		if sized && (info.Width <= 0 || info.Height <= 0) {
			info.Width, info.Height = 0, 0
			switch {
			case limitCut(read.err):
				info.Unsized = SizeLimit
			case read.err != nil:
				info.Unsized = SizeDamaged
			case within.N <= 0:
				info.Unsized = SizeTooFar
			default:
				info.Unsized = SizeDamaged
			}
		}
		part.Close()
		d.mu.Lock()
		d.imageBytes += rc.n
		d.mu.Unlock()
	}
	return d.keepImage(name, info)
}

// keepImage keeps what is known of the image that is the part name, for
// the document, while there is room, and returns it.
func (d *Document) keepImage(name string, info ImageInfo) ImageInfo {
	d.mu.Lock()
	if d.images == nil {
		d.images = map[string]ImageInfo{}
	}
	if len(d.images) < maxImages {
		d.images[name] = info
	}
	d.mu.Unlock()
	return info
}

// jpegSize returns the size of a JPEG image, as the first of its frame
// headers (SOF0 to SOF15, but for DHT, JPG and DAC) states it; 0 when the
// markers before it are not as the format writes them, or end first.
func jpegSize(r *bufio.Reader) (width, height int) {
	var buf [7]byte
	if _, err := io.ReadFull(r, buf[:2]); err != nil || buf[0] != 0xFF || buf[1] != 0xD8 {
		return 0, 0
	}
	for {
		// A marker: 0xFF, perhaps several, and its code.
		c, err := r.ReadByte()
		if err != nil || c != 0xFF {
			return 0, 0
		}
		for c == 0xFF {
			if c, err = r.ReadByte(); err != nil {
				return 0, 0
			}
		}
		switch {
		case c == 0x01 || c >= 0xD0 && c <= 0xD7:
			continue // no length
		case c == 0xD9 || c == 0xDA || c == 0x00:
			return 0, 0 // the end of the image, or its data, before a frame
		}
		if _, err := io.ReadFull(r, buf[:2]); err != nil {
			return 0, 0
		}
		n := int(buf[0])<<8 | int(buf[1])
		if n < 2 {
			return 0, 0
		}
		if c >= 0xC0 && c <= 0xCF && c != 0xC4 && c != 0xC8 && c != 0xCC {
			if n < 8 {
				return 0, 0
			}
			if _, err := io.ReadFull(r, buf[:5]); err != nil {
				return 0, 0
			}
			height, width = int(buf[1])<<8|int(buf[2]), int(buf[3])<<8|int(buf[4])
			if width == 0 || height == 0 {
				return 0, 0 // a height of 0 is given later (DNL): not read
			}
			return width, height
		}
		if _, err := r.Discard(n - 2); err != nil {
			return 0, 0
		}
	}
}

// tiffSize returns the size of the first image of a TIFF file, as the
// beginning of the file states it; 0 when it is not there.
func tiffSize(data []byte) (width, height int) {
	if len(data) < 8 {
		return 0, 0
	}
	var order binary.ByteOrder = binary.LittleEndian
	if data[0] == 'M' {
		order = binary.BigEndian
	}
	off := int(order.Uint32(data[4:]))
	// Compared without adding: on a system of 32 bits an offset near
	// the greatest int plus 2 is a negative number.
	if off < 8 || off > len(data)-2 {
		return 0, 0
	}
	n := int(order.Uint16(data[off:]))
	for i := range n {
		e := off + 2 + 12*i
		if e+12 > len(data) {
			break
		}
		tag, typ := order.Uint16(data[e:]), order.Uint16(data[e+2:])
		var v int
		switch typ {
		case 3:
			v = int(order.Uint16(data[e+8:]))
		case 4:
			v = int(order.Uint32(data[e+8:]) & 0x7FFFFFFF)
		default:
			continue
		}
		switch tag {
		case 256:
			width = v
		case 257:
			height = v
		}
	}
	if width <= 0 || height <= 0 || width > 1<<30 || height > 1<<30 {
		return 0, 0
	}
	return width, height
}

// ImageData returns the bytes of an image part, as the package holds
// them, when they are no more than limit: data is nil, with no error, when
// they are more. read is how many were read, also for nothing. The caller
// counts them, against the limit of the document in the order of its pages.
func (d *Document) ImageData(name string, limit int64) (data []byte, read int64, err error) {
	rc, err := d.pkg.Open(name)
	if err != nil {
		return nil, 0, err
	}
	defer rc.Close()
	// One byte more than the limit is read, to tell that there is more;
	// the greatest integer, which is no limit, has no successor.
	most := limit
	if most < math.MaxInt64 {
		most++
	}
	data, err = io.ReadAll(io.LimitReader(rc, most))
	read = int64(len(data))
	if read > limit {
		return nil, read, nil
	}
	if err != nil {
		return nil, read, err
	}
	return data, read, nil
}
