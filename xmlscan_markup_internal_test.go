// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// xmlScanBefore are the options the packets were read with before the
// scanner handed over comments, processing instructions and the document
// type declaration (Markup): it stopped at a declaration with an internal
// subset.
var xmlScanBefore = func() xmlscan.Options {
	o := xmlScanOptions
	o.Markup = false
	return o
}()

// scanned is all that a reading of a packet by xmlScan gives: its tokens,
// what its bounds cut, and what it notes and warns of on the file.
type scanned struct {
	tokens   []xmlToken
	cuts     []string
	notes    []file.XMLNotes
	warnings []string
}

func scanWith(t testing.TB, src string, opts *xmlscan.Options) scanned {
	t.Helper()
	f, err := file.Open(pdftest.OnePage("BT ET"), file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var out scanned
	x := &xmlScan{s: src, opts: opts, note: xmlNote{f, "the packet"},
		cut: func(b *file.Bound, id string, n, bytes int64) {
			out.cuts = append(out.cuts, fmt.Sprint(b.Key, id, n, bytes))
		}}
	for {
		tk := x.next()
		if tk.kind == tokEnd {
			break
		}
		out.tokens = append(out.tokens, tk)
	}
	out.notes = f.XMLNotes()
	for _, w := range f.Warnings() {
		out.warnings = append(out.warnings, w.Code+": "+w.Message)
	}
	return out
}

// hasDoctype reports whether src holds "<!DOCTYPE" in any case, which the
// scanner may read as a document type declaration.
func hasDoctype(src string) bool {
	return bytes.Contains(bytes.ToUpper([]byte(src)), []byte("<!DOCTYPE"))
}

// sameWithoutDoctype checks that a packet with no document type
// declaration is read the same with Markup, its comments and processing
// instructions passed over by xmlScan, as without it, where the scanner
// passed over them itself: the same tokens, text joined the same, the
// same cuts, notes and warnings.
func sameWithoutDoctype(t testing.TB, src string) bool {
	t.Helper()
	if hasDoctype(src) {
		return false
	}
	before, now := scanWith(t, src, &xmlScanBefore), scanWith(t, src, nil)
	if !reflect.DeepEqual(before, now) {
		t.Fatalf("%q read differently with Markup:\nbefore %+v\nnow    %+v", src, before, now)
	}
	return true
}

// markupSeeds returns the seeds of the fuzz targets that read packets,
// and markup that the scanner passes over itself without Markup, around
// and inside text. They are made when asked for: held in a variable of
// the package, their 370 KB would stay on the heap of every test and
// benchmark of the package, and make the collector run more often.
func markupSeeds() []string {
	return []string{
		`<rdf:RDF><rdf:Description a:b="c &amp; d"><x:y><rdf:li>v &#x41;&#66;</rdf:li></x:y></rdf:Description></rdf:RDF>`,
		`<rdf:Description><p:q><![CDATA[x]]></p:q><!-- c --><?pi?><p:r/></rdf:Description>`,
		`<rdf:Description p:a='1' p:b="2"/><rdf:Description><p:c>&#1114112;&#xD800;&bogus;&</p:c>`,
		`<rdf:RDF xmlns:d="http://purl.org/dc/elements/1.1/"><rdf:Description xmlns:x="http://ns.adobe.com/xap/1.0/"><d:creator><rdf:Seq><rdf:li>a &amp; <![CDATA[b]]></rdf:li></rdf:Seq></d:creator><x:CreateDate>2025-10-21T15:09:24+02:00</x:CreateDate></rdf:Description></rdf:RDF>`,
		`<xfa:datasets><xfa:data><f><a>1</a><g><b>x &amp; y</b></g><c><value>p</value><value>q</value></c></f></xfa:data></xfa:datasets>`,
		`<xdp:xdp><template/><xfa:datasets><xfa:data><f><r><body xmlns="http://www.w3.org/1999/xhtml"><p>rich <b>text</b></p></body></r></f></xfa:data><dd:dataDescription/></xfa:datasets></xdp:xdp>`,
		`<xfa:datasets><xfa:data><f><a/><b></b><c>`,
		`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><a>one<!-- c -->two<?pi x?>three</a></x:xmpmeta><?xpacket end="w"?>`,
		`<a>x<!-- -- -->y<!---->z<?xml version="1.0"?>w</a>`,
		`<!-- before --><?pi before?><a>t</a><!-- after -->text after<?pi?>`,
		`<a>x<![CDATA[c]]><!-- c -->y<![CDATA[d]]></a>`,
		`<a>text <!-- a comment that does not end`,
		`<a>text <?pi that does not end`,
		`<a>text <!- not a comment --> <! x> <!-</a>`,
		`<a>` + strings.Repeat("long text ", 20000) + `<!--` + strings.Repeat("c", 70000) + `-->` + strings.Repeat("more ", 20000) + `</a>`,
		`<a>&amp;<!-- c -->&lt;<?p?>&#65;</a>`,
		`<a>  <!-- c -->  </a><b>`,
		"<a>\x01<!--\x02-->\uFFFE<?p \x03?></a>",
		`<a><!--c--></b>t</a>`,
	}
}

// TestXMLScanMarkupSame: reading with Markup changes nothing of a packet
// with no document type declaration (sameWithoutDoctype), over the seeds
// and the fuzz targets' corpus.
func TestXMLScanMarkupSame(t *testing.T) {
	seeds := markupSeeds()
	n0 := len(seeds)
	for _, dir := range []string{"FuzzPacket", "FuzzXFAData", "FuzzXMLScanMarkup"} {
		files, _ := filepath.Glob(filepath.Join("testdata", "fuzz", dir, "*"))
		for _, name := range files {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			_, v, ok := strings.Cut(string(data), "string(")
			if !ok {
				t.Fatalf("%s: no string", name)
			}
			s, err := strconv.Unquote(strings.TrimSuffix(strings.TrimSpace(v), ")"))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			seeds = append(seeds, s)
		}
	}
	n := 0
	for _, src := range seeds {
		if sameWithoutDoctype(t, src) {
			n++
		}
	}
	if n < n0 {
		t.Fatalf("%d seeds compared", n)
	}
}

// FuzzXMLScanMarkup: sameWithoutDoctype over what the fuzzer makes.
func FuzzXMLScanMarkup(f *testing.F) {
	for _, s := range markupSeeds() {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		sameWithoutDoctype(t, src)
	})
}

// TestXMLScanLongTag: a tag longer than the scanner's token limit no
// longer stops it (go-fast-core v0.6.3): the tag is cut, counted as a
// cut (limit.exceeded, boundXMLTags), and what follows it is read. It
// stopped there before, and input.stream_damaged said so; with the
// options the packets are read with, nothing in a packet small enough to
// be read (packetMost) is that long: here, a token limit far lower than
// theirs.
func TestXMLScanLongTag(t *testing.T) {
	opts := xmlScanOptions
	opts.MaxTokenBytes = 64
	src := `<a><b>before</b><c d="` + strings.Repeat("x", 100) + `">after</c></a>`
	got := scanWith(t, src, &opts)
	var texts []string
	for _, tk := range got.tokens {
		if tk.kind == tokText {
			texts = append(texts, tk.text)
		}
	}
	if len(got.tokens) != 8 || strings.Join(texts, "|") != "before|after" || got.tokens[4].name != "c" {
		t.Errorf("tokens %+v", got.tokens)
	}
	if want := []string{fmt.Sprint(boundXMLTags.Key, "", 1, 0)}; !reflect.DeepEqual(got.cuts, want) {
		t.Errorf("cuts %q, want %q", got.cuts, want)
	}
	if len(got.warnings) != 0 {
		t.Errorf("warnings %q", got.warnings)
	}
}

// TestXMLScanCutsAll: every count of the scanner's Stats that Cuts adds
// up is counted when the reading of a packet ends (xmlScanCuts), worded
// as the scanner words it, but AttrsCut, which is counted as it is met:
// a count that a later version of go-fast-core adds fails here until it
// is carried.
func TestXMLScanCutsAll(t *testing.T) {
	v := reflect.ValueOf(&xmlscan.Stats{}).Elem()
	n := 0
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Type.Kind() != reflect.Int {
			continue
		}
		var st xmlscan.Stats
		reflect.ValueOf(&st).Elem().Field(i).SetInt(1)
		if st.Cuts() != 1 {
			continue // not a cut
		}
		n++
		if f.Name == "AttrsCut" {
			continue
		}
		var carried []string
		for _, c := range xmlScanCuts {
			if c.n(&st) == 1 {
				carried = append(carried, c.b.Message(1, 0))
			}
		}
		if len(carried) != 1 || carried[0] != st.CutMessage() {
			t.Errorf("%s: carried as %q, want %q", f.Name, carried, st.CutMessage())
		}
	}
	if n != len(xmlScanCuts)+1 {
		t.Errorf("%d counts are cuts, %d carried and AttrsCut", n, len(xmlScanCuts))
	}
}
