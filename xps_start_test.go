package gofastpdf_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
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
// (input.repaired), and that the core properties are not read.
func TestXPSPackageRelationshipsDoNotLeadIn(t *testing.T) {
	const (
		missing = "the package has no relationships part (_rels/.rels), which names the part that lists its documents"
		byType  = "that part was found by its content type"
		byName  = "that part was found by its name (.fdseq)"
		none    = "the archive has no part of that content type or named .fdseq either"
		noCore  = "the core properties, which only the relationships name, are not read"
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
		return doc
	}

	t.Run("no relationships part", func(t *testing.T) {
		data := xpsOne(xpstest.XPS, "No package relationships.").Remove("_rels/.rels").Bytes()
		read(t, data, gofastpdf.FormatXPS, "No package relationships.", missing, byType, noCore)
	})
	t.Run("OpenXPS, by the namespace of the list", func(t *testing.T) {
		data := xpsOne(xpstest.OpenXPS, "An OpenXPS document.").Remove("_rels/.rels").Bytes()
		read(t, data, gofastpdf.FormatOpenXPS, "An OpenXPS document.", missing, byType, noCore)
	})
	t.Run("no table of content types either", func(t *testing.T) {
		pkg := xpsOne(xpstest.XPS, "Found by its name.").Remove("_rels/.rels")
		pkg.NoTypes = true
		read(t, pkg.Bytes(), gofastpdf.FormatXPS, "Found by its name.", missing, byName, noCore)
	})
	t.Run("no part that lists the documents", func(t *testing.T) {
		data := xpsOne(xpstest.OpenXPS, "Only a fixed document.").Remove("_rels/.rels").Remove("FixedDocSeq.fdseq").Bytes()
		doc := read(t, data, gofastpdf.FormatOpenXPS, "Only a fixed document.", missing, none, noCore)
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
			"the relationships of the package (_rels/.rels), which name the part that lists its documents, cannot be read to their end and name no such part before the damage", byType, noCore)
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
		read(t, cut, gofastpdf.FormatXPS, "Relationships stored last.", missing, byType, noCore)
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
