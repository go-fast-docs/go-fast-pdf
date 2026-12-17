package gofastpdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestFinest: a picture has the columns and the rows of its mask where that
// has more, within the bounds on one picture.
func TestFinest(t *testing.T) {
	for _, c := range [][6]int{
		{2, 2, 1264, 273, 1264, 273},
		{100, 80, 50, 40, 100, 80},
		{100, 80, 100, 80, 100, 80},
		{100, 80, 300, 40, 300, 80},
		{2, 2, 34862, 4332, 34862, 4332},
		{2, 2, 1 << 14, 1<<14 - 1, 1 << 14, 1<<14 - 1}, // 1 GiB less 64 KiB
		{2, 2, 1 << 14, 1 << 14, 2, 2},                 // and 20 bytes more than 1 GiB
		{2, 2, 1 << 20, 1 << 20, 2, 2},
		{1 << 20, 1, 1, 1 << 20, 1 << 20, 1},
	} {
		if w, h := finest(c[0], c[1], c[2], c[3]); w != c[4] || h != c[5] {
			t.Errorf("%v: %d by %d", c, w, h)
		}
	}
	// One that the dictionaries say is past them, or cannot be, is
	// described with the size it is then given.
	for _, c := range []struct {
		image, mask string
		w, h        int
	}{
		{"", "/Width 20000 /Height 20000", 20, 12},
		{"", "/Width 20000 /Height 200", 20000, 200},
		{"", "/Width 20000 /Height 200 /Filter /JBIG2Decode", 20000, 200},
		{"", "/Width 20000 /Height 200 /Filter /JPXDecode", 20, 12},
		{"", "/Width -5 /Height 200", 20, 12},
		{"/ImageMask true", "/Width 20000 /Height 200", 20, 12},
	} {
		b := pdftest.New()
		b.AddStream("/Subtype /Image /Width 20 /Height 12 /BitsPerComponent 1 /ColorSpace /DeviceGray /SMask 2 0 R "+c.image, make([]byte, 36))
		b.AddStream("/Subtype /Image /ColorSpace /DeviceGray /BitsPerComponent 1 "+c.mask, nil)
		b.Root = b.Add("<< /Type /Catalog /Pages 4 0 R >>")
		b.Add("<< /Type /Pages /Kids [] /Count 0 >>")
		fl, err := file.Open(b.Bytes(), file.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if k := testKind(fl, imageSrc{v: fl.Object(1)}); k.width != c.w || k.height != c.h || !k.samples {
			t.Errorf("%s %s: %+v", c.image, c.mask, k)
		}
	}
}

// TestJPEGCounts holds the sum of what a JPEG counts for.
func TestJPEGCounts(t *testing.T) {
	for _, c := range []struct {
		j            pdftest.JPEG
		made, counts int64
	}{
		{pdftest.JPEG{Width: 1, Height: 1, Components: 1}, 1, 1024 + 64},
		{pdftest.JPEG{Width: 100, Height: 50, Components: 3}, 4 * 5000, 1024 + 104*56*3 + (4*5000 - 104*56*3)},
		{pdftest.JPEG{Width: 100, Height: 50, Components: 4}, 4 * 5000, 1024 + 104*56*4},
		{pdftest.JPEG{Width: 100, Height: 50, Components: 1, Progressive: true, Scans: 9}, 5000, 0},
	} {
		h, ok := readJPEGHeader(flatJPEG(c.j))
		if !ok {
			t.Fatal("no header")
		}
		if c.counts == 0 { // each scan but the first is a quarter more
			if c.counts = 1024 + 104*56 + 104*56*int64(h.scans-1)/4; h.scans < 9 {
				t.Errorf("%d scans", h.scans)
			}
		}
		if _, counts := h.cost(c.made); counts != c.counts {
			t.Errorf("%d by %d, %d: counts for %d, want %d", c.j.Width, c.j.Height, c.j.Components, counts, c.counts)
		}
	}
}

// TestMakingStopped: the rows of a picture are not gone through to the end
// once the reading has ended: of the samples, the mask, and the layers.
func TestMakingStopped(t *testing.T) {
	var stop atomic.Bool
	stop.Store(true)
	const w, h = 64, 64
	gray, rgb, cmyk := colourSpace{fam: famGray, n: 1}, colourSpace{fam: famRGB, n: 3}, colourSpace{fam: famCMYK, n: 4}
	dec := [][2]float64{{0, 1}, {0, 1}, {0, 1}, {0, 1}}
	for _, cs := range []colourSpace{gray, rgb, cmyk} {
		for _, bpc := range []int{8, 16} {
			s := samples{data: make([]byte, w*h*cs.n*bpc/8), width: w, height: h, bpc: bpc, n: cs.n}
			for _, alpha := range [][]byte{nil, make([]byte, w*h)} {
				if img, _, err := raster(dec, &s, &cs, false, alpha, 0, nil, &stop); !errors.Is(err, errStopped) {
					t.Errorf("%d components of %d bits: %v, %v", cs.n, bpc, img != nil, err)
				}
			}
		}
	}
	s := samples{data: make([]byte, w*h), width: w, height: h, bpc: 8, n: 1}
	m := mask{s: s, lut: make([]uint8, 256)}
	if _, err := m.over(&s, &stop); !errors.Is(err, errStopped) {
		t.Errorf("a mask: %v", err)
	}
	if _, err := layered(image.NewNRGBA(image.Rect(0, 0, 8, 8)), &m, w, h, 0, &stop); !errors.Is(err, errStopped) {
		t.Errorf("layers: %v", err)
	}
	if fillRGB(make([]byte, 3*w*h), image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420), w, h, true, &stop) {
		t.Error("the colours of a JPEG")
	}
	for _, img := range []image.Image{image.NewGray(image.Rect(0, 0, w, h)), image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio422)} {
		if _, err := turnUp.file(img, &stop); !errors.Is(err, errStopped) {
			t.Errorf("a file: %v", err)
		}
	}
}

// exif is a segment of EXIF data with an orientation, between two other
// entries.
func exif(order binary.AppendByteOrder, orientation uint16) []byte {
	name := "MM\x00\x2A"
	if order == binary.AppendByteOrder(binary.LittleEndian) {
		name = "II\x2A\x00"
	}
	p := append([]byte("Exif\x00\x00"+name), order.AppendUint32(nil, 10)...)
	p = order.AppendUint16(append(p, 0, 0), 3)
	for _, e := range [][2]uint16{{0x0100, 6}, {0x0112, orientation}, {0x0128, 6}} {
		p = order.AppendUint16(order.AppendUint16(p, e[0]), 3)
		p = order.AppendUint16(order.AppendUint16(order.AppendUint32(p, 1), e[1]), 0)
	}
	p = order.AppendUint32(p, 0)
	return append([]byte{0xFF, 0xE1, 0, byte(len(p) + 2)}, p...)
}

const profileSegment = "\xFF\xE2\x00\x19ICC_PROFILE\x00\x01\x01a profile"

// withSegments puts segments after the start of a JPEG.
func withSegments(j []byte, segments ...[]byte) []byte {
	return append(append([]byte{0xFF, 0xD8}, bytes.Join(segments, nil)...), j[2:]...)
}

// TestKeptJPEGIsUpright: what shows a PDF does not look at the orientation
// that the EXIF data of a JPEG states, so a program that does is told that
// it is upright, in the copy that is handed over. Nothing else of it
// changes, and a JPEG that is written again has its colour profile and no
// EXIF.
func TestKeptJPEGIsUpright(t *testing.T) {
	plain := flatJPEG(pdftest.JPEG{Width: 40, Height: 24, Components: 3, JFIF: true})
	for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
		data := withSegments(plain, exif(order, 6), []byte(profileSegment))
		want := withSegments(plain, exif(order, 1), []byte(profileSegment))
		for _, c := range []struct {
			dict string
			t    turn
			kept bool
		}{{"", 0, true}, {"", turnUp, false}, {"/Decode [1 0 1 0 1 0]", 0, false}} {
			f, src := jpegFile(t, "/ColorSpace /DeviceRGB /Width 40 /Height 24 "+c.dict, data)
			work, room := maxFunctionWork, int64(1<<30)
			pic, err := madeNow(readJPEG(f, function.NewReader(f), src, c.t, upTo(1<<26), &room, &work))
			if err != nil || pic.stored != "" {
				t.Fatal(err, pic.stored)
			}
			if c.kept != bytes.Equal(pic.data, want) {
				t.Errorf("%v %q %d: %d bytes", order, c.dict, c.t, len(pic.data))
			}
			if !c.kept && (bytes.Contains(pic.data, []byte("Exif")) || bytes.Contains(pic.data, []byte(profileSegment)) != (c.dict == "")) {
				t.Errorf("%v %q %d: written again with EXIF data, or the profile of other colours", order, c.dict, c.t)
			}
			// The file's own bytes are as they were.
			if raw, _, _, _ := src.decode(f, 1<<26); !bytes.Equal(raw, data) {
				t.Error("the file itself was changed")
			}
		}
	}
	// Whatever the segment holds, nothing but the orientation is written.
	whole := withSegments(plain, exif(binary.BigEndian, 6))
	for i := 2; i < 60; i++ {
		for _, v := range []byte{0, 1, 0x7F, 0xFF} {
			data := bytes.Clone(whole)
			data[i] = v
			was := bytes.Clone(data)
			uprightEXIF(data)
			changed := 0
			for k := range data {
				if data[k] != was[k] {
					changed++
				}
			}
			if changed > 2 {
				t.Errorf("byte %d, %#x: %d bytes changed", i, v, changed)
			}
		}
	}
}

// TestTurnedFile: a JPEG file that is turned keeps its profile, and one of
// four inks has the colours that such a JPEG has in a PDF.
func TestTurnedFile(t *testing.T) {
	turned := func(data []byte, by turn) picture {
		room := int64(1 << 30)
		todo, err := turnFile(picture{data: data, mime: mimeJPEG}, by, &room)
		if err != nil {
			t.Fatal(err)
		}
		pic, err := todo.run(nil)
		if err != nil || pic.stored != "" {
			t.Fatal(err, pic.stored)
		}
		return pic
	}
	for _, n := range []int{1, 3} {
		for _, progressive := range []bool{false, true} {
			j := pdftest.JPEG{Width: 40, Height: 24, Components: n, Progressive: progressive}
			if progressive {
				j.Scans = 2
			}
			data := withSegments(flatJPEG(j), exif(binary.BigEndian, 6), []byte(profileSegment))
			pic := turned(data, turnSwap)
			if !bytes.Contains(pic.data, []byte(profileSegment)) || bytes.Contains(pic.data, []byte("Exif")) || pic.width != 24 || pic.height != 40 {
				t.Errorf("%d components: %d by %d, %d bytes", n, pic.width, pic.height, len(pic.data))
			}
		}
	}
	// A flat colour of four inks, as a PDF and as a file.
	cmyk := pdftest.JPEG{Width: 40, Height: 24, Components: 4, Adobe: pdftest.Adobe(0), At: func(x, y int) [4]uint8 { return [4]uint8{0, 180, 180, 255} }}.Bytes()
	f, src := jpegFile(t, "/ColorSpace /DeviceCMYK /Decode [1 0 1 0 1 0 1 0] /Width 40 /Height 24", withSegments(cmyk, []byte(profileSegment)))
	work, room := maxFunctionWork, int64(1<<30)
	pdf, err := madeNow(readJPEG(f, function.NewReader(f), src, turnUp, upTo(1<<26), &room, &work))
	if err != nil {
		t.Fatal(err)
	}
	xps := turned(withSegments(cmyk, []byte(profileSegment)), turnUp)
	a, err := jpeg.Decode(bytes.NewReader(pdf.data))
	if err != nil {
		t.Fatal(err)
	}
	b, err := jpeg.Decode(bytes.NewReader(xps.data))
	if err != nil {
		t.Fatal(err)
	}
	if a.At(20, 12) != b.At(20, 12) || strings.Contains(string(xps.data)+string(pdf.data), "a profile") {
		t.Errorf("in a PDF %v, as a file %v", a.At(20, 12), b.At(20, 12))
	}
}
