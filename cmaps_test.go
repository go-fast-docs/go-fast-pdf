// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// repairedWith returns the document's input.repaired warnings that
// contain each of parts, at severity warning.
func repairedWith(t *testing.T, data []byte, parts ...string) []string {
	t.Helper()
	e, err := extractBytes(data, extractOpts{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, w := range e.Doc.Warnings {
		if w.Code != gofastcore.WarnInputRepaired || w.Severity != gofastcore.SeverityWarning {
			continue
		}
		all := true
		for _, p := range parts {
			all = all && strings.Contains(w.Message, p)
		}
		if all {
			out = append(out, w.Message)
		}
	}
	return out
}

// TestCMapRangeOfTwoLengths: a ToUnicode range whose two codes are
// written with different numbers of bytes is read by their values, as
// pdftotext reads it, and the document says the CMap breaks the rules
// (R21).
func TestCMapRangeOfTwoLengths(t *testing.T) {
	b := pdftest.New()
	tu := "/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n" +
		"1 beginbfrange\n<0041> <5A> <0041>\nendbfrange\n2 beginbfchar\n<0003> <0020>\n<0061> <0061>\nendbfchar\nendcmap\nend\nend"
	font := type0Font(b, "/DW 500", tu)
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font},
		pdftest.PageSpec{Content: "BT /F1 12 Tf 72 720 Td <004200410044000300610061> Tj ET"}).Bytes()
	textCase(t, "R21", data, "BAD aa", withOracle)
	if got := repairedWith(t, data, "ToUnicode CMap", "1 range whose two codes differ in length"); len(got) != 1 {
		t.Errorf("input.repaired: %q", got)
	}
}

// TestUTF8EncodingCMap: a font whose encoding is UniJIS-UTF8-H has its
// codes read as UTF-8, as pdftotext reads them; one whose encoding is a
// CMap this library does not know says how it read the codes (R22).
func TestUTF8EncodingCMap(t *testing.T) {
	b := pdftest.New()
	cid := b.Add("<< /Type /Font /Subtype /CIDFontType0 /BaseFont /KozMinPr6N-Regular /CIDSystemInfo << /Registry (Adobe) /Ordering (Japan1) /Supplement 6 >> /DW 1000 >>")
	font := fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /KozMinPr6N-Regular /Encoding /UniJIS-UTF8-H /DescendantFonts [%d 0 R] >>", cid)
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font},
		pdftest.PageSpec{Content: "BT /F1 20 Tf 72 700 Td <E697A5E69CAC41> Tj ET"}).Bytes()
	textCase(t, "R22", data, "日本A", withOracle)

	b = pdftest.New()
	cid = b.Add("<< /Type /Font /Subtype /CIDFontType0 /BaseFont /Test /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /DW 1000 >>")
	tu := b.AddStream("", []byte("1 begincodespacerange <0000> <FFFF> endcodespacerange 1 beginbfchar <0041> <0041> endbfchar"))
	font = fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding /Custom-H /ToUnicode %d 0 R /DescendantFonts [%d 0 R] >>", tu, cid)
	data = pdftest.Doc(pdftest.DocOptions{Base: b, Font: font},
		pdftest.PageSpec{Content: "BT /F1 20 Tf 72 700 Td <0041> Tj ET"}).Bytes()
	if got := repairedWith(t, data, "names /Custom-H as its encoding, a CMap this library does not have; its codes were read as two bytes each"); len(got) != 1 {
		t.Errorf("input.repaired: %q", got)
	}
}

// TestCIDWidthsPastFourRanges: a CID inside a wide range of /W that
// five narrower ranges follow has the wide range's width, not /DW, so
// no space appears inside the word (R32). Not checked against
// pdftotext, which reads "AB CD": poppler looks for the CID only in the
// range of /W that starts last before it, here 40 [500], and gives it
// /DW.
func TestCIDWidthsPastFourRanges(t *testing.T) {
	b := pdftest.New()
	tu := toUnicodeCMap("<0000> <FFFF>", "<0041> <0041>", "<0042> <0042>", "<0043> <0043>", "<0044> <0044>")
	font := type0Font(b, "/DW 500 /W [1 200 1000 3 [278] 10 [500] 20 [500] 30 [500] 40 [500]]", tu)
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font},
		pdftest.PageSpec{Content: "BT /F1 12 Tf 72 700 Td <00410042> Tj 24 0 Td <00430044> Tj ET"}).Bytes()
	textCase(t, "R32", data, "ABCD", noOracle)
}

// TestCMapBoundsAndEmptyRanges: codespace ranges past the 256 a CMap
// keeps are a cut, with limit.exceeded and their count, and a range of
// several codes whose text is empty is counted in the CMap's
// input.repaired warning. Both were passed over without a word.
func TestCMapBoundsAndEmptyRanges(t *testing.T) {
	var cs strings.Builder
	cs.WriteString("300 begincodespacerange\n")
	for i := range 300 {
		fmt.Fprintf(&cs, "<%04X> <%04X>\n", i*2, i*2+1)
	}
	cs.WriteString("endcodespacerange\n")
	b := pdftest.New()
	font := type0Font(b, "/DW 500", cs.String()+"1 beginbfrange <0041> <0043> <0041> endbfrange\n1 beginbfrange <0050> <0052> <> endbfrange")
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font},
		pdftest.PageSpec{Content: "BT /F1 12 Tf 72 720 Td <004100420043> Tj ET"}).Bytes()
	e, err := extractBytes(data, extractOpts{})
	if err != nil {
		t.Fatal(err)
	}
	var limits []string
	for _, p := range e.Doc.Parts {
		for _, w := range p.Warnings {
			if w.Code == gofastcore.WarnLimitExceeded {
				limits = append(limits, w.Message)
			}
		}
	}
	if len(limits) != 1 || !strings.Contains(limits[0], "codespace ranges of CMaps past 256 were not read") || !strings.Contains(limits[0], "(44 ranges)") {
		t.Errorf("limit.exceeded %q, want one on 44 codespace ranges", limits)
	}
	if got := repairedWith(t, data, "ToUnicode CMap", "1 range whose text is empty"); len(got) != 1 {
		t.Errorf("input.repaired: %q", got)
	}
}
