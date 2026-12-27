// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// xmpDoc is a document of one page with a metadata packet whose
// rdf:Description holds body, and with info as its document
// information.
func xmpDoc(body, info string) synthDoc {
	return synthDoc{
		Objects: []string{pdftest.Stream("/Type /Metadata /Subtype /XML", xmpPacket(body))},
		Catalog: "/Metadata 1 0 R",
		Info:    info,
		Pages:   []synthPage{{Content: pdftest.TextPage("A page.")}},
	}
}

// xmpPacket is the metadata packet of xmpDoc.
func xmpPacket(body string) string {
	return `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:d="http://purl.org/dc/elements/1.1/"
    xmlns:dc="http://example.com/not-dublin-core/"
    xmlns:pdf="http://ns.adobe.com/pdf/1.3/"
    xmlns:xmp="http://ns.adobe.com/xap/1.0/">` + body + `
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`
}

// The lists of the packet are the authors and the keywords; what the
// document information leaves out is taken from the packet.
func TestXMPMetadata(t *testing.T) {
	body := `
   <d:creator><rdf:Seq><rdf:li>First Author</rdf:li><rdf:li> Second Author </rdf:li><rdf:li> </rdf:li></rdf:Seq></d:creator>
   <d:subject><rdf:Bag><rdf:li>fish</rdf:li><rdf:li>chips, vinegar</rdf:li></rdf:Bag></d:subject>
   <pdf:Keywords>fish, chips, vinegar</pdf:Keywords>
   <d:description><rdf:Alt><rdf:li xml:lang="x-default">Fish &amp; <![CDATA[chips]]></rdf:li></rdf:Alt></d:description>
   <d:language><rdf:Bag><rdf:li>fr</rdf:li></rdf:Bag></d:language>
   <dc:title>Not a title: another namespace under the prefix dc</dc:title>
   <xmp:CreatorTool>Writer</xmp:CreatorTool>
   <xmp:CreateDate>2025-10-21T15:09:24+02:00</xmp:CreateDate>
   <xmp:MetadataDate>2025-10-21T15:09:24+02:00</xmp:MetadataDate>`
	doc := mustExtract(t, xmpDoc(body, "/Author (First Author) /Keywords (fish, chips)").bytes(), nil)
	md := doc.Metadata
	check := func(what string, got, want any) {
		t.Helper()
		if !equal(got, want) {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	check("authors", md.Authors, []string{"First Author", "Second Author"})
	check("keywords", md.Keywords, []string{"fish", "chips, vinegar"}) // as the list has them, not split further
	check("subject", md.Subject, "Fish & chips")
	check("language", md.Language, "fr")
	check("title", md.Title, "")
	check("application", md.Application, "Writer")
	want := time.Date(2025, 10, 21, 15, 9, 24, 0, time.FixedZone("", 2*3600))
	if !md.Created.Equal(want) || md.Created.Location().String() != "" {
		t.Errorf("created %v in %q", md.Created, md.Created.Location())
	}
	// Said once: what the information now has is not in the stored part.
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if strings.Contains(b.Text, "Second Author") || strings.Contains(b.Text, "chips") {
				t.Errorf("said again in the %s part: %q", p.Kind, b.Text)
			}
		}
	}

	t.Run("the information changed after the packet", func(t *testing.T) {
		doc := mustExtract(t, xmpDoc(body, "/Author (First Author) /Keywords (fish, chips) /ModDate (D:20260101000000Z)").bytes(), nil)
		md := doc.Metadata
		check("authors", md.Authors, []string{"First Author"})
		check("keywords", md.Keywords, []string{"fish, chips"})
	})

	t.Run("keywords as one string", func(t *testing.T) {
		doc := mustExtract(t, xmpDoc(`<pdf:Keywords>fish, chips</pdf:Keywords><pdf:Producer>A Producer</pdf:Producer>`, "").bytes(), nil)
		md := doc.Metadata
		check("keywords", md.Keywords, []string{"fish, chips"})
		check("producer", md.Extra["producer"], "A Producer")
		check("authors", md.Authors, []string(nil))
	})

	t.Run("a packet in another order of namespaces", func(t *testing.T) {
		// The prefix the packet gives the namespace does not matter.
		doc := mustExtract(t, xmpDoc(`<d:title><rdf:Alt><rdf:li xml:lang="x-default">The Title</rdf:li></rdf:Alt></d:title>`, "").bytes(), nil)
		check("title", doc.Metadata.Title, "The Title")
	})
}

func equal(a, b any) bool {
	switch a := a.(type) {
	case []string:
		b := b.([]string)
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	return a == b
}

// A packet does not change what is extracted from the pages.
func TestXMPLeavesPages(t *testing.T) {
	with := mustExtract(t, xmpDoc(`<d:creator><rdf:Seq><rdf:li>A</rdf:li></rdf:Seq></d:creator>`, "").bytes(), nil)
	if len(with.Parts) != 1 || len(with.Parts[0].Blocks) != 1 || with.Parts[0].Blocks[0].Text != "A page." {
		t.Errorf("%+v", with.Parts)
	}
}

// TestXMPScannerCuts: what a bound of the XML scanner cuts of the packet
// is said, in the scanner's words, once: here elements nested deeper
// than it reads apart.
func TestXMPScannerCuts(t *testing.T) {
	body := `<d:title><rdf:Alt><rdf:li>A title</rdf:li></rdf:Alt></d:title>` +
		strings.Repeat("<pdf:x>", 600) + "deep" + strings.Repeat("</pdf:x>", 600)
	doc := mustExtract(t, xmpDoc(body, "").bytes(), nil)
	if doc.Metadata.Title != "A title" {
		t.Errorf("title %q", doc.Metadata.Title)
	}
	var got []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnLimitExceeded {
			got = append(got, w.Message)
		}
	}
	if len(got) != 1 || got[0] != "bounds of the XML scanner reached: 91 elements nested too deep read as part of their ancestor" {
		t.Errorf("limit.exceeded: %q", got)
	}
}

// storedTexts is the text of each block of the stored part of a
// document, in order.
func storedTexts(doc *gofastcore.Document) []string {
	var out []string
	for _, p := range doc.Parts {
		if p.Kind == gofastcore.PartStored {
			for _, b := range p.Blocks {
				out = append(out, b.Attrs[gofastcore.AttrStored]+" "+b.Text)
			}
		}
	}
	return out
}

// TestMetadataValuesKept: every value the document information and the
// metadata packet state is in the output, once (PDF-R7). An entry of the
// file's own making is kept whatever it says: a place named in the
// title, a person who is also an author, an amount, a yes, a telephone
// number, one letter. A value of the packet is left out only where the
// metadata holds it in the field its property fills.
func TestMetadataValuesKept(t *testing.T) {
	doc := mustExtract(t, xmpDoc(`
   <d:title><rdf:Alt><rdf:li xml:lang="fr-FR">Titre fran&#231;ais</rdf:li><rdf:li xml:lang="x-default">English title</rdf:li></rdf:Alt></d:title>
   <d:creator><rdf:Seq><rdf:li>Jean Dupont</rdf:li><rdf:li>Marie Curie</rdf:li></rdf:Seq></d:creator>
   <xmp:Rating>3</xmp:Rating>`,
		"/Title (Rapport annuel de la Ville de Lyon) /Client (Lyon) /Reviewer (Marie Curie) /Total (1234.56) /Approved (yes) /Phone (+33 1 23 45 67 89) /Grade (a) /Status (Final)").bytes(), nil)
	want := []string{
		"custom_property Client: Lyon",
		"custom_property Reviewer: Marie Curie",
		"custom_property Total: 1234.56",
		"custom_property Approved: yes",
		"custom_property Phone: +33 1 23 45 67 89",
		"custom_property Grade: a",
		"custom_property Status: Final",
		// The title of the information is the document's title: the
		// packet's two are another statement, and kept.
		"custom_xml d:title: Titre français; English title",
		"custom_xml xmp:Rating: 3",
	}
	if got := storedTexts(doc); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the stored part:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if md := doc.Metadata; md.Title != "Rapport annuel de la Ville de Lyon" || strings.Join(md.Authors, "|") != "Jean Dupont|Marie Curie" {
		t.Errorf("metadata %+v", md)
	}
}

// TestUnreadableDatesKept: a date of the document information or of the
// metadata packet that is not a date is kept as written in
// Metadata.Extra, under the name of its entry or property in lower case,
// and the document says so (input.repaired); a date with more after it
// than a date is one too. Its field of the metadata is not filled from
// it (PDF-R29).
func TestUnreadableDatesKept(t *testing.T) {
	doc := mustExtract(t, xmpDoc(`
   <xmp:CreateDate>2023:11:05 10:00:00</xmp:CreateDate>
   <xmp:ModifyDate>2024-02-01T08:00:00Z</xmp:ModifyDate>`,
		"/CreationDate (garbage date) /ModDate (2017124)").bytes(), nil)
	md := doc.Metadata
	for key, want := range map[string]string{"creationdate": "garbage date", "moddate": "2017124", "createdate": "2023:11:05 10:00:00"} {
		if got := md.Extra[key]; got != want {
			t.Errorf("Extra[%q] = %q, want %q", key, got, want)
		}
	}
	if !md.Created.IsZero() || !md.Modified.Equal(time.Date(2024, 2, 1, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("created %v, modified %v", md.Created, md.Modified)
	}
	repaired := 0
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputRepaired && strings.Contains(w.Message, "is not a date that can be read") {
			repaired++
			if w.Severity != gofastcore.SeverityInfo {
				t.Errorf("%+v", w)
			}
		}
	}
	if repaired != 3 {
		t.Errorf("%d warnings for the dates: %+v", repaired, doc.Warnings)
	}
	// The packet's date kept in Extra is not said again in the stored
	// part.
	for _, s := range storedTexts(doc) {
		if strings.Contains(s, "CreateDate") {
			t.Errorf("in the stored part: %q", s)
		}
	}

	// Dates that are dates: nothing kept, nothing said.
	doc = mustExtract(t, xmpDoc(``, "/CreationDate (D:20080612094827-04'00') /ModDate (D:20230130144106Z00'00'\000)").bytes(), nil)
	if len(doc.Metadata.Extra) != 0 || doc.Metadata.Created.IsZero() || doc.Metadata.Modified.IsZero() {
		t.Errorf("metadata %+v", doc.Metadata)
	}
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputRepaired {
			t.Errorf("%+v", w)
		}
	}
}

// TestPacketPropertiesKept: the properties that programs keep for
// themselves are kept as any other, once: identifiers, the history of
// saves, what the document was made from, the PDF/A identification, the
// name of a colour profile. Values written in attributes are values, of
// the property and of the structures in it. Of a thumbnail, the size and
// format are kept and the picture is not. A value the metadata holds is
// not given again: Trapped as the document information states it.
func TestPacketPropertiesKept(t *testing.T) {
	doc := mustExtract(t, xmpDoc(`
   <xmpMM:DocumentID xmlns:xmpMM="http://ns.adobe.com/xap/1.0/mm/">uuid:aa11</xmpMM:DocumentID>
   <xmpMM:InstanceID xmlns:xmpMM="http://ns.adobe.com/xap/1.0/mm/">uuid:bb22</xmpMM:InstanceID>
   <xmpMM:DerivedFrom xmlns:xmpMM="http://ns.adobe.com/xap/1.0/mm/" xmlns:stRef="http://ns.adobe.com/xap/1.0/sType/ResourceRef#" stRef:instanceID="uuid:cc33" stRef:documentID="uuid:dd44"/>
   <xmpMM:History xmlns:xmpMM="http://ns.adobe.com/xap/1.0/mm/" xmlns:stEvt="http://ns.adobe.com/xap/1.0/sType/ResourceEvent#"><rdf:Seq>
     <rdf:li rdf:parseType="Resource"><stEvt:action>converted</stEvt:action><stEvt:softwareAgent>Acrobat Distiller 9.0</stEvt:softwareAgent></rdf:li>
     <rdf:li stEvt:action="saved" stEvt:softwareAgent="Writer 7" stEvt:when="2020-01-02T03:04:05+01:00"/>
     <rdf:li stEvt:action="saved" stEvt:softwareAgent="Writer 7" stEvt:when="2020-02-03T04:05:06+01:00"/>
     <rdf:li rdf:parseType="Resource"><stEvt:action>converted</stEvt:action><stEvt:softwareAgent>Acrobat Distiller 9.0</stEvt:softwareAgent></rdf:li>
   </rdf:Seq></xmpMM:History>
   <d:rights><rdf:Alt><rdf:li xml:lang="x-default">All rights reserved</rdf:li><rdf:li xml:lang="en">All rights reserved</rdf:li><rdf:li xml:lang="fr">Tous droits réservés</rdf:li></rdf:Alt></d:rights>
   <cc:license xmlns:cc="http://creativecommons.org/ns#" rdf:resource="https://creativecommons.org/licenses/by/4.0/"/>
   <xmpRights:WebStatement xmlns:xmpRights="http://ns.adobe.com/xap/1.0/rights/" rdf:resource="https://example.org/terms"></xmpRights:WebStatement>
   <d:relation><rdf:Bag><rdf:li rdf:resource="https://example.org/a"/><rdf:li rdf:resource="https://example.org/a"/><rdf:li rdf:resource="https://example.org/b"/></rdf:Bag></d:relation>
   <own:Sources xmlns:own="http://example.org/own/"><rdf:Seq>
     <rdf:li rdf:parseType="Resource"><own:from rdf:resource="https://example.org/s"/></rdf:li>
     <rdf:li rdf:parseType="Resource"><own:from rdf:resource="https://example.org/s"/></rdf:li>
   </rdf:Seq></own:Sources>
   <photoshop:ICCProfile xmlns:photoshop="http://ns.adobe.com/photoshop/1.0/">sRGB IEC61966-2.1</photoshop:ICCProfile>
   <pdfaid:part xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/">1</pdfaid:part>
   <pdfaid:conformance xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/">B</pdfaid:conformance>
   <d:format>application/pdf</d:format>
   <pdf:PDFVersion>1.4</pdf:PDFVersion>
   <pdf:Trapped>False</pdf:Trapped>
   <xmp:Thumbnails xmlns:xmpGImg="http://ns.adobe.com/xap/1.0/g/img/"><rdf:Alt><rdf:li rdf:parseType="Resource">
     <xmpGImg:width>256</xmpGImg:width><xmpGImg:height>256</xmpGImg:height><xmpGImg:format>JPEG</xmpGImg:format>
     <xmpGImg:image>/9j/4AAQSkZJRgABAgEASABIAAD</xmpGImg:image>
   </rdf:li></rdf:Alt></xmp:Thumbnails>`,
		"/Trapped /False").bytes(), nil)
	want := []string{
		"custom_xml xmpMM:DocumentID: uuid:aa11",
		"custom_xml xmpMM:InstanceID: uuid:bb22",
		"custom_xml xmpMM:DerivedFrom: uuid:cc33; uuid:dd44",
		// A field of a structure is kept each time it is written: two
		// saves by one program are two saves, and a conversion written
		// twice is two.
		"custom_xml xmpMM:History: converted; Acrobat Distiller 9.0; saved; Writer 7; 2020-01-02T03:04:05+01:00; saved; Writer 7; 2020-02-03T04:05:06+01:00; converted; Acrobat Distiller 9.0",
		// The same text twice among the items of a list is given once.
		"custom_xml d:rights: All rights reserved; Tous droits réservés",
		// An address given in rdf:resource is the value of its element:
		// of a property, of an item of a list (the same one twice is
		// given once), of a field of a structure (each is kept).
		"custom_xml cc:license: https://creativecommons.org/licenses/by/4.0/",
		"custom_xml xmpRights:WebStatement: https://example.org/terms",
		"custom_xml d:relation: https://example.org/a; https://example.org/b",
		"custom_xml own:Sources: https://example.org/s; https://example.org/s",
		"custom_xml photoshop:ICCProfile: sRGB IEC61966-2.1",
		"custom_xml pdfaid:part: 1",
		"custom_xml pdfaid:conformance: B",
		"custom_xml d:format: application/pdf",
		"custom_xml pdf:PDFVersion: 1.4",
		// The width and the height, which are the same, are two fields.
		"custom_xml xmp:Thumbnails: 256; 256; JPEG",
	}
	if got := storedTexts(doc); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the stored part:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := doc.Metadata.Extra["trapped"]; got != "False" {
		t.Errorf("trapped %q", got)
	}
	if len(doc.Warnings) != 0 {
		t.Errorf("warnings %+v", doc.Warnings)
	}
}

// TestInfoTrapped: the Trapped of the document information is kept as
// written in Metadata.Extra["trapped"]; a value that is not one of the
// names True, False and Unknown is said (input.repaired), and one with no
// text is not kept.
func TestInfoTrapped(t *testing.T) {
	for _, c := range []struct {
		info, want string
		said       bool
	}{
		{"/Trapped /True", "True", false},
		{"/Trapped /Unknown", "Unknown", false},
		{"/Trapped /Yes", "Yes", true},
		{"/Trapped (False)", "False", true},
		{"/Trapped false", "false", true},
		{"/Trapped ()", "", true},
		{"/Trapped null", "", false},
		{"/Title (No trapping stated)", "", false},
	} {
		doc := mustExtract(t, xmpDoc("", c.info).bytes(), nil)
		got, ok := doc.Metadata.Extra["trapped"]
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: trapped %q (%v), want %q", c.info, got, ok, c.want)
		}
		said := 0
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputRepaired && strings.Contains(w.Message, "Trapped") {
				said++
				if w.Severity != gofastcore.SeverityInfo {
					t.Errorf("%s: %+v", c.info, w)
				}
			}
		}
		if (said == 1) != c.said || said > 1 {
			t.Errorf("%s: warnings %+v", c.info, doc.Warnings)
		}
	}
}
