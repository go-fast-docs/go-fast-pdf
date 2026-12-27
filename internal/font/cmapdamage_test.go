// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// loadWarned is load, and returns the warnings that loading the font
// gave the file.
func loadWarned(t testing.TB, dict string, extra ...string) (*Font, []gofastcore.Warning) {
	t.Helper()
	b := pdftest.New()
	for _, e := range extra {
		b.Add(e)
	}
	font := b.Add(dict)
	data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{}).Bytes()
	f, err := file.Open(data, file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return Load(f, syntax.Value{Kind: syntax.Ref, N: int64(font)}), f.Warnings()
}

// splitCodes returns the codes of in by s, in hexadecimal.
func splitCodes(s *codespace, in string) string {
	var out []string
	for b := []byte(in); len(b) > 0; {
		code, n := s.next(b)
		out = append(out, fmt.Sprintf("%0*X", 2*n, code))
		b = b[n:]
	}
	return strings.Join(out, " ")
}

// repairs returns the messages of the input.repaired warnings.
func repairs(ws []gofastcore.Warning) []string {
	var out []string
	for _, w := range ws {
		if w.Code == gofastcore.WarnInputRepaired {
			if w.Severity != gofastcore.SeverityWarning {
				out = append(out, "(severity "+string(w.Severity)+") ")
			}
			out = append(out, w.Message)
		}
	}
	return out
}

// TestCMapRangeCodeLengths: a range whose two codes are written with
// different numbers of bytes is read by the values of its codes, as
// poppler reads it, and counted (R21).
func TestCMapRangeCodeLengths(t *testing.T) {
	c := parseCMap([]byte(`1 begincodespacerange <0000> <FFFF> endcodespacerange
2 beginbfrange
<0041> <5A> <0041>
<61> <007A> <0061>
endbfrange
1 begincidrange <0100> <01FF> 500 endcidrange`))
	for _, tc := range []struct {
		code uint32
		want string
	}{{0x41, "A"}, {0x42, "B"}, {0x5A, "Z"}, {0x5B, "(none)"}, {0x61, "a"}, {0x7A, "z"}} {
		if got := text(c, tc.code, 2); got != tc.want {
			t.Errorf("code %04X: %q, want %q", tc.code, got, tc.want)
		}
	}
	if cid, ok := c.cidOf(0x0101, 2); !ok || cid != 501 {
		t.Errorf("CID of 0101: %d, %v", cid, ok)
	}
	if want := (damage{mixed: 2}); c.damage != want {
		t.Errorf("damage %+v, want %+v", c.damage, want)
	}
	// The repro of the review: BAD as pdftotext reads it, and the
	// warning that says why.
	tu := "1 begincodespacerange <0000> <FFFF> endcodespacerange 1 beginbfrange <0041> <5A> <0041> endbfrange 2 beginbfchar <0003> <0020> <0061> <0061> endbfchar"
	dict, extra := type0("/Identity-H", "/DW 500", tu)
	f, ws := loadWarned(t, dict, extra...)
	if got, sh := show(f, "\x00\x42\x00\x41\x00\x44\x00\x03\x00\x61\x00\x61"); got != "BAD aa" || sh.Unmapped != 0 {
		t.Errorf("%q, %+v", got, sh)
	}
	want := []string{"the ToUnicode CMap of the font of object 3 breaks the rules of CMaps: 1 range whose two codes differ in length, read by the values of its codes"}
	if got := repairs(ws); !slices.Equal(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
}

// TestCMapDamageCounted: every entry that breaks the rules of CMaps is
// counted, read as written where it can be and left out where it
// cannot; an entry that keeps them is not counted.
func TestCMapDamageCounted(t *testing.T) {
	for _, tc := range []struct {
		name, cmap string
		want       damage
	}{
		{"well-formed", `/CIDInit /ProcSet findresource begin 12 dict begin begincmap
/CMapName /Test def
2 begincodespacerange <00> <7F> <8000> <FFFF> endcodespacerange
2 beginbfchar <01> <0041> <02> /eacute endbfchar
2 beginbfrange <10> <12> <0061> <20> <21> [<0058> <D83DDE00>] endbfrange
1 begincidchar <8000> 7 endcidchar
1 begincidrange <8100> <81FF> 100 endcidrange
1 beginbfchar <03> <> endbfchar
endcmap CMapName currentdict /CMap defineresource pop end end`, damage{}},
		{"texts that are not UTF-16", "4 beginbfchar <01> <D800> <02> <00E9E9> <03> <DC00D800> <04> <41> endbfchar", damage{badText: 4}},
		{"codes that are not codes", "3 beginbfchar <0102030405> <0041> <> <0041> 5 <0041> endbfchar", damage{unread: 3}},
		{"texts that are not texts", "3 beginbfchar <01> 65 <02> /nosuchglyphname <03> [<0041>] endbfchar", damage{unread: 3}},
		{"a range that ends before it starts", "1 beginbfrange <20> <10> <0041> endbfrange", damage{unread: 1}},
		{"more texts than codes", "1 beginbfrange <30> <31> [<0041> <0042> <0043>] endbfrange", damage{unread: 1}},
		{"an unreadable text in an array", "1 beginbfrange <30> <32> [<0041> 7 <0043>] endbfrange", damage{unread: 1}},
		{"CIDs that are not CIDs", "2 begincidchar <01> /x <02> -1 endcidchar 1 begincidrange <10> <20> (a) endcidrange", damage{unread: 3}},
		{"an entry cut short by a keyword", "2 beginbfchar <01> def <02> <0042> endbfchar 1 beginbfrange <10> endbfrange", damage{unread: 2}},
		{"codespace ranges", "3 begincodespacerange <00> <FFFF> <00> <FF> (abcde) (abcdf) endcodespacerange", damage{unread: 2}},
		{"mixed lengths in a CID range", "1 begincidrange <10> <0020> 5 endcidrange", damage{mixed: 1}},
		// A range of more than one code whose text is empty: the text
		// cannot be counted up from code to code.
		{"an empty text for a range", "2 beginbfrange <10> <12> <> <20> <20> <> endbfrange", damage{empty: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if c := parseCMap([]byte(tc.cmap)); c.damage != tc.want {
				t.Errorf("damage %+v, want %+v", c.damage, tc.want)
			}
		})
	}
	// The message names each count.
	if msg, want := (damage{empty: 2}).Message("x"), "x breaks the rules of CMaps: 2 ranges whose text is empty, read as giving each of their codes no text"; msg != want {
		t.Errorf("message %q, want %q", msg, want)
	}
	msg := damage{mixed: 2, badText: 1, unread: 3}.Message("the ToUnicode CMap of the font of object 7")
	want := "the ToUnicode CMap of the font of object 7 breaks the rules of CMaps: 2 ranges whose two codes differ in length, read by the values of their codes; " +
		"1 text that is not well-formed UTF-16 (half a surrogate pair is read as U+FFFD, a text of one byte as that character, the odd last byte of a longer one is dropped); " +
		"3 entries that could not be read, left out"
	if msg != want {
		t.Errorf("message\n%s\nwant\n%s", msg, want)
	}
	if msg := (damage{}).Message("x"); msg != "" {
		t.Errorf("no damage: %q", msg)
	}
}

// TestPredefinedCMapsWellFormed: the CMaps of cjk.bin keep the rules
// that parseCMap counts the breaking of, so that the count does not
// misread a CMap that is right.
func TestPredefinedCMapsWellFormed(t *testing.T) {
	n := 0
	for name := range cjkIndex {
		m := predefinedCMap(name)
		if m == nil {
			t.Errorf("%s: not read", name)
			continue
		}
		if m.damage != (damage{}) {
			t.Errorf("%s: damage %+v", name, m.damage)
		}
		n++
	}
	if n != 72 {
		t.Errorf("%d CMaps, want 64 of cjk.bin and 8 whose codes are UTF-8", n)
	}
}

// TestCMapWarnings: what parseCMap counts, of the ToUnicode CMap and of
// the encoding CMap of a font, is said with input.repaired, at severity
// warning, naming the font.
func TestCMapWarnings(t *testing.T) {
	tu := "1 begincodespacerange <0000> <FFFF> endcodespacerange 3 beginbfchar <0001> <0041> <0002> 66 <0003> <00> endbfchar"
	enc := pdftest.Stream("/Type /CMap", "1 begincodespacerange <0000> <FFFF> endcodespacerange 2 begincidrange <0000> <00FE> 0 <FF> <01FF> 255 endcidrange")
	f, ws := loadWarned(t, "<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding 1 0 R /ToUnicode 2 0 R /DescendantFonts [3 0 R] >>",
		enc, pdftest.Stream("", tu), "<< /Type /Font /Subtype /CIDFontType0 /BaseFont /Test /DW 500 >>")
	if got, sh := show(f, "\x00\x01\x00\x02\x00\x03"); got != "A�\x00" || sh.Unmapped != 1 {
		t.Errorf("%q, %+v", got, sh)
	}
	want := []string{
		"the ToUnicode CMap of the font of object 4 breaks the rules of CMaps: 1 text that is not well-formed UTF-16 (half a surrogate pair is read as U+FFFD, a text of one byte as that character, the odd last byte of a longer one is dropped); 1 entry that could not be read, left out",
		"the encoding CMap of the font of object 4 breaks the rules of CMaps: 1 range whose two codes differ in length, read by the values of its codes",
	}
	got := repairs(ws)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("warnings\n%q\nwant\n%q", got, want)
	}
	// A font whose CMaps keep the rules has none.
	dict, extra := type0("/Identity-H", "/DW 500", "1 begincodespacerange <0000> <FFFF> endcodespacerange 1 beginbfchar <0001> <0041> endbfchar")
	if _, ws := loadWarned(t, dict, extra...); len(ws) != 0 {
		t.Errorf("warnings %+v", ws)
	}
}

// TestUTF8CMaps: Adobe's CMaps whose codes are UTF-8 read them as
// UTF-8, with the CIDs of their twins whose codes are UTF-16 (R22).
func TestUTF8CMaps(t *testing.T) {
	s, form, vertical, known, guess := predefined("UniJIS-UTF8-V")
	if got := splitCodes(&s, "A\xC3\xA9\xE6\x97\xA5\xF0\x9F\x98\x80\x80"); got != "41 C3A9 E697A5 F09F9880 80" || form != unicodeUTF8 || !vertical || !known || guess {
		t.Errorf("%s, form %d, vertical %v, known %v, guess %v", got, form, vertical, known, guess)
	}
	m16 := predefinedCMap("UniJIS-UTF16-H")
	cidA, _ := m16.cidOf(0x0041, 2)
	cidNichi, _ := m16.cidOf(0x65E5, 2)
	for _, name := range []string{"UniJIS-UTF8-H", "UniJIS-UTF8-V", "UniGB-UTF8-H", "UniCNS-UTF8-H", "UniKS-UTF8-H"} {
		m := predefinedCMap(name)
		if m == nil {
			t.Fatalf("%s: none", name)
		}
		twin := predefinedCMap(strings.Replace(name, "UTF8", "UTF16", 1))
		for _, r := range []rune{'A', 'é', '日', '中', '한', '😀'} {
			b := []byte(string(r))
			code := codeValue(b)
			c16, n16 := utf16Code(code, len(b))
			want, wantOK := twin.cidOf(c16, n16)
			if got, ok := m.cidOf(code, len(b)); got != want || ok != wantOK {
				t.Errorf("%s: %q has CID %d (%v), its twin's %d (%v)", name, r, got, ok, want, wantOK)
			}
		}
		if m.collection != twin.collection || m.collection == "" {
			t.Errorf("%s: collection %q, its twin's %q", name, m.collection, twin.collection)
		}
	}
	// The repro of the review: 日本A, as pdftotext reads it, with the
	// widths of the CIDs.
	extra := []string{fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType0 /BaseFont /KozMinPr6N-Regular /CIDSystemInfo << /Registry (Adobe) /Ordering (Japan1) /Supplement 6 >> /DW 1000 /W [%d [500] %d [900]] >>", cidA, cidNichi)}
	f, ws := loadWarned(t, "<< /Type /Font /Subtype /Type0 /BaseFont /KozMinPr6N-Regular /Encoding /UniJIS-UTF8-H /DescendantFonts [1 0 R] >>", extra...)
	if got, sh := show(f, "\xE6\x97\xA5\xE6\x9C\xAC\x41"); got != "日本A" || sh.Glyphs != 3 || sh.Unmapped != 0 || !near(sh.Advance, 0.9+1+0.5) {
		t.Errorf("%q, %+v", got, sh)
	}
	if len(ws) != 0 {
		t.Errorf("warnings %+v", ws)
	}
	// A code that is not well-formed UTF-8 has no text.
	if got, sh := show(f, "\xC0\x80\xE6\x97"); got != "��" || sh.Unmapped != 2 || sh.Glyphs != 2 {
		t.Errorf("not UTF-8: %q, %+v", got, sh)
	}
	// One that cjk.bin has no twin of is read as UTF-8 all the same,
	// with the default width.
	f, ws = loadWarned(t, "<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding /UniJIS2004-UTF8-H /DescendantFonts [1 0 R] >>", extra...)
	if got, sh := show(f, "\xE6\x97\xA5A"); got != "日A" || !near(sh.Advance, 2) || len(ws) != 0 {
		t.Errorf("no twin: %q, %+v, %+v", got, sh, ws)
	}
	// An embedded CMap that uses one.
	enc := pdftest.Stream("/Type /CMap", "/UniJIS-UTF8-H usecmap 1 begincidchar <7A> 9 endcidchar")
	f, ws = loadWarned(t, "<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding 2 0 R /DescendantFonts [1 0 R] >>", extra[0], enc)
	if got, sh := show(f, "\xE6\x97\xA5Az"); got != "日Az" || !near(sh.Advance, 0.9+0.5+1) || len(ws) != 0 {
		t.Errorf("used by an embedded CMap: %q, %+v, %+v", got, sh, ws)
	}
}

// TestUnknownCMapWarned: a font whose encoding is a CMap this library
// does not know has its codes read as two bytes, or by its ToUnicode
// CMap, and says so (R22).
func TestUnknownCMapWarned(t *testing.T) {
	for _, tc := range []struct {
		name, enc, tu, want string
		extra               []string
	}{
		{"a name ending in -H", "/Foo-H", "", "the font of object 2 names /Foo-H as its encoding, a CMap this library does not have; its codes were read as two bytes each", nil},
		{"any other name", "/MyOwnCMap", "1 begincodespacerange <00> <FF> endcodespacerange 1 beginbfchar <41> <0058> endbfchar",
			"the font of object 3 names /MyOwnCMap as its encoding, a CMap this library does not have; its codes were read by the codespace ranges of its ToUnicode CMap", nil},
		{"no encoding", "[1 2]", "", "the font of object 2 has no encoding: its /Encoding is neither a name nor a CMap stream; its codes were read as two bytes each", nil},
		{"an embedded CMap without codespace", "2 0 R", "",
			"the font of object 3 has an encoding CMap without codespace ranges that uses /Bar-V, a CMap this library does not have; its codes were read as two bytes each",
			[]string{pdftest.Stream("/Type /CMap", "/Bar-V usecmap 1 begincidchar <0041> 9 endcidchar")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dict, extra := type0(tc.enc, "/DW 500", tc.tu)
			_, ws := loadWarned(t, dict, append(extra, tc.extra...)...)
			if got := repairs(ws); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("warnings %q, want %q", got, tc.want)
			}
		})
	}
	// The CMaps it has say nothing.
	for _, enc := range []string{"/Identity-H", "/90ms-RKSJ-V", "/UniGB-UTF16-H", "/UniJIS-UTF8-H", "/UniJIS-UTF32-H", "/H"} {
		dict, extra := type0(enc, "/DW 500", "")
		if _, ws := loadWarned(t, dict, extra...); len(ws) != 0 {
			t.Errorf("%s: warnings %+v", enc, ws)
		}
	}
}

// TestCIDWidthsAnyOrder: the width of a CID is found in /W however many
// entries come between it and the range that holds it, and of two
// ranges that hold it, the one that starts at the greater CID gives it,
// whatever their order (R32).
func TestCIDWidthsAnyOrder(t *testing.T) {
	// The repro of the review: a wide range, then five narrow ones.
	for _, w := range []string{
		"[1 200 1000 3 [278] 10 [500] 20 [500] 30 [500] 40 [500]]",
		"[40 [500] 30 [500] 3 [278] 20 [500] 1 200 1000 10 [500]]",
	} {
		dict, extra := type0("/Identity-H", "/DW 500 /W "+w, "")
		f := load(t, dict, extra...)
		for cid, want := range map[uint32]float32{0: 0.5, 1: 1, 2: 1, 3: 0.278, 4: 1, 10: 0.5, 11: 1, 40: 0.5, 41: 1, 0x41: 1, 200: 1, 201: 0.5} {
			if got := f.cidWidth(cid); got != want {
				t.Errorf("%s: CID %d: %v, want %v", w, cid, got, want)
			}
		}
	}
	// Against a direct reading of the rule, on ranges of every kind.
	rng := rand.New(rand.NewPCG(1, 2))
	for round := range 300 {
		var sb strings.Builder
		type item struct {
			first, last uint32
			arr         []float32
			w           float32
		}
		var items []item
		for range 1 + rng.IntN(12) {
			first := uint32(rng.IntN(60))
			if rng.IntN(2) == 0 {
				n := 1 + rng.IntN(8)
				it := item{first: first, last: first + uint32(n) - 1}
				fmt.Fprintf(&sb, "%d [", first)
				for range n {
					v := 100 * (1 + rng.IntN(9))
					it.arr = append(it.arr, float32(v)/1000)
					fmt.Fprintf(&sb, " %d", v)
				}
				sb.WriteString("] ")
				items = append(items, it)
			} else {
				last := first + uint32(rng.IntN(30))
				v := 100 * (1 + rng.IntN(9))
				fmt.Fprintf(&sb, "%d %d %d ", first, last, v)
				items = append(items, item{first: first, last: last, w: float32(v) / 1000})
			}
		}
		dict, extra := type0("/Identity-H", "/DW 50 /W ["+sb.String()+"]", "")
		f := load(t, dict, extra...)
		for cid := range uint32(100) {
			want, best := float32(0.05), -1
			for i, it := range items {
				if cid < it.first || cid > it.last {
					continue
				}
				if best < 0 || it.first >= items[best].first {
					best = i
				}
			}
			if best >= 0 {
				it := items[best]
				if it.arr != nil {
					want = it.arr[cid-it.first]
				} else {
					want = it.w
				}
			}
			if got := f.cidWidth(cid); got != want {
				t.Fatalf("round %d, /W [%s]: CID %d: %v, want %v", round, sb.String(), cid, got, want)
			}
		}
		for i := 1; i < len(f.w); i++ {
			if f.w[i].first <= f.w[i-1].last {
				t.Fatalf("round %d: ranges overlap: %+v", round, f.w)
			}
		}
	}
}

// TestCIDWidthsNested: a deep nest of ranges costs no more than two
// ranges each, and a lookup one search.
func TestCIDWidthsNested(t *testing.T) {
	const n = 20000
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "%d %d %d ", i, 2*n-i, 100+i%800)
	}
	dict, extra := type0("/Identity-H", "/DW 50 /W ["+sb.String()+"]", "")
	f := load(t, dict, extra...)
	if len(f.w) > 2*n {
		t.Errorf("%d ranges", len(f.w))
	}
	for _, cid := range []uint32{0, 1, n - 1, n, n + 1, 2*n - 1, 2 * n, 2*n + 1} {
		// The innermost range that holds the CID gives it.
		inner := min(cid, 2*n-cid, n-1)
		want := float32(0.05)
		if cid <= 2*n {
			want = advance(float64(100+inner%800) * 0.001)
		}
		if got := f.cidWidth(cid); got != want {
			t.Errorf("CID %d: %v, want %v", cid, got, want)
		}
	}
}

// TestCodespaceRangesPastTheCap: a CMap keeps 256 codespace ranges, and
// counts those past them, which the font gives as a cut (Cuts.Spaces).
func TestCodespaceRangesPastTheCap(t *testing.T) {
	var b strings.Builder
	b.WriteString("300 begincodespacerange\n")
	for i := range 300 {
		fmt.Fprintf(&b, "<%04X> <%04X>\n", i*2, i*2+1)
	}
	b.WriteString("endcodespacerange 1 beginbfchar <0000> <0041> endbfchar")
	c := parseCMap([]byte(b.String()))
	if len(c.space.ranges) != maxCodespaceRanges || c.spacesCut != 300-maxCodespaceRanges {
		t.Errorf("%d ranges kept, %d counted as cut; want %d and %d", len(c.space.ranges), c.spacesCut, maxCodespaceRanges, 300-maxCodespaceRanges)
	}
	if c.damage != (damage{}) {
		t.Errorf("damage %+v: ranges past the cap are a bound, not damage", c.damage)
	}
}
