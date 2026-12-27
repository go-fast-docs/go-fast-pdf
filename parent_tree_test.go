// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// parentTreeDoc is a tagged file of pages with a heading, a paragraph and a
// comment each. Their arrays of the parent tree are filled up with n nulls,
// one of them past maxPageMCIDs, and are written in the tree's one leaf, or
// with apart each as an object.
func parentTreeDoc(pages, n int, apart bool) []byte {
	const perPage = 5 // heading, paragraph, the comment's element, the comment, the array
	objects := []string{"<< /Type /StructTreeRoot /K 2 0 R /ParentTree 3 0 R >>", "", ""}
	var kids, arrays, notes strings.Builder
	d := synthDoc{Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >>"}
	for i := range pages {
		first := 4 + perPage*i
		fill := strings.Repeat("null ", n)
		if i == pages/2 {
			fill = strings.Repeat("null ", 1<<16)
		}
		array := fmt.Sprintf("[%d 0 R %d 0 R %s]", first, first+1, fill)
		inTree := array
		if apart {
			inTree = fmt.Sprintf("%d 0 R", first+4)
		}
		objects = append(objects,
			"<< /Type /StructElem /S /H2 /P 2 0 R /K 0 >>",
			"<< /Type /StructElem /S /P /P 2 0 R /K 1 >>",
			fmt.Sprintf("<< /Type /StructElem /S /Annot /P 2 0 R /K << /Type /OBJR /Obj %d 0 R >> >>", first+3),
			fmt.Sprintf("<< /Type /Annot /Subtype /Highlight /Rect [72 290 200 310] /StructParent %d /Contents (Comment %d) >>", pages+i, i),
			array)
		fmt.Fprintf(&kids, "%d 0 R %d 0 R %d 0 R ", first, first+2, first+1)
		fmt.Fprintf(&arrays, "%d %s ", i, inTree)
		fmt.Fprintf(&notes, "%d %d 0 R ", pages+i, first+2)
		d.Pages = append(d.Pages, synthPage{
			Content: fmt.Sprintf("/H2 << /MCID 0 >> BDC BT /F1 12 Tf 72 700 Td (Section %d) Tj ET EMC\n", i) +
				"/P << /MCID 1 >> BDC BT /F1 12 Tf 72 300 Td (The text of the section.) Tj ET EMC\n",
			Extra: fmt.Sprintf("/StructParents %d /Annots [%d 0 R]", i, first+3),
		})
	}
	objects[1] = "<< /Type /StructElem /S /Document /P 1 0 R /K [" + kids.String() + "] >>"
	objects[2] = "<< /Nums [" + arrays.String() + notes.String() + "] >>"
	d.Objects = objects
	return d.bytes()
}

// What the structure tree says of the pages is the same whether the arrays
// of the parent tree are in one long leaf of it, which is kept without
// them, or are objects of their own; and whatever the number of workers.
func TestParentTreeOfLongLeaves(t *testing.T) {
	const pages = 24
	var want *gofastcore.Document
	for _, apart := range []bool{true, false} {
		data := parentTreeDoc(pages, 400, apart)
		for _, workers := range []int{1, 4, 24} {
			doc := mustExtract(t, data, &gofastcore.Options{Workers: workers})
			doc.Source.Size = 0
			if want == nil {
				want = doc
				for i, p := range doc.Parts {
					if len(p.Blocks) != 3 || p.Blocks[0].Kind != gofastcore.KindHeading || p.Blocks[0].Level != 2 ||
						p.Blocks[1].Text != fmt.Sprintf("Comment %d", i) || p.Blocks[2].Kind != gofastcore.KindParagraph {
						t.Fatalf("page %d:\n%s", i+1, describe(&p))
					}
					if cut := p.Has(gofastcore.WarnLimitExceeded); cut != (i == pages/2) {
						t.Errorf("page %d: limit.exceeded is %v", i+1, cut)
					}
				}
			}
			if !reflect.DeepEqual(doc, want) {
				t.Errorf("arrays apart %v, %d workers: the document is not the same", apart, workers)
			}
		}
	}
}
