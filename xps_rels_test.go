// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// xpsRels is a relationships part holding the relationships given.
func xpsRels(rels ...string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		strings.Join(rels, "") + `</Relationships>`)
}

// xpsRel is a relationship of the type kind of XPS to target.
func xpsRel(id, kind, target string) string {
	return fmt.Sprintf(`<Relationship Id="%s" Type="%s/%s" Target="%s"/>`, id, xpstest.XPS, kind, target)
}

// xpsOutlined is a package of one page whose fixed document has an
// outline of one entry, "The Book", named by the relationships rels.
func xpsOutlined(rels []byte) *xpstest.Package {
	page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "The text of the page.", ""))
	pkg := xpsStructured([]string{page}, nil, `<OutlineEntry OutlineLevel="1" Description="The Book" OutlineTarget="../FixedDoc.fdoc#1"/>`, nil)
	return pkg.Add("Documents/1/_rels/FixedDoc.fdoc.rels", rels)
}

// TestXPSFixedDocumentRels: the relationships of a fixed document, which
// name its outline and its signature definitions, are read to a damage or
// to the limit on decompressed bytes, what they name before it is kept,
// and the damage (input.stream_damaged, a warning) or the cut
// (limit.exceeded, an error) is said. Before, an error reading them was
// dropped: what they named was not read, and nothing was said.
func TestXPSFixedDocumentRels(t *testing.T) {
	const damagedSaid = "the relationships of 1 fixed document cannot be read to their end; an outline or signature definitions named after the damage are not read"
	structure := xpsRel("R1", "documentstructure", "Structure/DocStructure.struct")
	other := `<Relationship Id="R0" Type="http://example.com/other" Target="/Other.xml"/>`
	broken := `<Relationship Id="R9" = "x"/>` // a syntax error the scanner stops at

	damaged := func(t *testing.T, doc *gofastcore.Document) {
		t.Helper()
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); strings.Join(got, "\n") != "warning: "+damagedSaid {
			t.Errorf("input.stream_damaged: %q", got)
		}
		wantBlocks(t, &doc.Parts[0], "paragraph: The text of the page.")
	}

	t.Run("damaged before the outline", func(t *testing.T) {
		doc := xpsExtract(t, nil, xpsOutlined(xpsRels(other, broken, structure)).Bytes())
		damaged(t, doc)
		if len(doc.Outline) != 0 {
			t.Errorf("outline %+v", doc.Outline)
		}
	})

	t.Run("damaged after the outline", func(t *testing.T) {
		// What the relationships name before the damage is read.
		doc := xpsExtract(t, nil, xpsOutlined(xpsRels(other, structure, broken)).Bytes())
		damaged(t, doc)
		if len(doc.Outline) != 1 || doc.Outline[0].Title != "The Book" {
			t.Errorf("outline %+v", doc.Outline)
		}
	})

	t.Run("not damaged", func(t *testing.T) {
		doc := xpsExtract(t, nil, xpsOutlined(xpsRels(other, structure)).Bytes())
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 0 {
			t.Errorf("input.stream_damaged: %q", got)
		}
		if len(doc.Outline) != 1 {
			t.Errorf("outline %+v", doc.Outline)
		}
	})

	t.Run("cut by the limit", func(t *testing.T) {
		// A comment of 1 MiB before the outline's relationship, and a
		// limit of 512 KiB: the parts read before the relationships take
		// a few KiB, so the limit is reached in the comment.
		rels := xpsRels(other, "<!--"+strings.Repeat("x", 1<<20)+"-->", structure)
		pkg := xpsOutlined(rels)
		for _, workers := range []int{1, 4} {
			doc := xpsExtract(t, &gofastcore.Options{Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: 512 << 10}}, pkg.Bytes())
			want := gofastcore.DecodeLimitMessage("the relationships of 1 fixed document are read as far as the limit goes; an outline or signature definitions named after that are not read")
			if m, ok := xpsLimit(doc.Warnings, "the relationships of"); !ok || m != want {
				t.Errorf("workers %d: limit.exceeded %q, want %q", workers, m, want)
			}
			for _, w := range withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged) {
				if strings.Contains(w, "relationships") {
					t.Errorf("workers %d: a cut said as damage: %q", workers, w)
				}
			}
			if len(doc.Outline) != 0 {
				t.Errorf("workers %d: outline %+v", workers, doc.Outline)
			}
		}
	})
}

// TestXPSPageRelsDamaged: the relationships of a page, which name its
// story fragments, are read by the reader of the page; when they break
// off before naming them, the page says so (input.stream_damaged). Before,
// the error was dropped and nothing was said.
func TestXPSPageRelsDamaged(t *testing.T) {
	page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "The first paragraph.", `Name="p1"`))
	frag := `<StoryFragment FragmentType="Content"><SectionStructure><ParagraphStructure><NamedElement NameReference="p1"/></ParagraphStructure></SectionStructure></StoryFragment>`
	pkg := xpsStructured([]string{page}, nil, "", []string{frag})
	pkg.Add("Documents/1/Pages/_rels/1.fpage.rels", xpsRels(`<Relationship Id="R9" = "x"/>`, xpsRel("R1", "storyfragments", "/Documents/1/Structure/Fragments/1.frag")))
	doc := xpsExtract(t, nil, pkg.Bytes())
	want := "warning: the relationships of the page cannot be read to their end; story fragments named after the damage are not read"
	if got := withCode(doc.Parts[0].Warnings, gofastcore.WarnInputStreamDamaged); strings.Join(got, "\n") != want {
		t.Errorf("input.stream_damaged: %q, want %q", got, want)
	}
	wantBlocks(t, &doc.Parts[0], "paragraph: The first paragraph.")
}

// TestXPSCorePropertiesDamaged: the core properties are read to a damage,
// and the damage is said. Before, the error was dropped: the properties
// after it were lost, and nothing was said.
func TestXPSCorePropertiesDamaged(t *testing.T) {
	page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "The text of the page.", ""))
	pkg := xpstest.Document(xpstest.XPS, page)
	pkg.Add("docProps/core.xml", []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
		`<dc:title>The title</dc:title><dc:creator = "x"/><dc:subject>Not read</dc:subject></cp:coreProperties>`))
	doc := xpsExtract(t, nil, pkg.Bytes())
	want := "warning: the part that holds the core properties of the document is damaged; the properties after the damage are not read"
	if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); strings.Join(got, "\n") != want {
		t.Errorf("input.stream_damaged: %q, want %q", got, want)
	}
	if doc.Metadata.Title != "The title" || doc.Metadata.Subject != "" {
		t.Errorf("title %q, subject %q", doc.Metadata.Title, doc.Metadata.Subject)
	}
}

// relsDoctype puts xpsDoctype before the root element of the part name,
// after its XML declaration if it has one.
func relsDoctype(pkg *xpstest.Package, name string) *xpstest.Package {
	data := string(pkg.Get(name))
	i := 0
	if strings.HasPrefix(data, "<?xml") {
		i = strings.Index(data, "?>") + len("?>")
	}
	return pkg.Add(name, []byte(data[:i]+xpsDoctype+data[i:]))
}

// xpsContentTypes is a table of content types for the parts of
// xpstest.Document, with before put before its root element.
func xpsContentTypes(before string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + before + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	for _, d := range [][2]string{
		{"rels", "application/vnd.openxmlformats-package.relationships+xml"},
		{"fdseq", "application/vnd.ms-package.xps-fixeddocumentsequence+xml"},
		{"fdoc", "application/vnd.ms-package.xps-fixeddocument+xml"},
		{"fpage", "application/vnd.ms-package.xps-fixedpage+xml"},
		{"odttf", "application/vnd.ms-package.obfuscated-opentype"},
		{"xml", "application/vnd.openxmlformats-package.core-properties+xml"},
		{"struct", "application/vnd.ms-package.xps-documentstructure+xml"},
		{"frag", "application/vnd.ms-package.xps-storyfragments+xml"},
	} {
		fmt.Fprintf(&b, `<Default Extension="%s" ContentType="%s"/>`, d[0], d[1])
	}
	b.WriteString(`</Types>`)
	return []byte(b.String())
}

// TestXPSPackageDoctype: a document type declaration with an internal
// subset in the table of content types or a relationships part, which
// go-fast-core's package reads itself, is passed over and the part read
// on (go-fast-core v0.6.4); the package's count is added to the
// reader's own, each part once, in the document's one input.repaired.
// Before, such a declaration in the table stopped the document from being
// read at all, and one in the relationships of a fixed document lost
// what they named, with nothing said.
func TestXPSPackageDoctype(t *testing.T) {
	text := xpstest.Glyphs(96, 120, 16, "The text of the page.", "")
	page := xpstest.Page(xpstest.XPS, 816, 1056, text)
	repaired := func(t *testing.T, doc *gofastcore.Document, n int) {
		t.Helper()
		want := []string{"warning: " + xmlscan.InternalSubsetMessage(n)}
		if got := withCode(doc.Warnings, gofastcore.WarnInputRepaired); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("input.repaired: %q, want %q", got, want)
		}
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 0 {
			t.Errorf("input.stream_damaged: %q", got)
		}
		wantBlocks(t, &doc.Parts[0], "paragraph: The text of the page.")
	}

	t.Run("the table, the package's and a fixed document's relationships, and a page", func(t *testing.T) {
		pkg := xpsStructured([]string{page}, nil, `<OutlineEntry OutlineLevel="1" Description="The Book" OutlineTarget="../FixedDoc.fdoc#1"/>`, nil)
		pkg.Add("[Content_Types].xml", xpsContentTypes(xpsDoctype))
		withDoctype(pkg, "Documents/1/Pages/1.fpage")
		relsDoctype(relsDoctype(pkg, "_rels/.rels"), "Documents/1/_rels/FixedDoc.fdoc.rels")
		doc := xpsExtract(t, nil, pkg.Bytes())
		repaired(t, doc, 4)
		if len(doc.Outline) != 1 || doc.Outline[0].Title != "The Book" {
			t.Errorf("outline %+v", doc.Outline)
		}
	})

	t.Run("the table only", func(t *testing.T) {
		pkg := xpstest.Document(xpstest.XPS, page).Add("[Content_Types].xml", xpsContentTypes(xpsDoctype))
		repaired(t, xpsExtract(t, nil, pkg.Bytes()), 1)
	})

	t.Run("a part the package and the reader both read", func(t *testing.T) {
		// A made-up package names the relationships part of its fixed
		// document as a page too, a FixedPage that holds a relationship:
		// the package reads it as relationships and the reader as a
		// page. The declaration in it counts once.
		pkg := xpstest.Document(xpstest.XPS, page)
		pkg.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"><PageContent Source="Pages/1.fpage"/><PageContent Source="_rels/FixedDoc.fdoc.rels"/></FixedDocument>`))
		both := strings.Replace(page, "<Glyphs", `<r:Relationship xmlns:r="http://schemas.openxmlformats.org/package/2006/relationships" Id="R0" Type="http://example.com/other" Target="/Other.xml"/><Glyphs`, 1)
		pkg.Add("Documents/1/_rels/FixedDoc.fdoc.rels", []byte(xpsDoctype+both))
		doc := xpsExtract(t, nil, pkg.Bytes())
		if len(doc.Parts) != 2 {
			t.Fatalf("%d parts", len(doc.Parts))
		}
		wantBlocks(t, &doc.Parts[1], "paragraph: The text of the page.")
		want := []string{"warning: " + xmlscan.InternalSubsetMessage(1)}
		if got := withCode(doc.Warnings, gofastcore.WarnInputRepaired); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("input.repaired: %q, want %q", got, want)
		}
	})
}

// TestDoctypeLiteralWithLessThan: a document type declaration whose
// system identifier holds a "<", which XML allows, followed by an
// internal subset, in a page of an XPS document and in the metadata
// packet of a PDF: the declaration is read to its end and passed over,
// and what follows it is read (go-fast-core v0.6.4, D9). Before, the
// scanner ended the declaration at the "<" and read the rest of it as
// markup: the page was not read past it (input.stream_damaged), and the
// metadata was lost.
func TestDoctypeLiteralWithLessThan(t *testing.T) {
	const dtd = `<!DOCTYPE x SYSTEM "a<b>" [<!ENTITY e "entity text">]>`

	t.Run("XPS page", func(t *testing.T) {
		g := xpstest.Glyphs
		body := strings.Replace(g(96, 120, 16, "Before QQQ after.", ""), "QQQ", "&e;", 1)
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, body))
		pkg.Add("Documents/1/Pages/1.fpage", append([]byte(dtd), pkg.Get("Documents/1/Pages/1.fpage")...))
		doc := xpsExtract(t, nil, pkg.Bytes())
		if xpsWarned(doc.Warnings, gofastcore.WarnInputStreamDamaged) || xpsWarned(doc.Parts[0].Warnings, gofastcore.WarnInputStreamDamaged) {
			t.Errorf("damaged: %+v %+v", doc.Warnings, doc.Parts[0].Warnings)
		}
		wantBlocks(t, &doc.Parts[0], "paragraph: Before &e; after.")
		if got, want := withCode(doc.Warnings, gofastcore.WarnInputRepaired), []string{"warning: " + xmlscan.InternalSubsetMessage(1)}; strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("document: %q, want %q", got, want)
		}
		if got, want := withCode(doc.Parts[0].Warnings, gofastcore.WarnInputRepaired), []string{"warning: " + xpsMalformedSaid(xmlscan.RuleEntity)}; strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("page: %q, want %q", got, want)
		}
	})

	t.Run("XMP packet", func(t *testing.T) {
		body := `<d:title><rdf:Alt><rdf:li>A &e; title</rdf:li></rdf:Alt></d:title>`
		d := xmpDoc("", "")
		d.Objects[0] = pdftest.Stream("/Type /Metadata /Subtype /XML", strings.Replace(xmpPacket(body), "<x:xmpmeta", dtd+"\n<x:xmpmeta", 1))
		doc := mustExtract(t, d.bytes(), nil)
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 0 {
			t.Errorf("input.stream_damaged: %q", got)
		}
		if doc.Metadata.Title != "A &e; title" {
			t.Errorf("title %q", doc.Metadata.Title)
		}
		want := "warning: the XMP metadata: " + xmlscan.InternalSubsetMessage(1) + "; " + xpsMalformedSaid(xmlscan.RuleEntity)
		if got := withCode(doc.Warnings, gofastcore.WarnInputRepaired); strings.Join(got, "\n") != want {
			t.Errorf("input.repaired: %q, want %q", got, want)
		}
	})
}

// TestXPSDocumentPartsCutByLimit: the outline, the core properties and
// the signature definitions of an XPS document cut by the limit on
// decompressed bytes are said as limit.exceeded, an error, and not as
// damage. Before, the outline and the signature definitions so cut were
// said to be damaged (input.stream_damaged, a warning), and the core
// properties' cut was dropped, with nothing said.
func TestXPSDocumentPartsCutByLimit(t *testing.T) {
	pad := "<!--" + strings.Repeat("x", 1<<20) + "-->"
	page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "The text of the page.", ""))
	limited := &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: 512 << 10}}
	noDamage := func(t *testing.T, doc *gofastcore.Document) {
		t.Helper()
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 0 {
			t.Errorf("a cut said as damage: %q", got)
		}
	}

	t.Run("outline", func(t *testing.T) {
		pkg := xpsStructured([]string{page}, nil, pad+`<OutlineEntry OutlineLevel="1" Description="The Book" OutlineTarget="../FixedDoc.fdoc#1"/>`, nil)
		doc := xpsExtract(t, limited, pkg.Bytes())
		want := gofastcore.DecodeLimitMessage("the outline of the document is read as far as the limit goes; the entries after that are not read")
		if m, ok := xpsLimit(doc.Warnings, "the outline of the document"); !ok || m != want {
			t.Errorf("limit.exceeded %q, want %q", m, want)
		}
		noDamage(t, doc)
		if len(doc.Outline) != 0 {
			t.Errorf("outline %+v", doc.Outline)
		}
	})

	t.Run("core properties", func(t *testing.T) {
		pkg := xpstest.Document(xpstest.XPS, page)
		pkg.Add("docProps/core.xml", []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
			`<dc:title>The title</dc:title>`+pad+`<dc:subject>Not read</dc:subject></cp:coreProperties>`))
		doc := xpsExtract(t, limited, pkg.Bytes())
		want := gofastcore.DecodeLimitMessage("the core properties of the document are read as far as the limit goes; the properties after that are not read")
		if m, ok := xpsLimit(doc.Warnings, "the core properties"); !ok || m != want {
			t.Errorf("limit.exceeded %q, want %q", m, want)
		}
		noDamage(t, doc)
		if doc.Metadata.Title != "The title" || doc.Metadata.Subject != "" {
			t.Errorf("title %q, subject %q", doc.Metadata.Title, doc.Metadata.Subject)
		}
	})

	t.Run("signature definitions", func(t *testing.T) {
		pkg := xpstest.Document(xpstest.XPS, page)
		pkg.Add("Documents/1/_rels/FixedDoc.fdoc.rels", xpsRels(xpsRel("R1", "signature-definitions", "Signatures/defs.xml")))
		pkg.Add("Documents/1/Signatures/defs.xml", []byte(`<SignatureDefinitions xmlns="`+xpstest.XPS+`/signature-definitions">`+pad+
			`<SignatureDefinition><Intent>Agreed.</Intent></SignatureDefinition></SignatureDefinitions>`))
		doc := xpsExtract(t, limited, pkg.Bytes())
		want := gofastcore.DecodeLimitMessage("the signature definitions of the document are read as far as the limit goes; what stands after that is not read")
		if m, ok := xpsLimit(doc.Warnings, "the signature definitions"); !ok || m != want {
			t.Errorf("limit.exceeded %q, want %q", m, want)
		}
		noDamage(t, doc)
	})
}
