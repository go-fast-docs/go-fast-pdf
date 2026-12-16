package gofastpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"runtime"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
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

// progressiveJPEG is a gray progressive JPEG of side by side pixels, all of
// the same gray. One that is not whole ends where its pixels are to begin:
// its few bytes have the decoder make all of them.
func progressiveJPEG(side int, whole bool) []byte {
	data := append([]byte("\xFF\xD8\xFF\xDB\x00\x43\x00"), bytes.Repeat([]byte{1}, 64)...)
	data = append(data, 0xFF, 0xC2, 0, 11, 8, byte(side>>8), byte(side), byte(side>>8), byte(side), 1, 1, 0x11, 0)
	// One code, of one bit: no difference from the block before.
	data = append(data, 0xFF, 0xC4, 0, 20, 0, 1)
	data = append(data, make([]byte, 16)...)
	data = append(data, "\xFF\xDA\x00\x08\x01\x01\x00\x00\x00\x00"...)
	if !whole {
		return append(data, make([]byte, 64)...)
	}
	blocks := (side + 7) / 8 * ((side + 7) / 8)
	data = append(data, make([]byte, (blocks+7)/8)...)
	return append(data, 0xFF, 0xD9)
}

// A progressive JPEG counts with what its decoder holds beside the
// pixels, and after a sound decode as any other.
func TestProgressiveJPEGMaskCounts(t *testing.T) {
	const side = 1000
	for _, whole := range []bool{false, true} {
		data := progressiveJPEG(side, whole)
		most := int64(len(data) + 5*side*side)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, n, err := jpegMask(t, data, side, side, most-1); !errors.Is(err, file.ErrTruncated) || n != int64(len(data)) {
			t.Errorf("whole %v, with a byte less than it takes: %d bytes counted, %v", whole, n, err)
		}
		runtime.ReadMemStats(&after)
		if made := after.TotalAlloc - before.TotalAlloc; made > 1<<20 {
			t.Errorf("whole %v, a mask over the limit: %d bytes made", whole, made)
		}
		want := most
		if whole {
			want -= 4 * side * side
		}
		if _, n, err := jpegMask(t, data, side, side, most); (err == nil) != whole || errors.Is(err, file.ErrTruncated) || n != want {
			t.Errorf("whole %v: %d bytes counted, want %d: %v", whole, n, want, err)
		}
	}
}

// maskedPictures is a page of pictures of side by side pixels, n of them,
// each of gray samples of its own and all with one mask, a progressive JPEG.
func maskedPictures(n, side int, whole bool) []byte {
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
	b.Add("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Reserve()
	size := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 ", side, side)
	mask := b.AddStream(size+"/Filter /DCTDecode", progressiveJPEG(side, whole))
	var names, content strings.Builder
	for i := range n {
		im := b.AddStream(fmt.Sprintf("%s/Filter /FlateDecode /SMask %d 0 R", size, mask), pdftest.Deflate(make([]byte, side*side)))
		fmt.Fprintf(&names, "/I%d %d 0 R ", i, im)
		fmt.Fprintf(&content, "q 20 0 0 20 %d 100 cm /I%d Do Q\n", 25*i, i)
	}
	b.Set(3, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /XObject << %s >> >> >>",
		b.AddStream("", []byte(content.String())), names.String()))
	return b.Bytes()
}

// A picture with a sound mask is given where what is made of both fits: the
// four bytes a pixel that the decoder of the mask let go were still counted,
// and large pictures were refused at the default limits. Pictures that share
// one mask take no more than the limit together, sound or not.
func TestPicturesWithProgressiveMask(t *testing.T) {
	const side = 1000
	// given is how many of the pictures of a file have data, under a limit on
	// the decoded bytes in bytes a pixel, and made is what was allocated.
	given := func(n int, whole bool, perPixel int64) (given int, made uint64) {
		data := maskedPictures(n, side, whole)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{
			Images: gofastcore.ImagesData, Workers: 1, Limits: gofastcore.Limits{MaxDecodedBytes: perPixel*side*side + 100_000}})
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range doc.Parts[0].Blocks {
			if b.Image != nil && len(b.Image.Data) > 0 {
				given++
			}
		}
		return given, after.TotalAlloc - before.TotalAlloc
	}
	// A byte a pixel for the samples, the mask and its scaling, and four for
	// the picture with its mask.
	if n, _ := given(1, true, 7); n != 1 {
		t.Error("a picture whose mask fits once decoded is given without its data")
	}
	if n, _ := given(1, true, 5); n != 0 {
		t.Error("a picture that does not fit is given")
	}
	for _, whole := range []bool{true, false} {
		n, made := given(20, whole, 30)
		t.Logf("whole %v: %d of 20 pictures given, %d KB made", whole, n, made>>10)
		// Seven bytes a pixel with a sound mask, and six with one that is
		// damaged, which is as none.
		if most := map[bool]int{true: 30 / 7, false: 30 / 6}[whole]; n == 0 || n > most {
			t.Errorf("whole %v: %d of 20 pictures given, under a limit for %d", whole, n, most)
		}
		// Twenty would make five times as much.
		if made > 3*30*side*side {
			t.Errorf("whole %v: %d bytes made under a limit of %d", whole, made, 30*side*side)
		}
	}
}
