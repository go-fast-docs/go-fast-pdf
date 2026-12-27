// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// hugeLengths returns files in which a stream says it is as long as the
// greatest integer: a file with no cross-reference data and an object
// stream that says so, which is decoded while the file is opened, and a
// one-page file whose content stream says so.
func hugeLengths() [][]byte {
	scanned := "%PDF-1.7\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n" +
		"14 0 obj\n<< /Type /ObjStm /N 1 /First 5 /Length 9223372036854775807 >>\nstream\n15 0 (in the stream)\nendstream\nendobj\n"
	page := regexp.MustCompile(`/Length \d+`).ReplaceAll(pdftest.OnePage(pdftest.TextPage("Hello, world")), []byte("/Length 9223372036854775807"))
	return [][]byte{[]byte(scanned), page}
}

// A stream whose /Length is near the greatest integer ended the process:
// the length added to where the stream begins is a negative number, and
// the reader went out of the file's bytes with it, while the file was
// opened and under no recover. The length is past the end of the file,
// and the stream is ended by its endstream keyword, with the file read.
func TestHugeStreamLength(t *testing.T) {
	files := hugeLengths()
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(files[0]), int64(len(files[0])), nil)
	if err != nil || len(doc.Parts) != 1 {
		t.Fatalf("an object stream of that length: %v", err)
	}
	doc, err = gofastpdf.Extract(context.Background(), bytes.NewReader(files[1]), int64(len(files[1])), nil)
	if err != nil {
		t.Fatalf("a content stream of that length: %v", err)
	}
	if !strings.Contains(doc.Text(), "Hello, world") {
		t.Errorf("a content stream of that length: text %q", doc.Text())
	}
	for _, p := range doc.Parts {
		if p.Has(gofastcore.WarnPartFailed) {
			t.Errorf("a content stream of that length: the page failed: %v", p.Warnings)
		}
	}
}
