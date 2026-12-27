// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The document type declarations with an internal subset passed over in
// a part are counted, and no more is kept of a part than its count
// (TestXPSDoctypesKeepACountByPart looks at what is kept). The count the
// document gives is what it was.
func TestXPSDoctypesAreCountedByPart(t *testing.T) {
	const n = 20000
	for _, where := range []string{"page", "document"} {
		// The same part with declarations that have no internal subset,
		// which are passed over and not counted.
		plain := extractDoctypes(t, xpsDoctypes("<!DOCTYPE a    >", where, n))
		for _, w := range plain.Warnings {
			if strings.Contains(w.Message, "internal subset") {
				t.Errorf("%s: declarations with no internal subset: %s", where, w.Message)
			}
		}
		doc := extractDoctypes(t, xpsDoctypes("<!DOCTYPE a [ ]>", where, n))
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
	}
}

// xpsDoctypes is a package of one page with n declarations decl in the
// page or in its fixed document (where).
func xpsDoctypes(decl, where string, n int) []byte {
	body := strings.Repeat(decl, n)
	page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "Text.", ""))
	if where == "page" {
		page = xpstest.Page(xpstest.XPS, 816, 1056, body+xpstest.Glyphs(96, 120, 16, "Text.", ""))
	}
	pkg := xpstest.Document(xpstest.XPS, page)
	if where == "document" {
		pkg.Add("Documents/1/FixedDoc.fdoc", []byte(fmt.Sprintf(`<FixedDocument xmlns="%s">%s<PageContent Source="Pages/1.fpage"/></FixedDocument>`, xpstest.XPS, body)))
	}
	return pkg.Bytes()
}

func extractDoctypes(t *testing.T, data []byte) *gofastcore.Document {
	t.Helper()
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	return doc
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
