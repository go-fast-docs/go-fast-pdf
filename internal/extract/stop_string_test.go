// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// Whether a page was called off was looked at between operators only,
// every 1,024 of them: a page of one string of many codes, each looked
// up in the font's CMaps, was read to its end whatever Options.Stop
// said. The string is now ended, with words asked for and without.
func TestOneStringOfManyCodesIsCalledOff(t *testing.T) {
	b := pdftest.New()
	cid := b.Add("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Test /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> >>")
	tu := b.AddStream("", []byte("1 begincodespacerange <0000> <FFFF> endcodespacerange\n1 beginbfrange <0000> <FFFF> <0041> endbfrange\n"))
	font := fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", cid, tu)
	content := "BT /F1 12 Tf 72 720 Td <" + strings.Repeat("0001", 20000) + "> Tj ET"
	data := pdftest.Doc(pdftest.DocOptions{Base: b, Font: font}, pdftest.PageSpec{Content: content}).Bytes()
	for _, words := range []bool{false, true} {
		f := open(t, data, file.Limits{})
		pages := f.Pages()
		res := Page(f, &pages[0], Options{Words: words})
		if res.Err != nil || len(res.Text) < 20000 {
			t.Fatalf("words %v, not called off: %d bytes of text, %v", words, len(res.Text), res.Err)
		}
		var stop atomic.Bool
		stop.Store(true)
		if res = Page(f, &pages[0], Options{Words: words, Stop: &stop}); !errors.Is(res.Err, ErrStopped) {
			t.Errorf("words %v, called off: %d bytes of text, error %v, want ErrStopped", words, len(res.Text), res.Err)
		}
	}
}
