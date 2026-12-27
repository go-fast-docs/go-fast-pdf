// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

// wrongOffsets is a file of pages pages, each with a content stream of
// its own that shows its number, whose cross-reference table names
// every object and gives the content streams of the pages from wrong
// on offsets that are three bytes off: those are found by scanning the
// file. filler bytes of endobj lines stand before the table, so that
// the scan takes a while.
func wrongOffsets(pages, wrong, filler int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := make([]int, 3+2*pages)
	obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", 3+2*i)
	}
	obj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> >>", kids.String(), pages))
	for i := range pages {
		obj(3+2*i, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Contents %d 0 R >>", 4+2*i))
		content := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Page number %d of the file.) Tj ET", i+1)
		obj(4+2*i, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
		if i+1 >= wrong {
			offs[4+2*i] += 3
		}
	}
	b.Write(bytes.Repeat([]byte("endobj\n"), filler/7))
	table := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs))
	for _, o := range offs[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs), table)
	return b.Bytes()
}

// wantEveryPage reads each page of the handle by itself and fails for
// one that does not have its text.
func wantEveryPage(t *testing.T, f *gofastpdf.File, pages int, when string) {
	t.Helper()
	for n := 1; n <= pages; n++ {
		p, err := f.Page(n)
		if err != nil {
			t.Fatal(err)
		}
		part, err := p.Part()
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf("Page number %d of the file.", n); !strings.Contains(part.Text(), want) {
			t.Errorf("%s: page %d has %q and %d warnings; want %q", when, n, part.Text(), len(part.Warnings), want)
		}
	}
}

// A reading of the pages that is ended early ends what the pages being
// read had set off: the scan of the file for the objects that its
// table gets wrong. The pages that waited for that scan were told that
// the objects are not in the file, and that was kept for the handle:
// every reading after it had those pages empty, with nothing said but
// that they have no text. Nothing that a reading given up read is kept.
func TestPagesAfterAReadingEndedEarly(t *testing.T) {
	const pages = 24
	data := wrongOffsets(pages, 10, 6<<20)
	for round := range 3 {
		f, err := gofastpdf.OpenBytes(data, &gofastcore.Options{Workers: 12})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, err := range f.Parts(context.Background()) {
			if err != nil {
				t.Fatal(err)
			}
			n++
			break
		}
		if n != 1 {
			t.Fatalf("%d parts", n)
		}
		wantEveryPage(t, f, pages, fmt.Sprintf("round %d, after a loop over the parts that was left at the first", round))
		f.Close()
	}
}

// The same of a document asked for with a deadline that passes while
// the file is scanned: the document is not made, and one asked for
// again from the same handle has every page.
func TestDocumentAgainAfterADeadline(t *testing.T) {
	const pages = 24
	data := wrongOffsets(pages, 10, 6<<20)
	for _, workers := range []int{1, 4} {
		f, err := gofastpdf.OpenBytes(data, &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		// The pages before the tenth take far less than this, and the
		// scan that the tenth sets off far more: where the deadline
		// falls otherwise, nothing was given up and the test says
		// nothing.
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Millisecond)
		doc, err := f.Document(ctx)
		cancel()
		if err == nil {
			t.Logf("workers %d: the document was read before the deadline (%d parts)", workers, len(doc.Parts))
		}
		doc, err = f.Document(context.Background())
		if err != nil || len(doc.Parts) != pages {
			t.Fatalf("workers %d: the document again: %v", workers, err)
		}
		for i := range doc.Parts {
			if want := fmt.Sprintf("Page number %d of the file.", i+1); !strings.Contains(doc.Parts[i].Text(), want) {
				t.Errorf("workers %d: again after the deadline, page %d has %q; want %q", workers, i+1, doc.Parts[i].Text(), want)
			}
		}
		wantEveryPage(t, f, pages, fmt.Sprintf("workers %d, after a deadline", workers))
		f.Close()
	}
}
