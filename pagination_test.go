// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// blockKinds lists a part's blocks as kind, origin and text.
func blockKinds(part gofastcore.Part) []string {
	var out []string
	for _, b := range part.Blocks {
		out = append(out, fmt.Sprintf("%s %s %q", b.Kind, b.Origin, b.Text))
	}
	return out
}

// Text that the file declares an artifact of pagination, in the tenth of
// the page at its top or bottom, is a header or a footer with
// OriginNative, on a page by itself too; elsewhere it is text of the
// page, and other artifacts are not headers or footers.
func TestPaginationArtifacts(t *testing.T) {
	content := "/Artifact << /Type /Pagination /Subtype /Header >> BDC " + line(72, 760, "Annual Report 2024") + "EMC\n" +
		body(1) +
		"/Artifact /Num BDC " + line(300, 30, "7") + "EMC\n" +
		"/Artifact << /Type /Pagination >> BDC " + line(72, 500, "The end of a cell that runs past the page") + "EMC\n" +
		"/Artifact << /Type /Layout >> BDC " + line(72, 50, "The label of a rule") + "EMC\n"
	doc := mustExtract(t, synthDoc{Font: fontCourier, Objects: []string{"<< /Type /Pagination /Subtype /PageNum >>"},
		Pages: []synthPage{{Content: content, Resources: "/Properties << /Num 1 0 R >>"}}}.bytes(), nil)
	want := []string{
		`header native "Annual Report 2024"`,
		`paragraph inferred "The text of page 1, which is different on every page."`,
		`paragraph inferred "A second paragraph of page 1, far below the first."`,
		`paragraph inferred "The end of a cell that runs past the page"`,
		`paragraph inferred "The label of a rule"`,
		`footer native "7"`,
	}
	got := blockKinds(doc.Parts[0])
	slices.Sort(got)
	slices.Sort(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The headers and footers that pages declare are evidence for a page
// that has the same text in its margin without declaring it.
func TestPaginationEvidence(t *testing.T) {
	pages := make([]synthPage, 3)
	for i := range pages {
		head := line(72, 760, "Annual Report 2024")
		if i < 2 {
			head = "/Artifact << /Type /Pagination >> BDC " + head + "EMC\n"
		}
		pages[i].Content = head + body(i+1)
	}
	doc := mustExtract(t, synthDoc{Font: fontCourier, Pages: pages}.bytes(), nil)
	want := []gofastcore.Origin{gofastcore.OriginNative, gofastcore.OriginNative, gofastcore.OriginInferred}
	for i, p := range doc.Parts {
		if b := p.Blocks[0]; b.Kind != gofastcore.KindHeader || b.Origin != want[i] {
			t.Errorf("page %d: %s %s %q, want a header, %s", i+1, b.Kind, b.Origin, b.Text, want[i])
		}
	}
}
