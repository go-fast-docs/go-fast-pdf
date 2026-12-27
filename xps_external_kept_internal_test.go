// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// What is kept of the elements of an XPS page that name a resource
// outside the package is a count for the part, and no place for each
// element: 20,000 of them left 20,000 places in the set of the
// document. The test looks at what the file holds once the page is
// read; it measured the bytes that the whole process allocated while
// the page was read, which any other goroutine adds to.
func TestXPSExternalsKeepACountByPart(t *testing.T) {
	const n = 20000
	data := xpstest.Document(xpstest.XPS, xpstest.OutsidePage(n, "http://example.com/a.png")).Bytes()
	f, err := OpenBytes(data, &gofastcore.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	page, err := f.Page(1)
	if err != nil {
		t.Fatal(err)
	}
	part, err := page.Part()
	if err != nil || !strings.Contains(part.Text(), "Text.") {
		t.Fatalf("the page is not read: %v", err)
	}
	f.externalMu.Lock()
	places, parts, counted := len(f.external), len(f.outside), 0
	for _, c := range f.outside {
		counted += c.N
	}
	f.externalMu.Unlock()
	if places != 0 || parts != 1 || counted != n {
		t.Errorf("%d elements: %d places kept and %d parts with %d counted; want no place, and one part with all of them counted", n, places, parts, counted)
	}
}
