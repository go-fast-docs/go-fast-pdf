// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/adler32"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// TestAmplification: a small file that stands for far more than it is
// (a stream that decompresses to gigabytes and is drawn on every page, a
// page tree that lists one node twice at every level, an object stream
// that says it holds millions of objects, an XPS part that is a zip
// bomb, files attached inside files) costs memory and time in
// proportion to the limit it is read under, not to what it stands for:
// go-fast-core's rule (limittest). Each case reads its input under a
// limit of 4 MiB and of 16 MiB.
func TestAmplification(t *testing.T) {
	cases := []limittest.Case{
		sharedForm(),
		textForm(),
		repeatedContents(),
		sharedFontProgram(),
		pageTreeDAG(),
		kidsInObjectStream(),
		objectStreamCount(),
		xpsPageBomb(),
		xpsFontFragments(),
		nestedAttachments(),
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if pdftest.RaceEnabled {
				// Read once, for the race detector alone: the memory is
				// measured without it.
				if err := c.Run(limittest.Low); err != nil {
					t.Error(err)
				}
				return
			}
			limittest.Check(t, c)
		})
	}
}

// amplifyWorkers is the number of workers the cases read with: 0, the
// default, but for TestLimitCutsAreDeterministic, which also has the JSON
// of each document read put in amplifyRecord.
var (
	amplifyWorkers int
	amplifyRecord  *[]byte
)

// amplifyExtract reads a file with the options given and checks the
// document it makes.
func amplifyExtract(data []byte, opts *gofastcore.Options) (*gofastcore.Document, error) {
	opts.Workers = amplifyWorkers
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("the document is not valid: %v", err)
	}
	if amplifyRecord != nil {
		*amplifyRecord, err = json.Marshal(doc)
	}
	return doc, err
}

// decodeLimit reads a file under a limit on decoded bytes and wants the
// document, or a document embedded in it, to say that a limit was
// reached.
func decodeLimit(data []byte, limit int64) (*gofastcore.Document, error) {
	doc, err := amplifyExtract(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
	if err != nil {
		return nil, err
	}
	if !limitWarned(doc) {
		return doc, fmt.Errorf("no %s warning in %d parts", gofastcore.WarnLimitExceeded, len(doc.Parts))
	}
	return doc, nil
}

// zlibOf returns what r.Zlib() does, without summing what r stands for a
// byte at a time: of gigabytes, that takes most of the time of these tests
// under the race detector. The checksum of a text and of the one after it
// give the checksum of both, and so that of any number of copies.
func zlibOf(r limittest.Repeat) []byte {
	const mod = 65521
	type sum struct{ a, b, n uint64 } // Adler-32, and the bytes it is of
	of := func(text []byte) sum {
		c := adler32.Checksum(text)
		return sum{uint64(c & 0xFFFF), uint64(c >> 16), uint64(len(text))}
	}
	join := func(x, y sum) sum {
		return sum{(x.a + y.a + mod - 1) % mod, (x.b + y.b + y.n%mod*(x.a+mod-1)) % mod, x.n + y.n}
	}
	all := of(r.Head)
	for body, count := of(r.Body), r.Count; count > 0; count /= 2 {
		if count%2 == 1 {
			all = join(all, body)
		}
		body = join(body, body)
	}
	all = join(all, of(r.Tail))
	out := append([]byte{0x78, 0xDA}, r.Deflate()...)
	return binary.BigEndian.AppendUint32(out, uint32(all.b<<16|all.a))
}

// TestZlibOf: zlibOf gives the bytes that limittest does.
func TestZlibOf(t *testing.T) {
	for _, r := range []limittest.Repeat{
		{}, {Head: []byte("head")}, {Body: []byte{0}, Count: 1}, {Body: []byte("\xff\xfe"), Count: 70_001, Tail: []byte("\xff")},
		{Head: []byte("a head, "), Body: []byte("3 0 R "), Count: 1_000_003, Tail: []byte("and a tail")},
	} {
		if !bytes.Equal(zlibOf(r), r.Zlib()) {
			t.Errorf("%q, %d times %q, %q: other bytes", r.Head, r.Count, r.Body, r.Tail)
		}
	}
}

// limitWarned says whether the document, a part of it or a document
// embedded in it has a limit.exceeded warning.
func limitWarned(doc *gofastcore.Document) bool {
	found := false
	doc.Walk(func(d *gofastcore.Document, _ int) bool {
		for _, w := range d.AllWarnings() {
			if w.Code == gofastcore.WarnLimitExceeded {
				found = true
			}
		}
		return !found
	})
	return found
}

// sharedForm: one form XObject, compressed, that decodes to 64 MiB of
// content, drawn on each of 2,000 pages. The file is about 2 MB; what
// its pages draw is 2,000 times the form. Each page decodes the form
// again, and the limit on decoded bytes counts each time: the document
// ends after a page or two.
func sharedForm() limittest.Case {
	const pages = 2000
	form := limittest.Repeat{Head: []byte("BT /F1 12 Tf 72 400 Td (A form drawn on every page) Tj ET\n"), Body: []byte("\n"), Count: 64 << 20}
	b := pdftest.New()
	fm := b.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Filter /FlateDecode", string(zlibOf(form))))
	specs := make([]pdftest.PageSpec, pages)
	for i := range specs {
		specs[i] = pdftest.PageSpec{
			Content: fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Page %d) Tj ET q /Fm1 Do Q", i+1),
			// The catalog, the page tree and the font come after the form.
			Resources: fmt.Sprintf("/Font << /F1 %d 0 R >> /XObject << /Fm1 %d 0 R >>", fm+3, fm),
		}
	}
	data := pdftest.Doc(pdftest.DocOptions{Base: b}, specs...).Bytes()
	return limittest.Case{
		Name:   "a form drawn on every page",
		Stands: pages * form.Len(),
		Run: func(limit int64) error {
			_, err := decodeLimit(data, limit)
			return err
		},
	}
}

// textForm: a page whose content, compressed, draws one form 200
// million times, each time 14 points lower; the form is fifty lines of
// text. The form is a few kilobytes; the page stands for gigabytes of
// text. The limit is the one on text; as in every case about the limit
// on text, the limit on decoded bytes is set to it too (the owner's
// policy A): that limit is the documented bound on what is decoded and
// held.
func textForm() limittest.Case {
	const lines = 50
	var form strings.Builder
	form.WriteString("BT /F1 10 Tf 72 700 Td 12 TL\n")
	for range lines {
		form.WriteString("(The same line of text, drawn again and again.) Tj T*\n")
	}
	form.WriteString("ET")
	content := limittest.Repeat{Body: []byte("1 0 0 1 0 -14 cm /Fm1 Do\n"), Count: 200 << 20}
	b := pdftest.New()
	fm := b.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792]", form.String()))
	page := b.Reserve()
	catalog, tree, font := b.Reserve(), b.Reserve(), b.Reserve()
	b.Root = catalog
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", tree))
	b.Set(font, pdftest.FontHelvetica)
	stm := b.Add(pdftest.Stream("/Filter /FlateDecode", string(zlibOf(content))))
	b.Set(page, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> /XObject << /Fm1 %d 0 R >> >> /Contents %d 0 R >>",
		tree, font, fm, stm))
	b.Set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R] /Count 1 >>", page))
	data := b.Bytes()
	return limittest.Case{
		Name:   "a form of text drawn over and over on a page",
		Stands: content.Count * int64(form.Len()),
		Run: func(limit int64) error {
			doc, err := amplifyExtract(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}})
			if err != nil {
				return err
			}
			if !limitWarned(doc) {
				return fmt.Errorf("no %s warning in %d parts", gofastcore.WarnLimitExceeded, len(doc.Parts))
			}
			return nil
		},
	}
}

// TestTextLimitOfPagesReadSideBySide: 200 pages, each of which draws a
// form of fifty lines of text 8,000 times, read under a limit on text
// alone (the limit on decoded bytes left at its default) with as many
// workers as the machine has. Each page is cut at the limit before it is
// laid out, and the first such page ends the document; the pages read
// side by side together hold no more text than the limit, besides the
// first of them (extract.Pool), so what is held does not grow with the
// number of workers. It held 1,155 MiB under a limit of 4 MiB with 24
// workers when each page was held to the limit by itself. The cases of
// TestAmplification set both limits (policy A), and the limit on
// decoded bytes then keeps the pages from being read side by side.
func TestTextLimitOfPagesReadSideBySide(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("a bound on memory; TestLimitCutsAreDeterministic reads the same pages with several workers")
	}
	data, stands := textPagesData()
	limittest.Check(t, limittest.Case{
		Name:   "many pages of text read side by side",
		Stands: stands,
		Run: func(limit int64) error {
			doc, err := amplifyExtract(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: limit}})
			if err != nil {
				return err
			}
			if !limitWarned(doc) {
				return fmt.Errorf("no %s warning in %d parts", gofastcore.WarnLimitExceeded, len(doc.Parts))
			}
			return nil
		},
	})
}

// textPagesData makes the file of textPages, and says what it stands for.
func textPagesData() ([]byte, int64) {
	const pages, draws, lines = 200, 8000, 50
	var form strings.Builder
	form.WriteString("BT /F1 10 Tf 72 700 Td 12 TL\n")
	for range lines {
		form.WriteString("(The same line of text, drawn again and again.) Tj T*\n")
	}
	form.WriteString("ET")
	content := limittest.Repeat{Body: []byte("1 0 0 1 0 -1 cm /Fm1 Do\n"), Count: draws}
	b := pdftest.New()
	fm := b.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792]", form.String()))
	stm := b.Add(pdftest.Stream("/Filter /FlateDecode", string(zlibOf(content))))
	font := b.Add(pdftest.FontHelvetica)
	catalog, tree := b.Reserve(), b.Reserve()
	b.Root = catalog
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", tree))
	var kids strings.Builder
	for range pages {
		page := b.Add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> /XObject << /Fm1 %d 0 R >> >> /Contents %d 0 R >>",
			tree, font, fm, stm))
		fmt.Fprintf(&kids, "%d 0 R ", page)
	}
	b.Set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pages))
	return b.Bytes(), pages * draws * int64(form.Len())
}

// repeatedContents: a page whose /Contents is an array that names one
// compressed stream 128 times. The stream decodes to 64 MiB, so the page
// stands for 8 GiB of content, from a file of some 70 KB.
func repeatedContents() limittest.Case {
	const times = 128
	content := limittest.Repeat{Head: []byte("BT /F1 12 Tf 72 720 Td (The same stream again) Tj ET\n"), Body: []byte("\n"), Count: 64 << 20}
	b := pdftest.New()
	catalog, tree, font := b.Reserve(), b.Reserve(), b.Reserve()
	b.Root = catalog
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", tree))
	b.Set(font, pdftest.FontHelvetica)
	stm := b.Add(pdftest.Stream("/Filter /FlateDecode", string(zlibOf(content))))
	page := b.Add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents [%s] >>",
		tree, font, strings.Repeat(fmt.Sprintf("%d 0 R ", stm), times)))
	b.Set(tree, fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R] /Count 1 >>", page))
	data := b.Bytes()
	return limittest.Case{
		Name:   "one content stream named many times by a page",
		Stands: times * content.Len(),
		Run: func(limit int64) error {
			_, err := decodeLimit(data, limit)
			return err
		},
	}
}

// sharedFontProgram: an embedded TrueType program, compressed, that
// decodes to 256 MiB: a real program and zeros after it. One font names
// it, and each of 2,000 pages uses the font. The font names no encoding
// and has no ToUnicode CMap, so the text of its codes is read from the
// program. A font used by many pages is meant to be read once.
func sharedFontProgram() limittest.Case {
	const pages = 2000
	program := limittest.Repeat{Head: xpstest.Font(nil), Body: []byte{0}, Count: 256 << 20}
	b := pdftest.New()
	prog := b.Add(pdftest.Stream(fmt.Sprintf("/Length1 %d /Filter /FlateDecode", program.Len()), string(zlibOf(program))))
	desc := b.Add(fmt.Sprintf("<< /Type /FontDescriptor /FontName /AmplifyTest /Flags 4 /FontBBox [0 -200 1000 800] /ItalicAngle 0 /Ascent 800 /Descent -200 /CapHeight 700 /StemV 80 /FontFile2 %d 0 R >>", prog))
	font := fmt.Sprintf("<< /Type /Font /Subtype /TrueType /BaseFont /AmplifyTest /FontDescriptor %d 0 R >>", desc)
	specs := make([]pdftest.PageSpec, pages)
	for i := range specs {
		specs[i] = pdftest.PageSpec{Content: fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Page %d) Tj ET", i+1)}
	}
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, specs...).Bytes()
	return limittest.Case{
		Name:   "a font program used on every page",
		Stands: pages * program.Len(),
		Run: func(limit int64) error {
			_, err := decodeLimit(data, limit)
			return err
		},
	}
}

// pageTreeDAG: a page tree of 40 levels in which each node lists the
// node below it twice, and the last lists one page twice: read as a
// tree, it has 2^40 pages. A node is read once, wherever it is listed
// again: the document has the two pages of the last node.
func pageTreeDAG() limittest.Case {
	const levels = 40
	content := "BT /F1 12 Tf 72 720 Td (A page listed many times) Tj ET"
	b := pdftest.New()
	catalog, font := b.Reserve(), b.Reserve()
	b.Root = catalog
	b.Set(font, pdftest.FontHelvetica)
	nodes := make([]int, levels)
	for i := range nodes {
		nodes[i] = b.Reserve()
	}
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", nodes[0]))
	stm := b.AddStream("", []byte(content))
	page := b.Add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
		nodes[levels-1], font, stm))
	for i, n := range nodes {
		kid := page
		if i+1 < levels {
			kid = nodes[i+1]
		}
		b.Set(n, fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R %d 0 R] /Count %d >>", kid, kid, int64(1)<<(levels-i)))
	}
	data := b.Bytes()
	return limittest.Case{
		Name:   "a page tree that lists each node twice",
		Stands: (1 << levels) * int64(len(content)),
		Run: func(limit int64) error {
			doc, err := amplifyExtract(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
			if err != nil {
				return err
			}
			pages := 0
			for i := range doc.Parts {
				if doc.Parts[i].Kind == gofastcore.PartPage {
					pages++
				}
			}
			if pages != 2 {
				return fmt.Errorf("%d pages, not the 2 of the last node", pages)
			}
			return nil
		},
	}
}

// A rawObject is an object of a file that rawPDF writes: written as it
// is, or, when stm is set, the object at index idx of object stream stm.
type rawObject struct {
	num      int
	body     string
	stm, idx int
}

// rawPDF writes a file of the objects given and a cross-reference stream
// that lists them, those inside object streams included; root is the
// catalog.
func rawPDF(root int, objs []rawObject) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	size := 0
	for _, o := range objs {
		size = max(size, o.num+1)
	}
	xref := size
	size++
	rows := make([]byte, 7*size)
	row := func(n, typ, f2, f3 int) {
		r := rows[7*n:]
		r[0] = byte(typ)
		r[1], r[2], r[3], r[4] = byte(f2>>24), byte(f2>>16), byte(f2>>8), byte(f2)
		r[5], r[6] = byte(f3>>8), byte(f3)
	}
	row(0, 0, 0, 0xFFFF)
	for _, o := range objs {
		if o.stm != 0 {
			row(o.num, 2, o.stm, o.idx)
			continue
		}
		row(o.num, 1, out.Len(), 0)
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
	}
	at := out.Len()
	row(xref, 1, at, 0)
	fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\nstartxref\n%d\n%%%%EOF\n", xref,
		pdftest.Stream(fmt.Sprintf("/Type /XRef /Size %d /W [1 4 2] /Root %d 0 R", size, root), string(rows)), at)
	return out.Bytes()
}

// kidsInObjectStream: the /Kids of the page tree, inside an object
// stream, names one page some 350 million times: "3 0 R " over and over,
// 2 GiB that compress to 2 MB. What the object stream decodes to is cut
// at the limit, and the array is read as far as it goes: hundreds of
// thousands of pages, each one an entry in the list of pages and a part
// of the document.
func kidsInObjectStream() limittest.Case {
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >> "
	tree := "<< /Type /Pages /Count 1 /Kids ["
	header := fmt.Sprintf("3 0 2 %d ", len(page))
	kids := limittest.Repeat{Head: []byte(header + page + tree), Body: []byte("3 0 R "), Count: 350 << 20}
	data := rawPDF(1, []rawObject{
		{num: 1, body: "<< /Type /Catalog /Pages 2 0 R >>"},
		{num: 2, stm: 4, idx: 1},
		{num: 3, stm: 4, idx: 0},
		{num: 4, body: pdftest.Stream(fmt.Sprintf("/Type /ObjStm /N 2 /First %d /Filter /FlateDecode", len(header)), string(zlibOf(kids)))},
	})
	return limittest.Case{
		Name:   "the kids of the page tree in an object stream",
		Stands: kids.Len(),
		Run: func(limit int64) error {
			_, err := decodeLimit(data, limit)
			return err
		},
	}
}

// objectStreamCount: four pages, each in an object stream of its own
// that decodes to 512 MiB, the page and zeros, and says it holds as
// many objects as it has bytes (/N). What a stream decodes to is cut at
// the limit, and /N is the limit, the most the stream's length allows:
// a file of 2 MB whose four streams say they hold 4 or 16 million
// objects each.
func objectStreamCount() limittest.Case {
	const pages = 4
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> >>"
	headers, bodies := make([]string, pages), make([]string, pages)
	for i := range pages {
		headers[i] = fmt.Sprintf("%d 0 ", 4+2*i)
		bodies[i] = string(zlibOf(limittest.Repeat{Head: []byte(headers[i] + page), Body: []byte{0}, Count: 512 << 20}))
	}
	build := func(limit int64) []byte {
		objs := []rawObject{
			{num: 1, body: "<< /Type /Catalog /Pages 2 0 R >>"},
			{num: 3, body: pdftest.FontHelvetica},
		}
		var kids []string
		for i := range pages {
			num, stm := 4+2*i, 5+2*i
			objs = append(objs,
				rawObject{num: num, stm: stm},
				rawObject{num: stm, body: pdftest.Stream(fmt.Sprintf("/Type /ObjStm /N %d /First %d /Filter /FlateDecode", limit, len(headers[i])), bodies[i])})
			kids = append(kids, fmt.Sprintf("%d 0 R", num))
		}
		objs = append(objs, rawObject{num: 2, body: fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, strings.Join(kids, " "))})
		return rawPDF(1, objs)
	}
	inputs := map[int64][]byte{limittest.Low: build(limittest.Low), limittest.High: build(limittest.High)}
	return limittest.Case{
		Name:   "object streams that say they hold millions of objects",
		Stands: pages * (512 << 20),
		Run: func(limit int64) error {
			_, err := decodeLimit(inputs[limit], limit)
			return err
		},
	}
}

// xpsWith returns the package as a zip archive in which the member
// name is replaced by big, deflated without being held.
func xpsWith(pkg *xpstest.Package, name string, big limittest.Repeat) []byte {
	data := pkg.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		panic(err)
	}
	var members []limittest.Member
	for _, f := range zr.File {
		if f.Name == name {
			members = append(members, limittest.Member{Name: name, Big: &big})
			continue
		}
		rc, err := f.Open()
		if err != nil {
			panic(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			panic(err)
		}
		members = append(members, limittest.Member{Name: f.Name, Data: b})
	}
	return limittest.Zip(members...)
}

// xpsPageBomb: an XPS document whose one FixedPage is a zip bomb: the
// same line of text, a Glyphs element, 13 million times, 2 GiB that
// compress to 2 MB.
func xpsPageBomb() limittest.Case {
	line := xpstest.Glyphs(96, 120, 16, "A line of text on a page that does not end.", "")
	page := limittest.Repeat{
		Head:  []byte(fmt.Sprintf(`<FixedPage xmlns="%s" Width="816" Height="1056" xml:lang="en-US">`, xpstest.XPS)),
		Body:  []byte(line),
		Count: (2 << 30) / int64(len(line)),
		Tail:  []byte(`</FixedPage>`),
	}
	data := xpsWith(xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, "")), "Documents/1/Pages/1.fpage", page)
	return limittest.Case{
		Name:   "an XPS page that is a zip bomb",
		Stands: page.Len(),
		Run: func(limit int64) error {
			_, err := decodeLimit(data, limit)
			return err
		},
	}
}

// xpsFontFragments: an XPS page of 4,096 Glyphs elements that name one
// font part, each with another fragment ("#0", "#1" …), the face of a
// collection. The font part is a real program and 64 MiB of zeros after
// it, compressed to 64 KB. A program that is not a collection has one
// face, whatever the fragment says.
func xpsFontFragments() limittest.Case {
	const faces = 4096
	var body strings.Builder
	for i := range faces {
		g := xpstest.Glyphs(96, float64(40+i%60*16), 12, fmt.Sprintf("Face %d", i), "")
		body.WriteString(strings.Replace(g, xpstest.FontName, fmt.Sprintf("%s#%d", xpstest.FontName, i), 1))
	}
	font := limittest.Repeat{Head: xpstest.Font(nil), Body: []byte{0}, Count: 64 << 20}
	pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, body.String()))
	data := xpsWith(pkg, strings.TrimPrefix(xpstest.FontName, "/"), font)
	return limittest.Case{
		Name:   "an XPS font part named by many fragments",
		Stands: faces * font.Len(),
		Run: func(limit int64) error {
			_, err := decodeLimit(data, limit)
			return err
		},
	}
}

// nestedAttachments: seven PDF files, each attached to the one before
// it, past the depth to which attached files are read (MaxDepth, 4).
// Each file attaches, after the next, a file that decodes to 256 MiB.
// The files share the limit of the first: the deepest that is read
// spends it, and what is attached to those above it is not read.
func nestedAttachments() limittest.Case {
	const levels = 7
	big := limittest.Repeat{Head: []byte("%PDF-1.7\n"), Body: []byte("\n"), Count: 256 << 20}
	bigStream := pdftest.Stream("/Type /EmbeddedFile /Filter /FlateDecode", string(zlibOf(big)))
	var level []byte
	for n := levels; n >= 1; n-- {
		b := pdftest.New()
		var names string
		if level != nil {
			next := b.Add(pdftest.Stream("/Type /EmbeddedFile /Filter /FlateDecode", string(pdftest.Deflate(level))))
			nextSpec := b.Add(fmt.Sprintf("<< /Type /Filespec /F (a-level%d.pdf) /EF << /F %d 0 R >> >>", n+1, next))
			names = fmt.Sprintf("(a-level%d.pdf) %d 0 R ", n+1, nextSpec)
		}
		large := b.Add(bigStream)
		largeSpec := b.Add(fmt.Sprintf("<< /Type /Filespec /F (b-large%d.pdf) /EF << /F %d 0 R >> >>", n, large))
		names += fmt.Sprintf("(b-large%d.pdf) %d 0 R", n, largeSpec)
		page := pdftest.PageSpec{Content: fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Level %d) Tj ET", n)}
		pdftest.Doc(pdftest.DocOptions{Base: b}, page)
		// Doc's catalog, with the attached files; the page tree is the
		// object after it.
		b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /Names << /EmbeddedFiles << /Names [%s] >> >> >>", b.Root+1, names))
		level = b.Bytes()
	}
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		return gofastpdf.Extract(ctx, r, size, opts)
	}
	data := level
	return limittest.Case{
		Name:   "files attached inside attached files",
		Stands: levels * big.Len(),
		Run: func(limit int64) error {
			doc, err := amplifyExtract(data, &gofastcore.Options{Child: child, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
			if err != nil {
				return err
			}
			if !limitWarned(doc) {
				return fmt.Errorf("no %s warning", gofastcore.WarnLimitExceeded)
			}
			// The files down to the depth limit are read; the one below
			// the last of them is listed.
			read, listed := -1, -1
			doc.Walk(func(d *gofastcore.Document, depth int) bool {
				if len(d.Parts) > 0 {
					read = max(read, depth)
				} else {
					listed = max(listed, depth)
				}
				return true
			})
			if read != gofastcore.DefaultMaxDepth || listed != gofastcore.DefaultMaxDepth+1 {
				return fmt.Errorf("files read down to depth %d and listed down to %d", read, listed)
			}
			return nil
		},
	}
}

// TestLimitCutsAreDeterministic: where a limit cuts a document, and what
// the document then says, do not depend on how many workers read it nor
// on how they were scheduled. Each document is cut by one of the limits
// that count in page order (decoded bytes over pages, fonts shared by
// pages, object streams, a page tree in an object stream, the text a
// page collects before it is laid out, XPS font parts, the text of the
// document) and read with 1 worker and with 8, 20 times each; the JSON must
// be the same byte for byte every time. Under the race detector, which is
// slower tenfold, it is read once with 1 worker and four times with 8, and
// cut by the lower limit alone.
func TestLimitCutsAreDeterministic(t *testing.T) {
	defer func() { amplifyWorkers, amplifyRecord = 0, nil }()
	rounds := 20
	if pdftest.RaceEnabled {
		rounds = 4
	}
	cases := []limittest.Case{
		sharedForm(), textForm(), repeatedContents(), sharedFontProgram(),
		kidsInObjectStream(), objectStreamCount(), xpsPageBomb(), xpsFontFragments(),
	}
	// Pages of 40 kB of content and of text each, cut in the middle of
	// the document by the limit on decoded bytes and by the limit on
	// text; and the pages of TestTextLimitOfPagesReadSideBySide, cut by
	// the limit on text before they are laid out.
	var pages []synthPage
	for i := 1; i <= 60; i++ {
		var text strings.Builder
		for j := range 40 {
			fmt.Fprintf(&text, "BT /F1 10 Tf 72 %d Td (Page %d, line %d: the same words again and again.) Tj ET\n", 760-18*j, i, j)
		}
		pages = append(pages, synthPage{Content: strings.Repeat("% a comment that decodes to nothing but bytes\n", 700) + text.String()})
	}
	long := synthDoc{Pages: pages}.bytes()
	heavy, _ := textPagesData()
	for _, c := range []struct {
		name   string
		data   []byte
		limits gofastcore.Limits
	}{
		{"pages cut by the limit on decoded bytes", long, gofastcore.Limits{MaxDecodedBytes: 1 << 20}},
		{"pages cut by the limit on text", long, gofastcore.Limits{MaxTextBytes: 40 << 10}},
		{"pages of text cut before they are laid out", heavy, gofastcore.Limits{MaxTextBytes: limittest.Low}},
	} {
		cases = append(cases, limittest.Case{Name: c.name, Run: func(int64) error {
			opts := &gofastcore.Options{Limits: c.limits}
			doc, err := amplifyExtract(c.data, opts)
			if err == nil && !limitWarned(doc) {
				err = fmt.Errorf("no %s warning in %d parts", gofastcore.WarnLimitExceeded, len(doc.Parts))
			}
			return err
		}})
	}
	for _, c := range cases {
		limits := []int64{limittest.Low, limittest.High}
		if c.Stands == 0 || pdftest.RaceEnabled {
			limits = limits[:1] // the one is of its own limits
		}
		for _, limit := range limits {
			var want, got []byte
			amplifyRecord = &got
			for round := range rounds {
				for _, workers := range []int{1, 8} {
					if pdftest.RaceEnabled && workers == 1 && round > 0 {
						continue
					}
					amplifyWorkers = workers
					if err := c.Run(limit); err != nil {
						t.Fatalf("%s, limit %d MiB, %d workers: %v", c.Name, limit>>20, workers, err)
					}
					if want == nil {
						want = got
					} else if !bytes.Equal(got, want) {
						t.Fatalf("%s, limit %d MiB: %d workers, round %d, give another document", c.Name, limit>>20, workers, round+1)
					}
				}
			}
		}
	}
}
