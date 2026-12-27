// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// toUnicodeFont loads a font of one byte a code, WinAnsiEncoding, whose
// ToUnicode stream has the given dictionary entries and data, from a
// file opened with the limit for one stream.
func toUnicodeFont(t *testing.T, dict string, raw []byte, limit int64) (*Font, *file.File) {
	t.Helper()
	b := pdftest.New()
	tu := b.AddStream(dict, raw)
	font := fmt.Sprintf("<< /Type /Font /Subtype /TrueType /BaseFont /ABCDEF+Test /Encoding /WinAnsiEncoding /FirstChar 65 /LastChar 90 /ToUnicode %d 0 R >>", tu)
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, pdftest.PageSpec{}).Bytes()
	f, err := file.Open(data, file.Limits{MaxStreamBytes: limit})
	if err != nil {
		t.Fatal(err)
	}
	// The stream is object 1, the catalog 2, the page tree 3, the font 4.
	ft := Load(f, syntax.Value{Kind: syntax.Ref, N: 4})
	if ft == nil {
		t.Fatal("no font")
	}
	return ft, f
}

// A ToUnicode stream that could not be decoded, that was decoded in part,
// that was cut at the limit for one stream, or that decodes and is no
// CMap, was read as far as it went, or not at all, and nothing was said:
// the text of the font came out by its encoding, or half by each. The
// text is what it was; the document now says which font, and why. A CMap
// that is whole says nothing, whether it maps codes or none.
func TestToUnicodeStreamNotReadWholeIsSaid(t *testing.T) {
	// The alphabet backwards: A shows Z, B shows Y.
	var cm bytes.Buffer
	cm.WriteString("/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n1 begincodespacerange <00> <FF> endcodespacerange\n26 beginbfchar\n")
	for i := range 26 {
		fmt.Fprintf(&cm, "<%02X> <%04X>\n", 0x41+i, 'Z'-i)
	}
	cm.WriteString("endbfchar\nendcmap\n")
	whole := pdftest.Deflate(cm.Bytes())
	// For the limit: one mapping, a long comment, another mapping.
	long := "1 begincodespacerange <00> <FF> endcodespacerange\n1 beginbfchar <41> <005A> endbfchar\n% " +
		strings.Repeat("x", 8000) + "\n1 beginbfchar <42> <0059> endbfchar\n"
	const font = "the font of object 4"
	for _, c := range []struct {
		name        string
		dict        string
		raw         []byte
		limit       int64
		text        string
		code        string
		severity    gofastcore.Severity
		message     string
		messageHead string
	}{
		{name: "whole", dict: "/Filter /FlateDecode", raw: whole, text: "ZYXCBA"},
		{name: "whole, not compressed", raw: cm.Bytes(), text: "ZYXCBA"},
		{name: "a CMap that maps nothing", raw: []byte("/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n1 begincodespacerange <00> <FF> endcodespacerange\nendcmap end end\n"), text: "ABCXYZ"},
		{name: "a CMap of one keyword", raw: []byte("begincmap endcmap"), text: "ABCXYZ"},
		{name: "cut in the compressed data", dict: "/Filter /FlateDecode", raw: whole[:len(whole)*2/3], text: "ZYXXYZ",
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			message: "the ToUnicode CMap of " + font + " is damaged: what could be decoded before the damage was read, and a code whose text it gives after that is read as if it gave none"},
		{name: "not compressed data at all", dict: "/Filter /FlateDecode", raw: []byte("this is not deflate data at all"), text: "ABCXYZ",
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			messageHead: "the ToUnicode CMap of " + font + " could not be decoded, and the text of the font is read without it: "},
		{name: "a filter that is not known", dict: "/Filter /NoSuchDecode", raw: cm.Bytes(), text: "ABCXYZ",
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			messageHead: "the ToUnicode CMap of " + font + " could not be decoded, and the text of the font is read without it: "},
		{name: "compressed data with no filter named", raw: whole, text: "ABCXYZ",
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			message: "the ToUnicode stream of " + font + " holds no CMap, and the text of the font is read without it"},
		{name: "text that is no CMap", raw: []byte("Lorem ipsum dolor sit amet, 12 dict begin end"), text: "ABCXYZ",
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			message: "the ToUnicode stream of " + font + " holds no CMap, and the text of the font is read without it"},
		{name: "an empty stream", raw: nil, text: "ABCXYZ",
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			message: "the ToUnicode stream of " + font + " holds no CMap, and the text of the font is read without it"},
		{name: "within the limit for one stream", dict: "/Filter /FlateDecode", raw: pdftest.Deflate([]byte(long)), text: "ZYCXYZ"},
		{name: "cut at the limit for one stream", dict: "/Filter /FlateDecode", raw: pdftest.Deflate([]byte(long)), limit: 4096, text: "ZBCXYZ",
			code: gofastcore.WarnLimitExceeded, severity: gofastcore.SeverityError,
			message: "the ToUnicode CMap of " + font + " decodes to more than the limit of 4096 bytes on one stream; it was cut there: its first 4096 bytes are read, and a code whose text it gives after them is read as if it gave none"},
		{name: "cut at the limit, not compressed", raw: []byte(long), limit: 4096, text: "ZBCXYZ",
			code: gofastcore.WarnLimitExceeded, severity: gofastcore.SeverityError,
			message: "the ToUnicode CMap of " + font + " decodes to more than the limit of 4096 bytes on one stream; it was cut there: its first 4096 bytes are read, and a code whose text it gives after them is read as if it gave none"},
	} {
		ft, f := toUnicodeFont(t, c.dict, c.raw, c.limit)
		if got, _ := show(ft, "ABCXYZ"); got != c.text {
			t.Errorf("%s: text %q, want %q", c.name, got, c.text)
		}
		var got []gofastcore.Warning
		for _, w := range f.Warnings() {
			if w.Code == gofastcore.WarnInputStreamDamaged || w.Code == gofastcore.WarnLimitExceeded {
				got = append(got, w)
			}
		}
		switch {
		case c.code == "" && len(got) > 0:
			t.Errorf("%s: %v, want no warning of the stream", c.name, got)
		case c.code == "":
		case len(got) != 1 || got[0].Code != c.code || got[0].Severity != c.severity:
			t.Errorf("%s: %+v, want one %s", c.name, got, c.code)
		case c.message != "" && got[0].Message != c.message:
			t.Errorf("%s: message\n%s\nwant\n%s", c.name, got[0].Message, c.message)
		case c.messageHead != "" && (!strings.HasPrefix(got[0].Message, c.messageHead) || len(got[0].Message) == len(c.messageHead)):
			t.Errorf("%s: message\n%s\nwant it to begin\n%s", c.name, got[0].Message, c.messageHead)
		}
	}
}

// A stream whose only keywords are those of the sections for codes that
// have no glyph, or the end of a CMap, is a CMap: it was told that it
// "holds no CMap". Data with only the keyword that ends a section is
// none.
func TestCMapKeywordsOfNotdefSections(t *testing.T) {
	const font = "the font of object 4"
	for raw, isCMap := range map[string]bool{
		"1 beginnotdefrange <00> <1F> 1 endnotdefrange": true,
		"1 beginnotdefchar <00> 1 endnotdefchar":        true,
		"end end endcmap":                               true,
		"1 endnotdefrange endbfchar endcodespacerange":  false,
		"notdefrange beginnotdef":                       false,
	} {
		if got := parseCMap([]byte(raw)).written; got != isCMap {
			t.Errorf("%q: a keyword of a CMap found: %v, want %v", raw, got, isCMap)
		}
		_, f := toUnicodeFont(t, "", []byte(raw), 0)
		said := false
		for _, w := range f.Warnings() {
			said = said || w.Message == "the ToUnicode stream of "+font+" holds no CMap, and the text of the font is read without it"
		}
		if said == isCMap {
			t.Errorf("%q: \"holds no CMap\" said: %v, want %v", raw, said, !isCMap)
		}
	}
}

// encodingFont loads a composite font whose /Encoding is a CMap stream
// with the given dictionary entries and data, from a file opened with
// the limit for one stream.
func encodingFont(t *testing.T, dict string, raw []byte, limit int64) (*Font, *file.File) {
	t.Helper()
	b := pdftest.New()
	enc := b.AddStream("/Type /CMap /CMapName /Test-H "+dict, raw)
	desc := b.Add("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /ABCDEF+Test /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /DW 1000 >>")
	font := fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /ABCDEF+Test /Encoding %d 0 R /DescendantFonts [%d 0 R] >>", enc, desc)
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, pdftest.PageSpec{}).Bytes()
	f, err := file.Open(data, file.Limits{MaxStreamBytes: limit})
	if err != nil {
		t.Fatal(err)
	}
	// The stream is object 1, the descendant 2, the catalog 3, the page
	// tree 4, the font 5.
	ft := Load(f, syntax.Value{Kind: syntax.Ref, N: 5})
	if ft == nil {
		t.Fatal("no font")
	}
	return ft, f
}

// The CMap stream that is the encoding of a composite font says how
// long its codes are and which glyph each is. One that could not be
// decoded was dropped with its error: the font was read as one with
// codes of two bytes, and nothing was said; one decoded in part, or cut
// at the limit for one stream, was read as far as it went and nothing
// was said either. The codes are read as they were; the document says
// which font, and why, as it does of a ToUnicode stream.
func TestEncodingCMapStreamNotReadWholeIsSaid(t *testing.T) {
	cm := "/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n1 begincodespacerange <00> <FF> endcodespacerange\n1 begincidrange <00> <FF> 0 endcidrange\nendcmap\n"
	whole := pdftest.Deflate([]byte(cm))
	long := "1 begincodespacerange <00> <FF> endcodespacerange\n% " + strings.Repeat("x", 8000) + "\n1 begincidrange <00> <FF> 0 endcidrange\n"
	const font = "the font of object 5"
	for _, c := range []struct {
		name        string
		dict        string
		raw         []byte
		limit       int64
		bytes       int // of one code
		code        string
		severity    gofastcore.Severity
		message     string
		messageHead string
	}{
		{name: "whole", dict: "/Filter /FlateDecode", raw: whole, bytes: 1},
		{name: "whole, not compressed", raw: []byte(cm), bytes: 1},
		{name: "not compressed data at all", dict: "/Filter /FlateDecode", raw: []byte("this is not deflate data at all"), bytes: 2,
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			messageHead: "the encoding CMap of " + font + " could not be decoded, and its codes were read as two bytes each: "},
		{name: "a filter that is not known", dict: "/Filter /NoSuchDecode", raw: []byte(cm), bytes: 2,
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			messageHead: "the encoding CMap of " + font + " could not be decoded, and its codes were read as two bytes each: "},
		// What is decoded before the cut does not reach the codespace
		// ranges: the codes are read as two bytes, which the font says
		// too (input.repaired).
		{name: "cut in the compressed data", dict: "/Filter /FlateDecode", raw: whole[:len(whole)*2/3], bytes: 2,
			code: gofastcore.WarnInputStreamDamaged, severity: gofastcore.SeverityWarning,
			message: "the encoding CMap of " + font + " is damaged: what could be decoded before the damage was read, and a code that it maps after that is read as one it does not map"},
		{name: "cut at the limit for one stream", dict: "/Filter /FlateDecode", raw: pdftest.Deflate([]byte(long)), limit: 4096, bytes: 1,
			code: gofastcore.WarnLimitExceeded, severity: gofastcore.SeverityError,
			message: "the encoding CMap of " + font + " decodes to more than the limit of 4096 bytes on one stream; it was cut there: its first 4096 bytes are read, and a code that it maps after them is read as one it does not map"},
	} {
		ft, f := encodingFont(t, c.dict, c.raw, c.limit)
		if _, n := ft.space.next([]byte("ABCD")); n != c.bytes {
			t.Errorf("%s: a code of %d bytes, want %d", c.name, n, c.bytes)
		}
		var got []gofastcore.Warning
		for _, w := range f.Warnings() {
			if w.Code == gofastcore.WarnInputStreamDamaged || w.Code == gofastcore.WarnLimitExceeded {
				got = append(got, w)
			}
		}
		switch {
		case c.code == "" && len(got) > 0:
			t.Errorf("%s: %v, want no warning of the stream", c.name, got)
		case c.code == "":
		case len(got) != 1 || got[0].Code != c.code || got[0].Severity != c.severity:
			t.Errorf("%s: %+v, want one %s", c.name, got, c.code)
		case c.message != "" && got[0].Message != c.message:
			t.Errorf("%s: message\n%s\nwant\n%s", c.name, got[0].Message, c.message)
		case c.messageHead != "" && (!strings.HasPrefix(got[0].Message, c.messageHead) || len(got[0].Message) == len(c.messageHead)):
			t.Errorf("%s: message\n%s\nwant it to begin\n%s", c.name, got[0].Message, c.messageHead)
		}
	}
}
