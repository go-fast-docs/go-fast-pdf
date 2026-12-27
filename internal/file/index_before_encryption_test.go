// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// encryptedWithEarlyScan is an encrypted file (AES-128, strings and
// streams) with a cross-reference table whose trailer names a
// cross-reference stream too (/XRefStm). The /Length of that stream is
// a reference to object 9, which the table does not name: it is found
// by scanning the file, while the cross-reference data is read, and
// before the encryption of the file is known. The table does not name
// objects 10, a string, and 12, which is in the object stream 11,
// either.
func encryptedWithEarlyScan(doc *encDoc) []byte {
	var b bytes.Buffer
	offs := map[int]int{}
	b.WriteString("%PDF-1.5\n")
	obj := func(n int, body string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body) }
	stream := func(n int, dict, data string) {
		data = doc.seal(cipherAESV2, n, data)
		obj(n, fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data))
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R >>")
	stream(4, "", "BT (the page) Tj ET")
	obj(6, "<< "+doc.dict+" >>")
	xrefStm := b.Len()
	b.WriteString("5 0 obj\n<< /Type /XRef /W [1 1 1] /Index [0 1] /Size 7 /Length 9 0 R >>\nstream\n\x00\x00\x00\nendstream\nendobj\n")
	named := []int{1, 2, 3, 4, 5, 6}
	offs[5] = xrefStm
	// What the table does not name.
	fmt.Fprintf(&b, "9 0 obj\n3\nendobj\n")
	fmt.Fprintf(&b, "10 0 obj\n%s\nendobj\n", hexString(doc.seal(cipherAESV2, 10, "a string of the file")))
	inside := "12 0 (a string in the object stream)"
	sealed := doc.seal(cipherAESV2, 11, inside)
	fmt.Fprintf(&b, "11 0 obj\n<< /Type /ObjStm /N 1 /First 5 /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(sealed), sealed)
	table := b.Len()
	b.WriteString("xref\n0 7\n0000000000 65535 f \n")
	for _, n := range named {
		fmt.Fprintf(&b, "%010d 00000 n \n", offs[n])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 7 /Root 1 0 R /Encrypt 6 0 R /ID [<%x> <%x>] /XRefStm %d >>\nstartxref\n%d\n%%%%EOF\n",
		"0123456789abcdef", "0123456789abcdef", xrefStm, table)
	return b.Bytes()
}

// The scan for an object that the cross-reference data does not name
// can be made while that data is read, for a reference in a
// cross-reference stream's dictionary: before the encryption of the
// file is set up. It looks at the object streams of the file, which are
// then still encrypted: it found nothing in them, and what it found was
// kept for as long as the file is open. An object in an object stream
// that the cross-reference data does not name was not found, in a file
// that has it. What is read before the encryption is set up is not
// kept past it.
func TestScanBeforeTheEncryptionIsSetUp(t *testing.T) {
	doc := newEncDoc(stdCF, "StdCF", "StdCF", true)
	data := encryptedWithEarlyScan(doc)
	for _, order := range [][]int64{{10, 12}, {12, 10}} {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if rebuilt, _ := f.Rebuilt(); rebuilt || len(f.Pages()) != 1 || content(t, f, 0) != "BT (the page) Tj ET" {
			t.Fatalf("rebuilt %v, %d pages; want the file read by its cross-reference data, with its page", rebuilt, len(f.Pages()))
		}
		want := map[int64]string{10: "a string of the file", 12: "a string in the object stream"}
		for _, num := range order {
			if got := f.Object(num); string(got.Data) != want[num] {
				t.Errorf("order %v: object %d is %v; want the string %q", order, num, got, want[num])
			}
		}
		if n, ok := f.Object(9).Integer(); !ok || n != 3 {
			t.Errorf("order %v: object 9 is %v", order, f.Object(9))
		}
		for _, w := range f.Warnings() {
			if w.Severity > gofastcore.SeverityInfo {
				t.Errorf("order %v: said %v", order, w)
			}
		}
	}
}
