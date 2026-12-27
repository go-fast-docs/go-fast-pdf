// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The example of ISO 32000-1, 7.4.7: an image of 52 by 66 pixels, and the
// symbol it uses in a stream of globals.
const (
	jbig2Dict    = "/Width 52 /Height 66 /Filter [/JBIG2Decode] /DecodeParms [<< /JBIG2Globals 2 0 R >>] "
	jbig2Globals = "0000000000010000000032000003fffdff02fefefe00000001000000012ae225aea9a5a538b4d9999c5c8e56ef0f8727f2b53d4e37ef795cc5506dffac"
	jbig2Data    = "00000001300001000000130000003400000042000000000000000040000000000002062000010000001e000000340000004200000000000000000200100000000231db51ce51ffac"
	// A region of text of which 2 of 30 bytes are there.
	jbig2CutRegion = "00000003062000010000001e0000"
)

func unhex(t *testing.T, s string) string {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestJBIG2Images: JBIG2 data as an image, as a stencil and as both kinds
// of mask gives the pixels of the standard's example, black where it is 1.
func TestJBIG2Images(t *testing.T) {
	const img = "/Type /XObject /Subtype /Image "
	text, err := os.ReadFile("internal/jbig2/testdata/iso-32000.txt")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Fields(string(text))
	globals, data := pdftest.Stream("", unhex(t, jbig2Globals)), unhex(t, jbig2Data)
	scaled := img + "/Width 52 /Height 66 /ColorSpace /DeviceGray /BitsPerComponent 8 "
	gray := strings.Repeat("\x80", 52*66)
	for _, c := range []struct {
		name, dict string
		image      string // the data of the image, whose mask is object 3
		mask       string
		// The gray value and the alpha of a pixel that is 1 in the data
		// and of one that is 0.
		one, zero [2]uint32
	}{
		{"image", jbig2Dict + "/ColorSpace /DeviceGray /BitsPerComponent 1", data, "", [2]uint32{0, 255}, [2]uint32{255, 255}},
		{"inverted", jbig2Dict + "/ColorSpace /DeviceGray /BitsPerComponent 1 /Decode [1 0]", data, "", [2]uint32{255, 255}, [2]uint32{0, 255}},
		{"stencil", jbig2Dict + "/ImageMask true", data, "", [2]uint32{0, 255}, [2]uint32{255, 255}},
		{"soft mask", "", gray, "/SMask 3 0 R", [2]uint32{0, 0}, [2]uint32{0x80, 255}},
		{"mask", "", gray, "/Mask 3 0 R", [2]uint32{0x80, 255}, [2]uint32{0, 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dict := img + c.dict
			if c.mask != "" {
				dict = scaled + c.mask
			}
			mask := jbig2Dict + "/ColorSpace /DeviceGray /BitsPerComponent 1"
			if c.name == "mask" {
				mask = jbig2Dict + "/ImageMask true"
			}
			im, part := imageOf(t, []string{pdftest.Stream(dict, c.image), globals, pdftest.Stream(img+mask, data)})
			if im.MIME != "image/png" || len(part.Warnings) != 1 { // part.image_only
				t.Fatalf("MIME %q, warnings %v", im.MIME, part.Warnings)
			}
			got, err := png.Decode(bytes.NewReader(im.Data))
			if err != nil {
				t.Fatal(err)
			}
			bad := 0
			for y, row := range rows {
				for x := range row {
					want := c.zero
					if row[x] == '#' {
						want = c.one
					}
					r, _, _, a := got.At(x, y).RGBA()
					if a>>8 != want[1] || a != 0 && r>>8 != want[0] {
						bad++
					}
				}
			}
			if b := got.Bounds(); b.Dx() != 52 || b.Dy() != 66 || bad > 0 {
				t.Errorf("%v, %d pixels differ", b, bad)
			}
		})
	}
}

// TestJBIG2Damaged: data that is damaged after a region gives what could
// be read of it and a warning, also where it is a mask; data of which
// nothing can be read, and a colour space it cannot have, no data.
func TestJBIG2Damaged(t *testing.T) {
	const img = "/Type /XObject /Subtype /Image "
	globals, data := pdftest.Stream("", unhex(t, jbig2Globals)), unhex(t, jbig2Data)
	gray := "/ColorSpace /DeviceGray /BitsPerComponent 1"
	read := func(dict, data, globals string) (*gofastcore.Image, string) {
		im, part := imageOf(t, []string{pdftest.Stream(img+dict, data), globals, pdftest.Stream(img+jbig2Dict+"/ImageMask true", unhex(t, jbig2Data+jbig2CutRegion))})
		for _, w := range part.Warnings {
			if w.Code == gofastcore.WarnInputStreamDamaged || w.Code == gofastcore.WarnImageUnsupportedEncoding {
				return im, w.Code + ": " + w.Message
			}
		}
		return im, ""
	}
	whole, _ := read(jbig2Dict+gray, data, globals)

	im, warning := read(jbig2Dict+gray, data+unhex(t, jbig2CutRegion), globals)
	if len(im.Data) == 0 || !bytes.Equal(im.Data, whole.Data) || !strings.HasPrefix(warning, gofastcore.WarnInputStreamDamaged) || !strings.Contains(warning, "JBIG2") {
		t.Errorf("a second region cut short: %d bytes, %q", len(im.Data), warning)
	}
	im, warning = read("/Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Mask 3 0 R", "\x80", globals)
	if len(im.Data) == 0 || !strings.HasPrefix(warning, gofastcore.WarnInputStreamDamaged) {
		t.Errorf("a mask cut short: %d bytes, %q", len(im.Data), warning)
	}
	for _, c := range []struct{ name, dict, data, globals string }{
		{"no segment", jbig2Dict + gray, "\x00\x00\x00\x00", globals},
		{"no globals", jbig2Dict + gray, data, "null"},
		{"three components", jbig2Dict + "/ColorSpace /DeviceRGB /BitsPerComponent 1", data, globals},
	} {
		im, warning := read(c.dict, c.data, c.globals)
		if im.Data != nil || !strings.HasPrefix(warning, gofastcore.WarnImageUnsupportedEncoding) || !strings.Contains(warning, "JBIG2") {
			t.Errorf("%s: %d bytes, %q", c.name, len(im.Data), warning)
		}
	}
}

// TestJBIG2GlobalsShared: the images of several pages that name one stream
// of globals have it decoded once, and it counts once against the room for
// pictures, which is 16 times the limit.
func TestJBIG2GlobalsShared(t *testing.T) {
	const pages = 8
	data := unhex(t, jbig2Data)
	// The example's symbol, and a blank region of 4 MB that is kept.
	globals := unhex(t, jbig2Globals+"0000000524000000000212"+"000020000000100000000000000000000001"+strings.Repeat("ff", 4096/8))
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
	b.Reserve()
	g := b.AddStream("", []byte(globals))
	var kids strings.Builder
	for range pages {
		im := b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width 52 /Height 66 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /JBIG2Decode /DecodeParms << /JBIG2Globals %d 0 R >>", g), []byte(data))
		content := b.AddStream("", []byte("q 52 0 0 66 0 0 cm /I Do Q"))
		fmt.Fprintf(&kids, "%d 0 R ", b.Add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /XObject << /I %d 0 R >> >> >>", content, im)))
	}
	b.Set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pages))
	pictures := func(limit int64) (n int) {
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(b.Bytes()), int64(len(b.Bytes())), &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range doc.Parts {
			for _, bl := range p.Blocks {
				if bl.Image != nil && bl.Image.Data != nil {
					n++
				}
			}
		}
		return n
	}
	if n := pictures(6 << 17); n != pages {
		t.Errorf("%d pictures of %d within the limit", n, pages)
	}
	if n := pictures(1 << 17); n != 0 {
		t.Errorf("%d pictures within less than their globals need", n)
	}
}

// jbig2Noise is JBIG2 data of one region of noise, of w by h pixels.
func jbig2Noise(w, h int, seed uint32) string {
	size := string(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(w)), uint32(h)))
	region := size + strings.Repeat("\x00", 10) + "\x03\xff\xfd\xff\x02\xfe\xfe\xfe" + strings.ReplaceAll(string(noise(w*h/8+20, seed)), "\xff", "\xfe") + "\xff\xac"
	return "\x00\x00\x00\x01\x30\x00\x01\x00\x00\x00\x13" + size + strings.Repeat("\x00", 8) + "\x40\x00\x00" +
		"\x00\x00\x00\x02\x26\x00\x01" + string(binary.BigEndian.AppendUint32(nil, uint32(len(region)))) + region
}

// TestJBIG2SameForAnyWorkers: a document with JBIG2 pictures and masks,
// some damaged, is the same for any number of workers, under limits that
// cut the pictures anywhere: also what is kept of the globals for the
// images after. And its text is that of the document read without the data.
func TestJBIG2SameForAnyWorkers(t *testing.T) {
	const image, pages = "/Type /XObject /Subtype /Image /BitsPerComponent 1 ", 9
	objs, num, kids := []rawObject{}, 5, ""
	add := func(body string) int {
		num++
		objs = append(objs, rawObject{num: num, body: body})
		return num
	}
	example, blank := unhex(t, jbig2Data), unhex(t, "0000000524000000000212"+"000002000000010000000000000000000001"+strings.Repeat("ff", 512/8))
	globals := []int{add(pdftest.Stream("", unhex(t, jbig2Globals))), add(pdftest.Stream("", unhex(t, jbig2Globals)+blank)), add(pdftest.Stream("", unhex(t, jbig2Globals)+blank[:40]))}
	for p := range pages {
		const size = "/Width 52 /Height 66 /Filter /JBIG2Decode "
		parms := fmt.Sprintf("/DecodeParms << /JBIG2Globals %d 0 R >> ", globals[p/2%3])
		side := 60 + p%4*40
		list := []int{
			add(pdftest.Stream(image+size+parms+"/ColorSpace /DeviceGray", example)),
			add(pdftest.Stream(image+fmt.Sprintf("/Width %d /Height %d /Filter /JBIG2Decode /ImageMask true", side, side), jbig2Noise(side, side, uint32(p)))),
			add(pdftest.Stream(image+size+parms+"/ColorSpace /DeviceGray", example+unhex(t, jbig2CutRegion))),
			add(pdftest.Stream(image+"/Width 8 /Height 2 /ColorSpace /DeviceGray /SMask "+fmt.Sprint(add(pdftest.Stream(image+size+parms+"/ColorSpace /DeviceGray", example)))+" 0 R", "\xF0\x0F")),
			add(pdftest.Stream(image+"/Width 8 /Height 2 /ColorSpace /DeviceGray /SMask "+fmt.Sprint(add(pdftest.Stream(image+size+"/ColorSpace /DeviceGray", "nothing")))+" 0 R", "\xF0\x0F")),
		}
		names, content := "", fmt.Sprintf("BT /F1 12 Tf 72 700 Td (The text of page %d.) Tj ET ", p+1)
		for i, n := range list {
			names += fmt.Sprintf("/I%d %d 0 R ", i, n)
			content += fmt.Sprintf("q 50 0 0 50 %d 100 cm /I%d Do Q q 0 50 -50 0 %d 200 cm /I%d Do Q ", 60*i, i, 60*i+60, i)
		}
		kids += fmt.Sprintf("%d 0 R ", add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> /XObject << %s >> >> >>", add(pdftest.Stream("", content)), names)))
	}
	objs = append(objs, rawObject{num: 1, body: "<< /Type /Catalog /Pages 2 0 R >>"}, rawObject{num: 3, body: pdftest.FontHelvetica},
		rawObject{num: 2, body: fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids)})
	data := rawPDF(1, objs)
	seen := map[int]bool{}
	// Under the race detector fewer limits.
	step, kinds := int64(8), 8 // of 7; of numbers of pictures given
	if pdftest.RaceEnabled {
		step, kinds = 14, 3
	}
	for limit := int64(3_000); limit < 400_000; limit = limit * step / 7 {
		whole, parts, embedded, doc := readings(t, data, gofastcore.ImagesData, 1, limit)
		_, _, _, plain := readings(t, data, gofastcore.ImagesMeta, 1, limit)
		if doc == nil || plain == nil {
			if doc != plain {
				t.Errorf("limit %d: read with the data %v, without %v", limit, doc != nil, plain != nil)
			}
			continue
		}
		given := 0
		for i, p := range doc.Parts {
			for k, b := range p.Blocks {
				if len(doc.Parts) != len(plain.Parts) || b.Text != plain.Parts[i].Blocks[k].Text {
					t.Fatalf("limit %d, page %d: another text", limit, i+1)
				}
				if b.Image != nil && b.Image.Data != nil {
					given++
				}
			}
		}
		seen[given] = true
		for _, workers := range []int{2, 3, 12} {
			if w, p, e, _ := readings(t, data, gofastcore.ImagesData, workers, limit); w != whole || p != parts || e != embedded {
				t.Errorf("limit %d, %d workers: whole %v, in parts %v, embedded %v", limit, workers, w != whole, p != parts, e != embedded)
			}
		}
	}
	if len(seen) < kinds || !seen[10*pages] {
		t.Errorf("the numbers of pictures given are %v", seen)
	}
}

// TestJBIG2Masks: a mask in JBIG2 that is finer than its picture gives it
// its pixels, of samples and of a JPEG; one that is damaged in part is laid
// over it and the page says so; and one that cannot be read is left out,
// which the page says too.
func TestJBIG2Masks(t *testing.T) {
	const img = "/Type /XObject /Subtype /Image "
	gray := img + "/Width 8 /Height 8 /ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 3 0 R "
	mask := img + jbig2Dict + "/ColorSpace /DeviceGray /BitsPerComponent 1"
	photo := pdftest.JPEG{Width: 8, Height: 8, Components: 1, At: func(x, y int) [4]uint8 { return [4]uint8{uint8(30 * x)} }}.Bytes()
	example := unhex(t, jbig2Data)
	for name, object := range map[string]string{
		"samples":           pdftest.Stream(gray, string(noise(64, 1))),
		"samples, one gray": pdftest.Stream(gray, strings.Repeat("\x80", 64)),
		"JPEG":              pdftest.Stream(gray+"/Filter /DCTDecode", string(photo)),
	} {
		for _, c := range []struct {
			what, mask string
			w, h       int
			code, says string
		}{
			{"whole", example, 52, 66, "", ""},
			{"damaged in part", example + unhex(t, jbig2CutRegion), 52, 66, gofastcore.WarnInputStreamDamaged, "as far as"},
			{"unreadable", "nothing", 8, 8, asStored, "without its mask"},
			{"of a template that is not read", unhex(t, "0000000130000100000013000000340000004200000000000000004000000000000226000100000012000000340000004200000000000000000010"), 8, 8, asStored, "12 movable pixels"},
		} {
			im, part := imageOf(t, []string{object, pdftest.Stream("", unhex(t, jbig2Globals)), pdftest.Stream(mask, c.mask)})
			if im.Width != c.w || im.Height != c.h || len(im.Data) == 0 {
				t.Errorf("%s, its mask %s: %d by %d, %d bytes", name, c.what, im.Width, im.Height, len(im.Data))
			}
			said := ""
			for _, w := range part.Warnings {
				if w.Code != gofastcore.WarnPartImageOnly {
					said += w.Code + ": " + w.Message
				}
			}
			if !strings.HasPrefix(said, c.code) || !strings.Contains(said, c.says) || c.code == "" && said != "" {
				t.Errorf("%s, its mask %s: %q", name, c.what, said)
			}
		}
	}
}

// TestJBIG2Bitmaps: the files of the public corpus whose names begin with
// bitmap are one picture, coded in as many ways as JBIG2 has: by each
// template, operator and corner, with and without Huffman codes. All give
// the pixels that Poppler and PDFium make of them.
func TestJBIG2Bitmaps(t *testing.T) {
	const want, files = "f195624b2fc5505fdbbd3473", 57
	cache, n := corpusCache(), 0
	var warned []string
	var manifest []publicFile
	readJSON(t, publicManifestPath("tune"), &manifest)
	for _, f := range manifest {
		if !strings.HasPrefix(path.Base(f.Name), "bitmap") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(cache, filepath.FromSlash(publicRel(f))))
		if err != nil {
			t.Skipf("no public corpus in %s; run testdata/fetch.sh", cache)
		}
		n++
		doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData})
		images := 0
		for _, part := range doc.Parts {
			for _, w := range part.Warnings {
				if w.Code == gofastcore.WarnInputStreamDamaged {
					warned = append(warned, path.Base(f.Name)+": "+w.Message)
				}
			}
			for _, b := range part.Blocks {
				if b.Image == nil || b.Image.Data == nil {
					continue
				}
				images++
				img, err := png.Decode(bytes.NewReader(b.Image.Data))
				if err != nil {
					t.Fatalf("%s: %v", f.Name, err)
				}
				size := img.Bounds()
				stride := (size.Dx() + 7) / 8
				pix := make([]byte, stride*size.Dy())
				for i := range pix {
					pix[i] = 0xFF
				}
				for y := range size.Dy() {
					for x := range size.Dx() {
						if r, _, _, _ := img.At(x, y).RGBA(); r == 0 {
							pix[y*stride+x/8] &^= 0x80 >> (x % 8)
						}
					}
				}
				if got := fmt.Sprintf("%x", sha256.Sum256(pix))[:len(want)]; got != want || size.Dx() != 399 || size.Dy() != 400 {
					t.Errorf("%s: another picture, of %v", f.Name, size)
				}
			}
		}
		if images != 1 {
			t.Errorf("%s: %d pictures", f.Name, images)
		}
	}
	if n != files {
		t.Errorf("%d files, not %d", n, files)
	}
	// The data of one ends 98,682 bits before what it codes, which the
	// standard allows and damage looks like.
	if len(warned) != 1 || !strings.HasPrefix(warned[0], "bitmap-trailing-7fff-stripped-harder-refine.pdf: ") || !strings.Contains(warned[0], "ends long before") {
		t.Errorf("warnings of damage: %q", warned)
	}
}
