// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// withCode lists the messages of the warnings of a code, each with its
// severity.
func withCode(ws []gofastcore.Warning, code string) []string {
	var out []string
	for _, w := range ws {
		if w.Code == code {
			out = append(out, fmt.Sprintf("%s: %s", w.Severity, w.Message))
		}
	}
	return out
}

// storedOf returns the stored part of doc, if it has one.
func storedOf(doc *gofastcore.Document) *gofastcore.Part {
	for i := range doc.Parts {
		if doc.Parts[i].Kind == gofastcore.PartStored {
			return &doc.Parts[i]
		}
	}
	return nil
}

// blockText joins the text of the blocks of p, which may be nil.
func blockText(p *gofastcore.Part) string {
	if p == nil {
		return ""
	}
	var out []string
	for _, b := range p.Blocks {
		out = append(out, b.Text)
	}
	return strings.Join(out, "\n")
}

// TestXMLPacketTooLarge: a packet of XML too large to be read is said,
// as limit.exceeded, an error, with what is left out. The metadata
// packet (XMP) and an XFA form's template are read where they decode to
// no more than a third of the 16 MiB of the stored part (a reader takes
// a stream where there is room for three times its bytes), or the limit
// for one stream where that is lower. Before, the packet was dropped
// with no warning, and so were the template's scripts from
// input.unread_content; a stored part that the cut left with no blocks
// was not there to say it.
func TestXMLPacketTooLarge(t *testing.T) {
	const most = 16 << 20 / 3 // 5,592,405
	read := func(t *testing.T, e *gofastpdf.Extractor, d synthDoc) *gofastcore.Document {
		t.Helper()
		data := d.bytes()
		opts := &gofastcore.Options{}
		doc, err := e.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkContract(doc, opts); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	const title = "Title of the packet"
	// xmp is a document whose metadata packet is size bytes long, with a
	// title, and with a field of the form on no page, which the stored
	// part reads after the packet.
	xmp := func(t *testing.T, size int) synthDoc {
		t.Helper()
		start := `<d:title><rdf:Alt><rdf:li>` + title + `</rdf:li></rdf:Alt></d:title><!--`
		pad := size - len(xmpPacket(start+"-->"))
		if pad < 0 {
			t.Fatalf("a packet of %d bytes is too small", size)
		}
		d := xmpDoc(start+strings.Repeat("x", pad)+"-->", "")
		if n := len(xmpPacket(start + strings.Repeat("x", pad) + "-->")); n != size {
			t.Fatalf("the packet has %d bytes, not %d", n, size)
		}
		d.Objects = append(d.Objects, "<< /T (unseen) /FT /Tx /V (A value on no page) >>")
		d.Catalog += " /AcroForm << /Fields [2 0 R] >>"
		return d
	}
	leftOut := func(most int64, of string) []string {
		return []string{fmt.Sprintf("error: the XMP metadata packet decodes to more than %d bytes, %s; the XMP metadata is left out (1 packet)", most, of)}
	}
	third := fmt.Sprintf("a third of the %d bytes the stored part holds", 16<<20)
	for _, c := range []struct {
		name string
		e    *gofastpdf.Extractor
		size int
		want []string
	}{
		{"at the bound", &gofastpdf.Extractor{}, most, nil},
		{"one byte past it", &gofastpdf.Extractor{}, most + 1, leftOut(most, third)},
		{"6 MiB", &gofastpdf.Extractor{}, 6 << 20, leftOut(most, third)},
		{"17 MiB", &gofastpdf.Extractor{}, 17 << 20, leftOut(most, third)},
		{"past the limit for one stream", &gofastpdf.Extractor{MaxStreamBytes: 1 << 20}, 2 << 20, leftOut(1<<20, "the limit for one stream")},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := read(t, c.e, xmp(t, c.size))
			if got := withCode(doc.Warnings, gofastcore.WarnLimitExceeded); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("limit.exceeded:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
			if got, want := doc.Metadata.Title, title; (c.want == nil) != (got == want) {
				t.Errorf("title %q", got)
			}
			// The packet left out, the stored part goes on after it.
			stored := storedOf(doc)
			if stored == nil || !strings.Contains(blockText(stored), "A value on no page") || len(stored.Warnings) != 0 {
				t.Errorf("the stored part: %+v", stored)
			}
		})
	}

	// The template of a static XFA form, too large to be read: its
	// scripts are not counted.
	template := `<template xmlns="http://www.xfa.org/schema/xfa-template/3.0/"><subform name="form1"><script>app.alert(1)</script><!--` +
		strings.Repeat("x", 6<<20) + `--></subform></template>`
	form := synthDoc{
		Objects: []string{pdftest.Stream("", template), pdftest.Stream("", xfaDatasets)},
		Catalog: "/AcroForm << /Fields [] /XFA [(template) 1 0 R (datasets) 2 0 R] >>",
		Pages:   []synthPage{{Content: visibleLines}},
	}
	doc := read(t, &gofastpdf.Extractor{}, form)
	want := fmt.Sprintf("error: the XFA form's template decodes to more than %d bytes, %s; it is not read, and its scripts are not counted (1 template)", most, third)
	if got := withCode(doc.Warnings, gofastcore.WarnLimitExceeded); strings.Join(got, "\n") != want {
		t.Errorf("the template: limit.exceeded:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}

	// The data of an XFA form too large for the stored part, which has
	// nothing else: the stored part is there to say it is cut.
	datasets := strings.Replace(xfaDatasets, `<zip>75001</zip>`, `<zip>75001</zip><!--`+strings.Repeat("x", 6<<20)+`-->`, 1)
	data := synthDoc{
		Objects: []string{pdftest.Stream("", datasets)},
		Catalog: "/AcroForm << /Fields [] /XFA [(datasets) 1 0 R] >>",
		Pages:   []synthPage{{Content: visibleLines}},
	}
	doc = read(t, &gofastpdf.Extractor{}, data)
	stored := storedOf(doc)
	if stored == nil {
		t.Fatalf("no stored part; warnings %v", doc.Warnings)
	}
	want = fmt.Sprintf("error: the text that the file stores and shows on no page does not fit the %d bytes the stored part holds, where a string or a stream takes room for three times its bytes until it is read; the rest is not read", 16<<20)
	if got := withCode(stored.Warnings, gofastcore.WarnLimitExceeded); len(stored.Blocks) != 0 || strings.Join(got, "\n") != want {
		t.Errorf("the stored part: %d blocks, limit.exceeded:\n%s\nwant:\n%s", len(stored.Blocks), strings.Join(got, "\n"), want)
	}
}

// TestXMLPacketDamaged: a packet of XML whose stream cannot be decoded to
// its end is said, as input.stream_damaged, a warning; what was decoded
// is read. Before, the stream's error was not looked at, and what was
// decoded was read with nothing said. (Where the scanner stops before
// the end of a packet, the same code says where and why.
// A document type declaration with an internal
// subset, which stopped it, is now passed over: TestXMLPacketDoctype.)
func TestXMLPacketDamaged(t *testing.T) {
	check := func(t *testing.T, doc *gofastcore.Document, want []string) {
		t.Helper()
		if got := withCode(doc.Warnings, gofastcore.WarnInputStreamDamaged); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("input.stream_damaged:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	// A packet whose stream cannot be decoded to its end: what was
	// decoded is read, and said to be all.
	cutShort := func(packet string) string {
		z := pdftest.Deflate([]byte(packet))
		return pdftest.Stream("/Filter /FlateDecode", string(z[:len(z)*2/3]))
	}
	streamDamaged := func(label string) []string {
		return []string{"warning: " + label + " could not be decoded to its end: its stream is damaged; what was decoded is read"}
	}
	// Words enough for the stream to be compressed in several blocks,
	// so that its first are whole.
	var words strings.Builder
	for i := range 40000 {
		fmt.Fprintf(&words, "word%d ", i*7919%100003)
	}
	long := `<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title><d:description><rdf:Alt><rdf:li>` +
		words.String() + `</rdf:li></rdf:Alt></d:description>`
	xmp := xmpDoc(long, "")
	xmp.Objects[0] = strings.Replace(cutShort(xmpPacket(long)), "<< ", "<< /Type /Metadata /Subtype /XML ", 1)
	doc := mustExtract(t, xmp.bytes(), nil)
	check(t, doc, streamDamaged("the XMP metadata"))
	if doc.Metadata.Title != "A title" {
		t.Errorf("title %q", doc.Metadata.Title)
	}
	longData := strings.Replace(xfaDatasets, `<zip>75001</zip>`, `<zip>75001</zip><more>`+words.String()+`</more>`, 1)
	form := synthDoc{
		Objects: []string{pdftest.Stream("", xfaTemplate), cutShort(longData)},
		Catalog: "/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 1 0 R (datasets) 2 0 R] >>",
		Pages:   []synthPage{{Content: "BT /F1 12 Tf 72 700 Td (Please wait...) Tj ET"}},
	}
	doc = mustExtract(t, form.bytes(), nil)
	check(t, doc, streamDamaged("the XFA form"))
	if stored := storedOf(doc); stored == nil || !strings.Contains(blockText(stored), "75001") {
		t.Errorf("the stored part: %+v", stored)
	}

	// Well formed, nothing is said.
	check(t, mustExtract(t, xmpDoc(`<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title>`, "").bytes(), nil), nil)
	check(t, mustExtract(t, storedDoc().bytes(), nil), nil)
}
