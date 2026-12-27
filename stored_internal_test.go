// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// The scanner of metadata packets against what XML can be: it ends,
// gives no more properties than are allowed, and gives text only.
func FuzzPacket(f *testing.F) {
	f.Add(`<rdf:RDF><rdf:Description a:b="c &amp; d"><x:y><rdf:li>v &#x41;&#66;</rdf:li></x:y></rdf:Description></rdf:RDF>`)
	f.Add(`<rdf:Description><p:q><![CDATA[x]]></p:q><!-- c --><?pi?><p:r/></rdf:Description>`)
	f.Add(`<rdf:Description p:a='1' p:b="2"/><rdf:Description><p:c>&#1114112;&#xD800;&bogus;&</p:c>`)
	f.Add(`<rdf:RDF xmlns:d="http://purl.org/dc/elements/1.1/"><rdf:Description xmlns:x="http://ns.adobe.com/xap/1.0/"><d:creator><rdf:Seq><rdf:li>a &amp; <![CDATA[b]]></rdf:li></rdf:Seq></d:creator><x:CreateDate>2025-10-21T15:09:24+02:00</x:CreateDate></rdf:Description></rdf:RDF>`)
	f.Fuzz(func(t *testing.T, src string) {
		props := packetProperties(src, noCut, xmlNote{})
		// What the document information takes of it keeps to the rules
		// of the shared model.
		var md gofastcore.Metadata
		fromPacket(nil, &md, packet{read: true, whole: true, props: props}, nil)
		doc := gofastcore.New(Format)
		doc.Metadata = md
		part := gofastcore.Part{Kind: gofastcore.PartPage, Number: 1, Width: 612, Height: 792}
		part.Finish()
		doc.Parts = []gofastcore.Part{part}
		if err := doc.Validate(); err != nil {
			t.Fatalf("%v: %+v", err, md)
		}
		if len(props) > maxVariables {
			t.Fatalf("%d properties", len(props))
		}
		for _, p := range props {
			if len(p.values) > maxXMPValues {
				t.Fatalf("%d values", len(p.values))
			}
			for _, v := range p.values {
				if utf8.ValidString(src) && !utf8.ValidString(v) {
					t.Fatalf("a value that is not UTF-8 from a packet that is: %q", v)
				}
			}
		}
	})
}

// The references of a packet, as the scanner of go-fast-core reads them
// for it: the five entities and character references are read, one to
// no character is U+FFFD, and an entity that is not XML's stays as it is
// written.
func TestPacketReferences(t *testing.T) {
	for in, want := range map[string]string{
		"a &amp; b":            "a & b",
		"&lt;&gt;&quot;&apos;": `<>"'`,
		"&#65;&#x42;&#X43;":    "ABC",
		"&#xD800;":             "\uFFFD",
		"&#1114112;":           "\uFFFD",
		"&own; & &;":           "&own; & &;",
		"no entity":            "no entity",
	} {
		props := packetProperties(`<rdf:RDF xmlns:rdf="r" xmlns:p="p"><rdf:Description><p:q>`+in+`</p:q></rdf:Description></rdf:RDF>`, noCut, xmlNote{})
		if len(props) != 1 || len(props[0].values) != 1 || props[0].values[0] != want {
			t.Errorf("%q: %+v, want %q", in, props, want)
		}
	}
}

// TestGiven: a value of the metadata packet is given once. It is left
// out of the stored part where the metadata holds it in the field its
// property fills, or where an entry of the document information of the
// file's own making has its name and value; every other value is kept,
// numbers, dates, identifiers, a yes or a no, and words that are part of
// a value given before.
func TestGiven(t *testing.T) {
	md := gofastcore.Metadata{
		Title: "Rapport annuel de la Ville de Lyon", Authors: []string{"Jean Dupont; Marie Curie"},
		Keywords: []string{"budget", "Lyon"}, Application: "Writer", Extra: map[string]string{"producer": "LibreOffice", extraXMPModified: "2023:11:05"},
		Created: time.Date(2023, 11, 5, 10, 0, 0, 0, time.FixedZone("", 3600)),
	}
	g := given{md: &md, own: map[string]string{"Company": "Acme", "Total": "1234.56"}}
	prop := func(ns, name string) *property { return &property{ns: ns, name: name} }
	for _, c := range []struct {
		p    *property
		v    string
		want bool
	}{
		{prop(nsDC, "dc:title"), "Rapport annuel de la Ville de Lyon", true},
		{prop(nsDC, "dc:title"), "Lyon", false}, // part of the title is not the title
		{prop(nsDC, "dc:title"), "English title", false},
		{prop(nsDC, "dc:creator"), "Marie Curie", true}, // an item of the one entry
		{prop(nsDC, "dc:creator"), "Marie", false},
		{prop(nsDC, "dc:subject"), "Lyon", true},
		{prop(nsPDF, "pdf:Keywords"), "budget; Lyon", true}, // the list as one string
		{prop(nsPDF, "pdf:Keywords"), "budget; Paris", false},
		{prop(nsXMP, "xmp:CreatorTool"), "Writer", true},
		{prop(nsPDF, "pdf:Producer"), "LibreOffice 7", false},
		{prop(nsXMP, "xmp:CreateDate"), "2023-11-05T10:00:00+01:00", true},
		{prop(nsXMP, "xmp:CreateDate"), "2023-11-05T09:00:00Z", false}, // the same instant in another zone
		{prop(nsXMP, "xmp:ModifyDate"), "2023:11:05", true},            // kept as written in Extra
		{prop(nsXMP, "xmp:MetadataDate"), "2023-11-05T10:00:00+01:00", false},
		{prop("http://ns.adobe.com/pdfx/1.3/", "pdfx:Company"), "Acme", true},
		{prop("http://ns.adobe.com/pdfx/1.3/", "pdfx:Company"), "Acme Ltd", false},
		{prop("http://example.com/own/", "own:Client"), "Lyon", false},
		{prop("http://example.com/own/", "own:Rating"), "3", false},
		{prop("http://example.com/own/", "own:Approved"), "yes", false},
		{prop("http://example.com/own/", "own:Total"), "1234.56", true},
		{prop("http://example.com/own/", "own:Grand"), "1234.56", false},
	} {
		if got := g.has(c.p, c.v); got != c.want {
			t.Errorf("%s %q: given %v, want %v", c.p.name, c.v, got, c.want)
		}
	}
}

// The reader of XFA data against what XML can be: it ends, and gives
// no more values than are allowed, each of them text.
func FuzzXFAData(f *testing.F) {
	f.Add(`<xfa:datasets><xfa:data><f><a>1</a><g><b>x &amp; y</b></g><c><value>p</value><value>q</value></c></f></xfa:data></xfa:datasets>`)
	f.Add(`<xdp:xdp><template/><xfa:datasets><xfa:data><f><r><body xmlns="http://www.w3.org/1999/xhtml"><p>rich <b>text</b></p></body></r></f></xfa:data><dd:dataDescription/></xfa:datasets></xdp:xdp>`)
	f.Add(`<xfa:datasets><xfa:data><f><a/><b></b><c>`)
	f.Fuzz(func(t *testing.T, src string) {
		blocks, _ := xfaValues(src, map[string]bool{}, noCut, xmlNote{}, nil)
		if len(blocks) > maxFields {
			t.Fatalf("%d values", len(blocks))
		}
		for _, b := range blocks {
			if b.Text == "" || utf8.ValidString(src) && !utf8.ValidString(b.Text) {
				t.Fatalf("a value %q", b.Text)
			}
		}
	})
}

// A name in the packet or in the data of a form is the file's, and is
// cleaned as text is: found by fuzzing, a property named by a control
// character.
func TestNamesAreCleaned(t *testing.T) {
	// A name with a control character in it comes from the scanner as
	// it is written, and is cleaned where it is used; what is named by a
	// control character alone is no tag, and its text belongs to no
	// property.
	props := packetProperties("<rdf:RDF><rdf:Description><\x1c>value</\x1c><p\x1cq>w</p\x1cq></rdf:Description></rdf:RDF>", noCut, xmlNote{})
	if len(props) != 1 || props[0].name != "p\x1cq" || len(props[0].values) != 1 || props[0].values[0] != "w" {
		t.Fatalf("%+v", props)
	}
	var rm removed
	blocks, _ := xfaValues("<xfa:datasets><xfa:data><f\x1c><a\x01>v\x02</a\x01></f\x1c></xfa:data></xfa:datasets>", map[string]bool{}, noCut, xmlNote{}, &rm)
	// The two of the field's name and the one of its value.
	if len(blocks) != 1 || blocks[0].Text != "v" || rm.count() != 3 {
		t.Errorf("%+v, %d removed", blocks, rm.count())
	}
	for _, b := range blocks {
		for _, r := range b.Attrs["field"] + b.Text {
			if r < 0x20 && r != '\n' && r != '\t' {
				t.Errorf("a control character in %q / %q", b.Attrs["field"], b.Text)
			}
		}
	}
}

// TestXFAValuesAsWritten: the text of a value of an XFA form's data is
// its pieces joined with nothing: rich text gets no space where an
// inline element opens or closes, and its paragraphs and line breaks end
// lines. Text that an element has beside elements in it (mixed content)
// is a value of its own, where it stands (PDF-R10).
func TestXFAValuesAsWritten(t *testing.T) {
	src := `<xfa:datasets xmlns:xfa="http://www.xfa.org/schema/xfa-data/1.0/"><xfa:data><form1>
<company>Dupont&amp;Fils</company>
<note><body xmlns="http://www.w3.org/1999/xhtml"><p>L'<b>&#233;t&#233;</b>, arrive<i>nt</i></p>
  <p>deux   <span>mots</span><br/>et
   une ligne</p></body></note>
<addr>12 rue X<line2>B&#226;t B</line2>69000 Lyon</addr>
<split>a<!-- c -->b<![CDATA[c]]></split>
<list><value>p</value><value>q</value></list>
</form1></xfa:data></xfa:datasets>`
	blocks, cut := xfaValues(src, map[string]bool{}, noCut, xmlNote{}, nil)
	var got []string
	for _, b := range blocks {
		got = append(got, b.Attrs[gofastcore.AttrField]+" = "+b.Text)
	}
	want := []string{
		"form1.company = Dupont&Fils",
		"form1.note = L'été, arrivent\ndeux mots\net une ligne",
		"form1.addr = 12 rue X",
		"form1.addr.line2 = Bât B",
		"form1.addr = 69000 Lyon",
		"form1.split = abc",
		"form1.list = p\nq",
	}
	if cut || strings.Join(got, "\n---\n") != strings.Join(want, "\n---\n") {
		t.Errorf("cut %v, values:\n%s\nwant:\n%s", cut, strings.Join(got, "\n---\n"), strings.Join(want, "\n---\n"))
	}
}
