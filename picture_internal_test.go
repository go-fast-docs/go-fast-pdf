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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/function"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestTurn: where a pixel comes from (from) and where it goes (steps) are
// the two sides of one thing, and the names of the positions say what
// they do: a quarter turn four times is none, and a mirror twice.
func TestTurn(t *testing.T) {
	const w, h = 5, 3
	stored := func(x, y int) int { return 10*y + x }
	shown := func(tu turn) (out []int) {
		sw, sh := tu.size(w, h)
		for y := range sh {
			for x := range sw {
				sx, sy := tu.from(x, y, w, h)
				out = append(out, stored(sx, sy))
			}
		}
		return out
	}
	for tu := range turn(8) {
		want := shown(tu)
		got := make([]int, w*h)
		first, right, down := tu.steps(w, h)
		for y := range h {
			for x := range w {
				got[first+x*right+y*down] = stored(x, y)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("position %d: steps %v, from %v", tu, got, want)
		}
	}
	names := map[string][]int{}
	for tu, name := range turnNames {
		names[name] = shown(turn(tu))
	}
	for name, first := range map[string]string{
		"": "[0 1 2 3 4", "-r90": "[20 10 0 21 11", "-r180": "[24 23 22 21 20", "-r270": "[4 14 24 3 13",
		"-m": "[4 3 2 1 0", "-m90": "[24 14 4 23 13", "-m180": "[20 21 22 23 24", "-m270": "[0 10 20 1 11",
	} {
		if got := fmt.Sprint(names[name]); len(names) != 8 || got[:len(first)] != first {
			t.Errorf("%q shows %s, want %s ...", name, got, first)
		}
	}
}

// TestSampleRows: the rows of samples of each depth, in each position,
// with and without bits left over at the end of a row, make the picture
// that its pixels are, and png.Encoder writes of them.
func TestSampleRows(t *testing.T) {
	for _, bpc := range []int{1, 2, 4, 8} {
		for i := range 38 {
			w, h := 1+i/2, 5+12*(i%2)
			s := samples{width: w, height: h, bpc: bpc, n: 1}
			s.data = make([]byte, s.stride()*h)
			for i := range s.data {
				s.data[i] = byte(i*89 + 41*w) // the bits left over too
			}
			pal := make(color.Palette, 1<<bpc)
			for i := range pal {
				pal[i] = color.NRGBA{uint8(i), uint8(3 * i), uint8(255 - i), 255}
			}
			for tu := range turn(8) {
				m := &sampleImage{s: &s, pal: pal, t: tu}
				var out bytes.Buffer
				if err := writeSamplePNG(&out, m, nil); err != nil {
					t.Fatal(err)
				}
				got, err := png.Decode(&out)
				if err != nil {
					t.Fatalf("%d bits, %d wide, position %d: %v", bpc, w, tu, err)
				}
				sw, sh := tu.size(w, h)
				if got.Bounds() != image.Rect(0, 0, sw, sh) {
					t.Fatalf("%d bits, %d wide, position %d: %v", bpc, w, tu, got.Bounds())
				}
				for y := range sh {
					for x := range sw {
						sx, sy := tu.from(x, y, w, h)
						if c := color.NRGBAModel.Convert(got.At(x, y)); c != pal[s.at(sx, sy, 0)] {
							t.Fatalf("%d bits, %d wide, position %d, at %d, %d: %v", bpc, w, tu, x, y, c)
						}
					}
				}
			}
		}
	}
}

// madeNow makes the picture that imageData or jpegPicture leaves to make.
func madeNow(pic picture, todo *making, err error) (picture, error) {
	if err == nil && todo != nil {
		pic, err = todo.run(nil)
	}
	return pic, err
}

// readJPEG is jpegPicture of the JPEG that src is.
func readJPEG(f *file.File, fr *function.Reader, src imageSrc, t turn, limit func() int64, room *int64, work *int) (picture, *making, error) {
	data, _, _, err := src.decode(f, limit())
	if err != nil {
		return picture{}, nil, err
	}
	pic, todo := jpegPicture(f, fr, src, data, t, limit, room, work)
	return pic, todo, nil
}

// upTo is the limit on one stream, as jpegPicture takes it.
func upTo(most int64) func() int64 { return func() int64 { return most } }

// jpegFile opens a file whose object 1 is a JPEG image.
func jpegFile(t testing.TB, dict string, data []byte) (*file.File, imageSrc) {
	b := pdftest.New()
	b.AddStream("/Type /XObject /Subtype /Image /BitsPerComponent 8 /Filter /DCTDecode "+dict, data)
	b.Add("<< /Type /Catalog /Pages 3 0 R >>")
	b.Add("<< /Type /Pages /Kids [] /Count 0 >>")
	b.Root = 2
	f, err := file.Open(b.Bytes(), file.Limits{MaxStreamBytes: 1 << 26})
	if err != nil {
		t.Fatal(err)
	}
	return f, imageSrc{v: f.Object(1)}
}

func flatJPEG(j pdftest.JPEG) []byte {
	j.At = func(x, y int) [4]uint8 { return [4]uint8{uint8(x), uint8(y), 90, 40} }
	return j.Bytes()
}

// TestJPEGBounds: what a JPEG would take is known from its header, and
// one that would take more than there is room for is not decoded at all:
// nothing is allocated for it but its own bytes.
func TestJPEGBounds(t *testing.T) {
	huge := flatJPEG(pdftest.JPEG{Width: 8, Height: 8, Components: 4})
	at := bytes.Index(huge, []byte{0xFF, 0xC0})
	copy(huge[at+5:], "\xFF\xFF\xFF\xFF") // 65535 by 65535, of a few bytes
	wide := bytes.Clone(huge)
	copy(wide[at+5:], "\x20\x00\x40\x00") // 8192 by 16384: 2^27 pixels
	scans := flatJPEG(pdftest.JPEG{Width: 640, Height: 480, Components: 3, Progressive: true, Scans: maxJPEGScans})
	for _, c := range []struct {
		name string
		data []byte
		room int64
	}{
		{"of more pixels than any image", huge, 1 << 50},
		{"of more memory than any picture", wide, 1 << 50},
		{"of more memory than there is room", flatJPEG(pdftest.JPEG{Width: 1024, Height: 1024, Components: 4}), 1<<20*12 - 1},
		{"of too many scans", scans, 1 << 40},
	} {
		f, src := jpegFile(t, "/ColorSpace /DeviceCMYK /Width 8 /Height 8 /Decode [1 0 1 0 1 0 1 0]", c.data)
		fr, work, room := function.NewReader(f), maxFunctionWork, c.room
		var pic picture
		var err error
		took := pdftest.AllocBytes(func() { pic, err = madeNow(readJPEG(f, fr, src, 0, upTo(1<<26), &room, &work)) })
		if err != nil || !pic.limit || pic.stored == "" || !bytes.Equal(pic.data, c.data) || room != c.room {
			t.Errorf("%s: limit %v, %q, %d bytes, %d of the room taken, %v", c.name, pic.limit, pic.stored, len(pic.data), c.room-room, err)
		}
		if most := uint64(2*len(c.data) + 1<<17); took > most {
			t.Errorf("%s: %d bytes allocated, want at most %d", c.name, took, most)
		}
	}
}

// TestJPEGCost: decoding and writing a JPEG takes no more memory than its
// header was said to cost, whatever kind it is, and a damaged one counts
// for as much as if it were whole.
func TestJPEGCost(t *testing.T) {
	const w, h = 1000, 700
	for _, c := range []struct {
		name string
		dict string
		j    pdftest.JPEG
	}{
		{"CMYK", "/ColorSpace /DeviceCMYK", pdftest.JPEG{Components: 4}},
		{"YCCK", "/ColorSpace /DeviceCMYK", pdftest.JPEG{Components: 4, Adobe: pdftest.Adobe(2)}},
		{"progressive CMYK", "/ColorSpace /DeviceCMYK", pdftest.JPEG{Components: 4, Progressive: true, Scans: 3}},
		{"RGB turned round", "/ColorSpace /DeviceRGB /Decode [1 0 1 0 1 0]", pdftest.JPEG{Components: 3}},
		{"progressive RGB turned round", "/ColorSpace /DeviceRGB /Decode [1 0 1 0 1 0]", pdftest.JPEG{Components: 3, Progressive: true, Scans: 20}},
		{"gray turned round", "/ColorSpace /DeviceGray /Decode [1 0]", pdftest.JPEG{Components: 1}},
		{"colours left out", "/ColorSpace /DeviceGray /Mask [0 10]", pdftest.JPEG{Components: 1}},
	} {
		c.j.Width, c.j.Height = w, h
		data := flatJPEG(c.j)
		head, ok := readJPEGHeader(data)
		if !ok || head.width != w || head.height != h || head.n != c.j.Components || head.progressive != c.j.Progressive {
			t.Fatalf("%s: %+v, %v", c.name, head, ok)
		}
		made := int64(4 * w * h)
		if c.j.Components == 1 {
			made = w * h
		}
		if strings.Contains(c.dict, "/Mask") {
			made = 5*w*h + 16*h
		}
		need, counts := head.cost(made)

		f, src := jpegFile(t, c.dict+" /Width 1000 /Height 700", data)
		fr, work, room := function.NewReader(f), maxFunctionWork, int64(1<<30)
		var pic picture
		took := pdftest.AllocBytes(func() { pic, _ = madeNow(readJPEG(f, fr, src, 0, upTo(1<<26), &room, &work)) })
		if pic.stored != "" || pic.width != w {
			t.Errorf("%s: not made: %q", c.name, pic.stored)
		}
		// The buffers of the coders and the bytes of the picture come to it.
		if most := uint64(need) + uint64(4*cap(pic.data)) + 2<<20; took > most {
			t.Errorf("%s: %d bytes allocated, want at most %d", c.name, took, most)
		}
		spent := 1<<30 - room
		if spent != counts {
			t.Errorf("%s: counts for %d, want %d", c.name, spent, counts)
		}

		head, _ = readJPEGHeader(data[:len(data)/2]) // it has fewer scans
		_, counts = head.cost(made)
		f, src = jpegFile(t, c.dict+" /Width 1000 /Height 700", data[:len(data)/2])
		fr, room = function.NewReader(f), 1<<30
		if pic, err := madeNow(readJPEG(f, fr, src, 0, upTo(1<<26), &room, &work)); err != nil || pic.stored == "" || pic.limit || 1<<30-room != counts {
			t.Errorf("%s, damaged: %q, counts for %d, want %d as if it were not; %v", c.name, pic.stored, 1<<30-room, counts, err)
		}
	}
}

// TestPictureStopped: a JPEG is not decoded on, nor a picture written,
// when the reading ends.
func TestPictureStopped(t *testing.T) {
	data := flatJPEG(pdftest.JPEG{Width: 640, Height: 480, Components: 3})
	f, src := jpegFile(t, "/ColorSpace /DeviceRGB /Decode [1 0 1 0 1 0] /Width 640 /Height 480", data)
	fr, work, room := function.NewReader(f), maxFunctionWork, int64(1<<30)
	var stop atomic.Bool
	stop.Store(true)
	_, todo, err := readJPEG(f, fr, src, 0, upTo(1<<26), &room, &work)
	if err != nil || todo == nil {
		t.Fatal(err)
	}
	if pic, err := todo.run(&stop); !errors.Is(err, errStopped) || pic.data != nil {
		t.Errorf("%d bytes, %v", len(pic.data), err)
	}
	if err := jpeg.Encode(&stopWriter{&bytes.Buffer{}, &stop}, image.NewGray(image.Rect(0, 0, 64, 64)), nil); !errors.Is(err, errStopped) {
		t.Errorf("writing: %v", err)
	}
	bits := samples{data: make([]byte, 8*64), width: 64, height: 64, bpc: 8, n: 1}
	if err := writeSamplePNG(&bytes.Buffer{}, &sampleImage{s: &bits, pal: color.Palette{color.NRGBA{A: 255}}}, &stop); !errors.Is(err, errStopped) {
		t.Errorf("writing samples: %v", err)
	}
	if todo, err = turnFile(picture{data: data, mime: mimeJPEG}, turnUp, &room); err != nil {
		t.Fatal(err)
	}
	if pic, err := todo.run(&stop); !errors.Is(err, errStopped) {
		t.Errorf("a file: %d bytes, %v", len(pic.data), err)
	}
}

// TestPicturesCancelled: a context that ends while the pictures of a page
// are made ends the reading at once, and no page with half its pictures
// is handed on.
func TestPicturesCancelled(t *testing.T) {
	b := pdftest.New()
	img := b.AddStream("/Type /XObject /Subtype /Image /Width 1600 /Height 1600 /ColorSpace /DeviceCMYK /BitsPerComponent 8 /Filter /DCTDecode",
		flatJPEG(pdftest.JPEG{Width: 1600, Height: 1600, Components: 4}))
	// Each of the 200 is an object of its own with the same data.
	var names, content bytes.Buffer
	for i := range 200 {
		n := img
		if i > 0 {
			n = b.AddStream("/Type /XObject /Subtype /Image /Width 1600 /Height 1600 /ColorSpace /DeviceCMYK /BitsPerComponent 8 /Filter /DCTDecode",
				flatJPEG(pdftest.JPEG{Width: 1600, Height: 1600, Components: 4, NoEnd: true})[:20000])
		}
		fmt.Fprintf(&names, "/I%d %d 0 R ", i, n)
		fmt.Fprintf(&content, "q 100 0 0 100 100 100 cm /I%d Do Q\n", i)
	}
	data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: content.String(), Resources: "/XObject << " + names.String() + ">>"}).Bytes()
	for _, after := range []time.Duration{30 * time.Millisecond, 60 * time.Millisecond} {
		ctx, cancel := context.WithTimeout(context.Background(), after)
		began := time.Now()
		doc, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: gofastcore.ImagesData})
		cancel()
		if took := time.Since(began); !errors.Is(err, context.DeadlineExceeded) || doc != nil || took > after+2*time.Second {
			t.Errorf("after %v: %v, a document: %v, in %v", after, err, doc != nil, took)
		}
		f, err := OpenBytes(data, &gofastcore.Options{Images: gofastcore.ImagesData})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel = context.WithTimeout(context.Background(), after)
		for part, err := range f.Parts(ctx) {
			if err == nil {
				t.Errorf("a page of %d blocks", len(part.Blocks))
			} else if !errors.Is(err, context.DeadlineExceeded) {
				t.Error(err)
			}
		}
		cancel()
	}
}

// FuzzJPEGPicture: whatever the JPEG and its dictionary say, what is
// given is the file's own bytes, with a word why where they are not the
// picture, or a picture of the size said; and no more is taken than there
// was room for.
func FuzzJPEGPicture(f *testing.F) {
	for i, j := range []pdftest.JPEG{
		{Components: 1}, {Components: 3, JFIF: true}, {Components: 3, IDs: "RGB"}, {Components: 4}, {Components: 4, Adobe: pdftest.Adobe(2)},
		{Components: 3, Progressive: true, Scans: 2}, {Components: 2}, {Components: 3, NoEnd: true, Adobe: pdftest.Adobe(0)},
	} {
		j.Width, j.Height = 20, 12
		data := flatJPEG(j)
		f.Add(data, "/ColorSpace /DeviceRGB", uint8(i))
		f.Add(data, "/ColorSpace /DeviceCMYK /Decode [1 0 1 0 1 0 1 0]", uint8(i))
		f.Add(data, "/ColorSpace [/Separation /S /DeviceRGB << /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [1 0 0] /N 1 >>] /Mask [3 90 0 255 0 255]", uint8(i))
		f.Add(data[:len(data)-9], "/DecodeParms << /ColorTransform 0 >> /SMask 1 0 R", uint8(i))
	}
	f.Fuzz(func(t *testing.T, data []byte, dict string, position uint8) {
		if bytes.Contains([]byte(dict), []byte("stream")) || bytes.Contains([]byte(dict), []byte("endobj")) {
			t.Skip()
		}
		b := pdftest.New()
		b.AddStream("/Type /XObject /Subtype /Image /Width 20 /Height 12 /BitsPerComponent 8 /Filter /DCTDecode "+dict, data)
		b.Add("<< /Type /Catalog /Pages 3 0 R >>")
		b.Add("<< /Type /Pages /Kids [] /Count 0 >>")
		b.Root = 2
		fl, err := file.Open(b.Bytes(), file.Limits{MaxStreamBytes: 1 << 22})
		if err != nil {
			return
		}
		src := imageSrc{v: fl.Object(1)}
		fr := function.NewReader(fl)
		kind := kindOfImage(fl, fr, src, 20, 12)
		if !kind.jpeg {
			return
		}
		const most = 1 << 22
		tu, room, work := turn(position%8), pictureRoom{work: most, files: most}, maxFunctionWork
		pic, err := madeNow(imageData(fl, fr, src, kind, tu, most, &room, &work))
		// A stream of 8 filters takes as much 8 times, once.
		if room.work < -8*most || room.work > most || room.files < -8*most {
			t.Fatalf("%+v left of %d each", room, most)
		}
		if err != nil {
			return
		}
		if file, _, _, _ := src.decode(fl, most); bytes.Equal(pic.data, file) {
			if (tu != 0 || kind.mime == mimePNG) && pic.stored == "" {
				t.Fatal("the file's bytes, and no word that the page shows them otherwise")
			}
			return
		}
		got, format, err := image.Decode(bytes.NewReader(pic.data))
		if err != nil || "image/"+format != pic.mime {
			t.Fatalf("%s, said to be %s: %v", format, pic.mime, err)
		}
		if b := got.Bounds(); b.Dx() != pic.width || b.Dy() != pic.height {
			t.Fatalf("%v, said to be %d by %d", b, pic.width, pic.height)
		}
	})
}
