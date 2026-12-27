// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// textLost reports the pages of 1 to n that are not in parts with their
// text, and those whose picture has no data and no word of the limit.
func textLost(parts []gofastcore.Part, n int) string {
	var out []string
	for i := range n {
		if i >= len(parts) {
			return fmt.Sprintf("%d pages of %d; %s", len(parts), n, strings.Join(out, "; "))
		}
		p, text, without := &parts[i], "", 0
		for _, b := range p.Blocks {
			text += b.Text
			if b.Image != nil && b.Image.Data == nil {
				without++
			}
		}
		if !strings.Contains(text, fmt.Sprintf("Page %d of a book", i+1)) {
			out = append(out, fmt.Sprintf("page %d has the text %q", i+1, text))
		}
		if without > 0 && !p.Has(gofastcore.WarnLimitExceeded) {
			out = append(out, fmt.Sprintf("page %d does not say that its picture has no data", i+1))
		}
	}
	return strings.Join(out, "; ")
}

// partsOf reads a file a part at a time.
func partsOf(t *testing.T, data []byte, opts *gofastcore.Options) []gofastcore.Part {
	t.Helper()
	f, err := gofastpdf.OpenBytes(data, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var parts []gofastcore.Part
	for p, err := range f.Parts(context.Background()) {
		if err != nil {
			t.Error(err)
			break
		}
		parts = append(parts, p)
	}
	return parts
}

// TestPicturesCostNoPage: pictures that use up the room there is for them
// take no page from the document, and no text, whatever they are encoded
// in: whole, a part at a time, and for any number of workers.
func TestPicturesCostNoPage(t *testing.T) {
	const pages = 8
	fax, err := os.ReadFile("internal/ccitt/testdata/g4.bin")
	if err != nil {
		t.Fatal(err)
	}
	big := func(dict string, size int) string {
		return pdftest.Stream("/Type /XObject /Subtype /Image /Width 400 /Height 300 /Filter /FlateDecode "+dict, string(pdftest.Deflate(make([]byte, size))))
	}
	const px = 400 * 300
	j := func(n int) string {
		return string(pdftest.JPEG{Width: 400, Height: 300, Components: n, At: func(x, y int) [4]uint8 { return [4]uint8{uint8(x * y), uint8(x), 90, 4} }}.Bytes())
	}
	dctOf := func(dict, data string) string {
		return pdftest.Stream("/Type /XObject /Subtype /Image /Width 400 /Height 300 /BitsPerComponent 8 /Filter /DCTDecode "+dict, data)
	}
	table := pdftest.Stream("/Filter /FlateDecode /FunctionType 0 /Domain [0 1] /Range [0 1] /Size [90000] /BitsPerSample 8", string(pdftest.Deflate(make([]byte, 90000))))
	mask8 := big("/ColorSpace /DeviceGray /BitsPerComponent 8", px)
	for _, c := range []struct{ name, image, other string }{
		{"RGB", big("/ColorSpace /DeviceRGB /BitsPerComponent 8", 3*px), ""},
		{"1 bit", big("/ColorSpace /DeviceGray /BitsPerComponent 1", px/8), ""},
		{"a stencil", big("/ImageMask true", px/8), ""},
		{"colours of a table", big("/ColorSpace [/Indexed /DeviceRGB 1 <FF000000FF00>] /BitsPerComponent 8", px), ""},
		{"an ink whose function has samples", big("/ColorSpace [/Separation /S /DeviceGray 2 0 R] /BitsPerComponent 8", px), table},
		{"a soft mask", big("/ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 2 0 R", px), mask8},
		{"a finer soft mask", strings.Replace(big("/ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 2 0 R", 30*20), "/Width 400 /Height 300", "/Width 30 /Height 20", 1), mask8},
		{"one colour, a finer soft mask", strings.Replace(big("/ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 2 0 R", 2*2), "/Width 400 /Height 300", "/Width 2 /Height 2", 1), mask8},
		{"CCITT fax", pdftest.Stream("/Type /XObject /Subtype /Image /Width 203 /Height 6100 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /CCITTFaxDecode /DecodeParms << /K -1 /Columns 203 >>", string(fax)), ""},
		{"a JPEG as it is", dctOf("/ColorSpace /DeviceRGB", j(3)), ""},
		{"a JPEG of inks", dctOf("/ColorSpace /DeviceCMYK", j(4)), ""},
		{"a JPEG with a mask", dctOf("/ColorSpace /DeviceRGB /SMask 2 0 R", j(3)), mask8},
		{"JPEG 2000", pdftest.Stream("/Type /XObject /Subtype /Image /Width 400 /Height 300 /Filter /JPXDecode", strings.Repeat("JPEG 2000", 5000)), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			// A picture of its own on each page.
			var d synthDoc
			d.Objects = []string{c.image, c.other}
			if c.other == "" {
				d.Objects[1] = "null"
			}
			for i := range pages {
				if i > 0 {
					d.Objects = append(d.Objects, c.image)
				}
				n := i + 2
				if i == 0 {
					n = 1
				}
				d.Pages = append(d.Pages, synthPage{Content: fmt.Sprintf("BT /F1 12 Tf 72 700 Td (Page %d of a book.) Tj ET q 100 0 0 75 72 300 cm /Im1 Do Q", i+1),
					Resources: fmt.Sprintf("/XObject << /Im1 %d 0 R >>", n)})
			}
			data := d.bytes()
			given := map[int]bool{}
			limits, with := []int64{2_250, 4_500, 9_000, 20_000, 70_000, 200_000, 600_000, 1_500_000, 0}, []int{1, 2, 7}
			if pdftest.RaceEnabled {
				limits, with = []int64{9_000, 200_000, 0}, []int{1, 7}
			}
			for _, limit := range limits {
				want := ""
				for _, workers := range with {
					opts := &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}}
					doc := mustExtract(t, data, opts)
					if lost := textLost(doc.Parts, pages); lost != "" {
						t.Errorf("limit %d, %d workers: %s", limit, workers, lost)
					}
					whole, err := json.Marshal(doc.Parts)
					if err != nil {
						t.Fatal(err)
					}
					if want == "" {
						want = string(whole)
						n := 0
						for i := range doc.Parts {
							for _, b := range doc.Parts[i].Blocks {
								if b.Image != nil && b.Image.Data != nil {
									n++
								}
							}
						}
						given[n] = true
					}
					parts, err := json.Marshal(partsOf(t, data, opts))
					if err != nil {
						t.Fatal(err)
					}
					if string(whole) != want || string(parts) != want {
						t.Errorf("limit %d: %d workers, or a part at a time, give other parts", limit, workers)
					}
				}
			}
			if !given[pages] || len(given) < 3 && !pdftest.RaceEnabled {
				t.Errorf("the data of so many pictures was given, by the limits: %v", given)
			}
		})
	}
}

// TestPicturesOfAttachmentsCostNoPage: the same of documents attached to a
// document, which share one room with it.
func TestPicturesOfAttachmentsCostNoPage(t *testing.T) {
	const pages, size = 3, 400 * 300 * 3
	book := func() []byte {
		var d synthDoc
		for i := range pages {
			d.Objects = append(d.Objects, pdftest.Stream("/Type /XObject /Subtype /Image /Width 400 /Height 300 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode", string(pdftest.Deflate(make([]byte, size)))))
			d.Pages = append(d.Pages, synthPage{Content: fmt.Sprintf("BT /F1 12 Tf 72 700 Td (Page %d of a book.) Tj ET q 100 0 0 75 72 300 cm /Im1 Do Q", i+1),
				Resources: fmt.Sprintf("/XObject << /Im1 %d 0 R >>", i+1)})
		}
		return d.bytes()
	}()
	var outer synthDoc
	names := ""
	for i := range 3 {
		outer.Objects = append(outer.Objects, pdftest.Stream("/Type /EmbeddedFile /Filter /FlateDecode", string(pdftest.Deflate(book))),
			fmt.Sprintf("<< /Type /Filespec /F (b%d.pdf) /EF << /F %d 0 R >> >>", i, 2*i+1))
		names += fmt.Sprintf("(b%d) %d 0 R ", i, 2*i+2)
	}
	outer.Catalog = "/Names << /EmbeddedFiles << /Names [" + names + "] >> >>"
	outer.Pages = []synthPage{{Content: "BT /F1 12 Tf 72 700 Td (Page 1 of a book.) Tj ET"}}
	data := outer.bytes()
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		return gofastpdf.Extract(ctx, r, size, opts)
	}
	// A picture counts for 7 bytes a pixel and 16 a row, and there is room
	// for four in 16 times the limit.
	const limit = (4*(7*400*300+16*300+1024) + 1000) / gofastcore.PictureWork
	for _, workers := range []int{1, 4} {
		doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Child: child, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
		if len(doc.Children) != 3 {
			t.Fatalf("%d attached files", len(doc.Children))
		}
		given := 0
		for i, child := range doc.Children {
			if lost := textLost(child.Parts, pages); lost != "" {
				t.Errorf("%d workers, file %d: %s", workers, i+1, lost)
			}
			for _, p := range child.Parts {
				for _, b := range p.Blocks {
					if b.Image != nil && b.Image.Data != nil {
						given++
					}
				}
			}
		}
		if given != 4 {
			t.Errorf("%d pictures have their data, want 4: the room is one for all", given)
		}
	}
	// In a document of another kind the pages of one document are safe from
	// its own pictures too, and what those take is gone of the room that the
	// two share.
	ctx, outerBudget := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: limit / 2}, 0)
	before := outerBudget.PictureLeft()
	doc, err := gofastpdf.Extract(ctx, bytes.NewReader(book), int64(len(book)), &gofastcore.Options{Images: gofastcore.ImagesData})
	if err != nil {
		t.Fatal(err)
	}
	if lost := textLost(doc.Parts, pages); lost != "" {
		t.Error(lost)
	}
	if took := before - outerBudget.PictureLeft(); took < 2*(7*400*300+16*300+1024) {
		t.Errorf("%d are gone of the room for pictures, want what two of them count for", took)
	}
	given := 0
	for _, p := range doc.Parts {
		given += len(p.Blocks[len(p.Blocks)-1].Image.Data)
	}
	if gone := limit/2 - outerBudget.PictureDataLeft(); given == 0 || gone != int64(given) {
		t.Errorf("%d bytes are gone of the room for data, want the %d given", gone, given)
	}
}

// TestXPSPicturesCostNoPage: the same of an XPS document, whose pictures
// are read from its package, and turned.
func TestXPSPicturesCostNoPage(t *testing.T) {
	const pages = 6
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * i >> 7)
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	for _, turn := range []string{"1,0,0,1,0,0", "0,1,-1,0,300,0"} {
		var bodies []string
		for i := range pages {
			bodies = append(bodies, xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 96, 16, fmt.Sprintf("Page %d of a book", i+1), "")+
				fmt.Sprintf(`<Path Data="M 0,0 L 300,0 L 300,200 L 0,200 Z" RenderTransform="%s"><Path.Fill><ImageBrush ImageSource="/Resources/p%d.png" Viewbox="0,0,300,200" Viewport="0,0,300,200" ViewboxUnits="Absolute" ViewportUnits="Absolute"/></Path.Fill></Path>`, turn, i)))
		}
		pkg := xpstest.Document(xpstest.XPS, bodies...)
		pkg.Types["png"] = "image/png"
		for i := range pages {
			pkg.Add(fmt.Sprintf("Resources/p%d.png", i), buf.Bytes())
		}
		data := pkg.Bytes()
		cut := false
		for _, limit := range []int64{int64(buf.Len()) + 50_000, 3 * int64(buf.Len()), 0} {
			for _, workers := range []int{1, 4} {
				opts := &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}}
				doc := xpsExtract(t, opts, data)
				if lost := textLost(doc.Parts, pages); lost != "" {
					t.Errorf("%s, limit %d, %d workers: %s", turn, limit, workers, lost)
				}
				cut = cut || doc.Parts[pages-1].Has(gofastcore.WarnLimitExceeded)
			}
		}
		if !cut {
			t.Errorf("%s: no limit cut a picture", turn)
		}
	}
}

// flat is one colour.
func flat(x, y int) [4]uint8 { return [4]uint8{90, 120, 130, 40} }

// noise is n bytes that no encoder makes shorter.
func noise(n int, seed uint32) []byte {
	out := make([]byte, n)
	for i := range out {
		seed = seed*1664525 + 1013904223
		out[i] = byte(seed >> 24)
	}
	return out
}

// TestDataHandedOn: the data of pictures comes to no more than the limit
// on decoded bytes. The first that does not fit, in the order of the pages,
// and all after it have none, whatever the number of workers and however
// long each takes to make, and their pages say so.
func TestDataHandedOn(t *testing.T) {
	const pages, px = 24, 120 * 90
	var d synthDoc
	for i := range pages {
		object := pdftest.Stream("/Type /XObject /Subtype /Image /Width 120 /Height 90 /ColorSpace /DeviceRGB /BitsPerComponent 8", string(noise(3*px, uint32(i))))
		switch i % 4 {
		case 1: // long to make, and short
			object = pdftest.Stream("/Type /XObject /Subtype /Image /Width 900 /Height 700 /ColorSpace /DeviceCMYK /BitsPerComponent 8 /Filter /DCTDecode",
				string(pdftest.JPEG{Width: 900, Height: 700, Components: 4, At: flat}.Bytes()))
		case 2: // not read
			object = pdftest.Stream("/Type /XObject /Subtype /Image /Width 120 /Height 90 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode", "damaged")
		case 3: // as it is in the file
			object = pdftest.Stream("/Type /XObject /Subtype /Image /Width 900 /Height 700 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /JPXDecode", string(noise(20_000, uint32(i))))
		}
		d.Objects = append(d.Objects, object)
		d.Pages = append(d.Pages, synthPage{Content: fmt.Sprintf("BT /F1 12 Tf 72 700 Td (Page %d of a book.) Tj ET q 100 0 0 75 72 300 cm /Im1 Do Q", i+1),
			Resources: fmt.Sprintf("/XObject << /Im1 %d 0 R >>", i+1)})
	}
	data := d.bytes()
	seen := map[int]bool{}
	for _, limit := range []int64{130_000, 145_000, 200_000, 300_000, 1_000_000} {
		want := ""
		with := []int{1, 2, 3, 12, 12, 12}
		if pdftest.RaceEnabled {
			with = []int{1, 3, 12}
		}
		for _, workers := range with {
			opts := &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}}
			doc := mustExtract(t, data, opts)
			if lost := textLost(doc.Parts, pages); lost != "" && !strings.HasPrefix(lost, "page 3 does not") {
				t.Errorf("limit %d: %s", limit, lost)
			}
			whole, err := json.Marshal(doc.Parts)
			if err != nil {
				t.Fatal(err)
			}
			parts, err := json.Marshal(partsOf(t, data, opts))
			if err != nil {
				t.Fatal(err)
			}
			if want == "" {
				want = string(whole)
			}
			if string(whole) != want || string(parts) != want {
				t.Errorf("limit %d: %d workers, or a part at a time, give other parts", limit, workers)
			}
			sum, end := int64(0), 0
			for i, p := range doc.Parts {
				for _, b := range p.Blocks {
					switch {
					case b.Image == nil:
					case b.Image.Data != nil:
						if sum += int64(len(b.Image.Data)); end > 0 {
							t.Errorf("limit %d: page %d has a picture after the end, page %d", limit, i+1, end)
						}
					case p.Has(gofastcore.WarnLimitExceeded) && end == 0:
						end = i + 1
					case end > 0 && (!p.Has(gofastcore.WarnLimitExceeded) || p.Has(gofastcore.WarnImageUnsupportedEncoding)):
						t.Errorf("limit %d: page %d after the end: %v", limit, i+1, p.Warnings)
					}
				}
			}
			if sum > limit || (end > 0) != (len(doc.Warnings) > 0) {
				t.Errorf("limit %d: %d bytes, ends at page %d, %v", limit, sum, end, doc.Warnings)
			}
			seen[end] = true
		}
	}
	if len(seen) < 4 || !seen[0] {
		t.Errorf("the limits cut only %v", seen)
	}
}

// TestStoredWhereNothingIsMade: where there is no room left to make a
// picture of a JPEG, the file's own bytes are given, and the ID, the size
// and the type are theirs. An image shown in two positions then has one ID,
// and its data once.
func TestStoredWhereNothingIsMade(t *testing.T) {
	const pages = 8
	size := "/Type /XObject /Subtype /Image /Width 400 /Height 300 /BitsPerComponent 8 "
	file := string(pdftest.JPEG{Width: 400, Height: 300, Components: 3, At: flat}.Bytes())
	var d synthDoc
	for i := range pages {
		dict := size + "/ColorSpace /DeviceRGB /Filter /DCTDecode "
		if i%2 == 1 {
			dict += fmt.Sprintf("/SMask %d 0 R ", pages+1)
		}
		d.Objects = append(d.Objects, pdftest.Stream(dict, file))
		d.Pages = append(d.Pages, synthPage{Content: fmt.Sprintf("BT /F1 12 Tf 72 700 Td (Page %d of a book.) Tj ET q 0 100 -75 0 200 300 cm /Im1 Do Q q -100 0 0 -75 400 300 cm /Im1 Do Q", i+1),
			Resources: fmt.Sprintf("/XObject << /Im1 %d 0 R >>", i+1)})
	}
	d.Objects = append(d.Objects, pdftest.Stream(size+"/ColorSpace /DeviceGray /Filter /FlateDecode", string(pdftest.Deflate(make([]byte, 400*300)))))
	data := d.bytes()
	// Each picture is read twice, for a position each time.
	limit := int64(2*pages*len(file)) + 6000
	if limit*8 > 4*(400*300*4) {
		t.Fatalf("the JPEG is too large for the test: %d bytes", len(file))
	}
	doc := mustExtract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
	if lost := textLost(doc.Parts, pages); lost != "" {
		t.Error(lost)
	}
	stored := 0
	for i := range doc.Parts {
		p := &doc.Parts[i]
		n, plain := 0, fmt.Sprintf("obj-%d", i+1)
		for _, b := range p.Blocks {
			im := b.Image
			if im == nil {
				continue
			}
			if im.ID != plain {
				if im.MIME == "image/jpeg" && string(im.Data) == file {
					t.Errorf("page %d: %s is the file's bytes", i+1, im.ID)
				}
				continue
			}
			if im.Width != 400 || im.Height != 300 || im.MIME != "image/jpeg" || im.Data != nil && string(im.Data) != file {
				t.Errorf("page %d: %s, %s, %d by %d, %d bytes", i+1, im.ID, im.MIME, im.Width, im.Height, len(im.Data))
			}
			if n++; im.Data != nil {
				stored++
			}
			if !p.Has(gofastcore.WarnLimitExceeded) || asStoredMessage(p) == "" {
				t.Errorf("page %d: %v", i+1, p.Warnings)
			}
		}
		if i >= 4 && n != 2 {
			t.Errorf("page %d: %d pictures as they are stored, want 2", i+1, n)
		}
	}
	if stored < 4 {
		t.Errorf("%d pictures are given as they are stored", stored)
	}
}
