// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The parser reads past bytes inside an array or a dictionary that are
// no part of a value, so that one of them does not cost the object, and
// counts the places (syntax.Parser.Skipped). Nothing read that count for
// the objects of a file: a font named "/AASGAA+Arial,Unicode MS", whose
// name ends at the space, was read with "MS" passed over and nothing
// said.
func TestBytesSkippedInsideObjects(t *testing.T) {
	skipped := func(objects, places int) string {
		return fmt.Sprintf("some objects have bytes inside an array or a dictionary that are no part of a value there; those were read past and the objects were read (%d objects, %d places)", objects, places)
	}
	for _, c := range []struct {
		name    string
		objStm  bool
		bodies  []string
		objects int
		places  int
	}{
		{"as the format has it", false, []string{"<< /FontName /AASGAA+Arial#2CUnicode#20MS /Flags 32 >>", "[1 2 (three) /Four]"}, 0, 0},
		{"a name with a space", false, []string{"<< /FontName /AASGAA+Arial,Unicode MS /Flags 32 >>"}, 1, 1},
		{"two objects", false, []string{"<< /FontName /AASGAA+Arial,Unicode MS /Flags 32 >>", "[1 2 ) 3 } 4]", "<< /Fine true >>"}, 2, 3},
		{"in an object stream", true, []string{"<< /FontName /AASGAA+Arial,Unicode MS /Flags 32 >>", "<< /Fine true >>"}, 1, 1},
	} {
		b := pdftest.New()
		b.ObjStm = c.objStm
		pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: "BT (the page) Tj ET"})
		var nums []int
		for _, body := range c.bodies {
			nums = append(nums, b.Add(body))
		}
		f := open(t, b.Bytes())
		content(t, f, 0)
		if got := repairs(t, f); len(got) != 0 {
			t.Errorf("%s: input.repaired %q before the objects are read", c.name, got)
		}
		// Twice: an object counts once however often it is read.
		for range 2 {
			for _, num := range nums {
				if v := f.Object(int64(num)); v.IsNull() {
					t.Errorf("%s: object %d is not read", c.name, num)
				}
			}
		}
		if v := f.Object(int64(nums[0])); v.IsDict() && v.Get("Flags").N != 32 {
			t.Errorf("%s: the entry after the bytes read past is lost: %v", c.name, v)
		}
		got := repairs(t, f)
		switch {
		case c.objects == 0 && len(got) != 0:
			t.Errorf("%s: input.repaired %q", c.name, got)
		case c.objects > 0 && (len(got) != 1 || got[0] != skipped(c.objects, c.places)):
			t.Errorf("%s: input.repaired %q, want %q", c.name, got, skipped(c.objects, c.places))
		}
		for _, w := range f.Warnings() {
			if w.Code == gofastcore.WarnLimitExceeded {
				t.Errorf("%s: %s: %s; nothing was left out", c.name, w.Code, w.Message)
			}
		}
	}
}
