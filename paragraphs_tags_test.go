// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// The paragraphs (P) of a tagged PDF end paragraphs where the line before
// ends a sentence; where it does not, as files that tag each line as a
// paragraph do, the layout's paragraph stands (layout.ParaBreaksOnly).
func TestTaggedParagraphs(t *testing.T) {
	lines := []string{
		"The first paragraph of this page ends right here.",
		"The second one begins on the line below it, and",
		"runs on to a third line, where its sentence goes",
		"on in a paragraph that the file tags on its own.",
	}
	mcids := []int{0, 1, 1, 2}
	var content strings.Builder
	for i, l := range lines {
		content.WriteString("/P << /MCID " + string(rune('0'+mcids[i])) + " >> BDC " + set("F1", 10, 72, 700-12*i, l) + "EMC\n")
	}
	objects := []string{
		"<< /Type /StructTreeRoot /K 2 0 R /ParentTree 6 0 R >>",
		"<< /Type /StructElem /S /Document /P 1 0 R /K [3 0 R 4 0 R 5 0 R] >>",
		"<< /Type /StructElem /S /P /P 2 0 R /K 0 >>",
		"<< /Type /StructElem /S /P /P 2 0 R /K 1 >>",
		"<< /Type /StructElem /S /P /P 2 0 R /K 2 >>",
		"<< /Nums [0 [3 0 R 4 0 R 4 0 R 5 0 R]] >>",
	}
	paras := func(doc *gofastcore.Document) []string {
		var out []string
		for _, b := range doc.Parts[0].Blocks {
			out = append(out, strings.ReplaceAll(b.Text, "\n", " "))
		}
		return out
	}
	untagged := mustExtract(t, synthDoc{Font: fontCourier, Pages: []synthPage{{Content: content.String()}}}.bytes(), nil)
	if got := paras(untagged); len(got) != 1 {
		t.Fatalf("without the tree, the layout makes %d paragraphs, want 1: %q", len(got), got)
	}
	tagged := mustExtract(t, synthDoc{Font: fontCourier, Objects: objects, Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >>",
		Pages: []synthPage{{Content: content.String(), Extra: "/StructParents 0"}}}.bytes(), nil)
	want := []string{lines[0], strings.Join(lines[1:], " ")}
	if got := paras(tagged); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
