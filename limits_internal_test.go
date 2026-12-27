// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/content"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// What a fixed bound of the library leaves out is reported as
// limit.exceeded, an error, on the part or the document it is left out
// of: each bound, past it by a little, in a file made for it.

func limitsDoc(t *testing.T, e *Extractor, data []byte, opts *gofastcore.Options) *gofastcore.Document {
	t.Helper()
	if opts == nil {
		opts = &gofastcore.Options{}
	}
	doc, err := e.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// limitIn reports whether ws has a limit.exceeded, an error, whose
// message has sub.
func limitIn(ws []gofastcore.Warning, sub string) bool {
	for _, w := range ws {
		if w.Code == gofastcore.WarnLimitExceeded && w.Severity == gofastcore.SeverityError && strings.Contains(w.Message, sub) {
			return true
		}
	}
	return false
}

func noLimits(t *testing.T, doc *gofastcore.Document) {
	t.Helper()
	ws := append([]gofastcore.Warning(nil), doc.Warnings...)
	for _, p := range doc.Parts {
		ws = append(ws, p.Warnings...)
	}
	for _, w := range ws {
		if w.Code == gofastcore.WarnLimitExceeded {
			t.Errorf("under the bound: %s", w.Message)
		}
	}
}

// noCut counts nothing.
var noCut cutFunc = func(*file.Bound, string, int64, int64) {}

// catalog rewrites the catalog of a document that pdftest.Doc made, with
// more entries.
func catalog(b *pdftest.Builder, entries string) {
	b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R %s >>", b.Root+1, entries))
}

// The audit's first probe: a TJ array of more elements than are kept.
func TestLimitArrayElements(t *testing.T) {
	text := func(n int) []byte {
		return pdftest.OnePage("BT /F1 12 Tf 72 700 Td [" + strings.Repeat("(a)", n) + "] TJ ET")
	}
	doc := limitsDoc(t, &Extractor{}, text(content.MaxElems+1000), nil)
	if !limitIn(doc.Parts[0].Warnings, fmt.Sprintf("elements of an operator's arrays past %d were not read (1000 elements)", content.MaxElems)) {
		t.Errorf("past the bound: %v", doc.Parts[0].Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, text(1000), nil))
}

// The second probe: a ToUnicode text longer than one code's text may be
// is cut, not dropped: the character is read as the beginning of its
// text, not by the encoding, and the page says so.
func TestLimitToUnicodeEntry(t *testing.T) {
	build := func(n int) []byte {
		b := pdftest.New()
		cmap := fmt.Sprintf("begincmap\n1 begincodespacerange <00> <FF> endcodespacerange\n1 beginbfchar\n<41> <%s>\nendbfchar\nendcmap", strings.Repeat("0042", n))
		tu := b.AddStream("", []byte(cmap))
		font := fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding /ToUnicode %d 0 R >>", tu)
		return pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (A) Tj ET"}).Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, build(4200), nil)
	if got := strings.Count(doc.Text(), "B"); got != 4096 || strings.Contains(doc.Text(), "A") {
		t.Errorf("%d Bs, the A there: %v", got, strings.Contains(doc.Text(), "A"))
	}
	if !limitIn(doc.Parts[0].Warnings, "texts of character codes in ToUnicode maps longer than 4096 bytes were cut there (1 texts, 104 bytes left out)") {
		t.Errorf("no warning: %v", doc.Parts[0].Warnings)
	}
	doc = limitsDoc(t, &Extractor{}, build(4000), nil)
	if strings.Count(doc.Text(), "B") != 4000 {
		t.Errorf("under the bound: %d Bs", strings.Count(doc.Text(), "B"))
	}
	noLimits(t, doc)
}

// The third probe: an outline deeper than is read, and one longer.
func TestLimitOutline(t *testing.T) {
	deep := func(levels int) []byte {
		b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET"})
		first := b.Reserve()
		outlines := b.Add(fmt.Sprintf("<< /Type /Outlines /First %d 0 R >>", first))
		n := first
		for level := 1; level <= levels; level++ {
			next := 0
			if level < levels {
				next = b.Reserve()
			}
			child := ""
			if next != 0 {
				child = fmt.Sprintf("/First %d 0 R", next)
			}
			b.Set(n, fmt.Sprintf("<< /Title (L%d) /Parent %d 0 R %s >>", level, outlines, child))
			n = next
		}
		catalog(b, fmt.Sprintf("/Outlines %d 0 R", outlines))
		return b.Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, deep(70), nil)
	if len(doc.Outline) != maxOutlineDepth || !limitIn(doc.Warnings, "the outline has more than 64 levels; the rest were not read") {
		t.Errorf("%d entries; %v", len(doc.Outline), doc.Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, deep(20), nil))

	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET"})
	outlines := b.Reserve()
	items := maxOutlineItems + 5
	nums := make([]int, items)
	for i := range nums {
		nums[i] = b.Reserve()
	}
	for i, n := range nums {
		next := ""
		if i+1 < items {
			next = fmt.Sprintf("/Next %d 0 R", nums[i+1])
		}
		b.Set(n, fmt.Sprintf("<< /Title (x) /Parent %d 0 R %s >>", outlines, next))
	}
	b.Set(outlines, fmt.Sprintf("<< /Type /Outlines /First %d 0 R >>", nums[0]))
	catalog(b, fmt.Sprintf("/Outlines %d 0 R", outlines))
	doc = limitsDoc(t, &Extractor{}, b.Bytes(), nil)
	if len(doc.Outline) != maxOutlineItems || !limitIn(doc.Warnings, "the outline has more than 131072 entries; the rest were not read") {
		t.Errorf("%d entries; %v", len(doc.Outline), doc.Warnings)
	}
}

// The fourth probe: a choice field with more options than are read.
func TestLimitChoices(t *testing.T) {
	build := func(n int) []byte {
		b := pdftest.New()
		field := b.Reserve()
		b = pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET", Extra: fmt.Sprintf("/Annots [%d 0 R]", field)})
		var opts strings.Builder
		for i := range n {
			fmt.Fprintf(&opts, "(opt%d) ", i)
		}
		b.Set(field, fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Ch /T (choice) /Rect [72 600 200 620] /Opt [%s] >>", opts.String()))
		catalog(b, fmt.Sprintf("/AcroForm << /Fields [%d 0 R] >>", field))
		return b.Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, build(maxChoices+100), nil)
	if !limitIn(doc.Warnings, "options of choice fields past 4096 were not read (100 options)") || !strings.Contains(doc.Text(), fmt.Sprintf("opt%d", maxChoices-1)) ||
		strings.Contains(doc.Text(), fmt.Sprintf("opt%d", maxChoices)) {
		t.Errorf("past the bound: %v", doc.Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(10), nil))
}

// The fifth probe: a name longer than is kept, a key of the document
// information.
func TestLimitName(t *testing.T) {
	build := func(n int) []byte {
		b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET"})
		info := b.Add(fmt.Sprintf("<< /%s (a value of the file's own) >>", strings.Repeat("K", n)))
		b.Trailer = fmt.Sprintf("/Info %d 0 R", info)
		return b.Bytes()
	}
	opts := &gofastcore.Options{}
	doc := limitsDoc(t, &Extractor{}, build(1500), opts)
	if !limitIn(doc.Warnings, "names longer than 1024 bytes were cut there (1 names, 476 bytes left out)") {
		t.Errorf("past the bound: %v", doc.Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(100), opts))
}

// The sixth probe: more annotations on a page than are read. The page
// says how many are not.
func TestLimitAnnotations(t *testing.T) {
	build := func(n int) []byte {
		b := pdftest.New()
		square := b.Add("<< /Type /Annot /Subtype /Square /Rect [0 0 10 10] >>")
		note := b.Add("<< /Type /Annot /Subtype /Text /Rect [0 0 10 10] /Contents (the note) >>")
		annots := strings.Repeat(fmt.Sprintf("%d 0 R ", square), n) + fmt.Sprintf("%d 0 R", note)
		return pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET", Extra: "/Annots [" + annots + "]"}).Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, build(extract.MaxAnnotations), nil)
	want := fmt.Sprintf("annotations of a page past %d were not read (1 annotations)", extract.MaxAnnotations)
	if !limitIn(doc.Parts[0].Warnings, want) || strings.Contains(doc.Text(), "the note") {
		t.Errorf("past the bound: %v", doc.Parts[0].Warnings)
	}
	doc = limitsDoc(t, &Extractor{}, build(100), nil)
	if !strings.Contains(doc.Text(), "the note") {
		t.Error("under the bound, the note is missing")
	}
	noLimits(t, doc)
}

// Bounds of the content of a page: nesting of q and of marked content, an
// inline image's dictionary.
func TestLimitPageContent(t *testing.T) {
	for _, c := range []struct {
		content, want string
	}{
		{strings.Repeat("/P BMC ", 4100) + "BT /F1 12 Tf 72 700 Td (x) Tj ET", "marked-content sequences nested past 4096 were not read (4 sequences)"},
		{"BT /F1 12 Tf 72 700 Td (x) Tj ET BI /W 1 /H 1 /CS /G /BPC 8 /X (" + strings.Repeat("x", 70000) + ") ID \x80 EI", "dictionaries of inline images longer than 65536 bytes were not read"},
	} {
		doc := limitsDoc(t, &Extractor{}, pdftest.OnePage(c.content), nil)
		if !limitIn(doc.Parts[0].Warnings, c.want) {
			t.Errorf("%q: %v", c.want, doc.Parts[0].Warnings)
		}
	}
	noLimits(t, limitsDoc(t, &Extractor{}, pdftest.OnePage(strings.Repeat("q ", 100)+strings.Repeat("/P BMC ", 100)+"BT /F1 12 Tf 72 700 Td (x) Tj ET"), nil))
	// Graphics states past the bound place text and are not in it: no
	// warning.
	noLimits(t, limitsDoc(t, &Extractor{}, pdftest.OnePage(strings.Repeat("q ", 4100)+"BT /F1 12 Tf 72 700 Td (x) Tj ET"), nil))
}

// Two bounds on one page give two warnings: limit.exceeded is kept once
// for each bound, not once for the page.
func TestLimitTwoBoundsOnAPage(t *testing.T) {
	doc := limitsDoc(t, &Extractor{}, pdftest.OnePage(strings.Repeat("/P BMC ", 4100)+"BT /F1 12 Tf 72 700 Td (x) Tj ET BI /W 1 /H 1 /CS /G /BPC 8 /X ("+strings.Repeat("x", 70000)+") ID \x80 EI"), nil)
	n := 0
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnLimitExceeded {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d limit warnings: %v", n, doc.Parts[0].Warnings)
	}
}

// A link's address longer than is kept.
func TestLimitHref(t *testing.T) {
	build := func(n int) []byte {
		b := pdftest.New()
		link := b.Add(fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [72 690 200 710] /A << /S /URI /URI (https://example.com/%s) >> >>", strings.Repeat("a", n)))
		return pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (linked) Tj ET", Extra: fmt.Sprintf("/Annots [%d 0 R]", link)}).Bytes()
	}
	opts := &gofastcore.Options{Spans: true}
	doc := limitsDoc(t, &Extractor{}, build(5000), opts)
	if !limitIn(doc.Parts[0].Warnings, "links whose address is longer than 4096 bytes were not kept (1 links)") {
		t.Errorf("past the bound: %v", doc.Parts[0].Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(50), opts))
}

// Bounds of the structure tree: a figure's alternate description, those
// of a page, and the identifiers of a page.
func TestLimitStructure(t *testing.T) {
	build := func(alt, mcids int) []byte {
		b := pdftest.New()
		root := b.Reserve()
		fig := b.Add(fmt.Sprintf("<< /Type /StructElem /S /Figure /P %d 0 R /Alt (%s) /K 0 >>", root, strings.Repeat("d", alt)))
		parents := strings.TrimSpace(strings.Repeat(fmt.Sprintf("%d 0 R ", fig), mcids))
		b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /K [%d 0 R] /ParentTree << /Nums [0 [%s]] >> >>", fig, parents))
		page := "/P <</MCID 0>> BDC BT /F1 12 Tf 72 700 Td (figure) Tj ET EMC"
		d := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: page, Extra: "/StructParents 0"})
		catalog(d, fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root))
		return d.Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, build(70000, 1), nil)
	if !limitIn(doc.Parts[0].Warnings, "descriptions of figures and formulas longer than 65536 bytes were cut there (1 descriptions, 4464 bytes left out)") {
		t.Errorf("Alt: %v", doc.Parts[0].Warnings)
	}
	doc = limitsDoc(t, &Extractor{}, build(10, maxPageMCIDs+1), nil)
	if !limitIn(doc.Parts[0].Warnings, "marked-content identifiers of a page past 65536 were not looked up") || !limitIn(doc.Parts[0].Warnings, "(1 identifiers)") {
		t.Errorf("identifiers: %v", doc.Parts[0].Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(10, 1), nil))

	// One description that every formula of the page refers to.
	shared := func(formulas int) []byte {
		b := pdftest.New()
		root := b.Reserve()
		alt := b.Add("(" + strings.Repeat("d", maxAltBytes) + ")")
		var parents, page strings.Builder
		for i := range formulas {
			n := b.Add(fmt.Sprintf("<< /Type /StructElem /S /Formula /P %d 0 R /Alt %d 0 R /K %d >>", root, alt, i))
			fmt.Fprintf(&parents, "%d 0 R ", n)
			fmt.Fprintf(&page, "/P <</MCID %d>> BDC BT /F1 8 Tf 72 %d Td (x) Tj ET EMC\n", i, 20+2*i)
		}
		b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /ParentTree << /Nums [0 [%s]] >> >>", parents.String()))
		d := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: page.String(), Extra: "/StructParents 0"})
		catalog(d, fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root))
		return d.Bytes()
	}
	most := maxPageAltBytes / maxAltBytes
	doc = limitsDoc(t, &Extractor{}, shared(most+3), nil)
	if !limitIn(doc.Parts[0].Warnings, "descriptions of figures and formulas are not read once those of the page have 16777216 bytes (3 descriptions)") {
		t.Errorf("descriptions of a page: %v", doc.Parts[0].Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, shared(most), nil))
}

// An image larger than the images whose data is made: limit.exceeded, not
// an encoding that is not delivered.
func TestLimitImagePixels(t *testing.T) {
	b := pdftest.New()
	img := b.AddStream("/Type /XObject /Subtype /Image /Width 2000000 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", []byte("\x80"))
	data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "q 100 0 0 100 72 500 cm /Im Do Q",
		Resources: fmt.Sprintf("/XObject << /Im %d 0 R >>", img),
	}).Bytes()
	doc := limitsDoc(t, &Extractor{}, data, &gofastcore.Options{Images: gofastcore.ImagesData})
	if !limitIn(doc.Parts[0].Warnings, "images of more than 268435456 pixels, or 1048576 on a side, were not given their data (1 images)") || doc.Parts[0].Has(gofastcore.WarnImageUnsupportedEncoding) {
		t.Errorf("%v", doc.Parts[0].Warnings)
	}
}

// Bounds of the document: a name tree too deep, a form field with too
// many fields above it, the entries of the document information, the
// scripts, the attached files and the fields of the form.
func TestLimitDocument(t *testing.T) {
	page := pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET"}
	stored := &gofastcore.Options{}

	// A name tree nested past its depth.
	b := pdftest.Doc(pdftest.DocOptions{}, page)
	leaf := b.Add("<< /Names [(f.txt) << /Type /Filespec /F (f.txt) >>] >>")
	node := leaf
	for range maxTreeDepth + 3 {
		node = b.Add(fmt.Sprintf("<< /Kids [%d 0 R] >>", node))
	}
	catalog(b, fmt.Sprintf("/Names << /EmbeddedFiles %d 0 R >>", node))
	if doc := limitsDoc(t, &Extractor{}, b.Bytes(), nil); !limitIn(doc.Warnings, "name trees and number trees past") || !limitIn(doc.Warnings, "(1 trees)") {
		t.Errorf("tree: %v", doc.Warnings)
	}

	// A field with more fields above it than are read.
	b = pdftest.New()
	widget := b.Reserve()
	b = pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: page.Content, Extra: fmt.Sprintf("/Annots [%d 0 R]", widget)})
	parent := b.Add("<< /T (top) >>")
	for i := range maxFieldDepth + 3 {
		parent = b.Add(fmt.Sprintf("<< /T (f%d) /Kids [] /Parent %d 0 R >>", i, parent))
	}
	b.Set(widget, fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Tx /T (leaf) /V (the value) /Rect [72 600 200 620] /Parent %d 0 R >>", parent))
	catalog(b, fmt.Sprintf("/AcroForm << /Fields [%d 0 R] >>", widget))
	if doc := limitsDoc(t, &Extractor{}, b.Bytes(), nil); !limitIn(doc.Warnings, "the names of form fields past 32 levels of fields above them were not read (1 fields)") {
		t.Errorf("field depth: %v", doc.Warnings)
	}

	// More entries in the document information than are read.
	b = pdftest.Doc(pdftest.DocOptions{}, page)
	var info strings.Builder
	for i := range maxVariables + 10 {
		fmt.Fprintf(&info, "/Key%d (value %d) ", i, i)
	}
	b.Trailer = fmt.Sprintf("/Info %d 0 R", b.Add("<< "+info.String()+">>"))
	if doc := limitsDoc(t, &Extractor{}, b.Bytes(), stored); !limitIn(doc.Warnings, "entries of the document information past 1024 were not read (10 entries)") {
		t.Errorf("information: %v", doc.Warnings)
	}

	// More scripts, attached files and fields than are read.
	b = pdftest.Doc(pdftest.DocOptions{}, page)
	js := b.Add("<< /S /JavaScript /JS (app.alert(1)) >>")
	spec := b.Add("<< /Type /Filespec /F (f.txt) >>")
	field := b.Add("<< /FT /Tx /T (f) >>")
	var scripts, files strings.Builder
	for i := 0; i <= maxScripts; i++ {
		fmt.Fprintf(&scripts, "(s%05d) %d 0 R ", i, js)
		fmt.Fprintf(&files, "(f%05d) %d 0 R ", i, spec)
	}
	// Fields of their own: one field named 65,537 times is one field,
	// and the walk of the form meets it once.
	fields := fmt.Sprintf("%d 0 R ", field) + strings.Repeat("<< /FT /Tx /T (f) >> ", maxFields)
	catalog(b, fmt.Sprintf("/Names << /JavaScript << /Names [%s] >> /EmbeddedFiles << /Names [%s] >> >> /AcroForm << /Fields [%s] >>",
		scripts.String(), files.String(), fields))
	doc := limitsDoc(t, &Extractor{}, b.Bytes(), stored)
	for _, want := range []string{"scripts past 4096 were not read (1 scripts)", "attached files past 4096 were not read (1 files)", "the form has more than 65536 fields; the rest were not read"} {
		if !limitIn(doc.Warnings, want) {
			t.Errorf("%s: %v", want, doc.Warnings)
		}
	}

	noLimits(t, limitsDoc(t, &Extractor{}, pdftest.Doc(pdftest.DocOptions{}, page).Bytes(), stored))
}

// An attached file over the bound on one stream is reported as that, not
// as the document's decoding budget.
func TestLimitAttachmentStream(t *testing.T) {
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (x) Tj ET"})
	ef := b.AddStream("/Type /EmbeddedFile", bytes.Repeat([]byte("attached "), 100))
	spec := b.Add(fmt.Sprintf("<< /Type /Filespec /F (notes.txt) /EF << /F %d 0 R >> >>", ef))
	catalog(b, fmt.Sprintf("/Names << /EmbeddedFiles << /Names [(notes.txt) %d 0 R] >> >>", spec))
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		d := gofastcore.New("text")
		d.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "a test child")
		return d, nil
	}
	doc := limitsDoc(t, &Extractor{MaxStreamBytes: 100}, b.Bytes(), &gofastcore.Options{Child: child})
	if !limitIn(doc.Warnings, "attached files that decode to more than the limit of 100 bytes for one stream were not extracted (1 files)") || limitIn(doc.Warnings, "the document decodes to more") {
		t.Errorf("%v", doc.Warnings)
	}
}

// The readers of XML: the values of a property, the attributes of an
// element and the properties of a metadata packet; the pieces of text of
// an XFA field and its nesting.
func TestLimitXML(t *testing.T) {
	var got []string
	warn := cutFunc(func(b *file.Bound, _ string, n, bytes int64) { got = append(got, b.Message(n, bytes)) })
	has := func(sub string) bool {
		for _, m := range got {
			if strings.Contains(m, sub) {
				return true
			}
		}
		return false
	}
	bag := "<rdf:RDF xmlns:rdf=\"http://www.w3.org/1999/02/22-rdf-syntax-ns#\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\"><rdf:Description><dc:subject><rdf:Bag>" +
		strings.Repeat("<rdf:li>k</rdf:li>", maxXMPValues+5) + "</rdf:Bag></dc:subject></rdf:Description></rdf:RDF>"
	packetProperties(bag, warn, xmlNote{})
	if !has("values") {
		t.Errorf("values: %v", got)
	}
	var attrs strings.Builder
	for i := range maxXMLAttrs + 5 {
		fmt.Fprintf(&attrs, " x:a%d=\"v\"", i)
	}
	got = nil
	packetProperties("<rdf:RDF><rdf:Description"+attrs.String()+"/></rdf:RDF>", warn, xmlNote{})
	if !has("attributes") {
		t.Errorf("attributes: %v", got)
	}
	var props strings.Builder
	for i := range maxVariables + 5 {
		fmt.Fprintf(&props, "<x:p%d>v</x:p%d>", i, i)
	}
	got = nil
	packetProperties("<rdf:RDF><rdf:Description>"+props.String()+"</rdf:Description></rdf:RDF>", warn, xmlNote{})
	if !has("properties") {
		t.Errorf("properties: %v", got)
	}
	var many strings.Builder
	for i := range 5 {
		fmt.Fprintf(&many, "<x:q%d><rdf:Bag>%s</rdf:Bag></x:q%d>", i, strings.Repeat("<rdf:li>k</rdf:li>", maxXMPTotal/4), i)
	}
	got = nil
	packetProperties("<rdf:RDF><rdf:Description>"+many.String()+"</rdf:Description></rdf:RDF>", warn, xmlNote{})
	if !has("values of the metadata packet past 65536") || has("values of one property") {
		t.Errorf("all the values: %v", got)
	}
	got = nil
	packetProperties("<rdf:RDF><rdf:Description>"+strings.Repeat("<x:p>v</x:p>", 10)+"</rdf:Description></rdf:RDF>", warn, xmlNote{})
	if len(got) != 0 {
		t.Errorf("under the bounds: %v", got)
	}

	got = nil
	xfaValues("<xfa:datasets><xfa:data><f>"+strings.Repeat("a<b/>", maxXFAPieces+5)+"</f></xfa:data></xfa:datasets>", map[string]bool{}, warn, xmlNote{}, nil)
	if !has("pieces of text") {
		t.Errorf("pieces: %v", got)
	}
	got = nil
	xfaValues("<xfa:datasets><xfa:data>"+strings.Repeat("<n>", maxXFADepth+5)+"v"+strings.Repeat("</n>", maxXFADepth+5)+"</xfa:data></xfa:datasets>", map[string]bool{}, warn, xmlNote{}, nil)
	if !has("data has more than 64 levels") {
		t.Errorf("nesting: %v", got)
	}
}

// A font program longer than is read: the page that shows text in the
// font says that its text may be wrong. Zeros compress to little, so the
// file is small.
func TestLimitFontProgram(t *testing.T) {
	build := func(size int) []byte {
		b := pdftest.New()
		prog := b.AddFlate("", make([]byte, size))
		desc := b.Add(fmt.Sprintf("<< /Type /FontDescriptor /FontName /Embedded /Flags 32 /FontBBox [0 0 1000 1000] /ItalicAngle 0 /Ascent 800 /Descent -200 /CapHeight 700 /StemV 80 /FontFile2 %d 0 R >>", prog))
		font := fmt.Sprintf("<< /Type /Font /Subtype /TrueType /BaseFont /Embedded /FirstChar 65 /LastChar 66 /Widths [600 600] /FontDescriptor %d 0 R >>", desc)
		return pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td (AB) Tj ET"}).Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, build(33<<20), nil)
	if !limitIn(doc.Parts[0].Warnings, "font programs longer than 33554432 bytes were cut there") {
		t.Errorf("past the bound: %v", doc.Parts[0].Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(1<<10), nil))
}

// The counting of the readers of XML goes to the document: by id once,
// without one each time.
func TestCutter(t *testing.T) {
	f, err := file.Open(pdftest.OnePage("BT ET"), file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	c := cutter(f)
	c(boundXMLAttrs, "", 2, 0)
	c(boundXMLAttrs, "", 1, 0)
	c(boundName, "a", 1, 10)
	c(boundName, "a", 1, 10)
	var got []string
	for _, w := range f.Warnings() {
		got = append(got, w.Message)
	}
	want := []string{"names longer than 1024 bytes were cut there (1 names, 10 bytes left out)", "attributes of one XML element past 256 were not read (3 attributes)"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%q\nwant %q", got, want)
	}
	cutDoc(nil, boundName, 1, 1) // no file: nothing, and no panic
}

// Past their bounds, q and marked content are not kept, and the Q or EMC
// that closes one of them closes nothing that is kept: what is around the
// flood is as it would be without it. Before, the extra closers closed
// the levels around it: the replacement text of a sequence, and the
// matrix of a q, ended early.
func TestNestingPastBound(t *testing.T) {
	page := func(content string) *gofastcore.Document {
		return limitsDoc(t, &Extractor{}, pdftest.OnePage(content), nil)
	}
	flood := func(open, close string) string {
		return strings.Repeat(open+" ", 4100) + strings.Repeat(close+" ", 4100)
	}
	// Marked content: the outer sequence's replacement text stands for
	// the text after the flood.
	marked := func(inner string) string {
		return "/Span <</ActualText (REPLACED)>> BDC " + inner + "BT /F1 12 Tf 72 700 Td (abc) Tj ET EMC"
	}
	if got, want := page(marked(flood("/P BMC", "EMC"))).Text(), page(marked("")).Text(); got != want || !strings.Contains(got, "REPLACED") {
		t.Errorf("marked content: %q, want %q", got, want)
	}
	// q: the outer matrix places the text after the flood.
	moved := func(inner string) string {
		return "q 1 0 0 1 0 -400 cm " + inner + "BT /F1 12 Tf 72 700 Td (low) Tj ET Q"
	}
	box := func(doc *gofastcore.Document) gofastcore.Rect {
		for _, b := range doc.Parts[0].Blocks {
			if strings.Contains(b.Text, "low") {
				return b.Loc.BBox
			}
		}
		t.Fatal("no text")
		return gofastcore.Rect{}
	}
	if got, want := box(page(moved(flood("q", "Q")))), box(page(moved(""))); got != want {
		t.Errorf("q: %+v, want %+v", got, want)
	}
}

// Tiling patterns past those whose cells are read on a page: each is
// counted once, however often it fills.
func TestLimitPatternCells(t *testing.T) {
	build := func(n int) []byte {
		b := pdftest.New()
		img := b.AddStream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8", []byte("\x00\x40\x80\xff"))
		var res, content strings.Builder
		for i := range n {
			pat := b.AddStream(fmt.Sprintf("/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 20 20] /XStep 20 /YStep 20 /Resources << /XObject << /Im %d 0 R >> >>", img),
				[]byte("q 20 0 0 20 0 0 cm /Im Do Q"))
			fmt.Fprintf(&res, "/P%d %d 0 R ", i, pat)
			fmt.Fprintf(&content, "/Pattern cs /P%d scn %d 100 1 1 re f\n", i, i%500)
		}
		// The last pattern fills a second time: it is counted once.
		fmt.Fprintf(&content, "/Pattern cs /P%d scn 10 300 5 5 re f\n", n-1)
		return pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: content.String(), Resources: "/Pattern << " + res.String() + ">>"}).Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, build(258), nil)
	if !limitIn(doc.Parts[0].Warnings, "tiling patterns of a page past 256 were not read for the images their cells draw (2 patterns)") {
		t.Errorf("past the bound: %v", doc.Parts[0].Warnings)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(20), nil))
}

// Files associated (/AF) with what a page draws and with the page itself,
// past the bounds on them: every file left out is counted.
func TestLimitAssociatedFiles(t *testing.T) {
	build := func(onPage, onForm int) []byte {
		b := pdftest.New()
		spec := b.Add("<< /Type /Filespec /F (f.xml) /AFRelationship /Data >>")
		ref := fmt.Sprintf("%d 0 R ", spec)
		form := b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Form /BBox [0 0 10 10] /AF [%s]", strings.Repeat(ref, onForm)), []byte("0 0 1 1 re f"))
		return pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
			Content:   "BT /F1 12 Tf 72 700 Td (x) Tj ET /Fm Do",
			Resources: fmt.Sprintf("/Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> /XObject << /Fm %d 0 R >>", form),
			Extra:     fmt.Sprintf("/AF [%s]", strings.Repeat(ref, onPage)),
		}).Bytes()
	}
	for _, c := range []struct {
		onPage, onForm, cut int
	}{
		{0, extract.MaxAssociated + 3, 3},   // the XObject's, past the bound of the page's XObjects
		{10, extract.MaxAssociated, 10},     // the XObject's, past the page's own
		{10, extract.MaxAssociated + 3, 13}, // both
		{maxAttachments + 2, 1, 3},          // the page's own, and then the XObject's
	} {
		doc := limitsDoc(t, &Extractor{}, build(c.onPage, c.onForm), nil)
		want := fmt.Sprintf("attached files past %d were not read (%d files)", maxAttachments, c.cut)
		if !limitIn(doc.Warnings, want) {
			t.Errorf("%d on the page, %d on the form: %v, want %q", c.onPage, c.onForm, doc.Warnings, want)
		}
	}
	noLimits(t, limitsDoc(t, &Extractor{}, build(10, 10), nil))

	// The files of a structure element that the page's content is in.
	tagged := func(n int) []byte {
		b := pdftest.New()
		spec := b.Add("<< /Type /Filespec /F (f.xml) /AFRelationship /Data >>")
		root := b.Reserve()
		el := b.Add(fmt.Sprintf("<< /Type /StructElem /S /P /P %d 0 R /K 0 /AF [%s] >>", root, strings.Repeat(fmt.Sprintf("%d 0 R ", spec), n)))
		b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /K [%d 0 R] /ParentTree << /Nums [0 [%d 0 R]] >> >>", el, el))
		d := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: "/P <</MCID 0>> BDC BT /F1 12 Tf 72 700 Td (tagged) Tj ET EMC", Extra: "/StructParents 0"})
		catalog(d, fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root))
		return d.Bytes()
	}
	doc := limitsDoc(t, &Extractor{}, tagged(maxAttachments+2), nil)
	if want := fmt.Sprintf("attached files past %d were not read (2 files)", maxAttachments); !limitIn(doc.Warnings, want) {
		t.Errorf("structure: %v, want %q", doc.Warnings, want)
	}
	noLimits(t, limitsDoc(t, &Extractor{}, tagged(10), nil))
}
