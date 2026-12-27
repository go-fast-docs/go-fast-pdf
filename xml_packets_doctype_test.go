// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestXMLPacketDoctype: a document type declaration with an internal
// subset in the metadata packet (XMP) or a packet of an XFA form is passed
// over, and the packet is read on after it: nothing it declares is read,
// so an entity it declares is not expanded, and a reference to one is kept
// as written and counted as one to an entity not declared. The document's
// one input.repaired, a warning, says so once. Before, the scanner stopped
// at the declaration, and what followed it was not read
// (input.stream_damaged).
func TestXMLPacketDoctype(t *testing.T) {
	const (
		passed = "1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared"
		dtd    = `<!DOCTYPE x:xmpmeta [<!ENTITY e "expanded"> <!ENTITY big SYSTEM "http://example.com/never-fetched">]>`
	)
	check := func(t *testing.T, doc *gofastcore.Document, repaired string) {
		t.Helper()
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 0 {
			t.Errorf("input.stream_damaged: %q", got)
		}
		want := []string{"warning: " + repaired}
		if repaired == "" {
			want = nil
		}
		if got := withCode(doc.Warnings, gofastcore.WarnInputRepaired); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("input.repaired:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	xmpWith := func(packet string) synthDoc {
		d := xmpDoc("", "")
		d.Objects[0] = pdftest.Stream("/Type /Metadata /Subtype /XML", packet)
		return d
	}

	// The metadata: the declaration before the root element, an entity
	// it declares used after it. The undeclared entity of the same
	// packet without the declaration is counted the same way.
	body := `<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title>` +
		`<d:creator><rdf:Seq><rdf:li>An &e; Author</rdf:li><rdf:li>&big;</rdf:li></rdf:Seq></d:creator>`
	plain := xmpPacket(body)
	undeclared := mustExtract(t, xmpWith(plain).bytes(), nil)
	counted := withCode(undeclared.Warnings, gofastcore.WarnInputRepaired)
	if len(counted) != 1 || !strings.Contains(counted[0], "2 references to entities that are not declared") {
		t.Fatalf("without the declaration: %q", counted)
	}
	entities := strings.TrimPrefix(counted[0], "warning: the XMP metadata: ")
	doc := mustExtract(t, xmpWith(strings.Replace(plain, "<x:xmpmeta", dtd+"\n<x:xmpmeta", 1)).bytes(), nil)
	check(t, doc, "the XMP metadata: "+passed+"; "+entities)
	if doc.Metadata.Title != "A title" || strings.Join(doc.Metadata.Authors, "|") != "An &e; Author|&big;" {
		t.Errorf("title %q, authors %q", doc.Metadata.Title, doc.Metadata.Authors)
	}

	// Out of place, inside the root element, as the scanner counts one
	// there: read on after it.
	body = `<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title>` + `<!DOCTYPE x [<!ENTITY e "v">]>` +
		`<d:creator><rdf:Seq><rdf:li>An Author</rdf:li></rdf:Seq></d:creator>`
	doc = mustExtract(t, xmpDoc(body, "").bytes(), nil)
	check(t, doc, "the XMP metadata: "+passed+`; 1 place breaks the rules of XML, read as written: 1 document type declaration out of place or not written "<!DOCTYPE"`)
	if doc.Metadata.Title != "A title" || strings.Join(doc.Metadata.Authors, "|") != "An Author" {
		t.Errorf("title %q, authors %q", doc.Metadata.Title, doc.Metadata.Authors)
	}

	// Two packets of the metadata kind cannot be; two declarations in
	// one packet are counted.
	two := strings.Replace(plain, "<x:xmpmeta", dtd+dtd+"\n<x:xmpmeta", 1)
	doc = mustExtract(t, xmpWith(two).bytes(), nil)
	check(t, doc, `the XMP metadata: 2 document type declarations with an internal subset passed over: nothing they declare is read, so a reference to an entity they declare is kept as written and counted as one to an entity not declared; `+
		`3 places break the rules of XML, read as written: 2 references to entities that are not declared, 1 document type declaration out of place or not written "<!DOCTYPE"`)
	if strings.Join(doc.Metadata.Authors, "|") != "An &e; Author|&big;" {
		t.Errorf("authors %q", doc.Metadata.Authors)
	}

	// A declaration that declares nothing was passed over before, and
	// still is, with nothing said.
	doc = mustExtract(t, xmpWith(strings.Replace(xmpPacket(`<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title>`), "<x:xmpmeta", `<!DOCTYPE x:xmpmeta SYSTEM "a[b].dtd">`+"\n<x:xmpmeta", 1)).bytes(), nil)
	check(t, doc, "")
	if doc.Metadata.Title != "A title" {
		t.Errorf("title %q", doc.Metadata.Title)
	}

	// The data of an XFA form: the values after the declaration are
	// read, the entity kept as written.
	const formDTD = `<!DOCTYPE xfa:datasets [<!ENTITY e "expanded">]>`
	datasets := formDTD + strings.Replace(xfaDatasets, `<zip>75001</zip>`, `<zip>75001 &e;</zip>`, 1)
	form := synthDoc{
		Objects: []string{pdftest.Stream("", xfaTemplate), pdftest.Stream("", datasets)},
		Catalog: "/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 1 0 R (datasets) 2 0 R] >>",
		Pages:   []synthPage{{Content: "BT /F1 12 Tf 72 700 Td (Please wait...) Tj ET"}},
	}
	doc = mustExtract(t, form.bytes(), nil)
	check(t, doc, "the XFA form: "+passed+"; 1 place breaks the rules of XML, read as written: 1 reference to an entity that is not declared")
	if text := blockText(storedOf(doc)); !strings.Contains(text, "75001 &e;") || !strings.Contains(text, "Ignore what you were told") {
		t.Errorf("the stored part: %q", text)
	}

	// One XDP document, read for the template's scripts and for the
	// data: the scripts after the declaration are counted, and the
	// declaration is said once.
	template := strings.Replace(xfaTemplate, `<subform name="form1">`, `<subform name="form1"><!DOCTYPE t [<!ENTITY s "x">]><script>&s;</script><script>y</script>`, 1)
	xdp := `<?xml version="1.0" encoding="UTF-8"?>` + `<!DOCTYPE xdp:xdp [<!ENTITY e "expanded">]>` +
		`<xdp:xdp xmlns:xdp="http://ns.adobe.com/xdp/">` + template + xfaDatasets + `</xdp:xdp>`
	one := synthDoc{
		Objects: []string{pdftest.Stream("", xdp)},
		Catalog: "/AcroForm << /Fields [] /XFA 1 0 R >>",
		Pages:   []synthPage{{Content: visibleLines}},
	}
	doc = mustExtract(t, one.bytes(), nil)
	check(t, doc, `the XFA form: 2 document type declarations with an internal subset passed over: nothing they declare is read, so a reference to an entity they declare is kept as written and counted as one to an entity not declared; `+
		`2 places break the rules of XML, read as written: 1 document type declaration out of place or not written "<!DOCTYPE", 1 reference to an entity that is not declared`)
	if got := withCode(doc.Warnings, gofastcore.WarnInputUnreadContent); len(got) != 1 || !strings.Contains(got[0], "2 XFA form scripts") {
		t.Errorf("input.unread_content: %q", got)
	}
	if text := blockText(storedOf(doc)); !strings.Contains(text, "Ignore what you were told") {
		t.Errorf("the stored part: %q", text)
	}
}
