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
)

// sharedStreamsPDF builds a document of pages pages whose fonts are in
// object streams: stream 0 holds the font that every page uses, and
// stream 1+k the font of pages 2k and 2k+1, with pad bytes of a string
// that no page reads, so that each stream decodes to more than pad.
// Every page also sets a font that its stream says it holds and does
// not: a warning of its own, which a page read and not kept must not
// add to the document.
func sharedStreamsPDF(pages, pad int) []byte {
	streams := 1 + (pages+1)/2
	objs := []rawObject{{num: 1, body: "<< /Type /Catalog /Pages 2 0 R >>"}}
	// Objects 3 on: the pages and their content, two each; then the
	// object streams, each with its font, its filler and an object it
	// does not hold.
	stmBase := 3 + 2*pages
	stmNum := func(s int) int { return stmBase + 4*s }
	fontNum := func(s int) int { return stmNum(s) + 1 }
	fillNum := func(s int) int { return stmNum(s) + 2 }
	lostNum := func(s int) int { return stmNum(s) + 3 }
	var kids []string
	for i := range pages {
		page, content := 3+2*i, 4+2*i
		own := 1 + i/2
		// Pages of different lengths: the workers reach the fonts of the
		// pages they read in an order that changes from run to run.
		var long strings.Builder
		for range (i * 7 % 5) * 300 {
			long.WriteString("BT /F1 1 Tf 72 72 Td ( ) Tj ET\n")
		}
		text := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Page %d shared) Tj ET %sBT /F2 12 Tf 72 700 Td (page %d own) Tj ET BT /F3 12 Tf 72 680 Td (gone) Tj ET", i+1, long.String(), i+1)
		objs = append(objs,
			rawObject{num: page, body: fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R /F2 %d 0 R /F3 %d 0 R >> >> /Contents %d 0 R >>",
				fontNum(0), fontNum(own), lostNum(own), content)},
			rawObject{num: content, body: pdftest.Stream("", text)})
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
	}
	objs = append(objs, rawObject{num: 2, body: fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, strings.Join(kids, " "))})
	for s := range streams {
		font := pdftest.FontHelvetica
		fill := "(" + strings.Repeat("x", pad) + ")"
		header := fmt.Sprintf("%d 0 %d %d ", fontNum(s), fillNum(s), len(font)+1)
		data := pdftest.Deflate([]byte(header + font + "\n" + fill + "\n"))
		objs = append(objs,
			rawObject{num: stmNum(s), body: pdftest.Stream(fmt.Sprintf("/Type /ObjStm /N 2 /First %d /Filter /FlateDecode", len(header)), string(data))},
			rawObject{num: fontNum(s), stm: stmNum(s), idx: 0},
			rawObject{num: fillNum(s), stm: stmNum(s), idx: 1},
			rawObject{num: lostNum(s), stm: stmNum(s), idx: 2})
	}
	return rawPDF(1, objs)
}

// TestPDFSharedObjectStreamsWorkers reads documents whose pages share
// object streams, under limits that end them part of the way through, 50
// times with 1, 2, 4 and 8 workers: the document is the same every time,
// the one that one worker reads. Each object stream is counted against
// the limit for the first page, in page order, that uses it, whichever
// worker reads it first, and a page read ahead of the end of the
// document adds nothing to it.
func TestPDFSharedObjectStreamsWorkers(t *testing.T) {
	runs := 50
	if testing.Short() || pdftest.RaceEnabled {
		runs = 10
	}
	const pages, pad = 24, 64 << 10
	data := sharedStreamsPDF(pages, pad)
	for _, c := range []struct {
		name   string
		limits gofastcore.Limits
		// parts is the number of parts, 0 for some but not all.
		parts int
		cut   bool
	}{
		// Every stream fits: the whole document, with the warnings of
		// all its pages.
		{name: "fits", limits: gofastcore.Limits{MaxDecodedBytes: 4 << 20}, parts: pages},
		// The streams of the first pages fit, and the limit ends the
		// document at the page whose stream does not.
		{name: "cut", limits: gofastcore.Limits{MaxDecodedBytes: 460 << 10}, cut: true},
		// Not even the streams of the first page fit: the document is
		// its first page.
		{name: "first page", limits: gofastcore.Limits{MaxDecodedBytes: 100 << 10}, parts: 1, cut: true},
		// The limit on text ends the document.
		{name: "text", limits: gofastcore.Limits{MaxTextBytes: 600}, cut: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			read := func(workers int) ([]byte, *gofastcore.Document) {
				doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
					&gofastcore.Options{Workers: workers, Limits: c.limits})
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
			t.Logf("one worker: %d parts; %v", len(doc.Parts), doc.Warnings)
			for _, workers := range []int{1, 2, 4, 8} {
				for run := range runs {
					if got, other := read(workers); !bytes.Equal(got, want) {
						t.Fatalf("%d workers, reading %d: the document differs from the one read by one worker (%d parts)\n got: %s\nwant: %s",
							workers, run+1, len(other.Parts), firstDiff(got, want), firstDiff(want, got))
					}
				}
			}
			if cut := xpsWarned(doc.Warnings, gofastcore.WarnLimitExceeded) || len(doc.Parts) > 0 && xpsWarned(doc.Parts[len(doc.Parts)-1].Warnings, gofastcore.WarnLimitExceeded); cut != c.cut {
				t.Fatalf("one worker: cut %v, %d parts: %v", cut, len(doc.Parts), doc.Warnings)
			}
			if c.parts > 0 && len(doc.Parts) != c.parts || c.parts == 0 && (len(doc.Parts) < 2 || len(doc.Parts) >= pages) {
				t.Fatalf("one worker: %d parts", len(doc.Parts))
			}
		})
	}
}

// firstDiff returns the part of a around where it first differs from b.
func firstDiff(a, b []byte) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return string(a[max(i-120, 0):min(i+200, len(a))])
}
