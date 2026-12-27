// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// A cross-reference stream is not encrypted, nor are the strings of its
// dictionary. Which object is one was decided by its saying /Type
// /XRef: a stream that says so, written in the clear in a file that
// encrypts its streams, was read as written, and the strings of any
// object that says so were not decrypted. It is decided by the
// cross-reference data having been read from it.
func TestXRefStreamIsOneByItsRoute(t *testing.T) {
	for _, xrefStream := range []bool{false, true} {
		doc := newEncDoc(stdCF, "StdCF", "StdCF", true)
		doc.b.XRefStream = xrefStream
		var clear, sealed, dict int
		f := doc.build(t, cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			clear, sealed, dict = b.Reserve(), b.Reserve(), b.Reserve()
			b.Set(clear, pdftest.Stream("/Type /XRef", "written in the clear, 32 bytes!!"+"and 32 more of it, as two blocks."))
			b.Set(sealed, pdftest.Stream("/Type /XRef", doc.seal(cipherAESV2, sealed, "encrypted, whatever it says it is")))
			b.Set(dict, fmt.Sprintf("<< /Type /XRef /Said %s /Written (in the clear) >>", hexString(doc.seal(cipherAESV2, dict, "a string of the file"))))
		})
		if got := content(t, f, 0); got != "the content stream" {
			t.Errorf("xref stream %v: content %q", xrefStream, got)
		}
		if got := string(f.Info().Get("Title").Data); got != "the title" {
			t.Errorf("xref stream %v: title %q", xrefStream, got)
		}
		if got, err := f.Decode(f.Object(int64(sealed)), nil, 0); err != nil || string(got) != "encrypted, whatever it says it is" {
			t.Errorf("xref stream %v: a stream that says /Type /XRef: %q, %v; want it decrypted", xrefStream, got, err)
		}
		if got, _ := f.Decode(f.Object(int64(clear)), nil, 0); string(got) == "written in the clear, 32 bytes!!and 32 more of it, as two blocks." {
			t.Errorf("xref stream %v: a stream written in the clear that says /Type /XRef was read as written in a file that encrypts its streams", xrefStream)
		}
		v := f.Object(int64(dict))
		if got := string(v.Get("Said").Data); got != "a string of the file" {
			t.Errorf("xref stream %v: the string of an object that says /Type /XRef is %q; want it decrypted", xrefStream, got)
		}
		if got := string(v.Get("Written").Data); got == "in the clear" {
			t.Errorf("xref stream %v: a string written in the clear in an object that says /Type /XRef was read as written", xrefStream)
		}
		if got := len(f.xrefStms); got != map[bool]int{false: 0, true: 1}[xrefStream] {
			t.Fatalf("xref stream %v: %d cross-reference streams read", xrefStream, got)
		}
		if !xrefStream {
			continue
		}
		// The cross-reference stream itself, read as an object: the
		// strings of its /ID are as written.
		at := f.xrefStms[0]
		for num := int64(1); num < int64(f.Size()); num++ {
			if e, _ := f.entryOf(num); e.kind == entryOffset && e.off == at {
				id := f.Object(num).Get("ID").Elems()
				if len(id) != 2 || string(id[0].Data) != "0123456789abcdef" {
					t.Errorf("the /ID of the cross-reference stream, read as object %d, is %v", num, id)
				}
				return
			}
		}
		t.Error("the cross-reference stream is not an object of its own table")
	}
}
