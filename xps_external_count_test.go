package gofastpdf_test

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The elements of an XPS page that name a resource outside the package
// are counted by part, as the document type declarations are, and no
// more is kept of a part than its count. Each was kept as a place of
// its own, three times over (the page's list and its set, the
// document's set), with no bound. The count the document gives is what
// it was (TestXPSExternalCount has a part that pages share).
func TestXPSExternalsAreCountedByPart(t *testing.T) {
	const n = 20000
	read := func(source string) (*gofastcore.Document, uint64) {
		brush := `<Path Data="M 0,0 L 9,0 L 9,9 Z"><Path.Fill><ImageBrush ImageSource="` + source + `" Viewbox="0,0,1,1" Viewport="0,0,1,1"/></Path.Fill></Path>`
		page := xpstest.Page(xpstest.XPS, 816, 1056, strings.Repeat(brush, n)+xpstest.Glyphs(96, 120, 16, "Text.", ""))
		data := xpstest.Document(xpstest.XPS, page).Bytes()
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
	// The same page with images that the package does not have, which
	// are no places outside it: what reading the page allocates without
	// the count. The names are as long.
	inside, base := read("/Resources/missing/a.png")
	if _, ok := warning(inside.Warnings, gofastcore.WarnInputExternalReference); ok {
		t.Errorf("images the package does not have: %v", inside.Warnings)
	}
	doc, got := read("http://example.com/a.png")
	want := gofastcore.ExternalReferenceMessage(n, "resources outside the package")
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok || w.Message != want {
		t.Errorf("%d elements: %q, want %q", n, w.Message, want)
	}
	if len(doc.Parts) != 1 || !strings.Contains(doc.Parts[0].Text(), "Text.") {
		t.Error("the page is not read")
	}
	t.Logf("%d elements: %d bytes allocated, %d for images the package does not have", n, got, base)
	// 8 bytes an element would be 160,000 bytes: a count takes none.
	// Not under the race detector, which changes what is allocated.
	if !pdftest.RaceEnabled && got > base+160000 {
		t.Errorf("%d elements that name a resource outside the package allocate %d bytes, and %d that name one the package does not have: %d bytes each", n, got, base, (int64(got)-int64(base))/n)
	}
}
