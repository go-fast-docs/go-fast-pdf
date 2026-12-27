// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// outlineDoc is a document of three pages with bookmarks. With n
// objects before the document, its pages are the objects n+5, n+7 and
// n+9.
func outlineDoc(loop bool) synthDoc {
	next := ""
	if loop {
		next = "/Next 2 0 R" // the list leads back into itself
	}
	return synthDoc{
		Objects: []string{
			"<< /Type /Outlines /First 2 0 R /Last 6 0 R /Count 5 >>",
			"<< /Title (Chapter 1) /Parent 1 0 R /Next 5 0 R /First 3 0 R /Last 4 0 R /Count 2 /Dest [11 0 R /XYZ 0 700 0] >>",
			"<< /Title (Section 1.1) /Parent 2 0 R /Next 4 0 R /Dest [11 0 R /FitH 400] >>",
			"<< /Title (Section 1.2) /Parent 2 0 R /Prev 3 0 R /A << /S /GoTo /D [13 0 R /Fit] >> >>",
			"<< /Title <FEFF004300680061007000740065007200A00032> /Parent 1 0 R /Prev 2 0 R /Next 6 0 R /Dest (second) >>",
			"<< /Title (Appendix) /Parent 1 0 R /Prev 5 0 R /Dest /Old " + next + " >>",
		},
		Catalog: "/Outlines 1 0 R /Names << /Dests << /Names [(second) [15 0 R /XYZ null 500 null]] >> >> /Dests << /Old << /D [15 0 R /FitR 0 0 100 600] >> >>",
		Pages:   []synthPage{{Content: visibleLines}, {Content: visibleLines}, {Content: visibleLines}},
	}
}

func TestOutline(t *testing.T) {
	want := []gofastcore.OutlineItem{
		{Title: "Chapter 1", Level: 1, Part: 1, Y: 92},
		{Title: "Section 1.1", Level: 2, Part: 1, Y: 392},
		{Title: "Section 1.2", Level: 2, Part: 2},
		{Title: "Chapter\u00a02", Level: 1, Part: 3, Y: 292},
		{Title: "Appendix", Level: 1, Part: 3, Y: 192},
	}
	for _, loop := range []bool{false, true} {
		doc := mustExtract(t, outlineDoc(loop).bytes(), nil)
		if !reflect.DeepEqual(doc.Outline, want) {
			t.Errorf("loop %v: outline %+v\nwant %+v", loop, doc.Outline, want)
		}
	}

	t.Run("the outline of a range of pages", func(t *testing.T) {
		// The entries point at their pages whether or not those are
		// among the parts.
		doc := mustExtract(t, outlineDoc(false).bytes(), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2, Last: 2}})
		if !reflect.DeepEqual(doc.Outline, want) {
			t.Errorf("outline %+v", doc.Outline)
		}
	})

	t.Run("on a rotated page", func(t *testing.T) {
		d := outlineDoc(false)
		d.Pages[0].Extra = "/Rotate 90"
		// (0, 700) of a page turned by 90 degrees is at y = 0 from the
		// top of what is displayed; the position along the other axis
		// is what moves.
		got := mustExtract(t, d.bytes(), nil).Outline[0]
		if got.Part != 1 || got.Y != 0 {
			t.Errorf("%+v", got)
		}
	})

	t.Run("damaged outlines", func(t *testing.T) {
		for _, objects := range [][]string{
			{"<< /Type /Outlines /First 1 0 R >>"},                            // its own first entry
			{"<< /Type /Outlines /First 2 0 R >>", "(not an entry)"},          // an entry that is no dictionary
			{"<< /Type /Outlines /First 2 0 R >>", "<< /Title 12 /Dest 7 >>"}, // wrong types
			{"<< /Type /Outlines /First 2 0 R >>", "<< /Title (Deep) /First 2 0 R >>"},
			{"<< /Type /Outlines /First 2 0 R >>", "<< /Title (Gone) /Dest [99 0 R /Fit] /Next 99 0 R >>"},
		} {
			d := synthDoc{Objects: objects, Catalog: "/Outlines 1 0 R", Pages: []synthPage{{Content: visibleLines}}}
			doc := mustExtract(t, d.bytes(), nil) // must not hang, and must keep the contract
			if len(doc.Outline) > 2 {
				t.Errorf("%q: %d entries", objects, len(doc.Outline))
			}
		}
	})

	t.Run("against qpdf", func(t *testing.T) {
		data := outlineDoc(false).bytes()
		path := pdftest.TempFile(t, data)
		out, _, err := pdftest.Run(30*time.Second, "qpdf", "--json", "--json-key=outlines", path)
		if err != nil {
			t.Skipf("qpdf: %v", err)
		}
		var parsed struct {
			Outlines []qpdfOutline `json:"outlines"`
		}
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Fatalf("qpdf's JSON: %v", err)
		}
		var theirs []string
		var walk func(list []qpdfOutline, level int)
		walk = func(list []qpdfOutline, level int) {
			for _, o := range list {
				theirs = append(theirs, fmt.Sprintf("%d %s -> %d", level, o.Title, o.Page))
				walk(o.Kids, level+1)
			}
		}
		walk(parsed.Outlines, 1)
		var ours []string
		for i, o := range mustExtract(t, data, nil).Outline {
			line := fmt.Sprintf("%d %s -> %d", o.Level, o.Title, o.Part)
			// Page 0 is qpdf's word for a destination it did not find.
			// Version 11 does not find one that the old dictionary of
			// destinations gives as a dictionary with /D; later ones do.
			// Where qpdf does not know, there is nothing to compare.
			if unknown := fmt.Sprintf("%d %s -> 0", o.Level, o.Title); i < len(theirs) && theirs[i] == unknown {
				line = unknown
			}
			ours = append(ours, line)
		}
		if !reflect.DeepEqual(ours, theirs) {
			t.Errorf("ours   %q\nqpdf's %q", ours, theirs)
		}
	})
}

type qpdfOutline struct {
	Title string        `json:"title"`
	Page  int           `json:"destpageposfrom1"`
	Kids  []qpdfOutline `json:"kids"`
}

// attachmentDoc has two files in the catalog's name tree and one
// attached to its second page; the file of the name tree is also
// attached to the first page, which must not list it twice.
func attachmentDoc() synthDoc {
	inner := string(onePage("BT /F1 12 Tf 72 720 Td (Text of the attached document.) Tj ET").bytes())
	return synthDoc{
		Objects: []string{
			pdftest.Stream("/Type /EmbeddedFile /Subtype /text#2Fplain /Params << /Size 11 >>", "hello world"),
			"<< /Type /Filespec /F (notes.txt) /UF (notes.txt) /EF << /F 1 0 R >> >>",
			pdftest.Stream(fmt.Sprintf("/Type /EmbeddedFile /Subtype /application#2Fpdf /Params << /Size %d >>", len(inner)), inner),
			"<< /Type /Filespec /F (inner.pdf) /EF << /F 3 0 R >> >>",
			pdftest.Stream("/Type /EmbeddedFile", "a,b\n1,2\n"),
			"<< /Type /Filespec /F (table.csv) /EF << /F 5 0 R >> >>",
			"<< /Type /Filespec /F (http://example.com/elsewhere.pdf) /FS /URL >>", // not in the document
		},
		Catalog: "/Names << /EmbeddedFiles << /Names [(inner.pdf) 4 0 R (notes.txt) 2 0 R (elsewhere) 7 0 R] >> >>",
		Pages: []synthPage{
			{Content: visibleLines, Extra: "/Annots [<< /Type /Annot /Subtype /FileAttachment /Rect [10 10 30 30] /FS 2 0 R >>]"},
			{Content: visibleLines, Extra: "/Annots [<< /Type /Annot /Subtype /FileAttachment /Rect [10 10 30 30] /FS 6 0 R >>]"},
		},
	}
}

func TestAttachments(t *testing.T) {
	data := attachmentDoc().bytes()
	names := func(doc *gofastcore.Document) []string {
		var out []string
		for _, c := range doc.Children {
			out = append(out, fmt.Sprintf("%s %s %d", c.Source.Name, c.Source.MIME, c.Source.Size))
		}
		return out
	}

	t.Run("listed without a child extractor", func(t *testing.T) {
		doc := mustExtract(t, data, nil)
		want := []string{"inner.pdf application/pdf " + fmt.Sprint(doc.Children[0].Source.Size), "notes.txt text/plain 11", "table.csv  0"}
		if got := names(doc); !reflect.DeepEqual(got, want) {
			t.Errorf("children %q, want %q", got, want)
		}
		for _, c := range doc.Children {
			w, ok := warning(c.Warnings, gofastcore.WarnChildNotExtracted)
			if !ok || w.Severity != gofastcore.SeverityWarning || len(c.Parts) != 0 || c.Source.Format != "" {
				t.Errorf("%s: warnings %+v, %d parts", c.Source.Name, c.Warnings, len(c.Parts))
			}
		}
	})

	// A child extractor that knows PDF and plain text, as a dispatcher
	// would be.
	var seen []string
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		seen = append(seen, fmt.Sprintf("%s depth %d password %q", name, opts.Depth, opts.Password))
		switch {
		case strings.HasSuffix(name, ".pdf"):
			return gofastpdf.Extract(ctx, r, size, opts)
		case strings.HasSuffix(name, ".txt"):
			buf := make([]byte, size)
			if _, err := r.ReadAt(buf, 0); err != nil && err != io.EOF {
				return nil, err
			}
			d := gofastcore.New("txt")
			part := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1, Blocks: []gofastcore.Block{{Kind: gofastcore.KindParagraph, Text: string(buf)}}}
			part.Finish()
			d.Parts = append(d.Parts, part)
			return d, nil
		}
		return nil, fmt.Errorf("%w: %s", gofastcore.ErrUnsupported, name)
	}

	t.Run("extracted through a child extractor", func(t *testing.T) {
		seen = nil
		doc, err := gofastpdf.Extract(context.Background(), strings.NewReader(string(data)), int64(len(data)), &gofastcore.Options{Child: child, Password: "pw"})
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Error(err)
		}
		if want := []string{`inner.pdf depth 1 password "pw"`, `notes.txt depth 1 password "pw"`, `table.csv depth 1 password "pw"`}; !reflect.DeepEqual(seen, want) {
			t.Errorf("the child extractor saw %q", seen)
		}
		if got := doc.Children[0]; got.Source.Format != "pdf" || got.Source.Name != "inner.pdf" || got.Parts[0].Text() != "Text of the attached document.\n" {
			t.Errorf("inner.pdf: %+v, %q", got.Source, got.Text())
		}
		if got := doc.Children[1]; got.Source.Format != "txt" || got.Text() != "hello world\n" || got.Source.MIME != "text/plain" {
			t.Errorf("notes.txt: %+v, %q", got.Source, got.Text())
		}
		if w, ok := warning(doc.Children[2].Warnings, gofastcore.WarnChildUnsupported); !ok || w.Severity != gofastcore.SeverityWarning {
			t.Errorf("table.csv: %+v", doc.Children[2].Warnings)
		}
	})

	t.Run("what the child extractor returns", func(t *testing.T) {
		for _, c := range []struct {
			err      error
			code     string
			severity gofastcore.Severity
		}{
			{gofastcore.ErrUnsupported, gofastcore.WarnChildUnsupported, gofastcore.SeverityWarning},
			{gofastcore.ErrPasswordRequired, gofastcore.WarnChildEncrypted, gofastcore.SeverityError},
			{gofastcore.ErrWrongPassword, gofastcore.WarnChildEncrypted, gofastcore.SeverityError},
			{errors.New("broken"), gofastcore.WarnChildFailed, gofastcore.SeverityError},
		} {
			failing := func(context.Context, string, string, io.ReaderAt, int64, *gofastcore.Options) (*gofastcore.Document, error) {
				return nil, c.err
			}
			doc := mustExtract(t, data, &gofastcore.Options{Child: failing})
			for _, ch := range doc.Children {
				if w, ok := warning(ch.Warnings, c.code); !ok || w.Severity != c.severity || len(ch.Parts) != 0 {
					t.Errorf("%v: %s has %+v", c.err, ch.Source.Name, ch.Warnings)
				}
			}
		}
	})

	t.Run("the depth limit", func(t *testing.T) {
		called := false
		never := func(context.Context, string, string, io.ReaderAt, int64, *gofastcore.Options) (*gofastcore.Document, error) {
			called = true
			return nil, errors.New("called")
		}
		doc := mustExtract(t, data, &gofastcore.Options{Child: never, Depth: 2, Limits: gofastcore.Limits{MaxDepth: 2}})
		if called {
			t.Error("the child extractor was called at the depth limit")
		}
		for _, ch := range doc.Children {
			// A cut like any other (core v0.2.0): limit.exceeded, an error.
			if w, ok := warning(ch.Warnings, gofastcore.WarnLimitExceeded); !ok || w.Severity != gofastcore.SeverityError {
				t.Errorf("%s: %+v", ch.Source.Name, ch.Warnings)
			}
		}
	})

	t.Run("a document inside a document inside a document", func(t *testing.T) {
		// Each level attaches the level below it.
		level := onePage("BT /F1 12 Tf 72 720 Td (Level 3) Tj ET").bytes()
		for n := 2; n >= 1; n-- {
			level = synthDoc{
				Objects: []string{
					pdftest.Stream("/Type /EmbeddedFile", string(level)),
					fmt.Sprintf("<< /Type /Filespec /F (level%d.pdf) /EF << /F 1 0 R >> >>", n+1),
				},
				Catalog: fmt.Sprintf("/Names << /EmbeddedFiles << /Names [(level%d.pdf) 2 0 R] >> >>", n+1),
				Pages:   []synthPage{{Content: fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Level %d) Tj ET", n)}},
			}.bytes()
		}
		doc := mustExtract(t, level, &gofastcore.Options{Child: child})
		var got []string
		doc.Walk(func(d *gofastcore.Document, depth int) bool {
			got = append(got, fmt.Sprintf("%d %s %q", depth, d.Source.Name, strings.TrimSpace(d.Text())))
			return true
		})
		if want := []string{`0  "Level 1"`, `1 level2.pdf "Level 2"`, `2 level3.pdf "Level 3"`}; !reflect.DeepEqual(got, want) {
			t.Errorf("%q", got)
		}
	})

	t.Run("an attached file larger than the limit", func(t *testing.T) {
		doc, err := gofastpdf.Extract(context.Background(), strings.NewReader(string(data)), int64(len(data)),
			&gofastcore.Options{Child: child, Limits: gofastcore.Limits{MaxDecodedBytes: 400}})
		if err != nil {
			t.Fatal(err)
		}
		if w, ok := warning(doc.Warnings, gofastcore.WarnLimitExceeded); !ok || w.Severity != gofastcore.SeverityError {
			t.Errorf("document warnings %+v", doc.Warnings)
		}
		if w, ok := warning(doc.Children[0].Warnings, gofastcore.WarnChildFailed); !ok || w.Severity != gofastcore.SeverityError {
			t.Errorf("inner.pdf: %+v", doc.Children[0].Warnings)
		}
	})
}

// TestExternalReferenceCount: input.external_reference gives the number of
// places that point outside the document, worded by core's
// ExternalReferenceMessage, each counted once however often it is drawn
// or named: an object by its number, an action written in an annotation
// that is also a form field once, an image drawn on two pages once. The
// same with one worker and several, and through a handle.
func TestExternalReferenceCount(t *testing.T) {
	link := func(action string) string {
		return "<< /Type /Annot /Subtype /Link /Rect [72 700 200 730] /A " + action + " >>"
	}
	gotor := "<< /S /GoToR /F (other.pdf) /D [0 /Fit] >>"
	image := pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /F (picture.jpg)", "")
	ref := pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100] /Ref << /F (other.pdf) /Page 0 >>", "")
	draw := synthPage{Content: visibleLines + "q 10 0 0 10 0 0 cm /Im1 Do Q q 10 0 0 10 50 0 cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}
	go1 := "an action that goes to another file or starts one"
	for _, c := range []struct {
		name   string
		doc    synthDoc
		n      int
		detail string
	}{
		{"one link into another file", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link(gotor) + "]"}}}, 1, go1},
		{"two links", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link(gotor) + link(gotor) + "]"}}}, 2,
			"actions that go to other files or start them"},
		{"one action named by two links", synthDoc{Objects: []string{gotor},
			Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link("1 0 R") + link("1 0 R") + "]"}}}, 1, go1},
		{"two annotations, one an object", synthDoc{Objects: []string{link(gotor)},
			Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [1 0 R " + link(gotor) + "]"}}}, 2,
			"actions that go to other files or start them"},
		{"a chain of two", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" +
			link("<< /S /GoToR /F (a.pdf) /D [0 /Fit] /Next << /S /SubmitForm /F (http://example.com/) >> >>") + "]"}}}, 2,
			go1 + ", an action that sends a form"},
		{"a button that is a field and an annotation", synthDoc{
			Objects: []string{"<< /Type /Annot /Subtype /Widget /FT /Btn /Ff 65536 /T (send) /Rect [72 600 200 630] /A << /S /SubmitForm /F (http://example.com/) >> >>"},
			Catalog: "/AcroForm << /Fields [1 0 R] >>",
			Pages:   []synthPage{{Content: visibleLines, Extra: "/Annots [1 0 R]"}}}, 1, "an action that sends a form"},
		{"an image drawn twice on two pages", synthDoc{Objects: []string{image}, Pages: []synthPage{draw, draw}}, 1,
			"a stream whose data is in another file"},
		{"of every kind", synthDoc{Objects: []string{image, ref},
			Catalog: "/OpenAction << /S /ImportData /F (data.fdf) >>",
			Pages: []synthPage{{Content: visibleLines + "q 10 0 0 10 0 0 cm /Im1 Do Q /Fm1 Do", Resources: "/XObject << /Im1 1 0 R /Fm1 2 0 R >>",
				Extra: "/Annots [" + link(gotor) + link("<< /S /Launch /F (calc.exe) >>") + "]"}}}, 5,
			"a stream whose data is in another file, a page of another document drawn on a page, actions that go to other files or start them, an action that loads data from a file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := gofastcore.ExternalReferenceMessage(c.n, c.detail)
			data := c.doc.bytes()
			for _, workers := range []int{1, 4} {
				doc := mustExtract(t, data, &gofastcore.Options{Workers: workers})
				if w, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok || w.Message != want {
					t.Errorf("workers %d: %q, want %q", workers, w.Message, want)
				}
			}
			// Through a handle, with each page read twice.
			f, err := gofastpdf.OpenBytes(data, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			collect(t, f)
			collect(t, f)
			if w, ok := warning(f.Warnings(), gofastcore.WarnInputExternalReference); !ok || w.Message != want {
				t.Errorf("handle: %q, want %q", w.Message, want)
			}
		})
	}
}

// TestActiveContentCount: input.active_content counts what is meant to
// run, worded by core's ActiveContentMessage: each script once however
// often it is named (stored as text), each Launch action once (not text).
// The same with one worker and several, and through a handle.
func TestActiveContentCount(t *testing.T) {
	link := func(action string) string {
		return "<< /Type /Annot /Subtype /Link /Rect [72 700 200 730] /A " + action + " >>"
	}
	js := "<< /S /JavaScript /JS (app.alert\\(1\\)) >>"
	launch := "<< /S /Launch /F (calc.exe) >>"
	script := func(n int) string {
		return gofastcore.ActiveContentMessage([]gofastcore.Active{{N: n, One: "script", Many: "scripts", Stored: true}})
	}
	for _, c := range []struct {
		name string
		doc  synthDoc
		want string
	}{
		{"one script", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link(js) + "]"}}}, script(1)},
		{"two scripts", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link(js) + link(js) + "]"}}}, script(2)},
		{"one script named by two links", synthDoc{Objects: []string{js},
			Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link("1 0 R") + link("1 0 R") + "]"}}}, script(1)},
		{"one script on two pages", synthDoc{Objects: []string{link(js)},
			Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [1 0 R]"}, {Content: visibleLines, Extra: "/Annots [1 0 R]"}}}, script(1)},
		{"scripts of the name tree", synthDoc{Objects: []string{js},
			Catalog: "/Names << /JavaScript << /Names [(a) 1 0 R (b) " + js + "] >> >> /OpenAction 1 0 R",
			Pages:   []synthPage{{Content: visibleLines}}}, script(2)},
		{"the script of a rendition action that plays a clip", synthDoc{Pages: []synthPage{{Content: visibleLines,
			Extra: "/Annots [" + link("<< /S /Rendition /OP 0 /R << /S /MR >> /JS (play\\(\\)) >>") + "]"}}}, script(1)},
		{"a script and two programs", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link(js) + link(launch) + link(launch) + "]"}}},
			"2 actions that start a program or open a file (read as text into the stored part), 1 script (read as text into the stored part); none of it is run"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := c.doc.bytes()
			for _, workers := range []int{1, 4} {
				doc := mustExtract(t, data, &gofastcore.Options{Workers: workers})
				if w, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); !ok || w.Message != c.want || w.Severity != gofastcore.SeverityInfo {
					t.Errorf("workers %d: %q (%s), want %q", workers, w.Message, w.Severity, c.want)
				}
			}
			f, err := gofastpdf.OpenBytes(data, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			collect(t, f)
			collect(t, f)
			if w, ok := warning(f.Warnings(), gofastcore.WarnInputActiveContent); !ok || w.Message != c.want {
				t.Errorf("handle: %q, want %q", w.Message, c.want)
			}
		})
	}
}

// TestActiveContentAndExternalReferences: a document says when it holds
// something meant to run, or points outside itself other than by a
// link. Nothing is run or fetched, and no script is read.
func TestActiveContentAndExternalReferences(t *testing.T) {
	annot := func(action string) synthDoc {
		return synthDoc{Pages: []synthPage{{Content: visibleLines,
			Extra: "/Annots [<< /Type /Annot /Subtype /Link /Rect [72 700 200 730] /A " + action + " >>]"}}}
	}
	for _, c := range []struct {
		name             string
		doc              synthDoc
		active, external bool
	}{
		{"an ordinary document", onePage(visibleLines), false, false},
		{"a link to an address", annot("<< /S /URI /URI (http://example.com/) >>"), false, false},
		{"a link inside the document", annot("<< /S /GoTo /D [5 0 R /Fit] >>"), false, false},
		{"JavaScript in the name tree", synthDoc{Catalog: "/Names << /JavaScript << /Names [(init) << /S /JavaScript /JS (app.alert\\(1\\)) >>] >> >>", Pages: []synthPage{{Content: visibleLines}}}, true, false},
		{"an empty JavaScript name tree", synthDoc{Catalog: "/Names << /JavaScript << /Names [] >> >>", Pages: []synthPage{{Content: visibleLines}}}, false, false},
		{"JavaScript when the document opens", synthDoc{Catalog: "/OpenAction << /S /JavaScript /JS (x) >>", Pages: []synthPage{{Content: visibleLines}}}, true, false},
		{"a destination when the document opens", synthDoc{Catalog: "/OpenAction [5 0 R /Fit]", Pages: []synthPage{{Content: visibleLines}}}, false, false},
		{"JavaScript when the document closes", synthDoc{Catalog: "/AA << /WC << /S /JavaScript /JS (x) >> >>", Pages: []synthPage{{Content: visibleLines}}}, true, false},
		{"JavaScript when a page opens", synthDoc{Pages: []synthPage{{Content: visibleLines, Extra: "/AA << /O << /S /JavaScript /JS (x) >> >>"}}}, true, false},
		{"JavaScript on a link", annot("<< /S /JavaScript /JS (x) >>"), true, false},
		{"JavaScript of a rendition action", annot("<< /S /Rendition /OP 0 /JS (x) >>"), true, false},
		{"JavaScript after a link's action", annot("<< /S /URI /URI (http://example.com/) /Next << /S /JavaScript /JS (x) >> >>"), true, false},
		{"JavaScript in a list of next actions", annot("<< /S /URI /URI (http://example.com/) /Next [<< /S /Named /N /NextPage >> << /S /JavaScript /JS (x) >>] >>"), true, false},
		{"JavaScript on a form field", synthDoc{
			Objects: []string{"<< /FT /Tx /T (total) /AA << /C << /S /JavaScript /JS (x) >> >> >>"},
			Catalog: "/AcroForm << /Fields [1 0 R] >>", Pages: []synthPage{{Content: visibleLines}}}, true, false},
		{"JavaScript on a field inside a field", synthDoc{
			Objects: []string{"<< /T (group) /Kids [2 0 R] >>", "<< /FT /Tx /T (inner) /Parent 1 0 R /A << /S /JavaScript /JS (x) >> >>"},
			Catalog: "/AcroForm << /Fields [1 0 R] >>", Pages: []synthPage{{Content: visibleLines}}}, true, false},
		{"a program started by a link", annot("<< /S /Launch /F (calc.exe) >>"), true, true},
		{"a program started by a link, Windows form", annot("<< /S /Launch /Win << /F (cmd.exe) /P (/c calc) >> >>"), true, true},
		{"a launch that names nothing", annot("<< /S /Launch >>"), true, false},
		{"a link into another file", annot("<< /S /GoToR /F (other.pdf) /D [0 /Fit] >>"), false, true},
		{"a form sent to an address", annot("<< /S /SubmitForm /F (http://example.com/collect) >>"), false, true},
		{"data loaded from a file", annot("<< /S /ImportData /F (data.fdf) >>"), false, true},
		{"an image whose data is in another file", synthDoc{
			Objects: []string{pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /F (picture.jpg)", "")},
			Pages:   []synthPage{{Content: visibleLines + "q 10 0 0 10 0 0 cm /Im1 Do Q", Resources: "/XObject << /Im1 1 0 R >>"}}}, false, true},
		{"a page of another document shown in this one", synthDoc{
			Objects: []string{pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100] /Ref << /F (other.pdf) /Page 0 >>", "")},
			Pages:   []synthPage{{Content: visibleLines + "/Fm1 Do", Resources: "/XObject << /Fm1 1 0 R >>"}}}, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, workers := range []int{1, 4} {
				doc := mustExtract(t, c.doc.bytes(), &gofastcore.Options{Workers: workers})
				a, active := warning(doc.Warnings, gofastcore.WarnInputActiveContent)
				e, external := warning(doc.Warnings, gofastcore.WarnInputExternalReference)
				if active != c.active || external != c.external {
					t.Errorf("input.active_content: %v, input.external_reference: %v; want %v and %v", active, external, c.active, c.external)
				}
				if active && a.Severity != gofastcore.SeverityInfo || external && e.Severity != gofastcore.SeverityWarning {
					t.Errorf("severities %s and %s", a.Severity, e.Severity)
				}
				// What a page shows is not changed by what it would run.
				if got := pageText(&doc.Parts[0]); got != visibleText+"\n" {
					t.Errorf("text %q", got)
				}
				// A script is read as text, never run: a code block, on its
				// page or in the stored part, with no display reason; so is
				// what a launch would start, without a language.
				scripts, launches := 0, 0
				for _, b := range doc.AllBlocks() {
					if b.Kind == gofastcore.KindCode {
						launch := strings.HasPrefix(b.Text, "Launch ")
						if launch {
							launches++
						} else {
							scripts++
						}
						if b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro || b.Display != 0 || (b.Language == "javascript") == launch {
							t.Errorf("a script: %+v", b)
						}
					}
				}
				if js := strings.Contains(c.name, "JavaScript") && !strings.Contains(c.name, "empty"); js != (scripts > 0) {
					t.Errorf("%d scripts", scripts)
				}
				if launch := strings.Contains(c.name, "program started"); launch != (launches > 0) {
					t.Errorf("%d launches", launches)
				}
			}
		})
	}

	t.Run("on a page that is not extracted", func(t *testing.T) {
		// What is on a page that was not asked for is not looked at.
		d := annot("<< /S /JavaScript /JS (x) >>")
		d.Pages = append(d.Pages, synthPage{Content: visibleLines})
		doc := mustExtract(t, d.bytes(), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2}})
		if _, ok := warning(doc.Warnings, gofastcore.WarnInputActiveContent); ok {
			t.Error("a script on page 1 was reported for an extraction of page 2")
		}
	})
}

// TestRepairedInput: a damaged file that was read all the same says so.
func TestRepairedInput(t *testing.T) {
	data := onePage(visibleLines).bytes()
	cut := data[:strings.LastIndex(string(data), "xref")] // no cross-reference table, no trailer
	doc := mustExtract(t, cut, nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputRepaired); !ok || w.Severity != gofastcore.SeverityInfo {
		t.Errorf("warnings %+v", doc.Warnings)
	}
	if doc.Parts[0].Text() != visibleText+"\n" {
		t.Errorf("text %q", doc.Parts[0].Text())
	}
	if _, ok := warning(mustExtract(t, data, nil).Warnings, gofastcore.WarnInputRepaired); ok {
		t.Error("input.repaired on a sound file")
	}
}

// TestAmbiguousInput: a file without usable cross-reference data that
// defines an object twice can be read in two ways. The last definition
// is read, and the document says that there was a choice.
func TestAmbiguousInput(t *testing.T) {
	data := onePage("BT /F1 12 Tf 72 720 Td (The first version of the page.) Tj ET").bytes()
	body := string(data[:strings.Index(string(data), "\nxref\n")+1]) // the objects, without table and trailer
	// The content stream of the page is object 4. A second definition
	// follows the first, as a later revision of the file would add it.
	again := "4 0 obj\n" + pdftest.Stream("", "BT /F1 12 Tf 72 720 Td (The second version of the page.) Tj ET") + "\nendobj\n"
	doc := mustExtract(t, []byte(body+again), nil)
	if w, ok := warning(doc.Warnings, gofastcore.WarnInputAmbiguous); !ok || w.Severity != gofastcore.SeverityWarning {
		t.Errorf("warnings %+v", doc.Warnings)
	}
	if got := doc.Parts[0].Text(); got != "The second version of the page.\n" {
		t.Errorf("text %q", got)
	}
	// Without a second definition there is no choice, and a sound file
	// that redefines an object says in its cross-reference data which
	// definition counts.
	if _, ok := warning(mustExtract(t, []byte(body), nil).Warnings, gofastcore.WarnInputAmbiguous); ok {
		t.Error("input.ambiguous on a file that defines every object once")
	}
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 720 Td (First) Tj ET"})
	b.Update()
	b.Set(4, pdftest.Stream("", "BT /F1 12 Tf 72 720 Td (Second) Tj ET"))
	doc = mustExtract(t, b.Bytes(), nil)
	if _, ok := warning(doc.Warnings, gofastcore.WarnInputAmbiguous); ok || doc.Parts[0].Text() != "Second\n" {
		t.Errorf("a file saved in two steps: warnings %+v, text %q", doc.Warnings, doc.Parts[0].Text())
	}
}

// TestAssociatedFiles: files associated (/AF, PDF 2.0, PDF/A-3) with
// the document, a page, an annotation, an XObject or a structure element
// are attached files of the document, each once however many of these
// name it: a Factur-X invoice's XML is both an embedded file and the
// catalog's associated file.
func TestAssociatedFiles(t *testing.T) {
	names := []string{"invoice.xml", "page.csv", "form.json", "note.txt", "table.xlsx"}
	var objects []string
	for _, n := range names { // 1 to 5: the data
		objects = append(objects, pdftest.Stream("/Type /EmbeddedFile /Subtype /text#2Fplain", "data of "+n))
	}
	for i, n := range names { // 6 to 10: the file specifications
		objects = append(objects, fmt.Sprintf("<< /Type /Filespec /F (%s) /UF (%s) /AFRelationship /Data /EF << /F %d 0 R >> >>", n, n, i+1))
	}
	objects = append(objects,
		"<< /Type /StructTreeRoot /K 12 0 R /ParentTree 13 0 R >>",                        // 11
		"<< /Type /StructElem /S /Table /P 11 0 R /K 0 /AF [10 0 R] >>",                   // 12: table.xlsx
		"<< /Nums [0 [12 0 R]] >>",                                                        // 13
		pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 10 10] /AF [8 0 R]", ""), // 14: form.json
	)
	content := visibleLines + "/Table << /MCID 0 >> BDC BT /F1 12 Tf 72 400 Td (Cell) Tj ET EMC /Fm1 Do /Fm1 Do"
	doc := synthDoc{Objects: objects,
		Catalog: "/Names << /EmbeddedFiles << /Names [(invoice.xml) 6 0 R] >> >> /AF [6 0 R] /StructTreeRoot 11 0 R /MarkInfo << /Marked true >>",
		Pages: []synthPage{{Content: content, Resources: "/XObject << /Fm1 14 0 R >>",
			Extra: "/AF [7 0 R] /StructParents 0 /Annots [<< /Type /Annot /Subtype /Text /Rect [500 700 520 720] /Contents (See) /AF [9 0 R 6 0 R] >>]"}}}
	got := mustExtract(t, doc.bytes(), nil)
	var children []string
	for _, c := range got.Children {
		children = append(children, c.Source.Name)
	}
	want := []string{"invoice.xml", "page.csv", "form.json", "table.xlsx", "note.txt"}
	if !reflect.DeepEqual(children, want) {
		t.Errorf("children %q, want %q", children, want)
	}
}

// A file attached by an annotation stands where the annotation does: its
// page and its box (Source.Origin), a file the catalog lists too
// included; one only the catalog lists has no place.
func TestAttachmentOrigins(t *testing.T) {
	inner := string(onePage("BT /F1 12 Tf 72 720 Td (Text of the attached document.) Tj ET").bytes())
	// The same file with bytes before its header, which its offsets do
	// not count: the places are in the input all the same.
	for _, lead := range []string{"", "junk before the header\n"} {
		data := append([]byte(lead), attachmentDoc().bytes()...)
		doc := mustExtract(t, data, nil)
		got := map[string]*gofastcore.ChildPlace{}
		for _, c := range doc.Children {
			got[c.Source.Name] = c.Source.Origin
		}
		for name, page := range map[string]int{"notes.txt": 1, "table.csv": 2} {
			o := got[name]
			if o == nil || o.Part != page || o.Loc.BBox.X0 != 10 || o.Loc.BBox.X1 != 30 || o.Loc.BBox.Y1-o.Loc.BBox.Y0 != 20 {
				t.Errorf("%s: origin %+v, want page %d and the annotation's box", name, o, page)
			}
		}
		// Each also gives its data's bytes in the file; a file attached
		// to the document only has those alone.
		for name, want := range map[string]string{"notes.txt": "hello world", "table.csv": "a,b\n1,2\n", "inner.pdf": inner} {
			o := got[name]
			if o == nil || o.Loc.Offset+o.Loc.Length > int64(len(data)) || string(data[o.Loc.Offset:o.Loc.Offset+o.Loc.Length]) != want {
				t.Errorf("lead %q: %s: origin %+v is not its data", lead, name, o)
			}
		}
		if o := got["inner.pdf"]; o == nil || o.Part != 0 || o.Loc.BBox != (gofastcore.Rect{}) {
			t.Errorf("inner.pdf, attached to the document only: origin %+v", o)
		}
	}
}

// TestActiveContentNotReadWhole: what a Launch action would start is read
// as text (a code block without a language, "Launch" and its keys); a
// launch that names it by other than text, and a script whose stream
// cannot be decoded, are active content not read whole, counted in
// input.unread_content too. What could be decoded of a script is kept.
func TestActiveContentNotReadWhole(t *testing.T) {
	link := func(action string) string {
		return "<< /Type /Annot /Subtype /Link /Rect [72 700 200 730] /A " + action + " >>"
	}
	onPage := func(objects []string, action string) synthDoc {
		return synthDoc{Objects: objects, Pages: []synthPage{{Content: visibleLines, Extra: "/Annots [" + link(action) + "]"}}}
	}
	damaged := pdftest.Stream("/Filter /FlateDecode", "not deflate data at all")
	launchText := func(n int) string {
		return gofastcore.ActiveContentMessage([]gofastcore.Active{{N: n, One: "action that starts a program or opens a file", Stored: true}})
	}
	for _, c := range []struct {
		name           string
		doc            synthDoc
		code           []string // the code blocks
		active, unread string
	}{
		{"a launch for Windows", onPage(nil, "<< /S /Launch /Win << /F (cmd.exe) /D (C:\\\\) /O (open) /P (/c calc) >> >>"),
			[]string{"Launch Win F: cmd.exe\nLaunch Win D: C:\\\nLaunch Win O: open\nLaunch Win P: /c calc"}, launchText(1), ""},
		{"a launch of a file specification", onPage(nil, "<< /S /Launch /F << /Type /Filespec /F (report.doc) /UF (report.doc) >> /NewWindow true >>"),
			[]string{"Launch F F: report.doc\nLaunch F UF: report.doc"}, launchText(1), ""},
		{"a launch whose file is a stream", onPage([]string{damaged}, "<< /S /Launch /F 1 0 R >>"), nil,
			"1 action that starts a program or opens a file named by other than text; none of it is run",
			"1 launch action whose target is not text"},
		{"a launch whose program is text and its parameters not", onPage(nil, "<< /S /Launch /Win << /F (cmd.exe) /P 7 >> >>"),
			[]string{"Launch Win F: cmd.exe"},
			"1 action that starts a program or opens a file named by other than text; none of it is run",
			"1 launch action whose target is not text"},
		{"a script whose stream is damaged", onPage([]string{damaged}, "<< /S /JavaScript /JS 1 0 R >>"), nil,
			"1 script whose stream could not be decoded whole; none of it is run",
			"1 script whose stream could not be decoded whole"},
		{"a script of the name tree whose stream is damaged", synthDoc{Objects: []string{damaged},
			Catalog: "/Names << /JavaScript << /Names [(init) << /S /JavaScript /JS 1 0 R >>] >> >>",
			Pages:   []synthPage{{Content: visibleLines}}}, nil,
			"1 script whose stream could not be decoded whole; none of it is run",
			"1 script whose stream could not be decoded whole"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, workers := range []int{1, 4} {
				doc := mustExtract(t, c.doc.bytes(), &gofastcore.Options{Workers: workers})
				var code []string
				for _, b := range doc.AllBlocks() {
					if b.Kind == gofastcore.KindCode {
						code = append(code, b.Text)
						if b.Language != "" || b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro {
							t.Errorf("a launch block: %+v", b)
						}
					}
				}
				if strings.Join(code, "|") != strings.Join(c.code, "|") {
					t.Errorf("workers %d: code %q, want %q", workers, code, c.code)
				}
				if w, _ := warning(doc.Warnings, gofastcore.WarnInputActiveContent); w.Message != c.active {
					t.Errorf("workers %d: active %q, want %q", workers, w.Message, c.active)
				}
				w, ok := warning(doc.Warnings, gofastcore.WarnInputUnreadContent)
				if w.Message != c.unread || ok && w.Severity != gofastcore.SeverityWarning {
					t.Errorf("workers %d: unread %q (%s), want %q", workers, w.Message, w.Severity, c.unread)
				}
			}
		})
	}
}
