// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The bounds on the links, the addressable names and the story fragments
// of a page of an XPS document: what each leaves out is counted and
// reported as limit.exceeded, an error, on the page.

// xpsLimit returns the message of the limit.exceeded among ws that has
// sub, and whether there is one.
func xpsLimit(ws []gofastcore.Warning, sub string) (string, bool) {
	for _, w := range ws {
		if w.Code == gofastcore.WarnLimitExceeded && w.Severity == gofastcore.SeverityError && strings.Contains(w.Message, sub) {
			return w.Message, true
		}
	}
	return "", false
}

// xpsNoLimits fails when a part of doc has a limit.exceeded.
func xpsNoLimits(t *testing.T, doc *gofastcore.Document) {
	t.Helper()
	for _, p := range doc.Parts {
		if w, ok := warning(p.Warnings, gofastcore.WarnLimitExceeded); ok {
			t.Errorf("under the bound: %s", w.Message)
		}
	}
}

// An address longer than is kept: a Glyphs element's, a Path's, and a
// Canvas's, which each element in it would take.
func TestXPSLimitHref(t *testing.T) {
	g := xpstest.Glyphs
	build := func(n int) string {
		href := "https://example.com/" + strings.Repeat("a", n)
		return g(96, 120, 16, "Its own address", `FixedPage.NavigateUri="`+href+`"`) +
			`<Path Data="M 96,200 L 300,200 L 300,220 L 96,220 Z" Fill="#00000000" FixedPage.NavigateUri="` + href + `"/>` +
			`<Canvas FixedPage.NavigateUri="` + href + `">` + g(96, 300, 16, "In the canvas", "") + g(96, 340, 16, "and again", "") + `</Canvas>` +
			// A Canvas in that one with an address of its own, which is kept.
			`<Canvas FixedPage.NavigateUri="` + href + `"><Canvas FixedPage.NavigateUri="https://example.org/">` + g(96, 400, 16, "Its own canvas", "") + `</Canvas></Canvas>`
	}
	spans := &gofastcore.Options{Spans: true}
	doc := xpsDoc(t, spans, build(5000))
	want := fmt.Sprintf("links whose address is longer than %d bytes were not kept (4 links)", xps.MaxHref)
	if m, ok := xpsLimit(doc.Parts[0].Warnings, "links whose address"); !ok || m != want {
		t.Errorf("past the bound: %q, want %q", m, want)
	}
	if !strings.Contains(fmt.Sprint(doc.Parts[0].Blocks), "https://example.org/") {
		t.Error("the address of the inner canvas is missing")
	}
	// Without spans the links of the text are not used: nothing is cut
	// of the output.
	xpsNoLimits(t, xpsDoc(t, nil, build(5000)))
	xpsNoLimits(t, xpsDoc(t, spans, build(50)))
	if xps.MaxHref != 4096 {
		t.Errorf("the bound on an address of XPS is %d, that of PDF, which the message gives, 4096", xps.MaxHref)
	}
}

// More links and more addressable names on a page than are kept.
func TestXPSLimitLinksAndAnchors(t *testing.T) {
	build := func(links, names int) *xpstest.Package {
		var body strings.Builder
		body.WriteString(`<Canvas FixedPage.NavigateUri="https://example.com/">`)
		for i := range links {
			fmt.Fprintf(&body, `<Path Data="M %d,100 L %d,110"/>`, i%700, i%700+1)
		}
		body.WriteString(`</Canvas>`)
		targets := map[string]int{}
		for i := range names {
			name := fmt.Sprintf("n%d", i)
			fmt.Fprintf(&body, `<Path Name="%s" Data="M %d,200 L %d,210"/>`, name, i%700, i%700+1)
			targets[name] = 1
		}
		body.WriteString(xpstest.Glyphs(96, 500, 16, "The text of the page.", ""))
		return xpsStructured([]string{xpstest.Page(xpstest.XPS, 816, 1056, body.String())}, targets, "", nil)
	}
	spans := &gofastcore.Options{Spans: true}
	doc := xpsExtract(t, spans, build(xps.MaxLinks+2, xps.MaxAnchors+3).Bytes())
	for _, want := range []string{
		fmt.Sprintf("links of a page past %d were not kept (2 links)", xps.MaxLinks),
		fmt.Sprintf("addressable names of a page past %d are not anchors (3 names)", xps.MaxAnchors),
	} {
		if _, ok := xpsLimit(doc.Parts[0].Warnings, want); !ok {
			t.Errorf("%s: %v", want, doc.Parts[0].Warnings)
		}
	}
	xpsNoLimits(t, xpsExtract(t, nil, build(xps.MaxLinks+2, xps.MaxAnchors+3).Bytes()))
	xpsNoLimits(t, xpsExtract(t, spans, build(100, 100).Bytes()))
}

// More named elements in the story fragments of a page than are read, a
// name longer than is kept, and more cells of its tables.
func TestXPSLimitFragments(t *testing.T) {
	frag := func(marks int, long bool, cells int) string {
		var b strings.Builder
		b.WriteString(`<StoryFragment StoryName="s" FragmentName="f" FragmentType="Content"><ParagraphStructure><NamedElement NameReference="first"/>`)
		for i := range marks {
			fmt.Fprintf(&b, `<NamedElement NameReference="m%d"/>`, i)
		}
		if long {
			// Twice: one name, counted once.
			name := strings.Repeat("x", xps.MaxName+1)
			fmt.Fprintf(&b, `<NamedElement NameReference="%s"/><NamedElement NameReference="%s"/>`, name, name)
		}
		b.WriteString(`</ParagraphStructure>`)
		if cells > 0 {
			b.WriteString(`<TableStructure><TableRowStructure>`)
			for range cells {
				b.WriteString(`<TableCellStructure/>`)
			}
			b.WriteString(`</TableRowStructure></TableStructure>`)
		}
		b.WriteString(`</StoryFragment>`)
		return b.String()
	}
	page := xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "The text of the page.", `Name="first"`))
	doc := xpsExtract(t, nil, xpsStructured([]string{page}, nil, "", []string{frag(xps.MaxMarks+1, true, xps.MaxCells+2)}).Bytes())
	for _, want := range []string{
		fmt.Sprintf("what the story fragments of a page declare of named elements past %d, or of names longer than %d bytes, was not read", xps.MaxMarks, xps.MaxName),
		"their text is read (3 elements)",
		fmt.Sprintf("table cells of the story fragments of a page past %d were not read as cells (2 cells)", xps.MaxCells),
	} {
		if _, ok := xpsLimit(doc.Parts[0].Warnings, want); !ok {
			t.Errorf("%s: %v", want, doc.Parts[0].Warnings)
		}
	}
	if !strings.Contains(doc.Text(), "The text of the page.") {
		t.Errorf("the text: %q", doc.Text())
	}
	xpsNoLimits(t, xpsExtract(t, nil, xpsStructured([]string{page}, nil, "", []string{frag(100, false, 3)}).Bytes()))
}
