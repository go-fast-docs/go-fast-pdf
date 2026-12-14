package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The document type declarations with an internal subset passed over in
// a part are counted, and no more is kept of a part than its count: a
// place was kept for each, twice over (the page's list, the document's
// set), so that a declaration of 16 bytes in a page cost some 370 bytes
// of memory, and a file of 8,516 bytes with 200,000 of them 75.7 MiB.
// The count the document gives is what it was.
func TestXPSDoctypesAreCountedByPart(t *testing.T) {
	const n = 20000
	read := func(decl string, where string) (*gofastcore.Document, uint64) {
		body := strings.Repeat(decl, n)
		page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "Text.", ""))
		if where == "page" {
			page = xpstest.Page(xpstest.XPS, 816, 1056, body+xpstest.Glyphs(96, 120, 16, "Text.", ""))
		}
		pkg := xpstest.Document(xpstest.XPS, page)
		if where == "document" {
			pkg.Add("Documents/1/FixedDoc.fdoc", []byte(fmt.Sprintf(`<FixedDocument xmlns="%s">%s<PageContent Source="Pages/1.fpage"/></FixedDocument>`, xpstest.XPS, body)))
		}
		data := pkg.Bytes()
		// The least of several readings: the windows the parts are read
		// through are pooled, and a reading that finds the pool empty
		// allocates them.
		var doc *gofastcore.Document
		least := ^uint64(0)
		for range 6 {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			d, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: 1})
			runtime.ReadMemStats(&after)
			if err != nil {
				t.Fatal(err)
			}
			doc, least = d, min(least, after.TotalAlloc-before.TotalAlloc)
		}
		return doc, least
	}
	for _, where := range []string{"page", "document"} {
		// The same part with declarations that have no internal subset,
		// which are passed over and not counted: what reading the part
		// allocates without the count.
		plain, base := read("<!DOCTYPE a    >", where)
		for _, w := range plain.Warnings {
			if strings.Contains(w.Message, "internal subset") {
				t.Errorf("%s: declarations with no internal subset: %s", where, w.Message)
			}
		}
		doc, got := read("<!DOCTYPE a [ ]>", where)
		want := fmt.Sprintf("%d document type declarations with an internal subset passed over", n)
		said := false
		for _, w := range doc.Warnings {
			said = said || w.Code == gofastcore.WarnInputRepaired && strings.Contains(w.Message, want)
		}
		if !said {
			t.Errorf("%s: no input.repaired with %q in %v", where, want, doc.Warnings)
		}
		if len(doc.Parts) != 1 || !strings.Contains(doc.Parts[0].Text(), "Text.") {
			t.Errorf("%s: the page is not read", where)
		}
		// 8 bytes a declaration would be 160,000 bytes: a count takes
		// none, and a place for each took over 100 times that.
		t.Logf("%s: %d declarations: %d bytes allocated, %d without an internal subset", where, n, got, base)
		// Not under the race detector, which changes what is allocated
		// (pdftest.RaceEnabled): the count above is checked there too.
		if !pdftest.RaceEnabled && got > base+160000 {
			t.Errorf("%s: %d declarations with an internal subset allocate %d bytes, and %d with none: %d bytes each", where, n, got, base, (got-base)/n)
		}
	}
}

// A part that two pages read counts once, as it did by its places.
func TestXPSDoctypesOfASharedPartCountOnce(t *testing.T) {
	dict := `<ResourceDictionary xmlns="` + xpstest.XPS + `"><!DOCTYPE a [ ]><!DOCTYPE a [ ]><!DOCTYPE a [ ]></ResourceDictionary>`
	page := xpstest.Page(xpstest.XPS, 816, 1056, `<FixedPage.Resources><ResourceDictionary Source="/Resources/d.dict"/></FixedPage.Resources><!DOCTYPE a [ ]>`+xpstest.Glyphs(96, 120, 16, "Text.", ""))
	pkg := xpstest.Document(xpstest.XPS, page, page, page)
	pkg.Add("Resources/d.dict", []byte(dict))
	data := pkg.Bytes()
	for _, workers := range []int{1, 3} {
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		// Three in the dictionary, and one in each of the three pages.
		const want = "6 document type declarations with an internal subset passed over"
		said := false
		for _, w := range doc.Warnings {
			said = said || strings.Contains(w.Message, want)
		}
		if !said {
			t.Errorf("%d workers: no %q in %v", workers, want, doc.Warnings)
		}
	}
}
