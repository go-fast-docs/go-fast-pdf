// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// The encoding built into a Type 1 program was read only where a space
// stands between the code and the name ("dup 65 /eacute put"). A name
// begins at its slash: written "dup 65/eacute put", the entries were
// passed over, the font had no encoding of its own, and its text came
// out by StandardEncoding ("AB" for the codes 65 and 66). Both forms
// are read, mixed in one program too.
func TestType1EncodingWithNoSpaceBeforeTheName(t *testing.T) {
	for _, forms := range [][2]string{
		{"dup %d /%s put\n", "dup %d /%s put\n"},
		{"dup %d/%s put\n", "dup %d/%s put\n"},
		{"dup %d/%s put\n", "dup %d /%s put\n"},
		{"dup %d/%s put ", "dup\n%d/%s\nput\n"},
	} {
		var p bytes.Buffer
		p.WriteString("%!PS-AdobeFont-1.0: Test 001.000\n/FontName/Test def\n/Encoding 256 array\n0 1 255 {1 index exch/.notdef put} for\n")
		fmt.Fprintf(&p, forms[0], 65, "eacute")
		fmt.Fprintf(&p, forms[1], 66, "fi")
		p.WriteString("readonly def\ncurrentdict end\ncurrentfile eexec\n")
		b := pdftest.New()
		prog := b.AddStream("", p.Bytes())
		desc := b.Add(fmt.Sprintf("<< /Type /FontDescriptor /FontName /Test /Flags 4 /FontFile %d 0 R >>", prog))
		font := b.Add(fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+Test /FontDescriptor %d 0 R /FirstChar 65 /LastChar 66 /Widths [500 500] >>", desc))
		f, err := file.Open(pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{}).Bytes(), file.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if got, sh := show(Load(f, syntax.Value{Kind: syntax.Ref, N: int64(font)}), "AB"); got != "éfi" || sh.Unmapped != 0 {
			t.Errorf("%q, %q: text %q, %d codes with no text, want %q", forms[0], forms[1], got, sh.Unmapped, "éfi")
		}
	}
	// The tokens: a slash begins one wherever it stands.
	var got []string
	for _, tok := range type1Tokens([]byte("dup 65/eacute put /a/b c/ // x")) {
		got = append(got, string(tok))
	}
	if want := "[dup 65 /eacute put /a /b c / / / x]"; fmt.Sprint(got) != want {
		t.Errorf("tokens %v, want %s", got, want)
	}
}
