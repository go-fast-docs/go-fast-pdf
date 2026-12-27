// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"testing"
)

// xrefStmWithRefs is a file with a cross-reference table whose trailer
// names a cross-reference stream too (/XRefStm), and the stream's
// /Length is a reference to an object that the table has just named.
func xrefStmWithRefs() []byte {
	var b bytes.Buffer
	var offs []int
	b.WriteString("%PDF-1.5\n")
	obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
	obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>\nendobj\n")
	obj("4 0 obj\n3\nendobj\n")
	stm := b.Len()
	b.WriteString("5 0 obj\n<< /Type /XRef /W [1 1 1] /Index [0 1] /Size 6 /Length 4 0 R >>\nstream\n\x00\x00\x00\nendstream\nendobj\n")
	table := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 6 /Root 1 0 R /XRefStm %d >>\nstartxref\n%d\n%%%%EOF\n", stm, table)
	return b.Bytes()
}

// A cross-reference stream is decoded while the cross-reference data is
// read, and its /Length and its filters can be references. When a table
// read before it had named the object, the reader looked for it in the
// list of objects kept, which is made when all the data is read: an
// index out of range, a panic, while the file is opened. The object is
// read as the table read so far finds it.
func TestReferenceWhileTheXRefDataIsRead(t *testing.T) {
	f, err := Open(xrefStmWithRefs(), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt, _ := f.Rebuilt(); rebuilt || len(f.Pages()) != 1 {
		t.Errorf("rebuilt %v, %d pages; want the file read by its cross-reference data, with its page", rebuilt, len(f.Pages()))
	}
	if n, ok := f.Object(4).Integer(); !ok || n != 3 {
		t.Errorf("object 4 is %v", f.Object(4))
	}
}
