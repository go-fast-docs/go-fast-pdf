// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// picturesInStreams is a document whose pages have their font in an object
// stream of their own, and pictures the data of which takes another: the
// numbers of its samples, a function, objects that cannot be read. What it
// decodes to is in the streams, and what it hands on in the pictures.
func picturesInStreams(pages int) []byte {
	r := rand.New(rand.NewPCG(7, 7))
	noise := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		return string(b)
	}
	const image = "/Type /XObject /Subtype /Image /BitsPerComponent 8 "
	var objs []rawObject
	num := 2
	add := func(body string) int {
		num++
		objs = append(objs, rawObject{num: num, body: body})
		return num
	}
	inStream := func(body string, long int) int {
		num++
		n := num
		head := fmt.Sprintf("%d 0 ", n)
		num++
		objs = append(objs, rawObject{num: n, stm: num}, rawObject{num: num, body: pdftest.Stream(
			fmt.Sprintf("/Type /ObjStm /N 1 /First %d /Filter /FlateDecode", len(head)), string(pdftest.Deflate([]byte(head+body+strings.Repeat(" ", long)))))})
		return n
	}
	kids := ""
	for p := range pages {
		side := 40
		if p%3 == 0 {
			side = 250
		}
		size := fmt.Sprintf("/Width %d /Height %d ", side, side)
		function := inStream("<< /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >>", 9_000)
		list := []int{
			add(pdftest.Stream(image+size+"/ColorSpace /DeviceGray", noise(side*side))),
			add(pdftest.Stream(image+fmt.Sprintf("/Width 8 /Height 8 /ColorSpace /DeviceGray /Decode %d 0 R", inStream("[1 0]", 30_000)), noise(64))),
			add(pdftest.Stream(image+fmt.Sprintf("/Width 8 /Height 8 /ColorSpace [/Separation /S /DeviceGray %d 0 R]", function), noise(64))),
			add(pdftest.Stream(image+fmt.Sprintf("/Width 8 /Height 8 /ColorSpace /DeviceGray /SMask %d 0 R", add(fmt.Sprintf("<< %d 0", p))), noise(64))),
			add(pdftest.Stream(image+size+"/ColorSpace /DeviceGray /Filter /DCTDecode", string(pdftest.JPEG{Width: side, Height: side, Components: 1,
				At: func(x, y int) [4]uint8 { return [4]uint8{uint8(x * y)} }}.Bytes()))),
		}
		names, content := "", fmt.Sprintf("BT /F1 12 Tf 72 700 Td (The text of page %d.) Tj ET ", p+1)
		for i, n := range list {
			names += fmt.Sprintf("/I%d %d 0 R ", i, n)
			content += fmt.Sprintf("q 50 0 0 50 %d 100 cm /I%d Do Q q 0 50 -50 0 %d 200 cm /I%d Do Q ", 60*i, i, 60*i+60, i)
		}
		kids += fmt.Sprintf("%d 0 R ", add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /Font << /F1 %d 0 R >> /XObject << %s >> >> >>",
			add(pdftest.Stream("", content)), inStream(pdftest.FontHelvetica, 20_000), names)))
	}
	objs = append(objs, rawObject{num: 1, body: "<< /Type /Catalog /Pages 2 0 R >>"},
		rawObject{num: 2, body: fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids)})
	return rawPDF(1, objs)
}

// readings returns what a document is, read whole, in parts, and embedded
// in another, of whose limit it says what is left. A document that is not
// opened gives its error.
func readings(t *testing.T, data []byte, images gofastcore.ImageMode, workers int, limit int64) (whole, parts, embedded string, doc *gofastcore.Document) {
	t.Helper()
	opts := &gofastcore.Options{Images: images, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}}
	read := func(ctx context.Context) (string, *gofastcore.Document) {
		f, err := gofastpdf.OpenBytes(data, opts)
		if err != nil {
			return err.Error(), nil
		}
		defer f.Close()
		d, err := f.Document(ctx)
		js, _ := json.Marshal(d)
		return fmt.Sprintf("%s %v", js, err), d
	}
	whole, doc = read(context.Background())
	ctx, left := gofastcore.WithDecodeBudget(context.Background(), opts.Limits, 0)
	embedded, _ = read(ctx)
	embedded += fmt.Sprint(left.Left())
	f, err := gofastpdf.OpenBytes(data, opts)
	if err != nil {
		return whole, err.Error(), embedded, nil
	}
	defer f.Close()
	for p, err := range f.Parts(context.Background()) {
		js, _ := json.Marshal(p)
		parts += fmt.Sprintf("%s %v\n", js, err)
	}
	return whole, parts, embedded, doc
}

// TestPicturesPastTheCut: an image past the first whose data is not handed
// on is read or not, by what is made by then, and nothing shows it: not the
// text of the pages after it, whose object streams are theirs, nor the
// warnings, nor what is left for other documents. The text is that of the
// document read without the data.
func TestPicturesPastTheCut(t *testing.T) {
	data := picturesInStreams(8)
	text := func(d *gofastcore.Document) (s string) {
		for _, p := range d.Parts {
			for _, b := range p.Blocks {
				s += b.Text
			}
		}
		return fmt.Sprint(len(d.Parts), s)
	}
	cuts, ends := 0, 0
	// Under the race detector, every third limit, and each read once with
	// each number of workers.
	step, again := 1, 2
	if pdftest.RaceEnabled {
		step, again = 3, 1
	}
	for i, limit := 0, int64(20_000); limit < 600_000; i, limit = i+1, limit*6/5 {
		if i%step != 0 {
			continue
		}
		_, _, _, plain := readings(t, data, gofastcore.ImagesMeta, 1, limit)
		whole, parts, embedded, doc := readings(t, data, gofastcore.ImagesData, 1, limit)
		if text(doc) != text(plain) {
			t.Errorf("limit %d: with the data of the images the text is %q, want %q", limit, text(doc), text(plain))
		}
		if strings.Contains(whole, "the data of some images is not included") {
			cuts++
		}
		if len(doc.Parts) < 8 {
			ends++
		}
		for _, workers := range []int{2, 3, 6} {
			for range again {
				w, p, e, d := readings(t, data, gofastcore.ImagesData, workers, limit)
				if text(d) != text(doc) {
					t.Errorf("limit %d: with %d workers the text is %q, want %q", limit, workers, text(d), text(doc))
				} else if w != whole {
					t.Errorf("limit %d: another document with %d workers", limit, workers)
				}
				if p != parts {
					t.Errorf("limit %d: other parts with %d workers", limit, workers)
				}
				if e != embedded {
					t.Errorf("limit %d: embedded, another document or another rest with %d workers", limit, workers)
				}
			}
		}
	}
	if cuts < 5/step || ends < 5/step {
		t.Errorf("%d limits cut the pictures, %d the pages", cuts, ends)
	}
}

// TestDamagedPicturesForAnyWorkers: the same of documents damaged at
// random, under limits at random.
func TestDamagedPicturesForAnyWorkers(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	base := [][]byte{picturesInStreams(5), picturesInStreams(2)}
	read, cuts := 0, 0
	docs := 100
	if pdftest.RaceEnabled {
		docs = 20
	}
	for i := range docs {
		data := append([]byte{}, base[i%2]...)
		for range 1 + r.IntN(6) {
			at := r.IntN(len(data))
			switch r.IntN(4) {
			case 0:
				data[at] = byte(r.Uint32())
			case 1:
				data = append(data[:at], data[min(at+r.IntN(40), len(data)):]...)
			case 2:
				copy(data[at:], fmt.Sprintf("%d 0 obj", r.IntN(40)))
			case 3:
				data = append(data[:at:at], append([]byte("\nendobj\n"), data[at:]...)...)
			}
		}
		limit := int64(20_000 + r.IntN(120_000))
		whole, parts, embedded, doc := readings(t, data, gofastcore.ImagesData, 1, limit)
		if doc != nil {
			read++
		}
		if strings.Contains(whole, "the data of some images is not included") {
			cuts++
		}
		for _, workers := range []int{2, 3, 6} {
			if w, p, e, _ := readings(t, data, gofastcore.ImagesData, workers, limit); w != whole || p != parts || e != embedded {
				t.Errorf("document %d, limit %d: another with %d workers: whole %v, in parts %v, embedded %v", i, limit, workers, w != whole, p != parts, e != embedded)
			}
		}
	}
	if read < docs*7/10 || cuts < docs*3/10 {
		t.Errorf("%d documents read, the pictures of %d cut", read, cuts)
	}
}
