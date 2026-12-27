// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// xpsPage is the markup of a FixedPage of 816 by 1056 units holding
// body.
func xpsPage(body string) string { return xpstest.Page(xpstest.XPS, 816, 1056, body) }

// wantWarning fails unless ws has a warning of code with the message and
// severity given.
func wantWarning(t *testing.T, ws []gofastcore.Warning, code, message string, severity gofastcore.Severity) {
	t.Helper()
	for _, w := range ws {
		if w.Code == code && w.Message == message && w.Severity == severity {
			return
		}
	}
	t.Errorf("no %s %q (severity %v) in %+v", code, message, severity, ws)
}

// TestXPSDamagedLists: a list of documents or of pages that breaks off
// is read up to the damage, with input.stream_damaged, and the sound
// documents and pages are read; only a package of which nothing can be
// read is refused.
func TestXPSDamagedLists(t *testing.T) {
	g := xpstest.Glyphs
	seq := func(inside string) []byte {
		return []byte(`<FixedDocumentSequence xmlns="` + xpstest.XPS + `">` + inside)
	}
	ref := func(n int) string { return fmt.Sprintf(`<DocumentReference Source="/Documents/%d/FixedDoc.fdoc"/>`, n) }
	twoDocs := func(second string) *xpstest.Package {
		p := xpstest.Document(xpstest.XPS, xpsPage(g(96, 120, 16, "Document one.", "")))
		p.Add("FixedDocSeq.fdseq", seq(ref(1)+ref(2)+`</FixedDocumentSequence>`))
		p.Add("Documents/2/FixedDoc.fdoc", []byte(second))
		p.Add("Documents/2/Pages/1.fpage", []byte(xpsPage(g(96, 120, 16, "Document two.", ""))))
		return p
	}
	const (
		seqDamaged = "the part that lists the documents of the sequence cannot be read to its end; the documents it names after the damage are not read"
		oneDoc     = "the list of pages of 1 fixed document cannot be read to its end; the pages it names after the damage are not read"
	)
	for _, c := range []struct {
		name    string
		pkg     *xpstest.Package
		pages   []string
		message string
	}{
		{"a list of pages broken in the middle", func() *xpstest.Package {
			p := xpstest.Document(xpstest.XPS, xpsPage(g(96, 120, 16, "Page one.", "")), xpsPage(g(96, 120, 16, "Page two.", "")), xpsPage(g(96, 120, 16, "Page three.", "")))
			return p.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"><PageContent Source="Pages/1.fpage"/><PageContent Source="Pages/2.fpage"></PageContentt><PageContent Source="Pages/3.fpage"/></FixedDocument>`))
		}(), []string{"Page one.", "Page two."}, oneDoc},
		{"the second document's list broken at its end",
			twoDocs(`<FixedDocument xmlns="` + xpstest.XPS + `"><PageContent Source="Pages/1.fpage"/></FixedDocumen>`),
			[]string{"Document one.", "Document two."}, oneDoc},
		{"the second document no FixedDocument",
			twoDocs(`<FixedPage xmlns="` + xpstest.XPS + `"/>`),
			[]string{"Document one."}, oneDoc},
		{"the sequence cut after its first document", func() *xpstest.Package {
			p := twoDocs(`<FixedDocument xmlns="` + xpstest.XPS + `"><PageContent Source="Pages/1.fpage"/></FixedDocument>`)
			return p.Add("FixedDocSeq.fdseq", seq(ref(1)+`<DocumentRef`))
		}(), []string{"Document one."}, seqDamaged},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := xpsExtract(t, nil, c.pkg.Bytes())
			var got []string
			for i := range doc.Parts {
				got = append(got, strings.TrimSpace(doc.Parts[i].Text()))
			}
			if strings.Join(got, "|") != strings.Join(c.pages, "|") {
				t.Errorf("pages %q, want %q", got, c.pages)
			}
			wantWarning(t, doc.Warnings, gofastcore.WarnInputStreamDamaged, c.message, gofastcore.SeverityWarning)
		})
	}
	// Two documents whose lists both break off are counted together.
	p := twoDocs(`<FixedDocument xmlns="` + xpstest.XPS + `"><PageContent Source="Pages/1.fpage"/></FixedDocumen>`)
	p.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"><PageContent Source="Pages/1.fpage"/><Page`))
	doc := xpsExtract(t, nil, p.Bytes())
	wantWarning(t, doc.Warnings, gofastcore.WarnInputStreamDamaged,
		"the lists of pages of 2 fixed documents cannot be read to their end; the pages they name after the damage are not read", gofastcore.SeverityWarning)
	if len(doc.Parts) != 2 {
		t.Errorf("%d parts", len(doc.Parts))
	}
	// Nothing sound: no document is read, and the document is refused
	// with what is wrong.
	p = xpstest.Document(xpstest.XPS, xpsPage(g(96, 120, 16, "Unreachable.", "")))
	p.Add("FixedDocSeq.fdseq", seq(`<DocumentRef`))
	data := p.Bytes()
	if _, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil); !errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "fixeddocseq.fdseq") {
		t.Errorf("a sequence that names no document before its damage: %v", err)
	}
}

// TestXPSStructureCost: the signature definitions, the outline and the
// links of a document find the pages and the documents they name in time
// that grows with what they hold, not with that times the pages or the
// documents of the package. Each took tens of seconds.
func TestXPSStructureCost(t *testing.T) {
	if testing.Short() || pdftest.RaceEnabled {
		t.Skip("large structure, timed")
	}
	rels := func(kind, target string) []byte {
		return []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="R1" Type="` + xpstest.XPS + `/` + kind + `" Target="` + target + `"/></Relationships>`)
	}
	// 300,000 pages, all the one part, and as many signature definitions
	// that each name a page the document does not have.
	const n = 300000
	sig := xpstest.Document(xpstest.XPS, xpsPage(xpstest.Glyphs(96, 120, 16, "The page.", "")))
	var b strings.Builder
	b.WriteString(`<FixedDocument xmlns="` + xpstest.XPS + `">`)
	for range n {
		b.WriteString(`<PageContent Source="Pages/1.fpage"/>`)
	}
	b.WriteString(`</FixedDocument>`)
	sig.Add("Documents/1/FixedDoc.fdoc", []byte(b.String()))
	b.Reset()
	b.WriteString(`<SignatureDefinitions xmlns="` + xpstest.XPS + `/signature-definitions">`)
	for range n {
		b.WriteString(`<SignatureDefinition><SpotLocation PageURI="Pages/none.fpage" StartX="0" StartY="0"/></SignatureDefinition>`)
	}
	b.WriteString(`</SignatureDefinitions>`)
	sig.Add("Documents/1/_rels/FixedDoc.fdoc.rels", rels("signature-definitions", "defs.xml"))
	sig.Add("Documents/1/defs.xml", []byte(b.String()))

	// 65,536 documents, an outline of 131,072 entries and a page of
	// 600,000 links, each naming a place in a document that is not the
	// last.
	many := xpstest.Document(xpstest.XPS)
	b.Reset()
	b.WriteString(`<FixedDocumentSequence xmlns="` + xpstest.XPS + `"><DocumentReference Source="/Documents/1/FixedDoc.fdoc"/>`)
	for i := range 65535 {
		fmt.Fprintf(&b, `<DocumentReference Source="/D/%d.fdoc"/>`, i)
	}
	b.WriteString(`</FixedDocumentSequence>`)
	many.Add("FixedDocSeq.fdseq", []byte(b.String()))
	b.Reset()
	for range 600000 {
		b.WriteString(`<Path Data="M 0,0 L 1,0 1,1 Z" FixedPage.NavigateUri="/D/x.fdoc#a"/>`)
	}
	many.Add("Documents/1/FixedDoc.fdoc", []byte(`<FixedDocument xmlns="`+xpstest.XPS+`"><PageContent Source="Pages/1.fpage"/></FixedDocument>`))
	many.Add("Documents/1/Pages/1.fpage", []byte(xpsPage(xpstest.Glyphs(96, 120, 16, "Linked.", "")+b.String())))
	b.Reset()
	for range 131072 {
		b.WriteString(`<OutlineEntry OutlineTarget="/D/x.fdoc#a" Description="e"/>`)
	}
	many.Add("Documents/1/_rels/FixedDoc.fdoc.rels", rels("documentstructure", "s.struct"))
	many.Add("Documents/1/s.struct", []byte(`<DocumentStructure xmlns="`+xpstest.XPS+`/documentstructure"><DocumentStructure.Outline><DocumentOutline>`+b.String()+`</DocumentOutline></DocumentStructure.Outline></DocumentStructure>`))

	for name, p := range map[string]*xpstest.Package{"signature definitions": sig, "outline and links": many} {
		t.Run(name, func(t *testing.T) {
			data := p.Bytes()
			var doc *gofastcore.Document
			var took time.Duration
			measured(func() {
				start := time.Now()
				doc = xpsExtract(t, &gofastcore.Options{Spans: true, Parts: gofastcore.PartRange{First: 1, Last: 1}}, data)
				took = time.Since(start)
			})
			t.Logf("%v", took.Round(time.Millisecond))
			if len(doc.Parts) != 1 || doc.Parts[0].Text() == "" {
				t.Errorf("parts: %d", len(doc.Parts))
			}
			// Loose on purpose, and still far below what a step that looks
			// at every page or document for each entry takes.
			if took > 10*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

// TestXPSSignatureSpot: the note of a signature definition is where its
// SpotLocation says the signature goes, the point at StartX, StartY.
func TestXPSSignatureSpot(t *testing.T) {
	pkg := xpstest.Document(xpstest.XPS, xpsPage(xpstest.Glyphs(96, 120, 16, "Page one.", "")), xpsPage(xpstest.Glyphs(96, 120, 16, "Page two.", "")))
	pkg.Add("Documents/1/_rels/FixedDoc.fdoc.rels", []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
		`<Relationship Id="R1" Type="`+xpstest.XPS+`/signature-definitions" Target="defs.xml"/></Relationships>`))
	pkg.Add("Documents/1/defs.xml", []byte(`<SignatureDefinitions xmlns="`+xpstest.XPS+`/signature-definitions">`+
		`<SignatureDefinition SpotID="s1" SignerName="Jane"><SpotLocation PageURI="Pages/2.fpage" StartX="96" StartY="920"/><Intent>I approve this document.</Intent></SignatureDefinition>`+
		`<SignatureDefinition SignerName="Joe"><Intent>No spot.</Intent></SignatureDefinition>`+
		`<SignatureDefinition SignerName="Ann"><SpotLocation PageURI="Pages/1.fpage" StartX="x" StartY="10"/><Intent>A spot not stated as numbers.</Intent></SignatureDefinition>`+
		`</SignatureDefinitions>`))
	doc := xpsExtract(t, nil, pkg.Bytes())
	wantBlocks(t, &doc.Parts[0], "paragraph: Page one.", "note: No spot.", "note: A spot not stated as numbers.")
	wantBlocks(t, &doc.Parts[1], "paragraph: Page two.", "note: I approve this document.")
	if box := doc.Parts[1].Blocks[1].Loc.BBox; box != (gofastcore.Rect{X0: 72, Y0: 690, X1: 72, Y1: 690}) {
		t.Errorf("the note with a spot: %+v", box)
	}
	for _, b := range doc.Parts[0].Blocks[1:] {
		if b.Loc.BBox != (gofastcore.Rect{}) {
			t.Errorf("%q: %+v", b.Text, b.Loc.BBox)
		}
	}
}

// TestXPSUnresolvedResource: a fill that names a resource that is not
// defined where it is used is a fill the file states, whose brush is not
// known: its text is not no_ink, and the page says the name is not
// resolved. A resource dictionary of another part that the package does
// not have is said too.
func TestXPSUnresolvedResource(t *testing.T) {
	glyphs := func(fill, text string) string {
		return `<Glyphs Fill="` + fill + `" FontUri="` + xpstest.FontName + `" FontRenderingEmSize="16" OriginX="96" OriginY="120" UnicodeString="` + text + `"/>`
	}
	remote := `<FixedPage.Resources><ResourceDictionary Source="/Resources/brushes.dict"/></FixedPage.Resources>`
	dict := func(inside string) []byte {
		return []byte(`<ResourceDictionary xmlns="` + xpstest.XPS + `" xmlns:x="http://schemas.microsoft.com/xps/2005/06/resourcedictionary-key">` + inside)
	}
	const (
		unresolved = "1 reference to a resource ({StaticResource name}) names none that is defined where it is used: it is read as if it were not there, but text whose fill it names is read as painted, its brush not known"
		missing    = "1 resource dictionary that the page draws on is not in the package; the resources it would define are not read"
		damaged    = "the markup of a resource dictionary that the page draws on is damaged; the resources after the damage are not read"
	)
	for _, c := range []struct {
		name, body string
		dict       []byte
		display    gofastcore.Display
		warnings   map[string]string
	}{
		{"not defined", glyphs("{StaticResource nosuch}", "Painted by a brush not known."), nil, 0,
			map[string]string{gofastcore.WarnInputRepaired: unresolved}},
		{"in a dictionary the package lacks", remote + glyphs("{StaticResource black}", "Painted by a brush not known."), nil, 0,
			map[string]string{gofastcore.WarnInputRepaired: unresolved, gofastcore.WarnInputStreamDamaged: missing}},
		{"after damage in its dictionary", remote + glyphs("{StaticResource black}", "Painted by a brush not known."),
			dict(`<SolidColorBrush x:Key="grey" Color="#FF808080"/><<<SolidColorBrush x:Key="black" Color="#FF000000"/></ResourceDictionary>`), 0,
			map[string]string{gofastcore.WarnInputRepaired: unresolved, gofastcore.WarnInputStreamDamaged: damaged}},
		{"defined", remote + glyphs("{StaticResource black}", "Painted black."),
			dict(`<SolidColorBrush x:Key="black" Color="#FF000000"/></ResourceDictionary>`), 0, nil},
		{"defined clear", remote + glyphs("{StaticResource clear}", "Painted with nothing."),
			dict(`<SolidColorBrush x:Key="clear" Color="#00000000"/></ResourceDictionary>`), gofastcore.DisplayNoInk, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := xpstest.Document(xpstest.XPS, xpsPage(c.body))
			if c.dict != nil {
				p.Add("Resources/brushes.dict", c.dict)
			}
			doc := xpsExtract(t, nil, p.Bytes())
			part := &doc.Parts[0]
			if len(part.Blocks) != 1 || part.Blocks[0].Display != c.display {
				t.Errorf("blocks %v, display %v", xpsBlocks(part), part.Blocks[0].Display)
			}
			for code, message := range c.warnings {
				wantWarning(t, part.Warnings, code, message, gofastcore.SeverityWarning)
			}
			if c.warnings == nil && len(part.Warnings) != 0 {
				t.Errorf("warnings %+v", part.Warnings)
			}
		})
	}
	// Two references, of a transformation and of a fill, counted together.
	doc := xpsDoc(t, nil, `<Canvas RenderTransform="{StaticResource m}">`+glyphs("{StaticResource b}", "Two names.")+`</Canvas>`)
	wantWarning(t, doc.Parts[0].Warnings, gofastcore.WarnInputRepaired,
		"2 references to resources ({StaticResource name}) name none that is defined where they are used: each is read as if it were not there, but text whose fill one names is read as painted, its brush not known", gofastcore.SeverityWarning)
}

// TestXPSFontSize: text whose font size is 0 is read at that size, as a
// PDF's is; text whose size is missing or is no number of 0 or more is
// read at size 0 too, and the page says so. It was dropped.
func TestXPSFontSize(t *testing.T) {
	glyphs := func(y float64, size, text string) string {
		return fmt.Sprintf(`<Glyphs Fill="#FF000000" FontUri="%s" %s OriginX="96" OriginY="%g" UnicodeString="%s"/>`, xpstest.FontName, size, y, text)
	}
	doc := xpsDoc(t, nil, xpstest.Glyphs(96, 60, 16, "Sized.", "")+glyphs(200, `FontRenderingEmSize="0"`, "Size zero."))
	if got := doc.Text(); !strings.Contains(got, "Size zero.") {
		t.Errorf("size 0: %q", got)
	}
	if len(doc.Parts[0].Warnings) != 0 {
		t.Errorf("size 0: %+v", doc.Parts[0].Warnings)
	}
	doc = xpsDoc(t, nil, xpstest.Glyphs(96, 60, 16, "Sized.", "")+
		glyphs(200, `FontRenderingEmSize="12,5"`, "Size with a comma.")+
		glyphs(400, ``, "No size.")+
		glyphs(600, `FontRenderingEmSize="-4"`, "Size below zero."))
	got := doc.Text()
	for _, want := range []string{"Sized.", "Size with a comma.", "No size.", "Size below zero."} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
	wantWarning(t, doc.Parts[0].Warnings, gofastcore.WarnInputRepaired,
		"3 Glyphs elements state no font size, or one that is not a number of 0 or more (FontRenderingEmSize): their text is read at size 0, at its origin", gofastcore.SeverityWarning)
}

// TestXPSFarTransform: text that a transformation places more than 1e9
// points from the page, or nowhere (its numbers overflow), is read, and
// the page says that its boxes are bounded. It was dropped.
func TestXPSFarTransform(t *testing.T) {
	g := xpstest.Glyphs
	far := `<Canvas RenderTransform="100000,0,0,100000,0,0"><Canvas RenderTransform="100000,0,0,100000,0,0">` + g(0, 0, 12, "Far away words", "") + `</Canvas></Canvas>`
	overflow := strings.Repeat(`<Canvas RenderTransform="1000000000,0,0,1000000000,0,0">`, 40) + g(0, 0, 12, "Words nowhere", "") + strings.Repeat(`</Canvas>`, 40)
	brush := `<Path Data="M 100,100 L 300,100 300,300 100,300 Z"><Path.Fill><VisualBrush Viewbox="0,0,100,100" ViewboxUnits="Absolute" Viewport="100,100,200,200" ViewportUnits="Absolute" Transform="1000000000,0,0,1000000000,0,0"><VisualBrush.Visual><Canvas RenderTransform="1000000000,0,0,1000000000,0,0">` +
		g(10, 20, 12, "In a far brush", "") + `</Canvas></VisualBrush.Visual></VisualBrush></Path.Fill></Path>`
	doc := xpsDoc(t, nil, g(96, 60, 12, "Visible.", "")+far+overflow+brush)
	got := doc.Text()
	for _, want := range []string{"Visible.", "Far away words", "Words nowhere", "In a far brush"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
	wantWarning(t, doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded,
		"3 Glyphs elements are drawn through a transformation with numbers past 1e9 or that are not numbers: their text is read, and a coordinate of their boxes beyond 1e9 or -1e9 points is given as that bound, one that is not a number as 0", gofastcore.SeverityError)
}

// TestXPSAlternateChoice: of alternate content, the first Choice whose
// Requires names only namespaces this reader understands, those of XPS
// and OpenXPS, is read, else the Fallback (ECMA-376 Part 3).
func TestXPSAlternateChoice(t *testing.T) {
	g := xpstest.Glyphs
	const mc = `xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
	alt := func(decls, inside string) string {
		return `<mc:AlternateContent ` + mc + ` ` + decls + `>` + inside + `</mc:AlternateContent>` + g(96, 400, 16, "After them.", "")
	}
	choice := func(requires, text string) string {
		return `<mc:Choice Requires="` + requires + `">` + g(96, 200, 16, text, "") + `</mc:Choice>`
	}
	fallback := `<mc:Fallback>` + g(96, 200, 16, "The fallback.", "") + `</mc:Fallback>`
	xps := `xmlns:xps="` + xpstest.XPS + `"`
	oxps := `xmlns:o="` + xpstest.OpenXPS + `"`
	v2 := `xmlns:v2="http://example.com/xps/v2"`
	for _, c := range []struct{ name, body, want string }{
		{"a choice of XPS", alt(xps, choice("xps", "The choice.")), "The choice."},
		{"a choice of XPS, then the fallback", alt(xps, choice("xps", "The choice.")+fallback), "The choice."},
		{"an unknown choice, then one of XPS", alt(xps+" "+v2, choice("v2", "Version two.")+choice("xps", "The choice.")+fallback), "The choice."},
		{"a choice that also needs another namespace", alt(xps+" "+v2, choice("xps v2", "Version two.")+fallback), "The fallback."},
		{"a choice of OpenXPS", alt(oxps, choice("o", "The choice.")+fallback), "The choice."},
		{"a prefix not declared", alt("", choice("xps", "Undeclared.")+fallback), "The fallback."},
		{"a prefix declared on the choice", alt("", `<mc:Choice Requires="p" xmlns:p="`+xpstest.XPS+`">`+g(96, 200, 16, "The choice.", "")+`</mc:Choice>`+fallback), "The choice."},
		{"a prefix declared on a canvas around it", `<Canvas ` + xps + `>` + alt("", choice("xps", "The choice.")+fallback) + `</Canvas>`, "The choice."},
		{"a prefix declared again nearer", `<Canvas ` + xps + `>` + alt(`xmlns:xps="http://example.com/xps/v2"`, choice("xps", "Version two.")+fallback) + `</Canvas>`, "The fallback."},
		{"an empty Requires", alt(xps, choice("", "Nothing required.")+fallback), "The fallback."},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := xpsDoc(t, nil, c.body)
			wantBlocks(t, &doc.Parts[0], "paragraph: "+c.want, "paragraph: After them.")
		})
	}
	// A prefix declared on the page itself.
	page := `<FixedPage xmlns="` + xpstest.XPS + `" xmlns:x2="` + xpstest.XPS + `" Width="816" Height="1056">` + alt("", choice("x2", "The choice.")+fallback) + `</FixedPage>`
	doc := xpsExtract(t, nil, xpstest.Document(xpstest.XPS, page).Bytes())
	wantBlocks(t, &doc.Parts[0], "paragraph: The choice.", "paragraph: After them.")
}

// TestXPSImagesNotInPackage: a path filled with an image that the
// package does not have, or that is outside it, is an image block with
// what the page says of it, its description; the page says the part is
// missing, and the document that an image is outside.
func TestXPSImagesNotInPackage(t *testing.T) {
	img := func(y int, src, alt string) string {
		return fmt.Sprintf(`<Path Data="M 96,%d L 296,%d L 296,%d L 96,%d Z" AutomationProperties.HelpText="%s"><Path.Fill><ImageBrush ImageSource="%s" Viewbox="0,0,1,1" Viewport="0,0,1,1"/></Path.Fill></Path>`, y, y, y+100, y+100, alt, src)
	}
	body := xpstest.Glyphs(96, 60, 12, "Text.", "") + img(100, "/Resources/missing.png", "Revenue chart 2024") + img(300, "http://example.com/a.png", "Remote picture")
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
		doc := xpsDoc(t, &gofastcore.Options{Images: images}, body)
		p := &doc.Parts[0]
		wantBlocks(t, p, "paragraph: Text.", "image: Revenue chart 2024", "image: Remote picture")
		for _, b := range p.Blocks[1:] {
			if im := b.Image; im == nil || im.ID != "" || im.MIME != "" || im.Width != 0 || im.Height != 0 || im.Data != nil || im.Href != "" {
				t.Errorf("%q: %+v", b.Text, b.Image)
			}
			if box := b.Loc.BBox; box.X1-box.X0 < 149 || box.X1-box.X0 > 151 {
				t.Errorf("%q: %+v", b.Text, box)
			}
		}
		wantWarning(t, p.Warnings, gofastcore.WarnInputStreamDamaged,
			"1 image on the page is in a part that the package does not have: its block has what the page says of it", gofastcore.SeverityWarning)
		if _, ok := warning(doc.Warnings, gofastcore.WarnInputExternalReference); !ok {
			t.Errorf("document warnings %+v", doc.Warnings)
		}
		if xpsWarned(p.Warnings, gofastcore.WarnPartImageOnly) || xpsWarned(p.Warnings, gofastcore.WarnImageUnsupportedEncoding) {
			t.Errorf("page warnings %+v", p.Warnings)
		}
	}
}

// TestXPSOutlineBounds: an outline title longer than is kept is cut with
// limit.exceeded, and a level past the bound, or that is not a whole
// number of 1 or more, is read as the nearest level with input.repaired.
func TestXPSOutlineBounds(t *testing.T) {
	long := strings.Repeat("Chapitre très long ", 4000) + "END"
	outline := `<OutlineEntry OutlineLevel="1" Description="` + long + `" OutlineTarget="../../../FixedDocSeq.fdseq#1"/>` +
		`<OutlineEntry OutlineLevel="99" Description="Deep" OutlineTarget="../../../FixedDocSeq.fdseq#1"/>` +
		`<OutlineEntry OutlineLevel="2.5" Description="Half" OutlineTarget="../../../FixedDocSeq.fdseq#1"/>` +
		`<OutlineEntry OutlineLevel="64" Description="Deepest" OutlineTarget="../../../FixedDocSeq.fdseq#1"/>`
	doc := xpsExtract(t, nil, xpsStructured([]string{xpsPage(xpstest.Glyphs(96, 120, 16, "Body.", ""))}, nil, outline, nil).Bytes())
	if len(doc.Outline) != 4 {
		t.Fatalf("%d entries", len(doc.Outline))
	}
	if o := doc.Outline[0]; len(o.Title) > 64<<10 || !strings.HasPrefix(o.Title, "Chapitre très long") {
		t.Errorf("title of %d bytes", len(o.Title))
	}
	for i, want := range []int{1, 64, 2, 64} {
		if doc.Outline[i].Level != want {
			t.Errorf("entry %d: level %d, want %d", i, doc.Outline[i].Level, want)
		}
	}
	wantWarning(t, doc.Warnings, gofastcore.WarnLimitExceeded,
		"1 outline title is longer than 65536 bytes and is cut there", gofastcore.SeverityError)
	wantWarning(t, doc.Warnings, gofastcore.WarnInputRepaired,
		"2 outline entries state a level that is not a whole number from 1 to 64 (OutlineLevel): a level above 64 is read as 64, a fraction between 1 and 64 as the whole number below it, anything else as 1", gofastcore.SeverityWarning)
}

// TestXPSLongProperty: a core property longer than is kept is cut with
// limit.exceeded.
func TestXPSLongProperty(t *testing.T) {
	pkg := xpstest.Document(xpstest.XPS, xpsPage(xpstest.Glyphs(96, 120, 16, "Body.", "")))
	long := strings.Repeat("Résumé du document ", 4000) + "END"
	pkg.Add("docProps/core.xml", []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Title</dc:title><dc:description>`+long+`</dc:description><dc:subject>`+long+`</dc:subject></cp:coreProperties>`))
	doc := xpsExtract(t, nil, pkg.Bytes())
	if d := doc.Metadata.Extra["description"]; len(d) > 64<<10 || !strings.HasPrefix(d, "Résumé") {
		t.Errorf("description of %d bytes", len(d))
	}
	wantWarning(t, doc.Warnings, gofastcore.WarnLimitExceeded,
		"2 core properties are longer than 65536 bytes and are cut there", gofastcore.SeverityError)
}

// TestXPSPathOpacityVisual: the opacity of a Path applies to the text of
// its visual brush, as that of a Canvas around it does.
func TestXPSPathOpacityVisual(t *testing.T) {
	vb := func(opacity, text string) string {
		return `<Path Opacity="` + opacity + `" Data="M 100,100 L 300,100 300,300 100,300 Z"><Path.Fill><VisualBrush Viewbox="0,0,100,100" ViewboxUnits="Absolute" Viewport="100,100,200,200" ViewportUnits="Absolute"><VisualBrush.Visual><Canvas>` +
			xpstest.Glyphs(10, 20, 12, text, "") + `</Canvas></VisualBrush.Visual></VisualBrush></Path.Fill></Path>`
	}
	for _, c := range []struct {
		body string
		want gofastcore.Display
	}{
		{vb("0", "Path of no opacity."), gofastcore.DisplayNoInk},
		{`<Canvas Opacity="0">` + vb("1", "Canvas of no opacity.") + `</Canvas>`, gofastcore.DisplayNoInk},
		{vb("0.5", "Half there."), 0},
	} {
		doc := xpsDoc(t, nil, c.body)
		if b := doc.Parts[0].Blocks; len(b) != 1 || b[0].Display != c.want {
			t.Errorf("%v: %v", xpsBlocks(&doc.Parts[0]), b[0].Display)
		}
	}
}

// TestXPSContextColor: a colour in a colour profile (ContextColor) whose
// alpha, its first number, is 0 is fully transparent, as other colours
// with an alpha of 0 are.
func TestXPSContextColor(t *testing.T) {
	glyphs := func(y float64, fill, text string) string {
		return fmt.Sprintf(`<Glyphs Fill="%s" FontUri="%s" FontRenderingEmSize="16" OriginX="96" OriginY="%g" UnicodeString="%s"/>`, fill, xpstest.FontName, y, text)
	}
	body := glyphs(100, "ContextColor /Resources/cmyk.icc 0,0,0,0,1", "Clear in a profile.") +
		glyphs(200, "ContextColor /Resources/cmyk.icc 1,0,0,0,1", "Opaque in a profile.") +
		glyphs(300, "ContextColor /Resources/cmyk.icc 0.0, 1,1,1,1", "Clear, spaced.") +
		`<Glyphs FontUri="` + xpstest.FontName + `" FontRenderingEmSize="16" OriginX="96" OriginY="400" UnicodeString="Clear brush."><Glyphs.Fill><SolidColorBrush Color="ContextColor /Resources/cmyk.icc 0,1,1,1,1"/></Glyphs.Fill></Glyphs>`
	p := xpstest.Document(xpstest.XPS, xpsPage(body))
	p.Add("Resources/cmyk.icc", []byte("x"))
	doc := xpsExtract(t, nil, p.Bytes())
	want := map[string]gofastcore.Display{
		"Clear in a profile.":  gofastcore.DisplayNoInk,
		"Opaque in a profile.": 0,
		"Clear, spaced.":       gofastcore.DisplayNoInk,
		"Clear brush.":         gofastcore.DisplayNoInk,
	}
	part := &doc.Parts[0]
	if len(part.Blocks) != len(want) {
		t.Fatalf("blocks: %v", xpsBlocks(part))
	}
	for _, b := range part.Blocks {
		if d, ok := want[b.Text]; !ok || d != b.Display {
			t.Errorf("%q: display %v", b.Text, b.Display)
		}
	}
}

// TestXPSPageSize: a page that states no width or height that is a
// number above 0 is read, its size made up as 816 by 1056 units for what
// it lacks, and the page says so; a size it states is kept.
func TestXPSPageSize(t *testing.T) {
	text := xpstest.Glyphs(96, 96, 12, "The text of the page.", "")
	for _, c := range []struct {
		name, attrs   string
		width, height float64
		message       string
	}{
		{"none", ``, 612, 792, "the page states no width and no height that is a number above 0 (Width, Height): it is read as 816 units wide (612 points) and 1056 units high (792 points)"},
		{"not numbers", `Width="816px" Height="-5"`, 612, 792, "the page states no width and no height that is a number above 0 (Width, Height): it is read as 816 units wide (612 points) and 1056 units high (792 points)"},
		{"no height", `Width="600"`, 450, 792, "the page states no height that is a number above 0 (Height): it is read as 1056 units high (792 points)"},
		{"no width", `Height="600"`, 612, 450, "the page states no width that is a number above 0 (Width): it is read as 816 units wide (612 points)"},
		{"both", `Width="600" Height="600"`, 450, 450, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := `<FixedPage xmlns="` + xpstest.XPS + `" ` + c.attrs + ` xml:lang="en-US">` + text + `</FixedPage>`
			doc := xpsExtract(t, nil, xpstest.Document(xpstest.XPS, page).Bytes())
			p := &doc.Parts[0]
			if p.Width != c.width || p.Height != c.height {
				t.Errorf("%v by %v", p.Width, p.Height)
			}
			wantBlocks(t, p, "paragraph: The text of the page.")
			if c.message == "" {
				if len(p.Warnings) != 0 {
					t.Errorf("warnings %+v", p.Warnings)
				}
				return
			}
			wantWarning(t, p.Warnings, gofastcore.WarnInputRepaired, c.message, gofastcore.SeverityWarning)
		})
	}
}
