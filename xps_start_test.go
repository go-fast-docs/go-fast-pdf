// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// xpsOne is a package of one page that says text, in the namespace ns.
func xpsOne(ns, text string) *xpstest.Package {
	return xpstest.Document(ns, xpstest.Page(ns, 816, 1056, xpstest.Glyphs(96, 120, 16, text, "")))
}

// repairedHas reports whether the document's input.repaired holds every
// one of parts.
func repairedHas(doc *gofastcore.Document, parts ...string) bool {
	for _, w := range doc.Warnings {
		if w.Code != gofastcore.WarnInputRepaired {
			continue
		}
		all := true
		for _, p := range parts {
			all = all && strings.Contains(w.Message, p)
		}
		if all {
			return true
		}
	}
	return false
}

// A package whose relationships (_rels/.rels) do not lead to the part
// that lists its documents was no XPS document to this library, and was
// then read as a PDF file: "startxref not found" for a zip archive.
// Writers often store the relationships last, so that is what a cut
// archive was told, with its documents and pages whole. The part is now
// found by its content type, else by its name, else the FixedDocument
// parts the archive holds are the documents; the document says which
// (input.repaired). Of the core properties, which the relationships
// name too, it said that they "are not read" whether the package had
// any or not: these have none, and nothing is said of them
// (TestXPSCorePropertiesWithoutRelationships has those that do).
func TestXPSPackageRelationshipsDoNotLeadIn(t *testing.T) {
	const (
		missing = "the package has no relationships part (_rels/.rels), which names the part that lists its documents"
		byType  = "that part was found by its content type"
		byName  = "that part was found by its name (.fdseq)"
		none    = "the archive has no part of that content type or named .fdseq either"
		noCore  = "the core properties"
	)
	read := func(t *testing.T, data []byte, format, text string, said ...string) *gofastcore.Document {
		t.Helper()
		doc := xpsExtract(t, nil, data)
		if doc.Source.Format != format {
			t.Errorf("format %q, want %q", doc.Source.Format, format)
		}
		wantBlocks(t, &doc.Parts[0], "paragraph: "+text)
		if !repairedHas(doc, said...) {
			t.Errorf("input.repaired: %q\nwant one with %q", withCode(doc.Warnings, gofastcore.WarnInputRepaired), said)
		}
		// These packages have no core properties part: nothing is said
		// of one.
		if repairedHas(doc, noCore) {
			t.Errorf("input.repaired: %q\nwant nothing of core properties, which the package does not have", withCode(doc.Warnings, gofastcore.WarnInputRepaired))
		}
		return doc
	}

	t.Run("no relationships part", func(t *testing.T) {
		data := xpsOne(xpstest.XPS, "No package relationships.").Remove("_rels/.rels").Bytes()
		read(t, data, gofastpdf.FormatXPS, "No package relationships.", missing, byType)
	})
	t.Run("OpenXPS, by the namespace of the list", func(t *testing.T) {
		data := xpsOne(xpstest.OpenXPS, "An OpenXPS document.").Remove("_rels/.rels").Bytes()
		read(t, data, gofastpdf.FormatOpenXPS, "An OpenXPS document.", missing, byType)
	})
	t.Run("no table of content types either", func(t *testing.T) {
		pkg := xpsOne(xpstest.XPS, "Found by its name.").Remove("_rels/.rels")
		pkg.NoTypes = true
		read(t, pkg.Bytes(), gofastpdf.FormatXPS, "Found by its name.", missing, byName)
	})
	t.Run("no part that lists the documents", func(t *testing.T) {
		data := xpsOne(xpstest.OpenXPS, "Only a fixed document.").Remove("_rels/.rels").Remove("FixedDocSeq.fdseq").Bytes()
		doc := read(t, data, gofastpdf.FormatOpenXPS, "Only a fixed document.", missing, none)
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 1 ||
			!strings.Contains(got[0], "the part that lists the documents of the sequence is missing; the 1 fixed document found in the archive is read") {
			t.Errorf("input.stream_damaged: %q", got)
		}
	})
	t.Run("relationships that name no fixed representation", func(t *testing.T) {
		pkg := xpsOne(xpstest.XPS, "Named by nothing.")
		pkg.Add("_rels/.rels", xpsRels(`<Relationship Id="R0" Type="http://example.com/other" Target="/Other.xml"/>`))
		doc := read(t, pkg.Bytes(), gofastpdf.FormatXPS, "Named by nothing.",
			"the relationships of the package (_rels/.rels) name no part that lists its documents (no fixed representation)", byType)
		if repairedHas(doc, noCore) {
			t.Errorf("input.repaired: %q", withCode(doc.Warnings, gofastcore.WarnInputRepaired))
		}
	})
	t.Run("relationships that break off before they name it", func(t *testing.T) {
		pkg := xpsOne(xpstest.XPS, "Broken before.")
		pkg.Add("_rels/.rels", xpsRels(`<Relationship Id="R9" = "x"/>`, xpsRel("R1", "fixedrepresentation", "/FixedDocSeq.fdseq")))
		read(t, pkg.Bytes(), gofastpdf.FormatXPS, "Broken before.",
			"the relationships of the package (_rels/.rels), which name the part that lists its documents, cannot be read to their end and name no such part before the damage", byType)
	})
	t.Run("relationships that break off after they name it", func(t *testing.T) {
		pkg := xpsOne(xpstest.XPS, "Broken after.")
		pkg.Add("_rels/.rels", xpsRels(xpsRel("R1", "fixedrepresentation", "/FixedDocSeq.fdseq"), `<Relationship Id="R9" = "x"/>`))
		doc := xpsExtract(t, nil, pkg.Bytes())
		wantBlocks(t, &doc.Parts[0], "paragraph: Broken after.")
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); len(got) != 1 ||
			got[0] != "warning: the relationships of the package (_rels/.rels) cannot be read to their end; what they name after the damage is not read" {
			t.Errorf("input.stream_damaged: %q", got)
		}
	})
	t.Run("a cut archive that stored them last", func(t *testing.T) {
		pkg := xpsOne(xpstest.XPS, "Relationships stored last.")
		pkg.Store = true
		rels := pkg.Get("_rels/.rels")
		pkg.Remove("_rels/.rels")
		pkg.Add("Resources/padding.bin", bytes.Repeat([]byte{'x'}, 4096))
		pkg.Add("_rels/.rels", rels)
		data := pkg.Bytes()
		whole := xpsExtract(t, nil, data)
		if xpsWarned(whole.Warnings, gofastcore.WarnInputRepaired) {
			t.Errorf("whole: %v", whole.Warnings)
		}
		// Cut inside the padding: everything before it is whole.
		cut := data[:bytes.Index(data, []byte("Resources/padding.bin"))+2000]
		read(t, cut, gofastpdf.FormatXPS, "Relationships stored last.", missing, byType)
	})
	t.Run("a sound package says nothing of it", func(t *testing.T) {
		doc := xpsExtract(t, nil, xpsOne(xpstest.XPS, "Sound.").Bytes())
		if xpsWarned(doc.Warnings, gofastcore.WarnInputRepaired) || xpsWarned(doc.Warnings, gofastcore.WarnInputStreamDamaged) {
			t.Errorf("warnings: %v", doc.Warnings)
		}
	})
}

// A zip archive that holds no XPS document is refused as what it is,
// and not for the startxref that a PDF file would have: unsupported
// when the archive is whole, malformed when it is cut short. A PDF file
// that a zip archive holds unpacked is still read, by scanning, as it
// was.
func TestZipThatHoldsNoXPSDocument(t *testing.T) {
	archive := func(members map[string][]byte, order ...string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for _, name := range order {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			if err != nil {
				t.Fatal(err)
			}
			w.Write(members[name])
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	extract := func(data []byte) (*gofastcore.Document, error) {
		return gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
	}
	plain := archive(map[string][]byte{"readme.txt": bytes.Repeat([]byte("Nothing of XPS in here. "), 200), "more.txt": []byte("Nor here.")}, "readme.txt", "more.txt")

	_, err := extract(plain)
	if !errors.Is(err, gofastcore.ErrUnsupported) || !strings.Contains(err.Error(), "a zip archive that holds no XPS document") || strings.Contains(err.Error(), "startxref") {
		t.Errorf("a zip archive of text files: %v", err)
	}
	// Cut in its first member: nothing of the second, no directory.
	_, err = extract(plain[:len(plain)/2])
	if !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "a zip archive that is cut short or damaged") || strings.Contains(err.Error(), "startxref") {
		t.Errorf("the same, cut short: %v", err)
	}
	// A package of another kind: relationships that lead elsewhere.
	other := xpstest.New()
	other.Add("_rels/.rels", xpsRels(`<Relationship Id="R0" Type="http://example.com/other" Target="/word/document.xml"/>`))
	other.Add("word/document.xml", []byte("<document/>"))
	if _, err = extract(other.Bytes()); !errors.Is(err, gofastcore.ErrUnsupported) || strings.Contains(err.Error(), "startxref") {
		t.Errorf("a package of another kind: %v", err)
	}
	// A PDF file inside a zip archive, not compressed.
	pdf := pdftest.OnePage("BT /F1 12 Tf 72 720 Td (A PDF file in a zip archive.) Tj ET")
	doc, err := extract(archive(map[string][]byte{"a.pdf": pdf}, "a.pdf"))
	if err != nil || len(doc.Parts) != 1 || !strings.Contains(doc.Parts[0].Blocks[0].Text, "A PDF file in a zip archive.") {
		t.Errorf("a PDF file in a zip archive: %v", err)
	}
}

// A package whose relationships do not lead in has its core properties
// all the same, when it has the part: they were not read, and the
// document said so whether the package had the part or not. The part
// is found as the list of documents is, by its content type or else by
// its name, and read; the document says how it was found. When several
// parts could be it, none is read, and that is said with how many.
func TestXPSCorePropertiesWithoutRelationships(t *testing.T) {
	const core = `<?xml version="1.0" encoding="UTF-8"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Found without relationships</dc:title><dc:creator>Someone</dc:creator></cp:coreProperties>`
	const (
		byType  = "the core properties were found by their content type"
		byName  = "the core properties were found by their name (.psmdcp)"
		several = "parts have the content type or the name of the core properties, and nothing says which of them holds them: they are not read"
	)
	for _, c := range []struct {
		name  string
		build func() *xpstest.Package
		title string
		said  string
	}{
		{"by its content type", func() *xpstest.Package {
			return xpsOne(xpstest.XPS, "Text.").Remove("_rels/.rels").Add("docProps/core.xml", []byte(core))
		}, "Found without relationships", byType},
		{"by its content type, with relationships that name nothing of XPS", func() *xpstest.Package {
			pkg := xpsOne(xpstest.XPS, "Text.").Add("docProps/core.xml", []byte(core))
			return pkg.Add("_rels/.rels", xpsRels(`<Relationship Id="R0" Type="http://example.com/other" Target="/Other.xml"/>`))
		}, "Found without relationships", byType},
		{"by its name, with no table of content types", func() *xpstest.Package {
			pkg := xpsOne(xpstest.XPS, "Text.").Remove("_rels/.rels").Add("package/services/metadata/core-properties/0a1b.psmdcp", []byte(core))
			pkg.NoTypes = true
			return pkg
		}, "Found without relationships", byName},
		{"two parts of its content type", func() *xpstest.Package {
			return xpsOne(xpstest.XPS, "Text.").Remove("_rels/.rels").Add("docProps/core.xml", []byte(core)).Add("docProps/other.xml", []byte(core))
		}, "", "2 " + several},
		{"relationships that name it", func() *xpstest.Package {
			return xpsOne(xpstest.XPS, "Text.").Add("docProps/core.xml", []byte(core))
		}, "Found without relationships", ""},
	} {
		doc := xpsExtract(t, nil, c.build().Bytes())
		wantBlocks(t, &doc.Parts[0], "paragraph: Text.")
		if doc.Metadata.Title != c.title {
			t.Errorf("%s: the title is %q, want %q", c.name, doc.Metadata.Title, c.title)
		}
		if c.title != "" && (len(doc.Metadata.Authors) != 1 || doc.Metadata.Authors[0] != "Someone") {
			t.Errorf("%s: the authors are %q", c.name, doc.Metadata.Authors)
		}
		for _, phrase := range []string{byType, byName, several} {
			if got, want := repairedHas(doc, phrase), c.said != "" && strings.HasSuffix(c.said, phrase); got != want {
				t.Errorf("%s: %q said: %v, want %v\n%q", c.name, phrase, got, want, withCode(doc.Warnings, gofastcore.WarnInputRepaired))
			}
		}
		if c.said != "" && !repairedHas(doc, c.said) {
			t.Errorf("%s: input.repaired %q, want %q in it", c.name, withCode(doc.Warnings, gofastcore.WarnInputRepaired), c.said)
		}
	}
}

// What a zip archive that holds no XPS document is told says what is
// the case in it. An archive with no relationships part at all was told
// that "its relationships name no fixed representation".
//
// A package of another kind is no XPS document whatever it holds: with
// relationships that are whole and name the main part of an Office
// document, a part named as XPS names its lists was read in their
// place, as an XPS document. And an archive in which nothing but the
// name or the type of a part says XPS, and that part leads to no page,
// holds no XPS document: it was refused as a malformed one.
func TestZipThatIsNoXPSDocumentSaysWhy(t *testing.T) {
	extract := func(data []byte) (*gofastcore.Document, error) {
		return gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
	}
	const (
		holdsNone = "the input is a zip archive that holds no XPS document: "
		noRels    = holdsNone + "it has no relationships part (_rels/.rels)"
		silent    = holdsNone + "its relationships (_rels/.rels) name no fixed representation"
		nothing   = ", and it has no part that lists documents and no fixed document"
		noPage    = ", and what it has that is named or typed as a list of documents or as a fixed document leads to no page"
		another   = ", and name the main part of a document of another kind"
	)
	office := xpsRels(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>`)
	for _, c := range []struct {
		name  string
		build func() *xpstest.Package
		want  string
	}{
		{"no relationships part and nothing of XPS", func() *xpstest.Package {
			return xpstest.New().Add("word/document.xml", []byte("<a/>"))
		}, noRels + nothing},
		{"relationships that name nothing, and nothing of XPS", func() *xpstest.Package {
			return xpstest.New().Add("_rels/.rels", xpsRels(`<Relationship Id="R0" Type="http://example.com/other" Target="/a.xml"/>`)).Add("a.xml", []byte("<a/>"))
		}, silent + nothing},
		{"an Office document", func() *xpstest.Package {
			return xpstest.New().Add("_rels/.rels", office).Add("word/document.xml", []byte("<document/>"))
		}, silent + another},
		{"an Office document that holds the parts of an XPS document", func() *xpstest.Package {
			return xpsOne(xpstest.XPS, "Not what this package is.").Add("_rels/.rels", office).Add("word/document.xml", []byte("<document/>"))
		}, silent + another},
		{"a lone part named .fdoc that is no fixed document", func() *xpstest.Package {
			pkg := xpstest.New().Add("junk.fdoc", []byte("not markup at all"))
			pkg.NoTypes = true
			return pkg
		}, noRels + noPage},
		{"a part named .fdoc whose root is of another kind", func() *xpstest.Package {
			pkg := xpstest.New().Add("drawing.fdoc", []byte(`<FixedDocument xmlns="urn:example:other"><PageContent Source="/1.fpage"/></FixedDocument>`))
			pkg.NoTypes = true
			return pkg
		}, noRels + noPage},
		{"relationships that name nothing, and a part named .fdoc whose root is of another kind", func() *xpstest.Package {
			pkg := xpstest.New().Add("_rels/.rels", xpsRels(`<Relationship Id="R0" Type="http://example.com/other" Target="/a.xml"/>`))
			return pkg.Add("Documents/1/FixedDoc.fdoc", []byte(`<document xmlns="urn:example:other"/>`))
		}, silent + noPage},
	} {
		_, err := extract(c.build().Bytes())
		if !errors.Is(err, gofastcore.ErrUnsupported) || errors.Is(err, gofastcore.ErrMalformed) {
			t.Errorf("%s: %v; want ErrUnsupported", c.name, err)
			continue
		}
		if got := err.Error(); !strings.HasSuffix(got, c.want) {
			t.Errorf("%s: %q\nwant it to end in %q", c.name, got, c.want)
		}
	}

	// A package whose relationships name the fixed representation is an
	// XPS document, and one with no page is a malformed one, as before.
	pkg := xpstest.Document(xpstest.XPS)
	if _, err := extract(pkg.Bytes()); !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "the document has no pages") {
		t.Errorf("an XPS document with no page: %v", err)
	}
	// So is one whose relationships do not lead in, when a part of it
	// that lists documents or pages has the root element of one, in the
	// namespace of XPS: that says what the package is, as a
	// relationship does. With no page it is a malformed XPS document,
	// and with a list that breaks off the error says where: such a
	// package was told that it holds no XPS document, for an archive
	// that is whole.
	const sequence = `<FixedDocumentSequence xmlns="` + xpstest.XPS + `"><DocumentReference Source="/Documents/1/FixedDoc.fdoc"/></FixedDocumentSequence>`
	for _, c := range []struct {
		name  string
		build func() *xpstest.Package
		want  string
	}{
		{"lists of documents and of pages with no page", func() *xpstest.Package {
			pkg := xpstest.New()
			pkg.Add("FixedDocSeq.fdseq", []byte(sequence))
			pkg.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"></FixedDocument>`))
			return pkg
		}, "the document has no pages"},
		{"relationships that name nothing, and a fixed document with no page", func() *xpstest.Package {
			pkg := xpstest.New().Add("_rels/.rels", xpsRels(`<Relationship Id="R0" Type="http://example.com/other" Target="/a.xml"/>`))
			return pkg.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"></FixedDocument>`))
		}, "the fixed document found in the archive lists no page before its end or its damage"},
		{"a list of pages cut in the middle of an element", func() *xpstest.Package {
			pkg := xpstest.New()
			pkg.Add("FixedDocSeq.fdseq", []byte(sequence))
			pkg.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`">`+"\n"+`<PageContent Sour`))
			return pkg
		}, "documents/1/fixeddoc.fdoc: xmlscan: malformed XML at byte 65"},
		{"a list of documents cut in the middle of an element, and no fixed document", func() *xpstest.Package {
			return xpstest.New().Add("FixedDocSeq.fdseq", []byte(`<FixedDocumentSequence xmlns="`+xpstest.XPS+`"><DocumentRefer`))
		}, "fixeddocseq.fdseq: xmlscan: malformed XML at byte 72"},
		{"a part named .fdoc that is cut before its root element ends", func() *xpstest.Package {
			pkg := xpstest.New().Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS))
			pkg.NoTypes = true
			return pkg
		}, "the fixed document found in the archive lists no page before its end or its damage"},
	} {
		_, err := extract(c.build().Bytes())
		if !errors.Is(err, gofastcore.ErrMalformed) || errors.Is(err, gofastcore.ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v; want ErrMalformed that says %q", c.name, err, c.want)
		}
	}
	// So is the archive that is cut short, which may have had its pages
	// in what is gone.
	whole := xpstest.New().Add("junk.fdoc", bytes.Repeat([]byte("not markup at all "), 400)).Add("more.txt", []byte("more"))
	whole.NoTypes, whole.Store = true, true
	data := whole.Bytes()
	if _, err := extract(data[:len(data)/2]); !errors.Is(err, gofastcore.ErrMalformed) {
		t.Errorf("a cut archive with a part named .fdoc: %v", err)
	}
}

// A package whose relationships are whole and name no fixed
// representation is a document of another kind, and is not read by the
// names or the types of its parts, only when they lead to the main part
// of a document of another kind, by the type of the relationship or by
// the content type of the part, and to no part of an XPS document. The
// third round of the review refused it for a relationship of any type
// but those of XPS and of OPC to any part it holds: real XPS content was
// refused for the fixed representation's type in other letters or with
// https, for a relationship of a type that nothing knows to its list of
// documents, a page or a font, for the core or extended properties in
// the namespace of Office documents, and for a relationship to the
// table of content types or to the relationships part itself.
func TestXPSPartsInAPackageThatLeadsElsewhere(t *testing.T) {
	extract := func(data []byte) (*gofastcore.Document, error) {
		return gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
	}
	const (
		office    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
		fixed     = "http://schemas.microsoft.com/xps/2005/06/fixedrepresentation"
		elsewhere = "its relationships (_rels/.rels) name no fixed representation, and lead to a part that it holds with the content type of the main part of a document of another kind; what it has that is named or typed as a list of documents or as a fixed document is not read in the place of that"
		another   = "its relationships (_rels/.rels) name no fixed representation, and name the main part of a document of another kind"
		loose     = "name the fixed representation by a type written otherwise than the format has it"
		docx      = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	)
	rel := func(kind, target, more string) string {
		return fmt.Sprintf(`<Relationship Id="R0" Type="%s" Target="%s"%s/>`, kind, target, more)
	}
	core := `<Relationship Id="R1" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="/docProps/core.xml"/>`
	for _, c := range []struct {
		name string
		rels string
		// mainType gives /word/document.xml the content type of the
		// main part of a Word document.
		mainType bool
		want     string // "" for a package that is read
		repaired string // what input.repaired says of it, when read
	}{
		{name: "the type of an Office document", rels: rel(office, "/word/document.xml", ""), want: another},
		{name: "the same in capitals", rels: rel(strings.ToUpper(office), "/word/document.xml", ""), want: another},
		{name: "the same with a space after it", rels: rel(office+" ", "/word/document.xml", ""), want: another},
		{name: "the same with a slash after it", rels: rel(office+"/", "/word/document.xml", ""), want: another},
		{name: "the same with https", rels: rel(strings.Replace(office, "http:", "https:", 1), "/word/document.xml", ""), want: another},
		{name: "the same, to a target outside the package", rels: rel(office, "http://example.com/document.xml", ` TargetMode="External"`), want: another},
		{name: "the manifest of a NuGet package", rels: rel("http://schemas.microsoft.com/packaging/2010/07/manifest", "/word/document.xml", "") + core, want: another},
		{name: "a type that nothing knows, to the main part of a Word document", rels: rel("http://example.com/other", "/word/document.xml", ""), mainType: true, want: elsewhere},
		// What says nothing of what the package is.
		{name: "a type that nothing knows, to a part that is no main part", rels: rel("http://example.com/other", "/word/document.xml", "")},
		{name: "the manifest of a VSIX package", rels: rel("http://schemas.microsoft.com/developer/vsx-schema/2011", "/word/document.xml", "")},
		{name: "a type that nothing knows, to a part that is not there", rels: rel("http://example.com/other", "/Other.xml", "")},
		{name: "a type that nothing knows, to a target outside the package", rels: rel("http://example.com/other", "http://example.com/word/document.xml", ` TargetMode="External"`)},
		{name: "the core properties and the thumbnail of any package", rels: core + `<Relationship Id="R2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail" Target="/word/document.xml"/>`},
		{name: "a fixed representation outside the package", rels: rel(fixed, "http://example.com/FixedDocSeq.fdseq", ` TargetMode="External"`)},
		{name: "the core properties in the namespace of Office documents", rels: rel("http://schemas.openxmlformats.org/officeDocument/2006/relationships/metadata/core-properties", "/docProps/core.xml", "")},
		{name: "the extended properties", rels: rel("http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties", "/docProps/app.xml", "")},
		{name: "a type that nothing knows, to the list of documents", rels: rel("http://example.com/other", "/FixedDocSeq.fdseq", "")},
		{name: "a type that nothing knows, to a page", rels: rel("http://example.com/other", "/Documents/1/Pages/1.fpage", "")},
		{name: "a type that nothing knows, to a font", rels: rel("http://example.com/other", xpstest.FontName, "")},
		{name: "a type that nothing knows, to the table of content types", rels: rel("http://example.com/other", "/[Content_Types].xml", "")},
		{name: "a type that nothing knows, to the relationships themselves", rels: rel("http://example.com/other", "/_rels/.rels", "")},
		{name: "the main part of another kind, beside one to the list of documents", rels: rel(office, "/word/document.xml", "") + `<Relationship Id="R3" Type="http://example.com/other" Target="/FixedDocSeq.fdseq"/>`, mainType: true},
		{name: "the type of an Office document, to the list of documents", rels: rel(strings.ToUpper(office), "/FixedDocSeq.fdseq", "")},
		{name: "the type of an Office document, to a part whose root is a list of documents", rels: rel(office, "/Seq.bin", "")},
		// The fixed representation in other letters or with https.
		{name: "the fixed representation in other letters", rels: rel(strings.Replace(fixed, "xps", "XPS", 1), "/FixedDocSeq.fdseq", ""), repaired: loose},
		{name: "the fixed representation in capitals", rels: rel(strings.ToUpper(fixed), "/FixedDocSeq.fdseq", ""), repaired: loose},
		{name: "the fixed representation with https", rels: rel(strings.Replace(fixed, "http:", "https:", 1), "/FixedDocSeq.fdseq", ""), repaired: loose},
		{name: "the fixed representation with a slash after it", rels: rel(fixed+"/", "/FixedDocSeq.fdseq", ""), repaired: loose},
	} {
		pkg := xpsOne(xpstest.XPS, "The page of the package.").Add("word/document.xml", []byte("<document/>")).Add("docProps/core.xml", []byte("<a/>")).Add("docProps/app.xml", []byte("<Properties/>"))
		pkg.Add("Seq.bin", pkg.Get("FixedDocSeq.fdseq"))
		if c.mainType {
			pkg.Overrides["/word/document.xml"] = docx
		}
		pkg.Add("_rels/.rels", xpsRels(c.rels))
		doc, err := extract(pkg.Bytes())
		if c.want == "" {
			if err != nil || len(doc.Parts) != 1 || !strings.Contains(doc.Text(), "The page of the package.") {
				t.Errorf("%s: %v; want the package read", c.name, err)
			} else if c.repaired != "" && !repairedHas(doc, c.repaired) {
				t.Errorf("%s: read, but input.repaired does not say %q: %v", c.name, c.repaired, doc.Warnings)
			}
			continue
		}
		if !errors.Is(err, gofastcore.ErrUnsupported) || !strings.HasSuffix(err.Error(), "the input is a zip archive that holds no XPS document: "+c.want) {
			t.Errorf("%s: %v\nwant ErrUnsupported that ends in %q", c.name, err, c.want)
		}
	}
	// With nothing named or typed as XPS, the package is told what it
	// was told: there is nothing that was not read in the place of
	// what the relationships name.
	plain := xpstest.New().Add("_rels/.rels", xpsRels(rel("http://example.com/other", "/a.xml", ""))).Add("a.xml", []byte("<a/>"))
	if _, err := extract(plain.Bytes()); !errors.Is(err, gofastcore.ErrUnsupported) || !strings.HasSuffix(err.Error(), "name no fixed representation, and it has no part that lists documents and no fixed document") {
		t.Errorf("nothing of XPS: %v", err)
	}
	// A damaged list of pages in a package whose fixed representation is
	// named in other letters is a malformed XPS document, with its place.
	pkg := xpsOne(xpstest.XPS, "The page of the package.")
	pkg.Add("_rels/.rels", xpsRels(rel(strings.Replace(fixed, "xps", "XPS", 1), "/FixedDocSeq.fdseq", "")))
	pkg.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"><PageCont`))
	if _, err := extract(pkg.Bytes()); !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "fixeddoc.fdoc") || !strings.Contains(err.Error(), "at byte") {
		t.Errorf("a damaged list of pages, the fixed representation in other letters: %v; want ErrMalformed with the part and the place", err)
	}
}
