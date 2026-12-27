// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The elements of an XPS page that name a resource outside the package
// are counted by part, as the document type declarations are, and no
// more is kept of a part than its count
// (TestXPSExternalsKeepACountByPart looks at what is kept). The count
// the document gives is what it was (TestXPSExternalCount has a part
// that pages share).
func TestXPSExternalsAreCountedByPart(t *testing.T) {
	const n = 20000
	read := func(source string) *gofastcore.Document {
		data := xpstest.Document(xpstest.XPS, xpstest.OutsidePage(n, source)).Bytes()
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: 1})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	// Images that the package does not have are no places outside it.
	if _, ok := warning(read("/Resources/missing/a.png").Warnings, gofastcore.WarnInputExternalReference); ok {
		t.Error("images the package does not have are said to be outside it")
	}
	doc := read("http://example.com/a.png")
	want := gofastcore.ExternalReferenceMessage(n, "resources outside the package")
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok || w.Message != want {
		t.Errorf("%d elements: %q, want %q", n, w.Message, want)
	}
	if len(doc.Parts) != 1 || !strings.Contains(doc.Parts[0].Text(), "Text.") {
		t.Error("the page is not read")
	}
}
