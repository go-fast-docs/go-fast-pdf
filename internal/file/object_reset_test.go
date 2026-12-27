// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// farNum is an object number beyond the table of a small file (dense):
// its cell is in farCells.
const farNum = 5000000

// What is kept of the objects read is let go when what an object is can
// have changed, the objects numbered beyond the table too: those were
// kept for good once they had been parsed keepAfter times, whatever was
// found after. Here the file is read by scanning; object farNum is
// written twice, the second time in the last object stream, and the
// /Length of every object stream refers to it, so that it is read while
// the object streams are looked at.
func TestFarObjectIsTheOneOfTheFinalIndex(t *testing.T) {
	for _, num := range []int{500, farNum} {
		var b bytes.Buffer
		b.WriteString("%PDF-1.7\n")
		obj := func(n int, s string) { fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
		obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
		obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
		obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
		obj(num, "(old)")
		for i := range 2 * keepAfter {
			head, body := fmt.Sprintf("%d 0 ", 100+i), "(a)"
			if i == 2*keepAfter-1 {
				head, body = fmt.Sprintf("%d 0 ", num), "(new)"
			}
			obj(10+i, fmt.Sprintf("<< /Type /ObjStm /N 1 /First %d /Length %d 0 R >>\nstream\n%s\nendstream", len(head), num, head+body))
		}
		b.WriteString("trailer\n<< /Root 1 0 R >>\n")
		f, err := Open(b.Bytes(), Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Object(int64(num)); string(got.Data) != "new" {
			t.Errorf("object %d is %q; want the later one, %q", num, got.Data, "new")
		}
		// What is counted as kept for good is what is kept so.
		held := int64(0)
		f.farCells.Range(func(_, c any) bool {
			if s := c.(*objCell).slot.Load(); s != nil {
				held += s.weigh()
			}
			return true
		})
		if got := f.pinned.Load(); num == farNum && got != held {
			t.Errorf("object %d: %d bytes are counted as kept for good, and %d are", num, got, held)
		}
	}
}

// The same of an object read before the encryption of the file is set
// up: entries of the encryption dictionary refer to it, and it was kept
// as it is written, still encrypted, with nothing said.
func TestFarObjectReadBeforeTheEncryption(t *testing.T) {
	for _, num := range []int{50, farNum} {
		doc := newEncDoc(stdCF, "StdCF", "StdCF", true)
		// Each of these is read before the encryption is known. They do
		// not matter to it, or have the same value when they are absent.
		dict := strings.NewReplacer("/Length 128 ", "", "/EncryptMetadata true", "").Replace(doc.dict)
		for _, key := range []string{"OE", "UE", "Perms", "EncryptMetadata", "Length"} {
			dict += fmt.Sprintf(" /%s %d 0 R", key, num)
		}
		var b bytes.Buffer
		offs := map[int]int{}
		b.WriteString("%PDF-1.5\n")
		obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
		obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
		obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
		obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
		obj(4, "<< "+dict+" >>")
		obj(num, hexString(doc.seal(cipherAESV2, num, "the title")))
		table := b.Len()
		b.WriteString("xref\n0 5\n0000000000 65535 f \n")
		for n := 1; n < 5; n++ {
			fmt.Fprintf(&b, "%010d 00000 n \n", offs[n])
		}
		fmt.Fprintf(&b, "%d 1\n%010d 00000 n \ntrailer\n<< /Size %d /Root 1 0 R /Encrypt 4 0 R /ID [<%x> <%x>] >>\nstartxref\n%d\n%%%%EOF\n",
			num, offs[num], num+1, "0123456789abcdef", "0123456789abcdef", table)
		f, err := Open(b.Bytes(), Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Object(int64(num)); string(got.Data) != "the title" {
			t.Errorf("object %d is %q; want it decrypted", num, got.Data)
		}
	}
}
