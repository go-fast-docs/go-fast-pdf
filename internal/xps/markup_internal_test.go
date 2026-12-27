// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// The options the parts are read with, by what they are read for.
var markupOptions = []struct {
	name string
	opts *xmlscan.Options
}{
	{"pages", &scanOptions},
	{"properties", &propOptions},
	{"structure", &structureOptions},
	{"signatures", &signatureOptions},
	{"relationships", &relsOptions},
}

// readMarkup reads src as a part is read, with opts, and writes down all
// that the reading gives: each token with what the reader may ask of it
// (its kind, name, namespace, attributes, text, depth, offsets), what
// skip and the text of an element give where a reader asks for them (at
// some start tags, by their order), and at the end the scanner's error,
// offset and Stats. With markup, the tokens are read by next, which
// passes over comments, processing instructions and document type
// declarations, and the text by appendText; without, by the scanner,
// which passes over them itself, and by its AppendText, as before. Span is written
// only where opts asks for spans (without, a reader does not use it), and
// not at the end, where there is no token.
func readMarkup(src []byte, opts *xmlscan.Options, markup, oneByte bool) string {
	o := *opts
	o.Markup = markup
	var r io.Reader = bytes.NewReader(src)
	if oneByte {
		r = iotest.OneByteReader(r)
		o.BufferSize = 64
	}
	var s xmlscan.Scanner
	s.Reset(r, &o)
	defer s.Release()
	var b strings.Builder
	var seen Doctypes
	for n := 0; ; n++ {
		var k xmlscan.Kind
		if markup {
			k = next(&s, "part", &seen)
		} else {
			k = s.Next()
		}
		fmt.Fprintf(&b, "%d %d d%d o%d", n, k, s.Depth(), s.Offset())
		if o.Spans && k != xmlscan.EOF {
			at, end := s.Span()
			fmt.Fprintf(&b, " s%d-%d", at, end)
		}
		switch k {
		case xmlscan.EOF:
			b.WriteByte('\n')
			fmt.Fprintf(&b, "err %v at %d\nstats %+v\n", s.Err(), s.Offset(), s.Stats)
			return b.String()
		case xmlscan.Start:
			fmt.Fprintf(&b, " <%q %d %q", s.Name(), s.Space(), s.Local())
			for i := range s.NumAttr() {
				space, local, value := s.AttrAt(i)
				fmt.Fprintf(&b, " %q=%d:%q:%q", s.AttrNameAt(i), space, local, value)
			}
			switch n % 7 {
			case 3:
				fmt.Fprintf(&b, " skip %v o%d", skip(&s), s.Offset())
			case 5:
				var text []byte
				if markup {
					text = appendText(&s, nil, "part", &seen)
				} else {
					text = s.AppendText(nil)
				}
				fmt.Fprintf(&b, " text %q o%d", text, s.Offset())
			}
		case xmlscan.End:
			fmt.Fprintf(&b, " </%q %d", s.Name(), s.Space())
		case xmlscan.Text:
			fmt.Fprintf(&b, " %q", s.Text())
		}
		b.WriteByte('\n')
	}
}

// hasDoctype reports whether src holds "<!DOCTYPE" in any case, which the
// scanner may read as a document type declaration.
func hasDoctype(src []byte) bool {
	return bytes.Contains(bytes.ToUpper(src), []byte("<!DOCTYPE"))
}

// sameWithoutDoctype checks that a part with no document type
// declaration is read the same with Markup, its comments and processing
// instructions passed over by next, as without it, where the scanner
// passed over them itself, with the options of each kind of part, read
// whole and a byte at a time.
func sameWithoutDoctype(t testing.TB, src []byte, oneByte bool) bool {
	t.Helper()
	if hasDoctype(src) {
		return false
	}
	for _, m := range markupOptions {
		for _, one := range []bool{false, true} {
			if one && !oneByte {
				continue
			}
			before, now := readMarkup(src, m.opts, false, one), readMarkup(src, m.opts, true, one)
			if before != now {
				t.Fatalf("%s, a byte at a time %v: %.200q read differently with Markup:\n%s", m.name, one, src, firstDiff(before, now))
			}
		}
	}
	return true
}

// firstDiff gives the first line where a and b differ.
func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(al), len(bl)) {
		if al[i] != bl[i] {
			return "before " + al[i] + "\nnow    " + bl[i]
		}
	}
	return fmt.Sprintf("%d lines before, %d now", len(al), len(bl))
}

// markupSeeds are parts as the reader meets them, and markup that the
// scanner passes over itself without Markup, around and inside elements,
// text and what a reader skips.
var markupSeeds = []string{
	`<?xml version="1.0" encoding="UTF-8"?><FixedPage xmlns="` + nsXPS + `" Width="816" Height="1056" xml:lang="en-US"><!-- c --><Glyphs Fill="#FF000000" FontUri="/f.ttf" FontRenderingEmSize="16" OriginX="96" OriginY="120" UnicodeString="Text &amp; more"/><?pi x?></FixedPage>`,
	`<FixedPage xmlns="` + nsXPS + `"><FixedPage.Resources><!-- r --><ResourceDictionary Source="http://example.com/a.dict"/></FixedPage.Resources><Canvas><!-- a --><Path Data="M 0,0 L 1,1"/><?p?><Canvas.Resources><ResourceDictionary Source="/b.dict"/></Canvas.Resources></Canvas></FixedPage>`,
	`<FixedDocumentSequence xmlns="` + nsXPS + `"><!-- c --><DocumentReference Source="/Documents/1/FixedDoc.fdoc"/></FixedDocumentSequence>`,
	`<FixedDocument xmlns="` + nsXPS + `"><PageContent Source="Pages/1.fpage"><!-- c --><PageContent.LinkTargets><LinkTarget Name="a"/><?p?></PageContent.LinkTargets></PageContent></FixedDocument>`,
	`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>one<!-- c -->two<?p x?>three</dc:title><dc:creator><![CDATA[x]]><!-- c --></dc:creator></cp:coreProperties>`,
	`<StoryFragments xmlns="` + nsXPS + `/documentstructure"><StoryFragment FragmentType="Content"><!-- c --><ParagraphStructure><NamedElement NameReference="a"/><?p?></ParagraphStructure></StoryFragment></StoryFragments>`,
	`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><!-- c --><Relationship Id="R1" Type="` + nsXPS + `/storyfragments" Target="/a.frag"/></Relationships>`,
	`<a>x<!-- -- -->y<!---->z<?xml version="1.0"?>w</a>`,
	`<!-- before --><?pi before?><a>t</a><!-- after -->text after<?pi?>`,
	`<a>x<![CDATA[c]]><!-- c -->y<![CDATA[d]]></a>`,
	`<a>text <!-- a comment that does not end`,
	`<a>text <?pi that does not end`,
	`<a>text <!- not a comment --> <! x> <!-</a>`,
	`<a>` + strings.Repeat("long text ", 2000) + `<!--` + strings.Repeat("c", 7000) + `-->` + strings.Repeat("more ", 2000) + `</a>`,
	`<a>&amp;<!-- c -->&lt;<?p?>&#65;&e;</a>`,
	`<a><b><!-- c --><c/><?p?></b><d>t<!-- c -->u</d></a>`,
	"<a>\x01<!--\x02-->￾<?p \x03?></a>",
	`<a><!--c--></b>t</a>`,
	`<a x="1"y="2"><b/><!-- -></a>`,
}

// fuzzStrings returns the strings of the entries of the fuzz corpus in
// dir: each argument of each entry.
func fuzzStrings(t testing.TB, dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	var out []string
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			v, ok := strings.CutPrefix(strings.TrimSpace(line), "string(")
			if !ok {
				continue
			}
			s, err := strconv.Unquote(strings.TrimSuffix(v, ")"))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			out = append(out, s)
		}
	}
	return out
}

// TestMarkupSame: reading with Markup changes nothing of a part with no
// document type declaration (sameWithoutDoctype), over the seeds and
// the fuzz corpora of the targets that read parts: tokens, text, offsets,
// spans, what Skip and AppendText give, the error and the counts.
func TestMarkupSame(t *testing.T) {
	seeds := append([]string(nil), markupSeeds...)
	for _, dir := range []string{"testdata/fuzz/FuzzMarkup", "../../testdata/fuzz/FuzzXPSPage", "../../testdata/fuzz/FuzzXPSStructure"} {
		seeds = append(seeds, fuzzStrings(t, dir)...)
	}
	n := 0
	for _, src := range seeds {
		if sameWithoutDoctype(t, []byte(src), true) {
			n++
		}
	}
	if n < len(markupSeeds) {
		t.Fatalf("%d seeds compared", n)
	}
	t.Logf("%d parts compared", n)
}

// TestMarkupSameCorpus: sameWithoutDoctype over every XML part of the
// XPS files of the shared corpus that are for development, when
// GOFAST_CORPUS names it: a member of the archive that starts as XML
// does (after a byte order mark and white space).
func TestMarkupSameCorpus(t *testing.T) {
	root := os.Getenv("GOFAST_CORPUS")
	if root == "" {
		t.Skip("GOFAST_CORPUS is not set")
	}
	files, _ := filepath.Glob(filepath.Join(root, "dev", "xps", "*.*ps"))
	if len(files) == 0 {
		t.Skipf("no XPS files under %s", root)
	}
	parts, withDoctype := 0, 0
	for _, path := range files {
		z, err := zip.OpenReader(path)
		if err != nil {
			continue // not read as an archive here
		}
		for _, m := range z.File {
			if m.UncompressedSize64 > 64<<20 {
				continue
			}
			rc, err := m.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				continue
			}
			head := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), " \t\r\n")
			if !bytes.HasPrefix(head, []byte("<")) {
				continue
			}
			if sameWithoutDoctype(t, data, false) {
				parts++
			} else {
				withDoctype++
			}
		}
		z.Close()
	}
	t.Logf("%d files, %d XML parts compared, %d with a document type declaration", len(files), parts, withDoctype)
	if parts == 0 {
		t.Fatal("no part compared")
	}
}

// FuzzMarkup: sameWithoutDoctype over what the fuzzer makes.
func FuzzMarkup(f *testing.F) {
	for _, s := range markupSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		sameWithoutDoctype(t, []byte(src), len(src) < 4096)
	})
}
