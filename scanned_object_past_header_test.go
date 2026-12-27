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

// scannedFile is a one-page file with no cross-reference data, read by
// scanning it, whose document information is info, followed by tail.
func scannedFile(info, tail string) []byte { return scannedFileWith(info, tail, "") }

// scannedFileWith is scannedFile whose page has more entries.
func scannedFileWith(info, tail, page string) []byte {
	const content = "BT /F1 12 Tf 72 720 Td (A file read by scanning) Tj ET"
	return []byte("%PDF-1.7\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> " + page + " >>\nendobj\n" +
		fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content) +
		"5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n" +
		"6 0 obj\n" + info + "\nendobj\n" +
		tail +
		"trailer\n<< /Root 1 0 R /Info 6 0 R >>\n")
}

// In a file read by scanning, a title that holds what reads as the
// header of an object ended there, and the author after it was not
// read. Both are read, and nothing is said of the object.
func TestScannedFileWithAHeaderInItsTitle(t *testing.T) {
	data := scannedFile("<< /Title (as written in\n9 0 obj of the old file) /Author (Someone) /Keep [1 2 3] >>", "")
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Metadata.Title; got != "as written in\n9 0 obj of the old file" && got != "as written in 9 0 obj of the old file" {
		t.Errorf("the title is %q", got)
	}
	if got := doc.Metadata.Authors; len(got) != 1 || got[0] != "Someone" {
		t.Errorf("the authors are %q", got)
	}
	if len(doc.Parts) != 1 || !strings.Contains(doc.Markdown(), "A file read by scanning") {
		t.Errorf("the page is not read: %q", doc.Markdown())
	}
	for _, w := range doc.Warnings {
		if strings.Contains(w.Message, "not closed where the next object begins") {
			t.Errorf("said of an object that is closed: %v", w)
		}
	}
}

// A file with more objects that are not closed at the next header than
// are read further says that the bound left content of theirs out
// (limit.exceeded: a bound of the work, no fault of the file); the same
// for any number of workers.
func TestScannedFileWithMoreUnclosedObjectsThanAreReadFurther(t *testing.T) {
	var tail strings.Builder
	for i := range 4200 {
		fmt.Fprintf(&tail, "%d 0 obj << /T (see\n7 0 obj there) /K %d >>\nendobj\n", 100+i, i)
	}
	// The page names them all, as its annotations, so that they are
	// read.
	var annots strings.Builder
	for i := range 4200 {
		fmt.Fprintf(&annots, "%d 0 R ", 100+i)
	}
	data := scannedFileWith("<< /Title (Many) >>", tail.String(), "/Annots ["+annots.String()+"]")
	var first string
	for _, workers := range []int{1, 4} {
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, w := range doc.Warnings {
			if strings.Contains(w.Message, "not closed where the next object begins") {
				if w.Code != gofastcore.WarnLimitExceeded || w.Severity != gofastcore.SeverityError || !strings.Contains(w.Message, "what they have after it is left out") {
					t.Errorf("%d workers: %v", workers, w)
				}
				said = append(said, w.Message)
			}
		}
		got := fmt.Sprint(said)
		if len(said) != 1 || !strings.HasSuffix(said[0], "(104 objects)") {
			t.Errorf("%d workers said %s; want it once, of the 104 objects past the 4,096 that are read further", workers, got)
		}
		if workers == 1 {
			first = got
		} else if got != first {
			t.Errorf("%d workers said %s, one said %s", workers, got, first)
		}
	}
}
