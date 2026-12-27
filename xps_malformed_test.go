// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// TestXPSMalformedXML: XML that breaks a rule of XML the scanner reads
// past is read as written and said with input.repaired at severity
// warning, in go-fast-core's words (xmlscan's Malformed.Message): on the
// page for a page's parts, as the scanner's cuts are, and on the document
// for the parts that belong to no page.
func TestXPSMalformedXML(t *testing.T) {
	text := xpstest.Glyphs(96, 120, 16, "The text of the page.", "")
	seq := func(comment string) []byte {
		return []byte(fmt.Sprintf(`<FixedDocumentSequence xmlns="%s">%s<DocumentReference Source="/Documents/1/FixedDoc.fdoc"/></FixedDocumentSequence>`, xpstest.XPS, comment))
	}
	read := func(body, comment string) *gofastcore.Document {
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, body))
		return xpsExtract(t, nil, pkg.Add("FixedDocSeq.fdseq", seq(comment)).Bytes())
	}
	broken := read(`<Canvas Opacity="1"Tag="x">`+text+`</Canvas>`, `<!-- a -- b -->`)
	well := read(`<Canvas Opacity="1" Tag="x">`+text+`</Canvas>`, `<!-- a b -->`)

	w, ok := warning(broken.Parts[0].Warnings, gofastcore.WarnInputRepaired)
	if want := `1 place breaks the rules of XML, read as written: 1 attribute with no white space before it`; !ok || w.Message != want || w.Severity != gofastcore.SeverityWarning {
		t.Errorf("page: %+v, want %q", broken.Parts[0].Warnings, want)
	}
	w, ok = warning(broken.Warnings, gofastcore.WarnInputRepaired)
	if want := `1 place breaks the rules of XML, read as written: 1 comment holding "--"`; !ok || w.Message != want || w.Severity != gofastcore.SeverityWarning {
		t.Errorf("document: %+v, want %q", broken.Warnings, want)
	}
	for _, ws := range [][]gofastcore.Warning{well.Warnings, well.Parts[0].Warnings} {
		if w, ok := warning(ws, gofastcore.WarnInputRepaired); ok {
			t.Errorf("well-formed: %+v", w)
		}
	}
	wantBlocks(t, &broken.Parts[0], "paragraph: The text of the page.")
	wantBlocks(t, &well.Parts[0], "paragraph: The text of the page.")

	// The relationships part go-fast-core's package reads itself is
	// counted on the document too.
	pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, text))
	pkg.Add("_rels/.rels", bytes.Replace(pkg.Get("_rels/.rels"), []byte(`</Relationships>`), []byte(`]]></Relationships>`), 1))
	rels := xpsExtract(t, nil, pkg.Bytes())
	w, ok = warning(rels.Warnings, gofastcore.WarnInputRepaired)
	if want := `1 place breaks the rules of XML, read as written: 1 "]]>" in text`; !ok || w.Message != want || w.Severity != gofastcore.SeverityWarning {
		t.Errorf("relationships: %+v, want %q", rels.Warnings, want)
	}
	wantBlocks(t, &rels.Parts[0], "paragraph: The text of the page.")
}

// TestXPSLongTag: a tag longer than go-fast-core's token limit (16 MiB),
// here for an attribute of 20 MiB, is cut and read past (go-fast-core
// v0.6.3): the text after it is read, and limit.exceeded on the page
// says what the bound cut. The page stopped there before, and
// input.stream_damaged said that what follows was not read.
func TestXPSLongTag(t *testing.T) {
	long := strings.Repeat("x", 20<<20)
	body := xpstest.Glyphs(96, 120, 16, "The text before it.", "") +
		`<Canvas Tag="` + long + `">` + xpstest.Glyphs(96, 400, 16, "The text after it.", "") + `</Canvas>`
	doc := xpsDoc(t, nil, body)
	p := &doc.Parts[0]
	wantBlocks(t, p, "paragraph: The text before it.", "paragraph: The text after it.")
	w, ok := warning(p.Warnings, gofastcore.WarnLimitExceeded)
	if want := "bounds of the XML scanner reached: 1 tag longer than the token limit cut"; !ok || w.Message != want || w.Severity != gofastcore.SeverityError {
		t.Errorf("page: %+v, want %q", p.Warnings, want)
	}
	if xpsWarned(p.Warnings, gofastcore.WarnInputStreamDamaged) || xpsWarned(doc.Warnings, gofastcore.WarnInputStreamDamaged) {
		t.Errorf("damaged: %+v %+v", p.Warnings, doc.Warnings)
	}
}

// TestXPSSkippedNotCounted: of an element the reader passes over unread
// (one of another namespace), nothing is counted, a byte that is not
// UTF-8 in the name of an element in it no more than in its text: the
// page said "1 byte sequence is not valid UTF-8 and is read as U+FFFD"
// of a name it did not read. One in what is read is counted.
func TestXPSSkippedNotCounted(t *testing.T) {
	text := xpstest.Glyphs(96, 120, 16, "The text of the page.", "")
	skipped := `<Other xmlns="urn:other"><n` + "\xff" + `a/><!-- ` + "\xff" + ` --><?p ` + "\xff" + `?>t` + "\xff" + `</Other>`
	doc := xpsDoc(t, nil, skipped+text)
	wantBlocks(t, &doc.Parts[0], "paragraph: The text of the page.")
	if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); ok {
		t.Errorf("skipped: %+v", w)
	}
	doc = xpsDoc(t, nil, skipped+xpstest.Glyphs(96, 120, 16, "The text of the page.", `Name="n`+"\xff"+`"`))
	if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); !ok || w.Message != "1 byte sequence is not valid UTF-8 and is read as U+FFFD" {
		t.Errorf("read: %+v", doc.Parts[0].Warnings)
	}
}
