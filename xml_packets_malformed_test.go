// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestXMLPacketsMalformed: what the metadata packet (XMP) and the packets
// of an XFA form break of the rules of XML is read as written, or
// leniently, and said in the document's one input.repaired, at severity
// warning, in go-fast-core's words, named by what was read; a packet read
// twice (the template and the data of one XDP document) counts once.
func TestXMLPacketsMalformed(t *testing.T) {
	said := func(t *testing.T, d synthDoc) (string, *gofastcore.Document) {
		t.Helper()
		doc := mustExtract(t, d.bytes(), nil)
		var got []string
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputRepaired {
				got = append(got, w.Message)
				if w.Severity != gofastcore.SeverityWarning {
					t.Errorf("severity %v", w.Severity)
				}
			}
		}
		if len(got) > 1 {
			t.Errorf("input.repaired more than once: %q", got)
		}
		return strings.Join(got, "|"), doc
	}

	xmp := xmpDoc(`<d:title><rdf:Alt><rdf:li xml:lang="x-default" xml:lang="fr">A title ]]> here</rdf:li></rdf:Alt></d:title>`, "")
	got, doc := said(t, xmp)
	if want := `the XMP metadata: 2 places break the rules of XML, read as written: 1 "]]>" in text, 1 attribute given twice in one tag`; got != want {
		t.Errorf("XMP: %q\nwant %q", got, want)
	}
	if doc.Metadata.Title != "A title ]]> here" {
		t.Errorf("title %q", doc.Metadata.Title)
	}

	lenient := xmpDoc(`<d:title><rdf:Alt><rdf:li>A title</rdf:Alt></d:title>`, "")
	if got, _ := said(t, lenient); got != "the XMP metadata: 1 place where the markup is not well formed read leniently (for example, an end tag that does not match the element open)" {
		t.Errorf("lenient: %q", got)
	}

	datasets := strings.Replace(xfaDatasets, `<zip>75001</zip>`, `<zip a="1" a="2">75001</zip>`, 1)
	template := strings.Replace(xfaTemplate, `<subform name="form1">`, `<subform name="form1"><script>x</script><!-- a -- b -->`, 1)
	xdp := `<?xml version="1.0" encoding="UTF-8"?><xdp:xdp xmlns:xdp="http://ns.adobe.com/xdp/">` + template + datasets + `</xdp:xdp>`
	form := synthDoc{
		Objects: []string{pdftest.Stream("", xdp)},
		Catalog: "/AcroForm << /Fields [] /XFA 1 0 R >>",
		Pages:   []synthPage{{Content: visibleLines}},
	}
	if got, _ := said(t, form); got != `the XFA form: 2 places break the rules of XML, read as written: 1 attribute given twice in one tag, 1 comment holding "--"` {
		t.Errorf("XFA, one XDP document: %q", got)
	}
	split := synthDoc{
		Objects: []string{pdftest.Stream("", template), pdftest.Stream("", datasets)},
		Catalog: "/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 1 0 R (datasets) 2 0 R] >>",
		Pages:   []synthPage{{Content: "BT /F1 12 Tf 72 700 Td (Please wait...) Tj ET"}},
	}
	if got, _ := said(t, split); got != `the XFA form: 2 places break the rules of XML, read as written: 1 attribute given twice in one tag, 1 comment holding "--"` {
		t.Errorf("XFA, two packets: %q", got)
	}

	for _, d := range []synthDoc{xmpDoc(`<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title>`, ""),
		{Objects: []string{pdftest.Stream("", xfaTemplate), pdftest.Stream("", xfaDatasets)},
			Catalog: "/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 1 0 R (datasets) 2 0 R] >>",
			Pages:   []synthPage{{Content: "BT /F1 12 Tf 72 700 Td (Please wait...) Tj ET"}}}} {
		if got, _ := said(t, d); got != "" {
			t.Errorf("well formed: %q", got)
		}
	}
}
