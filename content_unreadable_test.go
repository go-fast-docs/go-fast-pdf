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
