// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// lengthDoc is a one-page file whose content stream is written with the
// dictionary entries dict, the data body and, if end is set, the
// endstream keyword.
func lengthDoc(t *testing.T, dict, body string, end bool) *File {
	t.Helper()
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{})
	contentObj := RefNumber(open(t, b.Bytes()).Pages()[0].rootDict().Get("Contents"))
	obj := fmt.Sprintf("<< %s >>\nstream\n%s\n", dict, body)
	if end {
		obj += "endstream"
	}
	b.Set(int(contentObj), obj)
	return open(t, b.Bytes())
}

// repairs returns the messages of the input.repaired warnings of f, and
// fails the test if one of them is not at severity info.
func repairs(t *testing.T, f *File) []string {
	t.Helper()
	var out []string
	for _, w := range f.Warnings() {
		if w.Code == gofastcore.WarnInputRepaired {
			if w.Severity != gofastcore.SeverityInfo {
				t.Errorf("input.repaired at severity %v: %s", w.Severity, w.Message)
			}
			out = append(out, w.Message)
		}
	}
	return out
}

// A stream whose /Length cannot be used is ended at its endstream
// keyword. That was said when the length was a number inside the file
// that was wrong, and not when it was missing, negative, not a number,
// or past the end of the file: the stream was read through a repair
// that nothing told of.
func TestStreamWithoutUsableLength(t *testing.T) {
	const body = "BT (the content) Tj ET"
	const want = "some streams have a wrong or missing /Length; their end was found by their endstream keyword"
	for _, c := range []struct {
		name, dict string
		repaired   bool
	}{
		{"right", fmt.Sprintf("/Length %d", len(body)), false},
		{"too short", "/Length 5", true},
		{"too long", fmt.Sprintf("/Length %d", len(body)+7), true},
		{"missing", "", true},
		{"negative", "/Length -3", true},
		{"a name", "/Length /Unknown", true},
		{"past the end of the file", "/Length 99999999", true},
		{"a reference to no object", "/Length 987 0 R", true},
	} {
		f := lengthDoc(t, c.dict, body, true)
		if got := content(t, f, 0); got != body {
			t.Errorf("%s: content %q, want %q", c.name, got, body)
		}
		got := repairs(t, f)
		switch {
		case !c.repaired && len(got) != 0:
			t.Errorf("%s: input.repaired %q for a stream whose /Length is right", c.name, got)
		case c.repaired && (len(got) != 1 || got[0] != want):
			t.Errorf("%s: input.repaired %q, want %q", c.name, got, want)
		}
	}
}
