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

// A page whose content stream the limit on decoded bytes cuts keeps the
// text before the cut, and says how much was read (PDF-R8). The stream
// took all that was left of the limit, and the font was then refused,
// one of the standard 14 that decodes nothing included: the page had no
// text, the warnings said the rest of a page that was not read at all
// was not read, and part.no_text said the page had none.
func TestDecodeCutKeepsTheTextBefore(t *testing.T) {
	const limit = 64 << 10
	lines := make([]string, 4000) // about 100 KB of content
	for i := range lines {
		lines[i] = fmt.Sprintf("Line %d of a long page.", i+1)
	}
	content := pdftest.TextPage(lines...)
	if len(content) < 2*limit {
		t.Fatalf("content of %d bytes, want more than twice the limit", len(content))
	}
	// A ToUnicode map, which a font decodes when it is loaded.
	cmap := []byte("/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n" +
		"1 begincodespacerange <00> <FF> endcodespacerange\n" +
		"1 beginbfrange <20> <7E> <0020> endbfrange\nendcmap CMapName currentdict /CMap defineresource pop end end")
	for _, c := range []struct {
		name, font string
		want       string // in the page's text; "" for none
		warn       string // in the page's limit.exceeded
	}{
		{"standard font", pdftest.FontHelvetica, "Line 1 of a long page.",
			fmt.Sprintf("a content stream decodes to more than the %d bytes left of the page's limit on decoded bytes (Limits.MaxDecodedBytes); it was cut there, its first %d bytes are read and the rest is not", limit, limit)},
		// A font that decodes something (its ToUnicode map) does not fit
		// what the content left: its text is not read, and the warning
		// says why; the page is not said to have no text.
		{"font that decodes", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /ToUnicode %d 0 R >>", "",
			"a font that decodes to "},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := pdftest.New()
			font := c.font
			if strings.Contains(font, "%d") {
				font = fmt.Sprintf(font, b.AddStream("", cmap))
			}
			data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, pdftest.PageSpec{Content: content}).Bytes()
			doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
				&gofastcore.Options{Workers: 1, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Parts) == 0 {
				t.Fatal("no part")
			}
			p := &doc.Parts[0]
			text := p.Text()
			if c.want != "" && (!strings.Contains(text, c.want) || !strings.Contains(text, "Line 1000 of")) {
				t.Errorf("text has %d bytes, want the lines before the cut: %.80q", len(text), text)
			}
			if c.want == "" && text != "" {
				t.Errorf("text %.80q, want none", text)
			}
			var limits []string
			for _, w := range p.Warnings {
				switch w.Code {
				case gofastcore.WarnLimitExceeded:
					limits = append(limits, w.Message)
				case gofastcore.WarnPartNoText, gofastcore.WarnPartImageOnly:
					t.Errorf("%s: %s, but the limit cut the page", w.Code, w.Message)
				}
			}
			if !strings.Contains(strings.Join(limits, "\n"), c.warn) {
				t.Errorf("limit.exceeded %q, want %q", limits, c.warn)
			}
			if got, want := doc.Remarks("-max-decoded-bytes"), "raise -max-decoded-bytes to read more of it"; !strings.Contains(got, want) {
				t.Errorf("the remark %q, want one with %q", got, want)
			}
		})
	}
}
