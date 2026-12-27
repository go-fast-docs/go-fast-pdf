// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// imageFile is a file whose objects from 1 on are these, and the image that
// the first of them is.
func imageFile(t testing.TB, objects ...string) (*file.File, imageSrc) {
	t.Helper()
	b := pdftest.New()
	for _, o := range objects {
		b.Add(o)
	}
	fl, err := file.Open(pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{}).Bytes(), file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return fl, imageSrc{v: fl.Object(1)}
}

const imageDictionary = "/Type /XObject /Subtype /Image "

// TestWorkBeforeTheEnd: what the filters of an image make on the way is
// counted, though its data is nothing at the end: of its samples, of its
// mask, and of a file that it is.
func TestWorkBeforeTheEnd(t *testing.T) {
	const n = 1 << 20
	chain := "/Filter [/FlateDecode /FlateDecode /ASCIIHexDecode] "
	nothing := string(pdftest.Deflate(pdftest.Deflate(bytes.Repeat([]byte{' '}, n))))
	gray := "/Width 8 /Height 8 /ColorSpace /DeviceGray /BitsPerComponent 8 "
	for name, objects := range map[string][]string{
		"samples":       {pdftest.Stream(imageDictionary+gray+chain, nothing)},
		"a soft mask":   {pdftest.Stream(imageDictionary+gray+"/SMask 2 0 R", strings.Repeat("a", 64)), pdftest.Stream(imageDictionary+gray+chain, nothing)},
		"a JPEG":        {pdftest.Stream(imageDictionary+gray+strings.Replace(chain, "]", " /DCTDecode]", 1), nothing)},
		"a JPEG 2000":   {pdftest.Stream(imageDictionary+gray+strings.Replace(chain, "]", " /JPXDecode]", 1), nothing)},
		"a CCITT scan":  {pdftest.Stream(imageDictionary+strings.Replace(gray, "8 /Filter", "1 /Filter", 1)+strings.Replace(chain, "]", " /CCITTFaxDecode]", 1), nothing)},
		"JBIG2 data":    {pdftest.Stream(imageDictionary+gray+strings.Replace(chain, "]", " /JBIG2Decode]", 1), nothing)},
		"JBIG2 globals": {pdftest.Stream(imageDictionary+gray+"/Filter /JBIG2Decode /DecodeParms << /JBIG2Globals 2 0 R >>", ""), pdftest.Stream(chain, nothing)},
	} {
		fl, src := imageFile(t, objects...)
		if _, took, err := testData(fl, src, testKind(fl, src), 1<<26); took < 2*n || took > 3*n {
			t.Errorf("%s: %d bytes are counted, want what two filters put out, %d (%v)", name, took, 2*n, err)
		}
	}
	// And of the content of a page, which ends at its limit: every stream of
	// this one is nothing.
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
	b.Add("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Reserve()
	content := b.AddStream(chain, []byte(nothing))
	b.Set(3, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents [%s] >>", strings.Repeat(fmt.Sprintf("%d 0 R ", content), 20)))
	data := b.Bytes()
	for _, limit := range []int64{8 * n, 64 * n} {
		doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
		if err != nil {
			t.Fatal(err)
		}
		if cut := doc.Parts[0].Has(gofastcore.WarnLimitExceeded); cut != (limit < 40*n) {
			t.Errorf("a page whose content takes %d bytes to decode, with a limit of %d: cut %v", 40*n, limit, cut)
		}
	}
}

// TestTableOfFunction: a table of colours that a function makes takes the
// work of the function for each of its colours, each time it is made, and
// the image has no data where that is too much.
func TestTableOfFunction(t *testing.T) {
	space := "/ColorSpace [/Indexed [/Separation /X /DeviceGray 2 0 R] 99 <00>] "
	fl, src := imageFile(t, pdftest.Stream(imageDictionary+"/Width 1 /Height 1 /BitsPerComponent 8 "+space, "\x00"),
		pdftest.Stream("/FunctionType 4 /Domain [0 1] /Range [0 1]", "{ "+strings.Repeat("sin ", 500)+"}"))
	fr := function.NewReader(fl)
	fn, _, err := fr.Read(fl.Resolve(src.v.Get("ColorSpace")).List[1].List[3], 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	takes := 100 * fn.Cost()
	for range 3 {
		work, rooms := takes, roomFor(1<<20)
		if pic, err := madeNow(imageData(fl, fr, src, testKind(fl, src), 0, 1<<20, &rooms, &work)); err != nil || work != 0 || len(pic.data) == 0 {
			t.Errorf("%v, with %d of %d operations left", err, work, takes)
		}
		work = takes - 1
		if _, err := madeNow(imageData(fl, fr, src, testKind(fl, src), 0, 1<<20, &rooms, &work)); err != errFunctionWork || work != takes-1 {
			t.Errorf("with an operation too few: %v, %d left", err, work)
		}
	}
	// The table of a JPEG too, which is then given as it is.
	j := pdftest.JPEG{Width: 8, Height: 8, Components: 1, At: func(x, y int) [4]uint8 { return [4]uint8{uint8(x)} }}.Bytes()
	fl, src = imageFile(t, pdftest.Stream(imageDictionary+"/Width 8 /Height 8 /BitsPerComponent 8 /Filter /DCTDecode "+space, string(j)),
		pdftest.Stream("/FunctionType 4 /Domain [0 1] /Range [0 1]", "{ "+strings.Repeat("sin ", 500)+"}"))
	for _, work := range []int{takes, takes - 1} {
		rooms, left := roomFor(1<<20), work
		pic, err := madeNow(imageData(fl, function.NewReader(fl), src, testKind(fl, src), 0, 1<<20, &rooms, &left))
		if err != nil || bytes.Equal(pic.data, j) != (work < takes) || pic.limit != (work < takes) {
			t.Errorf("a JPEG, with %d of %d operations: %+v, %v", work, takes, pic.stored, err)
		}
	}
}

// TestNumbersPastTheComponents: of a Decode array and of the Range of Lab,
// the numbers are read that belong to a component, and no more.
func TestNumbersPastTheComponents(t *testing.T) {
	j := string(flatJPEG(pdftest.JPEG{Width: 8, Height: 8, Components: 3}))
	for decode, n := range map[string]int{"[0 1 0 1 0 1 1 0 1 0]": 0, "[0 1 0 1 1 0]": 1, "[0 1]": 0, "[1]": 1} {
		fl, src := imageFile(t, pdftest.Stream(imageDictionary+"/Width 8 /Height 8 /BitsPerComponent 8 /ColorSpace /DeviceRGB /Filter /DCTDecode /Decode "+decode, j))
		if got := decodes(fl, src.v, 3); got != (n > 0) {
			t.Errorf("%s of three components: changes the samples %v", decode, got)
		}
	}
	for _, r := range []string{"[-10 20 -30 40]", "[-10 20 -30 40 5 6 7]", "[-10 20]"} {
		fl, src := imageFile(t, pdftest.Stream(imageDictionary+"/Width 1 /Height 1 /BitsPerComponent 8 /ColorSpace [/Lab << /Range "+r+" >>]", "abc"))
		want := [4]float64{-10, 20, -30, 40}
		if r == "[-10 20]" {
			want = [4]float64{-10, 20, -100, 100}
		}
		if cs, why := readColourSpace(fl, function.NewReader(fl), src.v.Get("ColorSpace"), 0, 0, nil); cs.ab != want || why != "" {
			t.Errorf("%s: %v, %q", r, cs.ab, why)
		}
	}
}

// TestJPEGMaskScans: each scan of a JPEG that is a mask goes over the whole
// of it, and counts; past the most scans the picture is given without it.
func TestJPEGMaskScans(t *testing.T) {
	const side = 64
	mask := func(scans int) string {
		return string(pdftest.JPEG{Width: side, Height: side, Components: 1, Progressive: true, Scans: scans, At: func(x, y int) [4]uint8 { return [4]uint8{uint8(x * y)} }}.Bytes())
	}
	size := fmt.Sprintf("/Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 ", side, side)
	took := map[int]int64{}
	for _, scans := range []int{0, 40, corepicture.MaxScans - 1, corepicture.MaxScans} {
		m := mask(scans)
		fl, src := imageFile(t, pdftest.Stream(imageDictionary+size+"/SMask 2 0 R", strings.Repeat("a", side*side)), pdftest.Stream(imageDictionary+size+"/Filter /DCTDecode", m))
		work, rooms := maxFunctionWork, roomFor(1<<26)
		pic, err := madeNow(imageData(fl, function.NewReader(fl), src, testKind(fl, src), 0, 1<<26, &rooms, &work))
		if past := scans >= corepicture.MaxScans; err != nil || pic.limit != past || strings.Contains(pic.stored, errPictureLimit.Error()) != past {
			t.Errorf("a mask of %d scans and one: limit %v, %q, %v", scans, pic.limit, pic.stored, err)
		}
		took[scans] = 1<<29 - rooms.work - int64(len(m))
	}
	if more := took[40] - took[0]; more != 10*side*side {
		t.Errorf("40 scans more count for %d, want %d", more, 10*side*side)
	}
}

// TestFileReadAgain: a file that is read again for another position takes
// nothing from what there is for the files after it, as long as there is
// work left.
func TestFileReadAgain(t *testing.T) {
	unread := noiseBytes(50_000)
	small := string(flatJPEG(pdftest.JPEG{Width: 40, Height: 30, Components: 3}))
	size := "/Width 40 /Height 30 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode"
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
	b.Add("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /XObject << /A 5 0 R /B 6 0 R /C 7 0 R >> >> >>")
	b.AddStream("", []byte("q 40 0 0 30 10 10 cm /A Do Q q -40 0 0 -30 100 100 cm /A Do Q q 0 40 -30 0 200 100 cm /A Do Q q 40 0 0 30 300 10 cm /B Do Q q 40 0 0 30 400 10 cm /C Do Q"))
	b.AddStream(imageDictionary+size, unread)
	b.AddStream(imageDictionary+size, []byte(small))
	b.AddStream(imageDictionary+size, unread)
	data := b.Bytes()
	doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: int64(len(unread) + len(small) + 1000)}})
	if err != nil {
		t.Fatal(err)
	}
	var with []string
	for _, b := range doc.Parts[0].Blocks {
		if len(b.Image.Data) > 0 {
			with = append(with, b.Image.ID)
		}
	}
	if got := strings.Join(with, " "); got != "obj-5 obj-6" {
		t.Errorf("the images %s have their data, want obj-5 and obj-6", got)
	}
	// The last is past what there is for files, and the page says it.
	said := ""
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnLimitExceeded {
			said += w.Message
		}
	}
	if !strings.Contains(said, "images that are files of their own, as JPEG is, are read up to as many bytes") || !strings.Contains(said, "(1 images)") {
		t.Errorf("%q", said)
	}
}

func noiseBytes(n int) []byte {
	out, r := make([]byte, n), rand.New(rand.NewPCG(1, 2))
	for i := range out {
		out[i] = byte(r.IntN(255)) // no marker
	}
	return out
}

// TestOneDescription: all blocks with the ID of an image as it is stored
// say the same of it: what the one says that has its data.
func TestOneDescription(t *testing.T) {
	st := &state{making: newPictureMaker(context.Background(), 1)}
	st.making.data = 1 << 20
	defer st.making.end()
	of := st.storedImage("obj-6")
	file := &givenImage{of: of, pic: picture{data: []byte("the file"), mime: mimeJPEG, width: 40, height: 48, stored: "why", file: true}}
	none := &givenImage{of: of, bound: boundPictureFiles}
	again := &givenImage{of: of, pic: file.pic}
	shown := func(id string, g *givenImage, first bool) shownImage {
		return shownImage{&gofastcore.Image{ID: id, MIME: mimePNG, Width: 64, Height: 60}, g, first}
	}
	all := []shownImage{shown("obj-6-r90", file, true), shown("obj-6", none, true), shown("obj-6-m", again, true), shown("obj-6", none, false), shown("obj-6-r90", file, false)}
	st.givePicture(file, nil)
	st.givePicture(again, nil)
	for _, s := range all {
		var part gofastcore.Part
		st.deliver(&part, []shownImage{s})
	}
	for i, s := range all {
		if im := s.img; im.ID != "obj-6" || im.MIME != mimeJPEG || im.Width != 40 || im.Height != 48 || (im.Data != nil) != (i == 0) {
			t.Errorf("block %d: %s %s %d by %d, %d bytes", i+1, im.ID, im.MIME, im.Width, im.Height, len(im.Data))
		}
	}
	if st.making.given != int64(len("the file")) {
		t.Errorf("%d bytes counted", st.making.given)
	}
}

// TestDataFitted: the data of a block keeps no more memory than its length
// and an eighth, whatever it was made or read from.
func TestDataFitted(t *testing.T) {
	data := manyPictures(6)
	for _, workers := range []int{1, 4} {
		doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range doc.Parts {
			for _, b := range p.Blocks {
				if b.Image == nil || b.Image.Data == nil {
					continue
				}
				if n++; cap(b.Image.Data) > len(b.Image.Data)*5/4+64 { // the sizes memory is given in, too
					t.Errorf("%s: %d bytes in memory for %d", b.Image.ID, cap(b.Image.Data), len(b.Image.Data))
				}
			}
		}
		if n == 0 {
			t.Error("no data")
		}
	}
	if b := make([]byte, 1000, 2000); cap(fitted(b)) > 1200 || len(fitted(b)) != 1000 {
		t.Error("twice the memory is kept")
	}
	if b := make([]byte, 1000, 1024); &fitted(b)[0] != &b[0] {
		t.Error("data that fits is copied")
	}
}

// TestEncodePNG: it writes what image/png writes, and keeps nothing of the
// picture, nor the buffers of a wide one.
func TestEncodePNG(t *testing.T) {
	for _, w := range []int{5, widePNG + 1} {
		r := image.Rect(0, 0, w, 3)
		pal := color.Palette{color.NRGBA{A: 255}, color.NRGBA{255, 1, 2, 3}}
		for _, img := range []image.Image{image.NewGray(r), image.NewGray16(r), image.NewPaletted(r, pal), image.NewRGBA(r), image.NewRGBA64(r), image.NewNRGBA(r), image.NewNRGBA64(r)} {
			var want, got bytes.Buffer
			if err := png.Encode(&want, img); err != nil {
				t.Fatal(err)
			}
			if err := encodePNG(&pngEncoder, &got, img, nil); err != nil || !bytes.Equal(got.Bytes(), want.Bytes()) {
				t.Errorf("%T of %d: %d bytes, want %d, %v", img, w, got.Len(), want.Len(), err)
			}
			if w <= widePNG && pixelsOf(img) != 0 {
				t.Errorf("%T: the encoder keeps the picture", img)
			}
		}
	}
}

func pixelsOf(img image.Image) int {
	switch m := img.(type) {
	case *image.Gray:
		return len(m.Pix)
	case *image.Gray16:
		return len(m.Pix)
	case *image.Paletted:
		return len(m.Pix)
	case *image.RGBA:
		return len(m.Pix)
	case *image.RGBA64:
		return len(m.Pix)
	case *image.NRGBA:
		return len(m.Pix)
	case *image.NRGBA64:
		return len(m.Pix)
	}
	return -1
}

// TestOneColourByBytes: oneColour is whether every pixel has the samples of
// the first, which is looked at here one sample at a time.
func TestOneColourByBytes(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	yes := 0
	for range 20_000 {
		s := samples{width: 1 + r.IntN(40), height: 1 + r.IntN(4), n: 1 + r.IntN(5), bpc: []int{1, 2, 4, 8, 16}[r.IntN(5)]}
		s.data = make([]byte, s.stride()*s.height)
		colour := make([]int, s.n)
		for c := range colour {
			colour[c] = r.IntN(1 << min(s.bpc, 8))
		}
		put := func(x, y, c, v int) {
			bit := (x*s.n + c) * s.bpc
			at := y*s.stride() + bit/8
			switch s.bpc {
			case 8:
				s.data[at] = byte(v)
			case 16:
				s.data[at], s.data[at+1] = byte(v), byte(7*c)
			default:
				shift := 8 - s.bpc - bit%8
				s.data[at] = s.data[at]&^(byte(1<<s.bpc-1)<<shift) | byte(v)<<shift
			}
		}
		for i := range s.data {
			s.data[i] = byte(r.Uint32()) // the bits after the last pixel of a row
		}
		for y := range s.height {
			for x := range s.width {
				for c, v := range colour {
					put(x, y, c, v)
				}
			}
		}
		want := true
		if r.IntN(2) == 0 {
			x, y, c := r.IntN(s.width), r.IntN(s.height), r.IntN(s.n)
			put(x, y, c, colour[c]^1)
			want = s.width*s.height == 1
		}
		if got := s.oneColour(nil); got != want {
			t.Fatalf("%d by %d, %d of %d bits: one colour %v, want %v", s.width, s.height, s.n, s.bpc, got, want)
		}
		if want {
			yes++
		}
	}
	if yes < 5000 {
		t.Errorf("only %d of one colour", yes)
	}
}

// TestRowOnItsSide: a row of many samples turned on its side is as many
// rows, and counts for them.
func TestRowOnItsSide(t *testing.T) {
	const w = 1 << 16
	fl, src := imageFile(t, pdftest.Stream(imageDictionary+fmt.Sprintf("/Width %d /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 1", w), string(noiseBytes(w/8))))
	fr := function.NewReader(fl)
	for tu, want := range map[corepicture.Turn]int64{0: corepicture.Floor + w/8 + 16, corepicture.Swap: corepicture.Floor + w/8 + 16*w} {
		rooms, work := roomFor(1<<26), 0
		pic, err := madeNow(imageData(fl, fr, src, testKind(fl, src), tu, 1<<26, &rooms, &work))
		if err != nil {
			t.Fatal(err)
		}
		if took := pictureWork<<26 - rooms.work; took != want {
			t.Errorf("position %d: counts for %d, want %d", tu, took, want)
		}
		if img, err := png.Decode(bytes.NewReader(pic.data)); err != nil || img.Bounds().Dx()*img.Bounds().Dy() != w {
			t.Errorf("position %d: %v", tu, err)
		}
	}
	// Lab, whose colours are dear, counts for more: of samples and of a JPEG.
	for _, filter := range []string{"", "/Filter /DCTDecode"} {
		lab, data := "/ColorSpace [/Lab << /WhitePoint [1 1 1] >>] ", string(noiseBytes(3*64*64))
		if filter != "" {
			data = string(flatJPEG(pdftest.JPEG{Width: 64, Height: 64, Components: 3}))
		}
		var took [2]int64
		for i, space := range []string{"/ColorSpace /DeviceRGB /Decode [1 0 1 0 1 0] ", lab} {
			fl, src := imageFile(t, pdftest.Stream(imageDictionary+"/Width 64 /Height 64 /BitsPerComponent 8 "+space+filter, data))
			rooms, work := roomFor(1<<26), 0
			if _, err := madeNow(imageData(fl, function.NewReader(fl), src, testKind(fl, src), 0, 1<<26, &rooms, &work)); err != nil {
				t.Fatal(err)
			}
			took[i] = 1<<29 - rooms.work
		}
		if took[1]-took[0] != 12*64*64 {
			t.Errorf("%q: Lab counts for %d, RGB for %d", filter, took[1], took[0])
		}
	}
}

// What a panic leaves, and errors that are no limit, say nothing of one.
func TestCutOfAColourSpace(t *testing.T) {
	fl, src := imageFile(t, pdftest.Stream(imageDictionary+"/Width 1 /Height 1 /BitsPerComponent 8 /ColorSpace [/Separation /X /DeviceGray 2 0 R]", "\x00"),
		pdftest.Stream("/FunctionType 0 /Domain [0 1] /Range [0 1] /Size [1000] /BitsPerSample 8", "short"))
	work := maxFunctionWork
	cs, why := readColourSpace(fl, function.NewReader(fl), src.v.Get("ColorSpace"), 0, 1<<20, &work)
	if cs.cut != nil || why == "" {
		t.Errorf("a function with too few samples: %v, %q", cs.cut, why)
	}
	if cs, _ = readColourSpace(fl, function.NewReader(fl), src.v.Get("ColorSpace"), 0, 10, &work); !errors.Is(cs.cut, file.ErrTruncated) {
		t.Errorf("past the limit: %v", cs.cut)
	}
	if _, err := jpeg.Decode(strings.NewReader("")); err == nil {
		t.Error("nothing is a JPEG")
	}
}

// TestHeavyObjects: an object of many values that the dictionaries of small
// images name counts each time it is read for a picture; one of few does not.
func TestHeavyObjects(t *testing.T) {
	for _, values := range []int{100, 20_000} {
		b := pdftest.New()
		b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R >>")
		b.Add("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
		b.Add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /XObject << /A 5 0 R >> >> >>")
		b.AddStream("", []byte("q 40 0 0 30 10 10 cm /A Do Q q -40 0 0 -30 100 100 cm /A Do Q"))
		b.AddStream(imageDictionary+"/Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Decode 6 0 R", []byte("abc"))
		b.Add("[" + strings.Repeat("0 1 ", values/2) + "]")
		data := b.Bytes()
		// The two positions read it for the kind of the image, and for its
		// data: with room for 12,500 values, of 64 bytes, once.
		doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 20_000 * 40 / pictureWork}})
		if err != nil {
			t.Fatal(err)
		}
		given := 0
		for _, b := range doc.Parts[0].Blocks {
			given += int(btou8(len(b.Image.Data) > 0))
		}
		if want := 2 - int(btou8(values > 1000)); given != want {
			t.Errorf("%d values: %d pictures given, want %d, %v", values, given, want, doc.Parts[0].Warnings)
		}
	}
}

// TestJBIG2Regions: JBIG2 data counts with its samples, or with an eighth of
// the pixels gone over where its regions make that more; as a mask the same;
// and it ends when the reading does.
func TestJBIG2Regions(t *testing.T) {
	const side = 800
	size := []byte{0, 0, side >> 8, side & 0xFF, 0, 0, side >> 8, side & 0xFF}
	page := append(append([]byte{0, 0, 0, 0, 0x30, 0, 1, 0, 0, 0, 19}, size...), make([]byte, 11)...)
	// A region of the whole page, whose data soon ends: the codes past the
	// end count too.
	region := append(append([]byte{0, 0, 0, 1, 0x26, 0, 1, 0, 0, 0, 33}, size...), make([]byte, 9)...)
	region = append(region, 8, 3, 0xFF, 0xFD, 0xFF, 2, 0xFE, 0xFE, 0xFE, 0, 0, 0, 0, 0xFF, 0xAC)
	region = append(region, 0)
	const bits = "/Width 800 /Height 800 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /JBIG2Decode "
	for _, n := range []int{1, 10, 40} {
		data := pdftest.Stream(imageDictionary+bits, string(page)+strings.Repeat(string(region), n))
		for name, objects := range map[string][]string{
			"a picture": {data},
			"a mask":    {pdftest.Stream(imageDictionary+"/Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 2 0 R", "a"), data},
		} {
			fl, src := imageFile(t, objects...)
			src.stop = new(atomic.Bool)
			work, rooms := maxFunctionWork, roomFor(1<<24)
			before := rooms.work
			pic, _, err := imageData(fl, function.NewReader(fl), src, testKind(fl, src), 0, 1<<24, &rooms, &work)
			if took, want := before-rooms.work, int64(n*side*side/8); err != nil || pic.stored != "" || took < want || took > 2*want+1<<17 {
				t.Errorf("%s of %d regions: counts %d, want between %d and twice that (%v, %q)", name, n, took, want, err, pic.stored)
			}
			src.stop.Store(true)
			pic, _, err = imageData(fl, function.NewReader(fl), src, testKind(fl, src), 0, 1<<24, &rooms, &work)
			if name == "a picture" && err != errStopped || name == "a mask" && !strings.Contains(pic.stored, errStopped.Error()) {
				t.Errorf("%s of %d regions, when the reading has ended: %v, %q", name, n, err, pic.stored)
			}
		}
	}
}
