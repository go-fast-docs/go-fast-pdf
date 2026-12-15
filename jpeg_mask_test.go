package gofastpdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"runtime"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// jpegMask opens a file with a gray JPEG of w by h pixels as an image
// mask, and returns what reading it gives under a limit.
func jpegMask(t *testing.T, data []byte, w, h int, limit int64) (samples, int64, error) {
	t.Helper()
	b := pdftest.New()
	b.AddStream(fmt.Sprintf("/Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode", w, h), data)
	b.Add("<< /Type /Catalog /Pages 3 0 R >>")
	b.Add("<< /Type /Pages /Kids [] /Count 0 >>")
	b.Root = 2
	f, err := file.Open(b.Bytes(), file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return readSamples(f, imageSrc{v: f.Object(1)}, 1, true, limit)
}

// The pixels of a JPEG mask count before they are made, whether its data
// can then be decoded or not: a file can have any number of pictures with
// one damaged mask, and each makes its pixels again.
func TestDamagedJPEGMaskCounts(t *testing.T) {
	const w, h = 640, 480
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	whole := buf.Bytes()
	for name, data := range map[string][]byte{"whole": whole, "cut": whole[:len(whole)-40]} {
		_, n, err := jpegMask(t, data, w, h, 1<<20)
		if (err != nil) != (name == "cut") {
			t.Errorf("%s: %v", name, err)
		}
		if want := int64(len(data) + w*h); n != want {
			t.Errorf("%s: %d bytes counted, want %d", name, n, want)
		}
		if _, n, err := jpegMask(t, data, w, h, int64(len(data)+w*h-1)); !errors.Is(err, file.ErrTruncated) || n != int64(len(data)) {
			t.Errorf("%s, with a byte less than it takes: %d bytes counted, %v", name, n, err)
		}
	}
}

// A progressive JPEG counts with what its decoder holds beside the
// pixels. This one ends where its pixels are to begin: its few bytes have
// the decoder make those of 4000 by 4000.
func TestProgressiveJPEGMaskCounts(t *testing.T) {
	const side = 4000
	data := append([]byte("\xFF\xD8\xFF\xDB\x00\x43\x00"), bytes.Repeat([]byte{1}, 64)...)
	data = append(data, 0xFF, 0xC2, 0, 11, 8, side>>8, side&0xFF, side>>8, side&0xFF, 1, 1, 0x11, 0)
	data = append(data, 0xFF, 0xC4, 0, 20, 0, 1)
	data = append(data, make([]byte, 16)...)
	data = append(data, "\xFF\xDA\x00\x08\x01\x01\x00\x00\x00\x00"...)
	data = append(data, make([]byte, 64)...)
	most := int64(len(data) + 5*side*side)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, n, err := jpegMask(t, data, side, side, most-1); !errors.Is(err, file.ErrTruncated) || n != int64(len(data)) {
		t.Errorf("with a byte less than it takes: %d bytes counted, %v", n, err)
	}
	runtime.ReadMemStats(&after)
	if made := after.TotalAlloc - before.TotalAlloc; made > 1<<20 {
		t.Errorf("a mask over the limit: %d bytes made", made)
	}
	if _, n, err := jpegMask(t, data, side, side, most); err == nil || errors.Is(err, file.ErrTruncated) || n != most {
		t.Errorf("%d bytes counted, want %d: %v", n, most, err)
	}
}
