// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestUnreadContent: input.unread_content counts what a document holds of
// kinds that are not read, once for each annotation or form, worded by
// core's UnreadContentMessage: a sound, a movie, a screen annotation that
// plays a rendition, a RichMedia and a 3D annotation, the template of a
// dynamic XFA form, the scripts of the template of an XFA form. The same
// with one worker and several, and through a handle with each page read
// twice.
func TestUnreadContent(t *testing.T) {
	annot := func(subtype, rest string) string {
		return "<< /Type /Annot /Subtype /" + subtype + " /Rect [72 600 200 650] " + rest + " >>"
	}
	sound := pdftest.Stream("/Type /Sound /R 8000 /C 1 /B 8 /E /Raw", "\x80\x80\x80\x80")
	clip := "<< /S /MR /C << /S /MCD /CT (video/mp4) /D << /Type /Filespec /F (clip.mp4) >> >> >>"
	page := func(annots string) synthPage {
		return synthPage{Content: visibleLines, Extra: "/Annots [" + annots + "]"}
	}
	pages := func(annots string) synthDoc { return synthDoc{Pages: []synthPage{page(annots)}} }
	template := pdftest.Stream("", "<template xmlns=\"http://www.xfa.org/schema/xfa-template/3.3/\"><subform name=\"form1\"><draw><value><text>Name of the applicant</text></value></draw></subform></template>")
	xfa := func(catalog string) synthDoc {
		return synthDoc{Objects: []string{template}, Catalog: catalog, Pages: []synthPage{{Content: visibleLines}}}
	}
	// A template with two scripts with code and one without, and a whole
	// form whose config packet has a script element of options, not code.
	scripted := `<template xmlns="http://www.xfa.org/schema/xfa-template/3.3/"><subform name="form1"><field name="a">` +
		`<event activity="click"><script contentType="application/x-javascript">app.alert(1);</script></event>` +
		`<calculate><script>Sum(b, c)</script></calculate><validate><script> </script></validate><script/></field></subform></template>`
	scripts := func(catalog string) synthDoc {
		return synthDoc{Objects: []string{pdftest.Stream("", scripted)}, Catalog: catalog, Pages: []synthPage{{Content: visibleLines}}}
	}
	whole := pdftest.Stream("", `<xdp:xdp xmlns:xdp="http://ns.adobe.com/xdp/"><config xmlns="http://www.xfa.org/schema/xci/3.0/">`+
		`<acrobat><script><runScripts>both</runScripts></script></acrobat></config>`+scripted+`</xdp:xdp>`)
	for _, c := range []struct {
		name string
		doc  synthDoc
		want string // "" for no warning
	}{
		{"an ordinary document", onePage(visibleLines), ""},
		{"a sound annotation", synthDoc{Objects: []string{sound}, Pages: []synthPage{page(annot("Sound", "/Sound 1 0 R"))}}, "1 audio or video clip"},
		{"a movie annotation", pages(annot("Movie", "/Movie << /F (film.mov) >>")), "1 audio or video clip"},
		{"two movie annotations", pages(annot("Movie", "/Movie << /F (a.mov) >>") + annot("Movie", "/Movie << /F (b.mov) >>")), "2 audio or video clips"},
		{"a screen annotation that plays a rendition", synthDoc{
			Objects: []string{annot("Screen", "/A << /S /Rendition /OP 0 /AN 1 0 R /R "+clip+" >>")},
			Pages:   []synthPage{page("1 0 R")}}, "1 audio or video clip"},
		{"a rendition when the page opens", synthDoc{
			Objects: []string{annot("Screen", "/AA << /PO << /S /Rendition /OP 0 /AN 1 0 R /R "+clip+" >> >>")},
			Pages:   []synthPage{page("1 0 R")}}, "1 audio or video clip"},
		{"a screen annotation and buttons that play in it", synthDoc{
			Objects: []string{
				annot("Screen", "/A << /S /Rendition /OP 0 /AN 1 0 R /R "+clip+" >>"),
				annot("Link", "/A << /S /Rendition /OP 0 /AN 1 0 R /R "+clip+" >>"),
				annot("Link", "/A << /S /Rendition /OP 1 /AN 1 0 R >>"),
			},
			Pages: []synthPage{page("1 0 R 2 0 R 3 0 R")}}, "1 audio or video clip"},
		{"a rendition that names no screen", pages(annot("Link", "/A << /S /Rendition /R "+clip+" >>")), "1 audio or video clip"},
		{"a screen annotation that plays nothing", pages(annot("Screen", "")), ""},
		{"a rendition action that only runs a script", synthDoc{
			Objects: []string{annot("Screen", "/A << /S /Rendition /AN 1 0 R /JS (x) >>")},
			Pages:   []synthPage{page("1 0 R")}}, ""},
		{"a sound that a link plays", synthDoc{Objects: []string{sound}, Pages: []synthPage{page(annot("Link", "/A << /S /Sound /Sound 1 0 R >>"))}}, "1 audio or video clip"},
		{"a rendition when the document opens", synthDoc{
			Objects: []string{annot("Screen", "")},
			Catalog: "/OpenAction << /S /Rendition /OP 0 /AN 1 0 R /R " + clip + " >>",
			Pages:   []synthPage{page("1 0 R")}}, "1 audio or video clip"},
		{"a RichMedia annotation", pages(annot("RichMedia", "/RichMediaContent << /Assets << /Names [] >> >>")), "1 RichMedia annotation"},
		{"two RichMedia annotations", pages(annot("RichMedia", "") + annot("RichMedia", "")), "2 RichMedia annotations"},
		{"a 3D annotation", pages(annot("3D", "/3DD << >>")), "1 3D model"},
		{"one annotation on two pages", synthDoc{Objects: []string{annot("3D", "")}, Pages: []synthPage{page("1 0 R"), page("1 0 R")}}, "1 3D model"},
		{"one annotation listed twice", synthDoc{Objects: []string{annot("3D", "")}, Pages: []synthPage{page("1 0 R 1 0 R")}}, "1 3D model"},
		{"a hidden annotation", pages(annot("RichMedia", "/F 2")), "1 RichMedia annotation"},
		{"a dynamic XFA form", xfa("/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 1 0 R] >>"), "1 XFA form template (dynamic form text not read)"},
		{"a dynamic XFA form in one stream", xfa("/NeedsRendering true /AcroForm << /Fields [] /XFA 1 0 R >>"), "1 XFA form template (dynamic form text not read)"},
		{"a static XFA form", xfa("/AcroForm << /Fields [] /XFA [(template) 1 0 R] >>"), ""},
		{"a static XFA form that says so", xfa("/NeedsRendering false /AcroForm << /Fields [] /XFA [(template) 1 0 R] >>"), ""},
		{"an XFA form without a template", xfa("/NeedsRendering true /AcroForm << /Fields [] /XFA [(datasets) 1 0 R] >>"), ""},
		{"NeedsRendering without a form", xfa("/NeedsRendering true"), ""},
		{"a static XFA form with scripts", scripts("/AcroForm << /Fields [] /XFA [(template) 1 0 R] >>"), "2 XFA form scripts"},
		{"a dynamic XFA form with scripts", scripts("/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 1 0 R] >>"),
			"2 XFA form scripts, 1 XFA form template (dynamic form text not read)"},
		{"an XFA form in one stream with scripts", synthDoc{Objects: []string{whole}, Catalog: "/AcroForm << /Fields [] /XFA 1 0 R >>",
			Pages: []synthPage{{Content: visibleLines}}}, "2 XFA form scripts"},
		{"scripts in the form's data, not its template", synthDoc{Objects: []string{pdftest.Stream("", scripted)},
			Catalog: "/AcroForm << /Fields [] /XFA [(datasets) 1 0 R] >>", Pages: []synthPage{{Content: visibleLines}}}, ""},
		{"of every kind", synthDoc{Objects: []string{sound, template},
			Catalog: "/NeedsRendering true /AcroForm << /Fields [] /XFA [(template) 2 0 R] >>",
			Pages: []synthPage{
				page(annot("Sound", "/Sound 1 0 R") + annot("Movie", "/Movie << /F (a.mov) >>") + annot("3D", "")),
				page(annot("RichMedia", "") + annot("RichMedia", "") + annot("RichMedia", "")),
			}}, "3 RichMedia annotations, 2 audio or video clips, 1 3D model, 1 XFA form template (dynamic form text not read)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := c.doc.bytes()
			check := func(how string, ws []gofastcore.Warning) {
				t.Helper()
				w, ok := warning(ws, gofastcore.WarnInputUnreadContent)
				switch {
				case ok != (c.want != ""):
					t.Errorf("%s: input.unread_content %v (%q), want %q", how, ok, w.Message, c.want)
				case ok && (w.Message != c.want || w.Severity != gofastcore.SeverityWarning):
					t.Errorf("%s: %q (%s), want %q", how, w.Message, w.Severity, c.want)
				}
			}
			for _, workers := range []int{1, 4} {
				doc := mustExtract(t, data, &gofastcore.Options{Workers: workers})
				check("extract", doc.Warnings)
				for _, p := range doc.Parts {
					if _, ok := warning(p.Warnings, gofastcore.WarnInputUnreadContent); ok {
						t.Errorf("part %d has input.unread_content", p.Number)
					}
				}
			}
			f, err := gofastpdf.OpenBytes(data, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			collect(t, f)
			collect(t, f)
			check("handle", f.Warnings())
		})
	}

	t.Run("the note of a media annotation is read", func(t *testing.T) {
		doc := mustExtract(t, pages(annot("3D", "/Contents (A model of the bridge)")).bytes(), nil)
		found := false
		for _, b := range doc.AllBlocks() {
			if b.Kind == gofastcore.KindNote && b.Text == "A model of the bridge" {
				found = true
			}
		}
		if !found {
			t.Error("the Contents of a 3D annotation is not a note")
		}
		if w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); !ok || w.Message != "1 3D model" {
			t.Errorf("warnings %+v", doc.Warnings)
		}
	})

	t.Run("on a page that is not extracted", func(t *testing.T) {
		d := pages(annot("Movie", "/Movie << /F (a.mov) >>"))
		d.Pages = append(d.Pages, synthPage{Content: visibleLines})
		doc := mustExtract(t, d.bytes(), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2}})
		if _, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent); ok {
			t.Error("a movie on page 1 was reported for an extraction of page 2")
		}
	})
}
