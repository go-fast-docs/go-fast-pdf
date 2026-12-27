// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// xpsJPEG is the beginning of a JPEG image of w by h pixels whose frame
// header comes after pad bytes of application segments, as a camera's
// metadata and thumbnail come before it.
func xpsJPEG(w, h, pad int) []byte {
	b := []byte{0xFF, 0xD8}
	for pad > 0 {
		n := min(pad, 60000)
		b = append(b, 0xFF, 0xE1)
		b = binary.BigEndian.AppendUint16(b, uint16(n+2))
		b = append(b, bytes.Repeat([]byte{'m'}, n)...)
		pad -= n
	}
	b = append(b, 0xFF, 0xC0, 0x00, 0x11, 0x08)
	b = binary.BigEndian.AppendUint16(b, uint16(h))
	b = binary.BigEndian.AppendUint16(b, uint16(w))
	b = append(b, 3, 1, 0x22, 0, 2, 0x11, 1, 3, 0x11, 1)
	b = append(b, 0xFF, 0xDA, 0x00, 0x0C, 3, 1, 0x00, 2, 0x11, 3, 0x11, 0x00, 0x3F, 0x00) // the scan, with no data
	return append(b, 0xFF, 0xD9)
}

// xpsImagePage is a page that draws the images named, one under the
// other, after a line of text.
func xpsImagePage(srcs ...string) string {
	body := xpstest.Glyphs(96, 80, 16, "The text of the page.", "")
	for i, src := range srcs {
		y := 100 + 120*float64(i)
		body += fmt.Sprintf(`<Path Data="M 96,%g L 296,%g L 296,%g L 96,%g Z"><Path.Fill><ImageBrush ImageSource="%s" Viewbox="0,0,1,1" Viewport="0,0,1,1"/></Path.Fill></Path>`, y, y, y+100, y+100, src)
	}
	return xpstest.Page(xpstest.XPS, 816, 1056, body)
}

// xpsImageSizes returns the sizes of the images of a part, in order.
func xpsImageSizes(p *gofastcore.Part) []string {
	var out []string
	for i := range p.Blocks {
		if img := p.Blocks[i].Image; img != nil {
			out = append(out, fmt.Sprintf("%dx%d", img.Width, img.Height))
		}
	}
	return out
}

// corruptMember makes the compressed data of the member name of the zip
// archive data unreadable from its first byte: a deflate block of the
// type no block has.
func corruptMember(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	out := bytes.Clone(data)
	for i := 0; i+30 < len(out); i++ {
		if !bytes.Equal(out[i:i+4], []byte("PK\x03\x04")) {
			continue
		}
		n, e := int(binary.LittleEndian.Uint16(out[i+26:])), int(binary.LittleEndian.Uint16(out[i+28:]))
		if string(out[i+30:i+30+n]) == name {
			out[i+30+n+e] = 0xFF
			return out
		}
	}
	t.Fatalf("no member %s", name)
	return nil
}

// TestXPSImageSize: the size of an image is read from its beginning. Where
// that cannot be done, the size is not given (0, which the JSON leaves
// out), and the page says why: input.stream_damaged, a warning, for an
// image damaged there, limit.exceeded, an error, where the limit on
// decompressed bytes or one of the bounds on what is read of images to
// find their sizes cuts it. Each image once on each page that shows it,
// the same for any number of workers. Before, the size was left 0 with
// nothing said.
func TestXPSImageSize(t *testing.T) {
	const damagedOne = "warning: the beginning of 1 image on the page, where its size is written, cannot be read; it is given no size"
	build := func(images map[string][]byte, pages ...string) *xpstest.Package {
		pkg := xpstest.Document(xpstest.XPS, pages...)
		pkg.Types["png"], pkg.Types["jpg"] = "image/png", "image/jpeg"
		for name, data := range images {
			pkg.Add(name, data)
		}
		return pkg
	}
	each := func(t *testing.T, opts gofastcore.Options, data []byte, check func(t *testing.T, doc *gofastcore.Document)) {
		t.Helper()
		for _, workers := range []int{1, 4} {
			for range 5 {
				o := opts
				o.Workers = workers
				check(t, xpsExtract(t, &o, data))
			}
		}
	}
	sizes := func(t *testing.T, p *gofastcore.Part, want ...string) {
		t.Helper()
		if got := xpsImageSizes(p); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("sizes %q, want %q", got, want)
		}
	}
	warned := func(t *testing.T, p *gofastcore.Part, code string, want ...string) {
		t.Helper()
		if got := withCode(p.Warnings, code); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n%s\nwant:\n%s", code, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	t.Run("read", func(t *testing.T) {
		pkg := build(map[string][]byte{"Resources/a.png": xpsPNG(t, 40, 20), "Resources/b.jpg": xpsJPEG(64, 48, 70000)},
			xpsImagePage("/Resources/a.png", "/Resources/b.jpg"))
		each(t, gofastcore.Options{}, pkg.Bytes(), func(t *testing.T, doc *gofastcore.Document) {
			sizes(t, &doc.Parts[0], "40x20", "64x48")
			warned(t, &doc.Parts[0], gofastcore.WarnInputStreamDamaged)
			warned(t, &doc.Parts[0], gofastcore.WarnLimitExceeded)
		})
	})

	t.Run("damaged member", func(t *testing.T) {
		pkg := build(map[string][]byte{"Resources/a.png": bytes.Repeat(xpsPNG(t, 40, 20), 50), "Resources/b.png": xpsPNG(t, 8, 8)},
			xpsImagePage("/Resources/a.png", "/Resources/b.png", "/Resources/a.png"), xpsImagePage("/Resources/a.png"))
		data := corruptMember(t, pkg.Bytes(), "Resources/a.png")
		each(t, gofastcore.Options{}, data, func(t *testing.T, doc *gofastcore.Document) {
			sizes(t, &doc.Parts[0], "0x0", "8x8", "0x0")
			warned(t, &doc.Parts[0], gofastcore.WarnInputStreamDamaged, damagedOne)
			sizes(t, &doc.Parts[1], "0x0")
			warned(t, &doc.Parts[1], gofastcore.WarnInputStreamDamaged, damagedOne)
		})
	})

	t.Run("damaged where the size is written", func(t *testing.T) {
		png := xpsPNG(t, 40, 20)
		png[20] ^= 0xFF // the width, which the checksum of the header no longer holds
		jpeg := xpsJPEG(64, 48, 0)
		jpeg = jpeg[:len(jpeg)-29] // ends inside the frame header
		pkg := build(map[string][]byte{"Resources/a.png": png, "Resources/b.jpg": jpeg},
			xpsImagePage("/Resources/a.png", "/Resources/b.jpg"))
		each(t, gofastcore.Options{}, pkg.Bytes(), func(t *testing.T, doc *gofastcore.Document) {
			sizes(t, &doc.Parts[0], "0x0", "0x0")
			warned(t, &doc.Parts[0], gofastcore.WarnInputStreamDamaged,
				"warning: the beginnings of 2 images on the page, where their sizes are written, cannot be read; they are given no size")
		})
	})

	t.Run("cut by the limit", func(t *testing.T) {
		// The frame header after 400 KiB, the limit 160 KiB: the opening
		// of the package takes a few KiB of it, and what it leaves for
		// the parts that belong to no page is reached in the image.
		pkg := build(map[string][]byte{"Resources/a.jpg": xpsJPEG(64, 48, 400<<10), "Resources/b.png": xpsPNG(t, 8, 8)},
			xpsImagePage("/Resources/a.jpg"), xpsImagePage("/Resources/a.jpg", "/Resources/b.png"))
		want := "error: " + gofastcore.DecodeLimitMessage("the size of 1 image on the page is not read")
		each(t, gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: 160 << 10}}, pkg.Bytes(), func(t *testing.T, doc *gofastcore.Document) {
			if len(doc.Parts) != 2 {
				t.Fatalf("%d parts", len(doc.Parts))
			}
			sizes(t, &doc.Parts[0], "0x0")
			warned(t, &doc.Parts[0], gofastcore.WarnLimitExceeded, want)
			// What the limit left is used up: the next image's size is not
			// read either.
			sizes(t, &doc.Parts[1], "0x0", "0x0")
			warned(t, &doc.Parts[1], gofastcore.WarnLimitExceeded,
				"error: "+gofastcore.DecodeLimitMessage("the sizes of 2 images on the page are not read"))
			warned(t, &doc.Parts[0], gofastcore.WarnInputStreamDamaged)
		})
	})

	t.Run("past what is read of one image", func(t *testing.T) {
		pkg := build(map[string][]byte{"Resources/a.jpg": xpsJPEG(64, 48, xps.MaxImageHeader+1000)},
			xpsImagePage("/Resources/a.jpg"))
		each(t, gofastcore.Options{}, pkg.Bytes(), func(t *testing.T, doc *gofastcore.Document) {
			sizes(t, &doc.Parts[0], "0x0")
			warned(t, &doc.Parts[0], gofastcore.WarnLimitExceeded,
				fmt.Sprintf("error: images whose size is not in their first %d bytes, all that is read of one to find it, are given no size (1 images)", xps.MaxImageHeader))
			warned(t, &doc.Parts[0], gofastcore.WarnInputStreamDamaged)
		})
	})

	t.Run("past what is read of all images", func(t *testing.T) {
		defer func(n int64) { xps.MaxImageHeaders = n }(xps.MaxImageHeaders)
		xps.MaxImageHeaders = 1 // the first image read uses it up
		images := map[string][]byte{}
		var pages []string
		for i := range 6 {
			name := fmt.Sprintf("Resources/%d.png", i)
			images[name] = xpsPNG(t, 10+i, 10)
			pages = append(pages, xpsImagePage("/"+name))
		}
		pkg := build(images, pages...)
		want := "error: the sizes of images are not read once 1 bytes of the images of the document have been read to find them; these are given no size (1 images)"
		each(t, gofastcore.Options{}, pkg.Bytes(), func(t *testing.T, doc *gofastcore.Document) {
			sizes(t, &doc.Parts[0], "10x10")
			warned(t, &doc.Parts[0], gofastcore.WarnLimitExceeded)
			for i := 1; i < 6; i++ {
				sizes(t, &doc.Parts[i], "0x0")
				warned(t, &doc.Parts[i], gofastcore.WarnLimitExceeded, want)
			}
		})
	})
}
