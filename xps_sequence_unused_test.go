// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// A list of documents that leads to no fixed document the package holds
// leaves the package with the FixedDocument parts it stores, as one
// without the list has: they are read, and that is said. The list was
// read and the stored documents never looked at: an empty list, one with
// no reference, or one of another kind gave "no XPS document" or "the
// document has no pages" for a package with a sound fixed document and
// its page.
func TestXPSSequenceThatLeadsNowhere(t *testing.T) {
	extract := func(data []byte) (*gofastcore.Document, error) {
		return gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
	}
	const (
		nowhere = "the part that lists the documents of the sequence leads to no fixed document that the package holds; the 1 fixed document found in the archive is read in its place"
		other   = "the part that lists the documents of the sequence is not a FixedDocumentSequence; the 1 fixed document found in the archive is read in its place"
	)
	coreOnly := xpsRels(`<Relationship Id="R2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="/docProps/core.xml"/>`)
	for _, c := range []struct {
		name     string
		rels     []byte // nil: no relationships part; else the part
		seq      string
		repaired string
	}{
		{"no relationships, an empty list", nil, "", nowhere},
		{"no relationships, a list with no reference", nil, `<FixedDocumentSequence xmlns="` + xpstest.XPS + `"/>`, nowhere},
		{"relationships of the core properties only, an empty list", coreOnly, "", nowhere},
		{"relationships that lead in, a list with no reference", []byte{}, `<FixedDocumentSequence xmlns="` + xpstest.XPS + `"/>`, nowhere},
		{"no relationships, a list of a document that is not there", nil, `<FixedDocumentSequence xmlns="` + xpstest.XPS + `"><DocumentReference Source="/Gone.fdoc"/></FixedDocumentSequence>`, nowhere},
		{"no relationships, a list of another kind", nil, `<html/>`, other},
		{"no relationships, a list with no namespace", nil, `<FixedDocumentSequence><DocumentReference Source="/Documents/1/FixedDoc.fdoc"/></FixedDocumentSequence>`, other},
	} {
		pkg := xpsOne(xpstest.XPS, "The page of the package.").Add("docProps/core.xml", []byte("<a/>"))
		pkg.Add("FixedDocSeq.fdseq", []byte(c.seq))
		switch {
		case c.rels == nil:
			pkg.Remove("_rels/.rels")
		case len(c.rels) > 0:
			pkg.Add("_rels/.rels", c.rels)
		}
		doc, err := extract(pkg.Bytes())
		if err != nil || len(doc.Parts) != 1 || !strings.Contains(doc.Text(), "The page of the package.") {
			t.Errorf("%s: %v; want the stored document read", c.name, err)
			continue
		}
		if !repairedHas(doc, c.repaired) {
			t.Errorf("%s: input.repaired does not say %q: %v", c.name, c.repaired, doc.Warnings)
		}
	}
}

// A part of another kind where a list of documents or of pages is
// expected is the same fault for both: when nothing but its name or its
// content type says XPS, and nothing else leads to a page, the archive
// holds no XPS document (ErrUnsupported); when the relationships of the
// package lead to it, the document is a malformed one (ErrMalformed),
// and the error says which part and what it is not. A .fdseq of another
// kind was ErrMalformed where a .fdoc of another kind was
// ErrUnsupported. And the damage of the one fixed document of a package
// with no list of documents is the error, with its part and its cause,
// where only "lists no page" was said.
func TestXPSPartOfAnotherKindWhereAListIsExpected(t *testing.T) {
	extract := func(data []byte) error {
		_, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		return err
	}
	const noXPS = "the input is a zip archive that holds no XPS document"
	for _, c := range []struct {
		name, member string
	}{
		{"a list of documents", "a.fdseq"},
		{"a list of pages", "a.fdoc"},
	} {
		err := extract(xpstest.New().Add(c.member, []byte("<html/>")).Bytes())
		if !errors.Is(err, gofastcore.ErrUnsupported) || !strings.Contains(err.Error(), noXPS) {
			t.Errorf("%s of another kind, by its name only: %v; want ErrUnsupported, no XPS document", c.name, err)
		}
	}
	seq := xpsOne(xpstest.XPS, "The page.").Add("FixedDocSeq.fdseq", []byte("<html/>")).Remove("Documents/1/FixedDoc.fdoc")
	if err := extract(seq.Bytes()); !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "fixeddocseq.fdseq is not a FixedDocumentSequence") {
		t.Errorf("a list of documents of another kind, led to by the relationships: %v", err)
	}
	pages := xpsOne(xpstest.XPS, "The page.").Add("Documents/1/FixedDoc.fdoc", []byte("<html/>"))
	if err := extract(pages.Bytes()); !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "fixeddoc.fdoc is not a FixedDocument") {
		t.Errorf("a list of pages of another kind, led to by the relationships: %v", err)
	}

	// A fixed document stored, whose checksum is wrong, in a package
	// with no list of documents and no relationships.
	pkg := xpsOne(xpstest.XPS, "The page.").Remove("FixedDocSeq.fdseq").Remove("_rels/.rels")
	pkg.Store = true
	data := pkg.Bytes()
	at := bytes.Index(data, []byte(`<PageContent Source="Pages/1.fpage"/>`))
	if at < 0 {
		t.Fatal("the fixed document is not stored as written")
	}
	data[at+1] = 'p' // the CRC-32 of the member no longer holds
	err := extract(data)
	if !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "fixeddoc.fdoc") || !strings.Contains(err.Error(), "checksum") ||
		!strings.Contains(err.Error(), "the package has no part that lists its documents") {
		t.Errorf("a stored fixed document with a wrong checksum: %v; want its part, its cause and what was looked for", err)
	}
}
