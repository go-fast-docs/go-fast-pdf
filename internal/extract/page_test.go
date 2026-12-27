// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

func open(t testing.TB, data []byte, limits file.Limits) *file.File {
	t.Helper()
	f, err := file.Open(data, limits)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return f
}

// extractAll extracts every page and fails the test on a page error.
func extractAll(t testing.TB, f *file.File, opts Options) []Result {
	t.Helper()
	pages := f.Pages()
	out := make([]Result, len(pages))
	for i := range pages {
		out[i] = Page(f, &pages[i], opts)
		if out[i].Err != nil {
			t.Fatalf("page %d: %v", i+1, out[i].Err)
		}
	}
	return out
}

func onePage(t testing.TB, content string) Result {
	t.Helper()
	return extractAll(t, open(t, pdftest.OnePage(content), file.Limits{}), Options{})[0]
}

func codes(ws []gofastcore.Warning) string {
	var out []string
	for _, w := range ws {
		out = append(out, w.Code)
	}
	return strings.Join(out, ",")
}

func TestText(t *testing.T) {
	cases := []struct{ name, content, want string }{
		{"one string", "BT /F1 12 Tf 72 720 Td (Hello) Tj ET", "Hello"},
		{"two lines", "BT /F1 12 Tf 72 720 Td (one) Tj 0 -14 Td (two) Tj ET", "one\ntwo"},
		{"T* and leading", "BT /F1 12 Tf 14 TL 72 720 Td (one) Tj T* (two) Tj ET", "one\ntwo"},
		{"quote operators", "BT /F1 12 Tf 14 TL 72 720 Td (one) Tj (two) ' 1 0.5 (three) \" ET", "one\ntwo\nthree"},
		{"TJ kerning keeps the word", "BT /F1 12 Tf 72 720 Td [(Hel) -20 (lo)] TJ ET", "Hello"},
		{"TJ gap makes a space", "BT /F1 12 Tf 72 720 Td [(Hello) -900 (World)] TJ ET", "Hello World"},
		{"hex string", "BT /F1 12 Tf 72 720 Td <48656C6C6F> Tj ET", "Hello"},
		{"escapes", `BT /F1 12 Tf 72 720 Td (a\(b\)c\101) Tj ET`, "a(b)cA"},
		{"no font", "BT 72 720 Td (plain) Tj ET", "plain"},
		{"unknown font name", "BT /Nope 12 Tf 72 720 Td (plain) Tj ET", "plain"},
		{"font name with an escape", "BT /F#31 12 Tf 72 720 Td (escaped) Tj ET", "escaped"},
		{"q and Q", "q 2 0 0 2 0 0 cm Q BT /F1 12 Tf 72 720 Td (x) Tj ET", "x"},
		{"unbalanced Q", "Q Q Q BT /F1 12 Tf 72 720 Td (x) Tj ET", "x"},
		{"empty page", "", ""},
		{"only paths", "0 0 m 100 100 l S 1 2 3 4 re f", ""},
	}
	for _, c := range cases {
		if got := onePage(t, c.content).Text; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Defect C1: an operator without its operands is skipped; the text
// around it survives and nothing panics.
func TestMissingAndWrongOperands(t *testing.T) {
	ops := []string{"Tf", "Tc", "Tw", "Tz", "TL", "Td", "TD", "Tm", "T*", "Tj", "TJ", "'", "\"", "cm", "Do", "BI", "q", "Q", "BT", "ET"}
	operands := []string{"", "1", "(s)", "/N", "[1 (a)]", "<< /A 1 >>", "1 2 3 4 5", "(a) (b) /C [1] 5 true", "1 2 3 4 5 6 7 8"}
	for _, op := range ops {
		for _, args := range operands {
			content := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (before) Tj %s %s ET", args, op)
			res := onePage(t, content)
			if !strings.HasPrefix(res.Text, "before") {
				t.Errorf("%q: text %q lost what came before", args+" "+op, res.Text)
			}
		}
	}
}

func TestContentsArray(t *testing.T) {
	// Three streams; the operands of Tm and of Tj arrive in different
	// streams from their operators.
	b := pdftest.New()
	font := b.Add(pdftest.FontHelvetica)
	s1 := b.AddStream("", []byte("BT /F1 12 Tf 1 0 0 1"))
	s2 := b.AddFlate("", []byte(" 72 720 Tm (first)"))
	s3 := b.AddStream("", []byte(" Tj 0 -14 Td (second) Tj ET"))
	missing := 999
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Resources: fmt.Sprintf("/Font << /F1 %d 0 R >>", font)})
	f := open(t, b.Bytes(), file.Limits{})
	page := f.Pages()[0]
	// Point /Contents at the three streams, a missing object and a number.
	b.Set(int(page.Obj), fmt.Sprintf("<< /Type /Page /Parent 5 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents [%d 0 R %d 0 R %d 0 R %d 0 R 42] >>",
		font, s1, s2, missing, s3))
	f = open(t, b.Bytes(), file.Limits{})
	if got := extractAll(t, f, Options{})[0].Text; got != "first\nsecond" {
		t.Errorf("text %q", got)
	}
}

func TestDamagedContent(t *testing.T) {
	t.Run("stray bytes", func(t *testing.T) {
		res := onePage(t, "BT /F1 12 Tf 72 720 Td (ok) Tj } ) > 0 -14 Td (kept) Tj ET")
		if res.Text != "ok\nkept" || codes(res.Warnings) != "pdf.content_bytes_skipped" {
			t.Errorf("text %q, warnings %s", res.Text, codes(res.Warnings))
		}
	})
	t.Run("damaged flate keeps the prefix", func(t *testing.T) {
		var lines []string
		for i := range 500 {
			lines = append(lines, fmt.Sprintf("line %03d", i))
		}
		z := pdftest.Deflate([]byte(pdftest.TextPage(lines...)))
		b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{})
		b.Set(4, pdftest.Stream("/Filter /FlateDecode", string(z[:len(z)/2])))
		res := extractAll(t, open(t, b.Bytes(), file.Limits{}), Options{})[0]
		if !strings.HasPrefix(res.Text, "line 000\nline 001") || codes(res.Warnings) != "pdf.content_stream_damaged" {
			t.Errorf("text starts %.30q, warnings %s", res.Text, codes(res.Warnings))
		}
	})
	t.Run("unsupported filter", func(t *testing.T) {
		b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{})
		b.Set(4, pdftest.Stream("/Filter /JBIG2Decode", "xx"))
		res := extractAll(t, open(t, b.Bytes(), file.Limits{}), Options{})[0]
		if res.Text != "" || codes(res.Warnings) != "pdf.content_stream_unreadable" {
			t.Errorf("text %q, warnings %s", res.Text, codes(res.Warnings))
		}
	})
	t.Run("glyphs with no text become U+FFFD", func(t *testing.T) {
		// Codes 233 and 234 are glyphs whose names say nothing, and they
		// are not ASCII: which characters they are cannot be told.
		font := "<< /Type /Font /Subtype /Type1 /Encoding << /Differences [233 /g1 /g2] >> >>"
		data := pdftest.Doc(pdftest.DocOptions{Font: font}, pdftest.PageSpec{Content: "BT /F1 12 Tf 72 720 Td (a\\351\\352b) Tj ET"}).Bytes()
		res := extractAll(t, open(t, data, file.Limits{}), Options{})[0]
		if res.Text != "a\uFFFD\uFFFDb" || codes(res.Warnings) != gofastcore.WarnTextUnmappedGlyphs {
			t.Errorf("text %q, warnings %s", res.Text, codes(res.Warnings))
		}
		if !strings.Contains(res.Warnings[0].Message, "2 character codes") {
			t.Errorf("message %q", res.Warnings[0].Message)
		}
	})
	t.Run("page tree entry that is not a page", func(t *testing.T) {
		b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "x"}, pdftest.PageSpec{Content: "y"})
		b.Set(5, "42")
		f := open(t, b.Bytes(), file.Limits{})
		if res := Page(f, &f.Pages()[0], Options{}); res.Err == nil || res.Text != "" {
			t.Errorf("result %+v, want an error", res)
		}
	})
}

func imageDoc(t testing.TB, body string, objects func(b *pdftest.Builder) string) *file.File {
	b := pdftest.New()
	resources := objects(b)
	return open(t, pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: body, Resources: resources}).Bytes(), file.Limits{})
}

func TestImages(t *testing.T) {
	t.Run("off by default", func(t *testing.T) {
		if res := onePage(t, "BI /W 1 /H 1 ID x EI"); res.Images != nil {
			t.Errorf("images %v without the option", res.Images)
		}
	})
	t.Run("XObject and inline", func(t *testing.T) {
		f := imageDoc(t, "q 200 0 0 100 72 500 cm /Im1 Do Q BI /W 4 /H 2 /CS /RGB /BPC 8 ID abc\nEI /Missing Do /Im1 Do",
			func(b *pdftest.Builder) string {
				img := b.AddStream("/Type /XObject /Subtype /Image /Width 640 /Height 480 /ColorSpace /DeviceRGB /BitsPerComponent 8", []byte("not decoded"))
				return fmt.Sprintf("/XObject << /Im1 %d 0 R >>", img)
			})
		got := extractAll(t, f, Options{Images: true, InlineDicts: true})[0].Images
		// The inline image's dictionary, written out; its data is kept
		// only when asked for.
		if len(got) == 3 {
			d := got[1].Dict
			if w, _ := d.Get("Width").Integer(); w != 4 || !d.Get("ColorSpace").IsName("DeviceRGB") || got[1].Data != nil {
				t.Errorf("inline dictionary %+v, data %q", d, got[1].Data)
			}
			got[1].Dict = syntax.Value{}
		}
		unit := Quad{0, 0, 1, 0, 1, 1, 0, 1}
		want := []Image{
			{Name: "/Im1", Obj: 1, Rect: [4]float64{72, 500, 200, 100}, Quad: Quad{72, 500, 272, 500, 272, 600, 72, 600},
				Axes: [4]float64{200, 0, 0, -100}, Width: 640, Height: 480, ColorSpace: "/DeviceRGB", MCID: -1},
			{Inline: true, Rect: [4]float64{0, 0, 1, 1}, Quad: unit, Axes: [4]float64{1, 0, 0, -1}, Width: 4, Height: 2, ColorSpace: "/DeviceRGB", MCID: -1},
			{Name: "/Im1", Obj: 1, Rect: [4]float64{0, 0, 1, 1}, Quad: unit, Axes: [4]float64{1, 0, 0, -1}, Width: 640, Height: 480, ColorSpace: "/DeviceRGB", MCID: -1},
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	})
	t.Run("image data is never decoded", func(t *testing.T) {
		// A corrupt stream with a filter this reader does not have, and
		// one that would inflate to 64 MB: both are listed from their
		// dictionaries alone (defect P4).
		f := imageDoc(t, "/Bad Do /Big Do", func(b *pdftest.Builder) string {
			bad := b.AddStream("/Type /XObject /Subtype /Image /Width 10 /Height 10 /Filter /JBIG2Decode", []byte("garbage"))
			big := b.AddFlate("/Type /XObject /Subtype /Image /Width 8192 /Height 8192", make([]byte, 64<<20))
			return fmt.Sprintf("/XObject << /Bad %d 0 R /Big %d 0 R >>", bad, big)
		})
		var res Result
		var n uint64
		collectorOff(func() { n = pdftest.AllocBytes(func() { res = Page(f, &f.Pages()[0], Options{Images: true}) }) })
		if len(res.Images) != 2 || res.Images[1].Width != 8192 || len(res.Warnings) != 0 {
			t.Errorf("images %+v, warnings %s", res.Images, codes(res.Warnings))
		}
		if n > 1<<20 {
			t.Errorf("allocated %d KB to list two images", n>>10)
		}
	})
	t.Run("sizes that no image has", func(t *testing.T) {
		// Found by FuzzPage: a height beyond what an integer holds became
		// a negative one.
		f := imageDoc(t, "BI /W -5 /H 9227000000000000000 ID x\nEI BI /W 2.7 /H 3 ID x\nEI /Odd Do", func(b *pdftest.Builder) string {
			odd := b.AddStream("/Type /XObject /Subtype /Image /Width -3 /Height 99999999999999999999", nil)
			return fmt.Sprintf("/XObject << /Odd %d 0 R >>", odd)
		})
		got := extractAll(t, f, Options{Images: true, InlineDicts: true})[0].Images
		want := [][2]float64{{0, 1 << 30}, {2, 3}, {0, 1 << 30}}
		if len(got) != len(want) {
			t.Fatalf("%d images", len(got))
		}
		for i, img := range got {
			if img.Width != want[i][0] || img.Height != want[i][1] {
				t.Errorf("image %d: %v by %v, want %v", i, img.Width, img.Height, want[i])
			}
		}
	})
	t.Run("what the entries on its masks refer to is not read", func(t *testing.T) {
		// Every image drawn is asked whether it can be seen through,
		// whatever the options. What its entries refer to can be of any
		// size and is parsed again for each image.
		for _, c := range []struct {
			entry string
			want  bool
		}{
			{"/SMask %d 0 R", true}, {"/Mask %d 0 R", true}, {"/SMaskInData %d 0 R", false}, {"/ImageMask %d 0 R", false},
			{"/SMask null /Mask null /SMaskInData 0 /ImageMask false", false}, {"/Mask [0 0]", true}, {"/SMaskInData 1", true}, {"/ImageMask true", true},
		} {
			f := imageDoc(t, "/Im Do", func(b *pdftest.Builder) string {
				entry := c.entry
				if big := b.Add("[" + strings.Repeat("0 1 ", 10000) + "]"); strings.Contains(entry, "%d") {
					entry = fmt.Sprintf(entry, big)
				}
				return fmt.Sprintf("/XObject << /Im %d 0 R >>", b.AddStream("/Type /XObject /Subtype /Image /Width 8 /Height 8 /ColorSpace /DeviceGray /BitsPerComponent 8 "+entry, []byte("x")))
			}).View()
			res := Page(f, &f.Pages()[0], Options{Images: true})
			if len(res.Images) != 1 || res.Images[0].SeeThrough != c.want || f.Heavy() != 0 {
				t.Errorf("%s: images %+v, %d bytes of heavy objects read; want SeeThrough %v", c.entry, res.Images, f.Heavy(), c.want)
			}
		}
	})
	t.Run("images inside forms", func(t *testing.T) {
		f := imageDoc(t, "/Outer Do", func(b *pdftest.Builder) string {
			img := b.AddStream("/Type /XObject /Subtype /Image /Width 3 /Height 4", nil)
			inner := b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /I %d 0 R >> >>", img), []byte("/I Do /I Do"))
			outer := b.AddFlate(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /In %d 0 R /I %d 0 R >> >>", inner, img), []byte("/In Do /I Do"))
			return fmt.Sprintf("/XObject << /Outer %d 0 R >>", outer)
		})
		if got := extractAll(t, f, Options{Images: true, InlineDicts: true})[0].Images; len(got) != 3 {
			t.Errorf("%d images, want 3", len(got))
		}
	})
}

// Defect C3: forms that draw themselves or each other, and a tree of
// forms that doubles at every level, all end quickly.
func TestFormRecursionIsBounded(t *testing.T) {
	t.Run("draws itself", func(t *testing.T) {
		f := imageDoc(t, "BT /F1 12 Tf 72 720 Td (Body) Tj ET /Fm Do", func(b *pdftest.Builder) string {
			font := b.Add(pdftest.FontHelvetica)
			form := b.Reserve()
			b.Set(form, pdftest.Stream(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /Fm %d 0 R >> >>", form), "/Fm Do /Fm Do"))
			return fmt.Sprintf("/Font << /F1 %d 0 R >> /XObject << /Fm %d 0 R >>", font, form)
		})
		if res := extractAll(t, f, Options{Images: true})[0]; res.Text != "Body" {
			t.Errorf("text %q", res.Text)
		}
	})
	t.Run("two forms draw each other", func(t *testing.T) {
		f := imageDoc(t, "/A Do", func(b *pdftest.Builder) string {
			a, c := b.Reserve(), b.Reserve()
			b.Set(a, pdftest.Stream(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /B %d 0 R >> >>", c), "/B Do"))
			b.Set(c, pdftest.Stream(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /A %d 0 R >> >>", a), "/A Do"))
			return fmt.Sprintf("/XObject << /A %d 0 R >>", a)
		})
		extractAll(t, f, Options{Images: true})
	})
	t.Run("doubling tree", func(t *testing.T) {
		// 40 levels, each drawing the next twice: 2^40 forms if followed.
		f := imageDoc(t, "/L0 Do", func(b *pdftest.Builder) string {
			img := b.AddStream("/Type /XObject /Subtype /Image /Width 1 /Height 1", nil)
			next := img
			for i := 39; i >= 0; i-- {
				next = b.AddStream(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /N %d 0 R >> >>", next), []byte("/N Do /N Do"))
			}
			return fmt.Sprintf("/XObject << /L0 %d 0 R >>", next)
		})
		var res Result
		var d time.Duration
		collectorOff(func() {
			start := time.Now()
			res = extractAll(t, f, Options{Images: true})[0]
			d = time.Since(start)
		})
		if d > 5*time.Second {
			t.Errorf("took %v", d)
		}
		if !strings.Contains(codes(res.Warnings), gofastcore.WarnLimitExceeded) {
			t.Errorf("warnings %q, want limit.exceeded", codes(res.Warnings))
		}
	})
}

// limitDoc has ten pages; the content of page 4 is larger than the
// stream limit and that of page 7 is exactly at it.
func limitDoc(t testing.TB) *file.File {
	const limit = 1 << 16
	pad := func(text string, size int) string {
		body := pdftest.TextPage(text)
		return body + strings.Repeat(" ", size-len(body))
	}
	pages := make([]pdftest.PageSpec, 10)
	for i := range pages {
		pages[i].Content = pdftest.TextPage(fmt.Sprintf("page %d", i+1))
	}
	pages[3].Content = pad("starts within the limit", limit) + pdftest.TextPage("beyond the limit")
	pages[6].Content = pad("exactly at the limit", limit)
	return open(t, pdftest.Doc(pdftest.DocOptions{Compress: true}, pages...).Bytes(), file.Limits{MaxStreamBytes: limit})
}

func TestStreamLimit(t *testing.T) {
	res := extractAll(t, limitDoc(t), Options{})
	if got := res[3]; got.Text != "starts within the limit" || codes(got.Warnings) != gofastcore.WarnLimitExceeded || got.Warnings[0].Severity != gofastcore.SeverityError {
		t.Errorf("page 4: text %q, warnings %+v", got.Text, got.Warnings)
	}
	if got := res[6]; got.Text != "exactly at the limit" || len(got.Warnings) != 0 {
		t.Errorf("page 7: text %q, warnings %s", got.Text, codes(got.Warnings))
	}
	if got := res[4]; got.Text != "page 5" || len(got.Warnings) != 0 {
		t.Errorf("the page after the cut one: %q, %s", got.Text, codes(got.Warnings))
	}
}

func TestPageBudget(t *testing.T) {
	// Three content streams of 40 KB each and a budget of 100 KB for the
	// page: the third is read only in part.
	b := pdftest.New()
	font := b.Add(pdftest.FontHelvetica)
	var refs []string
	for i := range 3 {
		body := pdftest.TextPage(fmt.Sprintf("stream %d", i+1))
		refs = append(refs, fmt.Sprintf("%d 0 R", b.AddFlate("", []byte(body+strings.Repeat(" ", 40000-len(body))))))
	}
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{})
	f := open(t, b.Bytes(), file.Limits{})
	page := f.Pages()[0]
	b.Set(int(page.Obj), fmt.Sprintf("<< /Type /Page /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents [%s] >>", font, strings.Join(refs, " ")))
	f = open(t, b.Bytes(), file.Limits{})
	res := Page(f, &f.Pages()[0], Options{MaxDecodedBytes: 100000})
	if res.Decoded != 100000 || !strings.Contains(res.Text, "stream 3") || codes(res.Warnings) != gofastcore.WarnLimitExceeded {
		t.Errorf("decoded %d, text %q, warnings %s", res.Decoded, res.Text, codes(res.Warnings))
	}
	res = Page(f, &f.Pages()[0], Options{MaxDecodedBytes: 80000})
	if res.Decoded != 80000 || strings.Contains(res.Text, "stream 3") || codes(res.Warnings) != gofastcore.WarnLimitExceeded {
		t.Errorf("budget 80000: decoded %d, text %q, warnings %s", res.Decoded, res.Text, codes(res.Warnings))
	}
}

// The same pages extracted from many goroutines in different orders give
// what a sequential run gives, limits and warnings included. Run with
// -race.
func TestConcurrentPagesAreDeterministic(t *testing.T) {
	for name, f := range map[string]*file.File{
		"with a limit": limitDoc(t),
		"fixture":      open(t, benchDoc(200), file.Limits{}),
	} {
		want := extractAll(t, f, Options{Images: true})
		pages := f.Pages()
		var wg sync.WaitGroup
		var mu sync.Mutex
		var diffs []string
		for g := range 32 {
			wg.Go(func() {
				for k := range pages {
					i := (k*7 + g*13) % len(pages)
					got := Page(f, &pages[i], Options{Images: true})
					if got.Text != want[i].Text || codes(got.Warnings) != codes(want[i].Warnings) || got.Decoded != want[i].Decoded || fmt.Sprint(got.Images) != fmt.Sprint(want[i].Images) {
						mu.Lock()
						diffs = append(diffs, fmt.Sprintf("page %d", i+1))
						mu.Unlock()
					}
				}
			})
		}
		wg.Wait()
		if len(diffs) > 0 {
			t.Errorf("%s: %d results differ from the sequential run, first %s", name, len(diffs), diffs[0])
		}
	}
}

func benchDoc(n int) []byte {
	var lines []string
	for i := range 40 {
		lines = append(lines, fmt.Sprintf("Line %d of the page carries ordinary words for the extractor to read.", i))
	}
	pages := make([]pdftest.PageSpec, n)
	for i := range pages {
		pages[i].Content = pdftest.TextPage(lines...)
	}
	return pdftest.Doc(pdftest.DocOptions{Compress: true}, pages...).Bytes()
}

// collectorOff runs fn with the collector held off. What a test counts
// or times there does not depend on when a collection runs: one empties
// the pools, and what is then allocated again, and the time it takes,
// depend on when it ran.
func collectorOff(fn func()) {
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fn()
}

// Defect P1: a page of ordinary text costs a handful of allocations.
func TestAllocationsPerPage(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("allocation counts are not meaningful under the race detector")
	}
	f := open(t, benchDoc(50), file.Limits{})
	pages := f.Pages()
	run := func() {
		for i := range pages {
			Page(f, &pages[i], Options{})
		}
	}
	run() // fonts are parsed and buffers grown on the first pass
	var perPage float64
	collectorOff(func() { perPage = testing.AllocsPerRun(5, run) / float64(len(pages)) })
	if perPage > 6 {
		t.Errorf("%.1f allocations per page, budget 6", perPage)
	}
}

func FuzzExtract(f *testing.F) {
	f.Add(pdftest.OnePage(pdftest.TextPage("Hello, world")))
	f.Add(pdftest.Doc(pdftest.DocOptions{Compress: true, Configure: func(b *pdftest.Builder) { b.ObjStm = true }},
		pdftest.PageSpec{Content: "q 1 0 0 1 0 0 cm BT /F1 12 Tf [(a) -20 (b)] TJ ET Q BI /W 1 /H 1 ID x EI"}).Bytes())
	f.Add(bytes.Replace(pdftest.OnePage("BT /F1 1 Tf (x) Tj ET"), []byte("/Encoding /WinAnsiEncoding"),
		[]byte("/Encoding << /Differences [65 /B] >>"), 1))
	// Everything the interpreter reads besides plain text: forms with a
	// matrix, marked content with /ActualText and optional content, a
	// graphics state dictionary, colour spaces, rotated and spaced text.
	rich := pdftest.New()
	rich.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 50 50] /Matrix [2 0 0 2 5 5] /OC 2 0 R", "BT /F1 9 Tf (in) Tj ET /Fm Do"))
	rich.Add("<< /Type /OCG /Name (layer) >>")
	pdftest.Doc(pdftest.DocOptions{Base: rich}, pdftest.PageSpec{
		Content: "/G gs /Cs cs 1 0 0 scn 0.5 g 1 0 0 RG 0 0 0 1 k 3 Tr 5 Ts 80 Tz 2 Tc 3 Tw 12 TL " +
			"BT /F1 12 Tf 0 1 -1 0 300 400 Tm (up) Tj T* (next) ' 1 2 (q) \" ET " +
			"/Span << /ActualText (fi) >> BDC BT /F1 1 Tf (x) Tj ET EMC /OC /L BDC BT (y) Tj ET EMC /Fm Do 0 0 1 1 re f /Sh sh " +
			"q 10 10 m 20 10 l 20 20 l 10 20 l h W* n 3 w 1 2 m 3 4 5 6 7 8 c 9 9 9 9 v 1 1 1 1 y B Q 5 5 9 9 re W S BT 7 Tr (z) Tj ET 0 0 m f",
		Resources: "/Font << /F1 5 0 R >> /XObject << /Fm 1 0 R >> /ExtGState << /G << /ca 0.5 /CA 0 /Font [5 0 R 7] >> >> " +
			"/ColorSpace << /Cs [/ICCBased 1 0 R] >> /Properties << /L 2 0 R >>",
	})
	rich.Set(3, "<< /Type /Catalog /Pages 4 0 R /OCProperties << /D << /OFF [2 0 R] >> >> >>")
	f.Add(rich.Bytes())
	// A content stream that says it is as long as the greatest integer.
	f.Add(regexp.MustCompile(`/Length \d+`).ReplaceAll(pdftest.OnePage(pdftest.TextPage("Hello, world")), []byte("/Length 9223372036854775807")))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := file.Open(data, file.Limits{MaxStreamBytes: 1 << 20, MaxPages: 64})
		if err != nil {
			return
		}
		pages := file.Pages()
		for i := range pages {
			res := Page(file, &pages[i], Options{Images: true, Runs: true, MaxDecodedBytes: 4 << 20})
			if res.Err != nil && strings.Contains(res.Err.Error(), "internal error") {
				t.Fatalf("page %d: a panic was caught at the page boundary: %v", i+1, res.Err)
			}
			if !utf8.ValidString(res.Text) || !utf8.Valid(res.RunText) {
				t.Fatalf("page %d: text is not valid UTF-8", i+1)
			}
			// Every run lies inside the text, on a place that is a
			// number.
			for _, r := range res.Runs {
				if r.Off < 0 || r.Len < 0 || int(r.Off)+int(r.Len) > len(res.RunText) {
					t.Fatalf("page %d: a run of %d bytes at %d in %d bytes of text", i+1, r.Len, r.Off, len(res.RunText))
				}
				for _, v := range []float64{r.X0, r.Y0, r.X1, r.Y1, r.Dx, r.Dy, r.Size, r.SizeX, r.Rise, r.SpaceWidth} {
					if math.IsNaN(v) {
						t.Fatalf("page %d: a run has a position that is not a number: %+v", i+1, r)
					}
				}
				if r.Mode > 7 || r.Sep != 0 && r.Sep != ' ' && r.Sep != '\n' {
					t.Fatalf("page %d: %+v", i+1, r)
				}
			}

			// With the places of the spaces and the rules recorded the
			// runs and their text are what they are without, every break
			// is a space of the text, in the order of the text, at a
			// place that is a number, and every rule is a thin box.
			words := Page(file, &pages[i], Options{Words: true, Rules: true, MaxDecodedBytes: 4 << 20, Use: func(c *Content) {
				for _, r := range c.Rules {
					if !(r[2] >= r[0] && r[3] >= r[1]) || min(r[2]-r[0], r[3]-r[1]) > MaxRuleWidth || math.IsInf(r[2]-r[0]+r[3]-r[1], 0) {
						t.Fatalf("page %d: a rule %v", i+1, r)
					}
				}
				if len(c.Rules) > maxRules {
					t.Fatalf("page %d: %d rules", i+1, len(c.Rules))
				}
				if res.Err == nil && (len(c.Runs) != len(res.Runs) || !bytes.Equal(c.Text, res.RunText)) {
					t.Fatalf("page %d: with words %d runs and %q, without %d and %q", i+1, len(c.Runs), c.Text, len(res.Runs), res.RunText)
				}
				for k, b := range c.Breaks {
					if b.Off < 0 || int(b.Off) >= len(c.Text) || c.Text[b.Off] != ' ' || k > 0 && b.Off <= c.Breaks[k-1].Off {
						t.Fatalf("page %d: break %d of %d at %d in %q", i+1, k, len(c.Breaks), b.Off, c.Text)
					}
					for _, v := range [...]float64{b.X0, b.Y0, b.X1, b.Y1} {
						if math.IsNaN(v) {
							t.Fatalf("page %d: break %d is at a place that is not a number: %+v", i+1, k, b)
						}
					}
				}
			}})
			if words.Err == nil != (res.Err == nil) {
				t.Fatalf("page %d: with words %v, without %v", i+1, words.Err, res.Err)
			}
		}
	})
}

// A page whose content cannot be decoded reports nothing that belongs to
// the page read before it: the interpreter and its scanner are reused.
func TestNothingCarriesOverToAPageWithoutContent(t *testing.T) {
	b := pdftest.Doc(pdftest.DocOptions{},
		pdftest.PageSpec{Content: "BT /F1 12 Tf 72 720 Td (text) Tj ET ) ) )"}, // three bytes that are not syntax
		pdftest.PageSpec{})
	// Objects: 1 catalog, 2 page tree, 3 font, 4 and 5 the first page,
	// 6 the content of the second. It becomes a stream that does not
	// decode.
	b.Set(6, pdftest.Stream("/Filter /FlateDecode", "not deflate data"))
	f := open(t, b.Bytes(), file.Limits{})
	collectorOff(func() {
		for range 50 { // the pool hands the same interpreter out again
			first := Page(f, &f.Pages()[0], Options{})
			second := Page(f, &f.Pages()[1], Options{})
			if !hasWarning(first.Warnings, "pdf.content_bytes_skipped") {
				t.Fatalf("first page: warnings %+v", first.Warnings)
			}
			if hasWarning(second.Warnings, "pdf.content_bytes_skipped") || second.Text != "" {
				t.Fatalf("second page: text %q, warnings %+v", second.Text, second.Warnings)
			}
		}
	})
}

func hasWarning(ws []gofastcore.Warning, code string) bool {
	for _, w := range ws {
		if w.Code == code {
			return true
		}
	}
	return false
}

// TestTextEnd: a page after the one that the limit on text ends the
// document at collects no text and gives none (Options.TextEnd), also
// when it is read by the state that read the page cut (Worker), and a
// page that waits for its share of the text stops waiting once the cut
// is made. The page cut, and a page before it, keep their text.
func TestTextEnd(t *testing.T) {
	var body strings.Builder
	for i := range 60 {
		fmt.Fprintf(&body, "BT /F1 10 Tf 72 %d Td (A line of text that is drawn again and again, down the page, line after line) Tj ET\n", 760-12*i)
	}
	pages := make([]pdftest.PageSpec, 3)
	for i := range pages {
		pages[i].Content = body.String()
	}
	f := open(t, pdftest.Doc(pdftest.DocOptions{}, pages...).Bytes(), file.Limits{})
	ps := f.Pages()
	read := func(i int, w *Worker, end *atomic.Int64, ticket *Ticket) (runs int, cut bool) {
		res := Page(f, &ps[i], Options{Worker: w, MaxTextBytes: 4000, TextEnd: end, TextTicket: ticket, Use: func(c *Content) { runs = len(c.Runs) }})
		return runs, res.TextCut
	}

	var w Worker
	defer w.Release()
	var end atomic.Int64
	if runs, cut := read(1, &w, &end, nil); runs == 0 || !cut || end.Load() != 2 {
		t.Fatalf("the page cut: %d runs, cut %v, end %d", runs, cut, end.Load())
	}
	if runs, cut := read(2, &w, &end, nil); runs != 0 || cut {
		t.Errorf("a page after the cut: %d runs, cut %v", runs, cut)
	}
	if runs, _ := read(0, &w, &end, nil); runs == 0 {
		t.Error("a page before the cut has no text")
	}

	// Page 3 waits for the pool, which page 2, the head, empties.
	end.Store(0)
	pool := NewPool(4000, 1)
	done := make(chan int)
	go func() {
		runs, _ := read(2, nil, &end, pool.Ticket(2))
		done <- runs
	}()
	time.Sleep(20 * time.Millisecond)
	if runs, cut := read(1, nil, &end, pool.Ticket(1)); runs == 0 || !cut {
		t.Fatalf("the head: %d runs, cut %v", runs, cut)
	}
	select {
	case runs := <-done:
		if runs != 0 {
			t.Errorf("the page that waited: %d runs", runs)
		}
	case <-time.After(10 * time.Second):
		pool.Close()
		t.Fatal("the page after the cut still waits")
	}
}
