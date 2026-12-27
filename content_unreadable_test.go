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
)

// A content stream that the table puts at a wrong offset is looked for
// by a scan of the file, and the last header of its number that the
// scan finds is taken, as the newest: here text in a string of a later
// object. The page lost its text and said nothing above info ("found by
// scanning", "no text"). It says, as a warning, that its content stream
// could not be read. Nothing is recovered otherwise.
func TestPageWhoseContentIsNoStreamSaysSo(t *testing.T) {
	var b bytes.Buffer
	var offs []int
	b.WriteString("%PDF-1.7\n")
	obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
	obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 6 0 R >> >> >>\nendobj\n")
	obj("4 0 obj\n<< /Length 38 >>\nstream\nBT /F1 12 Tf 72 720 Td (Hello) Tj ET\nendstream\nendobj\n")
	offs[3] += 3 // a wrong offset
	obj("5 0 obj\n<< /Note (see 4 0 obj in the old file) >>\nendobj\n")
	obj("6 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")
	table := b.Len()
	b.WriteString("xref\n0 7\n0000000000 65535 f \n")
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 7 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", table)
	data := b.Bytes()
	d, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
	if err != nil || len(d.Parts) != 1 {
		t.Fatalf("%v, %v", d, err)
	}
	var said []gofastcore.Warning
	for _, w := range d.Parts[0].Warnings {
		if w.Severity >= gofastcore.SeverityWarning {
			said = append(said, w)
		}
	}
	if len(said) != 1 || said[0].Code != "pdf.content_stream_unreadable" || !strings.Contains(said[0].Message, "object 4") {
		t.Errorf("the page says %v; want one warning that its content stream, object 4, could not be read", d.Parts[0].Warnings)
	}
}

// A content stream that the page names and the file does not have, or
// that cannot be read, is a warning, which names the first such object
// and counts them. An object that the file has as null is no content
// (ISO 32000-1, 7.3.10), and nothing is wrong: none is given for it,
// where its place is wrong in the table too.
func TestContentStreamThatIsNullOrMissing(t *testing.T) {
	const missing = "a content stream of the page, object %s, could not be read: the file does not have the object, or it cannot be read"
	// An object stream, 8, that holds object 9, null; the table does not
	// name 9, and puts object 5, null as well, at a wrong offset.
	inStream := "9 0 null"
	for _, c := range []struct{ contents, want string }{
		{"4 0 R", ""},
		{"[4 0 R 4 0 R]", ""},
		{"5 0 R", ""},
		{"[9 0 R]", ""},
		{"6 0 R", ""}, // an empty array
		{"99 0 R", fmt.Sprintf(missing, "99")},
		{"7 0 R", fmt.Sprintf(missing, "7")}, // deleted
		// The file has the object, with nothing in it: in the table, and
		// as only a scan finds it.
		{"10 0 R", "a content stream of the page, object 10, could not be read: the object is empty"},
		{"11 0 R", "a content stream of the page, object 11, could not be read: the object is empty"},
		{"[4 0 R 98 0 R 99 0 R 98 0 R]", fmt.Sprintf(missing, "98") + " (the first of 3 such, of the 4 that the page names)"},
		{"[1 0 R 99 0 R]", "a content stream of the page, object 1, could not be read: the object is not a stream (dictionary) (the first of 2 such, of the 2 that the page names)"},
	} {
		var b bytes.Buffer
		offs := map[int]int{}
		b.WriteString("%PDF-1.7\n")
		obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
		obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
		obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
		obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents "+c.contents+" >>")
		obj(4, "null")
		obj(5, "null")
		offs[5] += 3
		obj(6, "[]")
		obj(8, fmt.Sprintf("<< /Type /ObjStm /N 1 /First 4 /Length %d >>\nstream\n%s\nendstream", len(inStream), inStream))
		obj(10, "")
		obj(11, "")
		table := b.Len()
		b.WriteString("xref\n0 9\n")
		for n := range 9 {
			if o, ok := offs[n]; ok {
				fmt.Fprintf(&b, "%010d 00000 n \n", o)
			} else {
				b.WriteString("0000000000 65535 f \n")
			}
		}
		fmt.Fprintf(&b, "10 1\n%010d 00000 n \n", offs[10])
		fmt.Fprintf(&b, "trailer\n<< /Size 11 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", table)
		d, err := gofastpdf.Extract(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()), nil)
		if err != nil || len(d.Parts) != 1 {
			t.Fatalf("%v, %v", d, err)
		}
		got := ""
		for _, w := range d.Parts[0].Warnings {
			if w.Code == gofastpdf.WarnContentStreamUnreadable {
				got += w.Message
			}
		}
		if got != c.want {
			t.Errorf("/Contents %s: said %q; want %q", c.contents, got, c.want)
		}
	}
}
