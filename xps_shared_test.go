// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// sharedFontsXPS returns a document of twelve pages that all use the same
// four fonts, each page beginning with another of them, so that workers
// that begin pages at once read different fonts at once. Each font is
// fontBytes long. The core properties, which belong to no page, take
// propsBytes, in three properties, each shorter than the 64 KiB past
// which one is cut.
func sharedFontsXPS(fontBytes, propsBytes int) []byte {
	const fonts = 4
	var pages []string
	for i := range 12 {
		var body strings.Builder
		for k := range fonts {
			f := (i + k) % fonts
			line := xpstest.Glyphs(96, float64(120+40*k), 16, fmt.Sprintf("Page %d is set in font %d.", i+1, f), "")
			body.WriteString(strings.Replace(line, xpstest.FontName, fmt.Sprintf("/Resources/shared%d.ttf", f), 1))
		}
		pages = append(pages, xpstest.Page(xpstest.XPS, 816, 1056, body.String()))
	}
	pkg := xpstest.Document(xpstest.XPS, pages...)
	for f := range fonts {
		prog := xpstest.Font(&xpstest.FontOptions{Name: fmt.Sprintf("Shared %d", f)})
		// Bytes after the tables, which the font does not use: a longer
		// program, read whole.
		prog = append(prog, make([]byte, max(fontBytes-len(prog), 0))...)
		pkg.Add(fmt.Sprintf("Resources/shared%d.ttf", f), prog)
	}
	pkg.Add("docProps/core.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>`+
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
		`<dc:title>Shared fonts</dc:title><dc:description>`+strings.Repeat("A description. ", propsBytes/45)+`</dc:description>`+
		`<dc:subject>`+strings.Repeat("A description. ", propsBytes/45)+`</dc:subject>`+
		`<cp:keywords>`+strings.Repeat("A description. ", propsBytes/45)+`</cp:keywords>`+
		`</cp:coreProperties>`))
	return pkg.Bytes()
}

// TestXPSSharedFontsWorkers: a font that several pages share is read
// once, by whichever worker comes to it first, and counted against the
// limit on decompressed bytes with the first page that uses it. What
// the pages read of it, and where the limit cuts the document, are the
// same for any number of workers and from one reading to the next: the
// reading of a font is not cut by what the other workers are reading at
// that moment (as was found on ms-XPS_1_0.xps of the corpus).
func TestXPSSharedFontsWorkers(t *testing.T) {
	runs := 50
	if testing.Short() || pdftest.RaceEnabled {
		runs = 10
	}
	for _, c := range []struct {
		name                         string
		limit                        int64
		fontBytes, propsBytes, parts int
		cut                          bool
	}{
		// The fonts fit the limit, and what belongs to no page leaves
		// less than all four for the package.
		{name: "fits", limit: 160 << 10, fontBytes: 24 << 10, propsBytes: 100 << 10, parts: 12},
		// The four fonts fit, with the first page, and the limit ends the
		// document some pages after it.
		{name: "cut", limit: 100 << 10, fontBytes: 24 << 10, propsBytes: 50 << 10, cut: true},
		// The fonts are longer than the limit: the first page is read as
		// far as the limit goes, without them, and the document ends with
		// it.
		{name: "font past the limit", limit: 20 << 10, fontBytes: 24 << 10, propsBytes: 8 << 10, parts: 1, cut: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := sharedFontsXPS(c.fontBytes, c.propsBytes)
			read := func(workers int) ([]byte, *gofastcore.Document) {
				doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
					&gofastcore.Options{Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: c.limit}})
				if err != nil {
					t.Fatalf("%d workers: %v", workers, err)
				}
				out, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				return out, doc
			}
			want, doc := read(1)
			if cut := xpsWarned(doc.Warnings, gofastcore.WarnLimitExceeded) || len(doc.Parts) > 0 && xpsWarned(doc.Parts[len(doc.Parts)-1].Warnings, gofastcore.WarnLimitExceeded); cut != c.cut {
				t.Fatalf("one worker: cut %v, %d parts", cut, len(doc.Parts))
			}
			if c.parts > 0 && len(doc.Parts) != c.parts || c.parts == 0 && (len(doc.Parts) < 2 || len(doc.Parts) >= 12) {
				t.Fatalf("one worker: %d parts", len(doc.Parts))
			}
			// The fonts are read, but one that the limit cuts: the text set
			// in it is placed by the advances the page states.
			if unread := xpsWarned(doc.Parts[0].Warnings, gofastpdf.WarnFontUnreadable); unread != (c.fontBytes > int(c.limit)) {
				t.Fatalf("one worker: font unreadable %v: %v", unread, doc.Parts[0].Warnings)
			}
			for _, workers := range []int{1, 2, 4, 8} {
				for run := range runs {
					if got, doc := read(workers); !bytes.Equal(got, want) {
						t.Fatalf("%d workers, reading %d: the document differs from the one read by one worker (%d parts)", workers, run+1, len(doc.Parts))
					}
				}
			}
		})
	}
}
