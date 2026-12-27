// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// xpsDoctype is a document type declaration with an internal subset,
// which declares an entity that the markup after it uses.
const xpsDoctype = `<!DOCTYPE x [<!ENTITY e "entity text">]>`

// xpsDoctypeSaid is what the document's input.repaired says of n such
// declarations passed over.
func xpsDoctypeSaid(n int) string {
	if n == 1 {
		return "1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared"
	}
	return fmt.Sprintf("%d document type declarations with an internal subset passed over: nothing they declare is read, so a reference to an entity they declare is kept as written and counted as one to an entity not declared", n)
}

// xpsMalformedSaid is go-fast-core's wording of the places that break
// the rules given, one each.
func xpsMalformedSaid(rules ...xmlscan.Rule) string {
	var m xmlscan.Malformed
	for _, r := range rules {
		m[r]++
	}
	return m.Message()
}

// withDoctype puts xpsDoctype before the root element of the part name.
func withDoctype(pkg *xpstest.Package, name string) *xpstest.Package {
	return pkg.Add(name, append([]byte(xpsDoctype), pkg.Get(name)...))
}

// TestXPSDoctype: a document type declaration with an internal subset in
// a part of an XPS document is passed over, and the part is read on
// after it: nothing it declares is read, so a reference to an entity it
// declares is kept as written and counted as one to an entity not
// declared (on the page for a page's parts, on the document for the
// others), and the document's one input.repaired says how many were
// passed over, each once however many pages read its part. Before, the
// scanner stopped at it (xmlscan.ErrDTD): a page was read to there, with
// input.stream_damaged; a document whose sequence, document or page list
// held one was not read at all; the core properties, the outline and the
// story fragments after one were lost.
func TestXPSDoctype(t *testing.T) {
	g := xpstest.Glyphs
	// The text of a page that uses the entity.
	entity := strings.Replace(g(96, 120, 16, "Before QQQ after.", ""), "QQQ", "&e;", 1)
	page := func(body string) string { return xpstest.Page(xpstest.XPS, 816, 1056, body) }
	text := g(96, 120, 16, "The text of the page.", "")
	repairedOf := func(ws []gofastcore.Warning) string {
		w, ok := warning(ws, gofastcore.WarnInputRepaired)
		if !ok {
			return ""
		}
		if w.Severity != gofastcore.SeverityWarning {
			t.Errorf("input.repaired at %v", w.Severity)
		}
		return w.Message
	}
	notDamaged := func(t *testing.T, doc *gofastcore.Document) {
		t.Helper()
		if xpsWarned(doc.Warnings, gofastcore.WarnInputStreamDamaged) {
			t.Errorf("document: %+v", doc.Warnings)
		}
		for i := range doc.Parts {
			if xpsWarned(doc.Parts[i].Warnings, gofastcore.WarnInputStreamDamaged) {
				t.Errorf("part %d: %+v", i+1, doc.Parts[i].Warnings)
			}
		}
	}

	t.Run("page", func(t *testing.T) {
		pkg := withDoctype(xpstest.Document(xpstest.XPS, page(entity)), "Documents/1/Pages/1.fpage")
		doc := xpsExtract(t, nil, pkg.Bytes())
		notDamaged(t, doc)
		wantBlocks(t, &doc.Parts[0], "paragraph: Before &e; after.")
		if got, want := repairedOf(doc.Parts[0].Warnings), xpsMalformedSaid(xmlscan.RuleEntity); got != want {
			t.Errorf("page: %q, want %q", got, want)
		}
		if got, want := repairedOf(doc.Warnings), xpsDoctypeSaid(1); got != want {
			t.Errorf("document: %q, want %q", got, want)
		}
	})

	t.Run("inside the root element", func(t *testing.T) {
		doc := xpsDoc(t, nil, xpsDoctype+text)
		notDamaged(t, doc)
		wantBlocks(t, &doc.Parts[0], "paragraph: The text of the page.")
		if got, want := repairedOf(doc.Parts[0].Warnings), xpsMalformedSaid(xmlscan.RuleDoctype); got != want {
			t.Errorf("page: %q, want %q", got, want)
		}
		if got, want := repairedOf(doc.Warnings), xpsDoctypeSaid(1); got != want {
			t.Errorf("document: %q, want %q", got, want)
		}
	})

	t.Run("the parts that list the pages", func(t *testing.T) {
		pkg := xpstest.Document(xpstest.XPS, page(text))
		withDoctype(withDoctype(pkg, "FixedDocSeq.fdseq"), "Documents/1/FixedDoc.fdoc")
		doc := xpsExtract(t, nil, pkg.Bytes())
		notDamaged(t, doc)
		wantBlocks(t, &doc.Parts[0], "paragraph: The text of the page.")
		if got, want := repairedOf(doc.Warnings), xpsDoctypeSaid(2); got != want {
			t.Errorf("document: %q, want %q", got, want)
		}
	})

	t.Run("core properties", func(t *testing.T) {
		pkg := xpstest.Document(xpstest.XPS, page(text))
		pkg.Add("docProps/core.xml", []byte(xpsDoctype+`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
			`<dc:title>The &e; title</dc:title></cp:coreProperties>`))
		doc := xpsExtract(t, nil, pkg.Bytes())
		notDamaged(t, doc)
		if doc.Metadata.Title != "The &e; title" {
			t.Errorf("title %q", doc.Metadata.Title)
		}
		if got, want := repairedOf(doc.Warnings), xpsDoctypeSaid(1)+"; "+xpsMalformedSaid(xmlscan.RuleEntity); got != want {
			t.Errorf("document: %q, want %q", got, want)
		}
	})

	t.Run("a dictionary two pages share", func(t *testing.T) {
		dict := xpsDoctype + `<ResourceDictionary xmlns="` + xpstest.XPS + `" xmlns:x="` + xpstest.XPS + `/resourcedictionary-key">` +
			`<SolidColorBrush x:Key="red" Color="#FFFF0000"/></ResourceDictionary>`
		shared := page(`<FixedPage.Resources><ResourceDictionary Source="/Resources/shared.dict"/></FixedPage.Resources>` + text)
		pkg := xpstest.Document(xpstest.XPS, shared, shared).Add("Resources/shared.dict", []byte(dict))
		doc := xpsExtract(t, nil, pkg.Bytes())
		notDamaged(t, doc)
		for i := range doc.Parts {
			wantBlocks(t, &doc.Parts[i], "paragraph: The text of the page.")
		}
		if got, want := repairedOf(doc.Warnings), xpsDoctypeSaid(1); got != want {
			t.Errorf("document: %q, want %q", got, want)
		}
	})

	t.Run("outline and story fragments", func(t *testing.T) {
		pages := []string{page(g(96, 120, 16, "The first paragraph.", `Name="p1"`) + g(96, 400, 16, "The second paragraph.", `Name="p2"`))}
		outline := `<OutlineEntry OutlineLevel="1" Description="The Book" OutlineTarget="../FixedDoc.fdoc#1"/>`
		frag := `<StoryFragment FragmentType="Content"><SectionStructure><ParagraphStructure><NamedElement NameReference="p1"/></ParagraphStructure>` +
			`<ParagraphStructure><NamedElement NameReference="p2"/></ParagraphStructure></SectionStructure></StoryFragment>`
		pkg := xpsStructured(pages, nil, outline, []string{frag})
		withDoctype(withDoctype(pkg, "Documents/1/Structure/DocStructure.struct"), "Documents/1/Structure/Fragments/1.frag")
		doc := xpsExtract(t, nil, pkg.Bytes())
		notDamaged(t, doc)
		if len(doc.Outline) != 1 || doc.Outline[0].Title != "The Book" {
			t.Errorf("outline %+v", doc.Outline)
		}
		wantBlocks(t, &doc.Parts[0], "paragraph: The first paragraph.", "paragraph: The second paragraph.")
		if got, want := repairedOf(doc.Warnings), xpsDoctypeSaid(2); got != want {
			t.Errorf("document: %q, want %q", got, want)
		}
	})

	t.Run("without one", func(t *testing.T) {
		doc := xpsDoc(t, nil, `<!-- a comment -->`+text)
		if w, ok := warning(doc.Warnings, gofastcore.WarnInputRepaired); ok {
			t.Errorf("document: %+v", w)
		}
		// One that declares nothing was passed over before, and still is,
		// with nothing said.
		pkg := xpstest.Document(xpstest.XPS, `<!DOCTYPE FixedPage SYSTEM "x[1].dtd">`+page(text))
		doc = xpsExtract(t, nil, pkg.Bytes())
		notDamaged(t, doc)
		if w, ok := warning(doc.Warnings, gofastcore.WarnInputRepaired); ok {
			t.Errorf("a declaration that declares nothing: %+v", w)
		}
	})
}

// TestXPSExternalPlaces: each element of a page that names a resource
// outside the package is a place of its own (input.external_reference),
// known by where its start tag is. The scanner did not say where a start
// tag is (Options.Spans), and every such element of a part was taken to
// be at its start: two counted as one.
func TestXPSExternalPlaces(t *testing.T) {
	text := xpstest.Glyphs(96, 120, 16, "The text of the page.", "")
	two := `<FixedPage.Resources><ResourceDictionary Source="http://example.com/one.dict"/></FixedPage.Resources>` +
		`<Canvas><Canvas.Resources><ResourceDictionary Source="http://example.com/two.dict"/></Canvas.Resources></Canvas>` + text
	doc := xpsDoc(t, nil, two)
	want := gofastcore.ExternalReferenceMessage(2, "resources outside the package")
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok || w.Message != want {
		t.Errorf("%q, want %q", w.Message, want)
	}
}
