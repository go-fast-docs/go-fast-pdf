// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// What is kept of the document type declarations with an internal
// subset of an XPS part is a count for the part, and no place for each:
// 20,000 in a page left 20,000 places in the page's list and in the
// document's set, and as many in a FixedDocument part. The test looks
// at what the file and its document hold once the page is read; it
// measured the bytes that the whole process allocated while the page
// was read, which any other goroutine adds to, and which the collector
// moves.
func TestXPSDoctypesKeepACountByPart(t *testing.T) {
	const n = 20000
	for _, where := range []string{"page", "document"} {
		body := strings.Repeat("<!DOCTYPE a [ ]>", n)
		page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "Text.", ""))
		if where == "page" {
			page = xpstest.Page(xpstest.XPS, 816, 1056, body+xpstest.Glyphs(96, 120, 16, "Text.", ""))
		}
		pkg := xpstest.Document(xpstest.XPS, page)
		if where == "document" {
			pkg.Add("Documents/1/FixedDoc.fdoc", []byte(fmt.Sprintf(`<FixedDocument xmlns="%s">%s<PageContent Source="Pages/1.fpage"/></FixedDocument>`, xpstest.XPS, body)))
		}
		f, err := OpenBytes(pkg.Bytes(), &gofastcore.Options{Workers: 1})
		if err != nil {
			t.Fatal(err)
		}
		pg, err := f.Page(1)
		if err != nil {
			t.Fatal(err)
		}
		part, err := pg.Part()
		if err != nil || !strings.Contains(part.Text(), "Text.") {
			t.Fatalf("%s: the page is not read: %v", where, err)
		}
		// The page's counts, kept by the file, and the document's own,
		// of the parts it reads itself.
		f.externalMu.Lock()
		kept := f.doctypes
		f.externalMu.Unlock()
		if where == "document" {
			kept = f.x.Doctypes()
		}
		if len(kept) != 1 || kept.Total() != n {
			t.Errorf("%s: %d declarations: %d entries kept, %d counted; want one entry, for the part, with all of them counted", where, n, len(kept), kept.Total())
		}
		f.Close()
	}
}
