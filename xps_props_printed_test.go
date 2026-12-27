// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The core properties of an XPS document say when it was last printed
// (cp:lastPrinted) and what its identifier is (dc:identifier): both were
// dropped. They are kept in Metadata.Extra under the keys go-fast-ooxml
// keeps an Office document's under, "printed" and "identifier"; a
// lastPrinted that is not a date that can be read is kept as written and
// said, as the other dates are. cp:version is not read.
func TestXPSLastPrintedAndIdentifier(t *testing.T) {
	core := func(printed string) []byte {
		return []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/">` +
			`<dc:title>T</dc:title><dc:identifier>urn:uuid:1234</dc:identifier><cp:version>2.1</cp:version>` +
			`<cp:lastPrinted>` + printed + `</cp:lastPrinted><cp:revision>7</cp:revision></cp:coreProperties>`)
	}
	read := func(printed string) *gofastcore.Document {
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "Text.", "")))
		pkg.Add("docProps/core.xml", core(printed))
		return xpsExtract(t, nil, pkg.Bytes())
	}
	said := func(doc *gofastcore.Document) string {
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputRepaired && strings.Contains(w.Message, "lastPrinted") {
				if w.Severity != gofastcore.SeverityInfo {
					t.Errorf("%+v", w)
				}
				return w.Message
			}
		}
		return ""
	}
	doc := read(" 2026-03-01T09:21:44Z ")
	md := doc.Metadata
	if md.Extra["printed"] != "2026-03-01T09:21:44Z" || md.Extra["identifier"] != "urn:uuid:1234" || md.Extra["revision"] != "7" {
		t.Errorf("extra: %v", md.Extra)
	}
	if _, ok := md.Extra["version"]; ok || len(md.Extra) != 3 {
		t.Errorf("extra: %v", md.Extra)
	}
	if msg := said(doc); msg != "" {
		t.Errorf("a date that can be read: %s", msg)
	}
	doc = read("1 March 2026")
	if got := doc.Metadata.Extra["printed"]; got != "1 March 2026" {
		t.Errorf("printed: %q", got)
	}
	const want = `the cp:lastPrinted of the core properties is not a date that can be read; it is kept as written in Metadata.Extra["printed"]`
	if msg := said(doc); msg != want {
		t.Errorf("a date that cannot be read: %q", msg)
	}
	// None written: no key.
	doc = read("")
	if _, ok := doc.Metadata.Extra["printed"]; ok || said(doc) != "" {
		t.Errorf("no date: %v", doc.Metadata.Extra)
	}
}
