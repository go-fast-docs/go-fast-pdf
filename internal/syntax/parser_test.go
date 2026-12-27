// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package syntax

import (
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

// show renders a value in a compact form for comparison in tests.
func show(v Value) string {
	switch v.Kind {
	case Null:
		return "null"
	case Bool:
		return fmt.Sprint(v.N == 1)
	case Int:
		return fmt.Sprintf("%d", v.N)
	case Real:
		return fmt.Sprintf("%g", v.Number())
	case Name:
		return "/" + string(v.Data)
	case String:
		if v.Hex {
			return fmt.Sprintf("<%q>", v.Data)
		}
		return fmt.Sprintf("(%q)", v.Data)
	case Ref:
		return fmt.Sprintf("%d %d R", v.N, v.Gen)
	case Keyword:
		return "kw:" + string(v.Data)
	case Array:
		parts := make([]string, len(v.List))
		for i, e := range v.List {
			parts[i] = show(e)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case Dict, Stream:
		parts := make([]string, 0, len(v.List)/2)
		for i := 0; i+1 < len(v.List); i += 2 {
			parts = append(parts, show(v.List[i])+" "+show(v.List[i+1]))
		}
		return "<<" + strings.Join(parts, " ") + ">>"
	}
	return "?"
}

// parseAll reads every object in src.
func parseAll(src string) (string, error) {
	p := NewParser([]byte(src), 0, 0)
	var parts []string
	for {
		v, err := p.Object()
		if err == io.EOF {
			return strings.Join(parts, " | "), nil
		}
		if err != nil {
			return strings.Join(parts, " | "), err
		}
		parts = append(parts, show(v))
	}
}

func TestObjects(t *testing.T) {
	cases := []struct{ src, want string }{
		// Scalars.
		{"null true false", "null | true | false"},
		{"nulls truex", "kw:nulls | kw:truex"},
		{"0 12 -7 +3 007", "0 | 12 | -7 | 3 | 7"},
		{"1.5 -2.25 .5 -.5 +.5 4. 0.0", "1.5 | -2.25 | 0.5 | -0.5 | 0.5 | 4 | 0"},
		{"- . + --1 -+2", "0 | 0 | 0 | -1 | -2"},
		{"1-2 3.5.6 12abc", "1 | -2 | 3.5 | 0.6 | 12 | kw:abc"},
		{"9223372036854775807 -9223372036854775807", "9223372036854775807 | -9223372036854775807"},
		{"0.1 0.000001 123456.789", "0.1 | 1e-06 | 123456.789"},

		// Names.
		{"/Name /A#20B /#2F /", "/Name | /A B | // | /"},
		{"/a#zz /a#4 /lime#20Green", "/a#zz | /a#4 | /lime Green"},
		{"/A/B/C", "/A | /B | /C"},
		{"/Name(str)", `/Name | ("str")`},

		// Literal strings.
		{"(plain)", `("plain")`},
		{"()", `("")`},
		{"(a (nested (deep)) b)", `("a (nested (deep)) b")`},
		{`(\(\)\\)`, `("()\\")`},
		{`(\n\r\t\b\f\q)`, `("\n\r\t\b\fq")`},
		{`(\101\102\1039 \0 \12x \777)`, `("ABC9 \x00 \nx \xff")`},
		{"(line\\\ncontinued)", `("linecontinued)`[:15] + `")`},
		{"(a\\\r\nb)", `("ab")`},
		{"(a\r\nb\rc\nd)", `("a\nb\nc\nd")`},
		{"(unterminated", `("unterminated")`},
		{"(ends with backslash\\", `("ends with backslash")`},

		// Hexadecimal strings.
		{"<48656C6C6F>", `<"Hello">`},
		{"<48 65\n6c 6C 6f>", `<"Hello">`},
		{"<4>", `<"@">`},
		{"<>", `<"">`},
		{"<4z8>", `<"H">`},
		{"<48", `<"H">`},

		// References.
		{"12 0 R", "12 0 R"},
		{"12 0 R 7", "12 0 R | 7"},
		{"12 0 Rx", "12 | 0 | kw:Rx"},
		{"12 0 obj", "12 | 0 | kw:obj"},
		{"1 2 3 R", "1 | 2 3 R"},
		{"-1 0 R", "-1 | 0 | kw:R"},
		{"1.5 0 R", "1.5 | 0 | kw:R"},
		{"12 0\nR", "12 0 R"},
		{"[1 0 R 2 0 R]", "[1 0 R 2 0 R]"},
		{"12 0 R/Name", "12 0 R | /Name"},

		// Arrays and dictionaries.
		{"[]", "[]"},
		{"[1 /A (s) [2 3] <<>>]", `[1 /A ("s") [2 3] <<>>]`},
		{"<< /A 1 /B [2] /C << /D (x) >> >>", `<</A 1 /B [2] /C <</D ("x")>>>>`},
		{"<</A/B/C 1>>", "<</A /B /C 1>>"},
		{"<< /A >>", "<</A null>>"},
		{"<< /A 1 /B >>", "<</A 1 /B null>>"},
		{"<</A 1 0 R/B 2 0 R>>", "<</A 1 0 R /B 2 0 R>>"},

		// Damage inside containers is skipped.
		{"[1 ) 2 } 3]", "[1 2 3]"},
		{"[1 2", "[1 2]"},
		{"<< /A 1 /B", "<</A 1 /B null>>"},
		{"<< 5 /A 1 >>", "<</A 1>>"},
		{"<< /A 1 > /B 2", "<</A 1>> | /B | 2"},

		// Comments and white space.
		{"1 % comment\n2", "1 | 2"},
		{"1 % comment\r2", "1 | 2"},
		{"%only a comment", ""},
		{"\x00\t\f 1", "1"},
		{"(a % not a comment)", `("a % not a comment")`},

		// Keywords.
		{"obj endobj stream BT ET Tj ' \" T*", `kw:obj | kw:endobj | kw:stream | kw:BT | kw:ET | kw:Tj | kw:' | kw:" | kw:T*`},
	}
	for _, c := range cases {
		got, err := parseAll(c.src)
		if err != nil {
			t.Errorf("%q: error %v after %q", c.src, err, got)
			continue
		}
		if got != c.want {
			t.Errorf("%q:\n got  %s\n want %s", c.src, got, c.want)
		}
	}
}

func TestIntegerOverflowBecomesReal(t *testing.T) {
	p := NewParser([]byte("99999999999999999999 -99999999999999999999"), 0, 0)
	for _, want := range []float64{1e20, -1e20} {
		v, err := p.Object()
		if err != nil || v.Kind != Real || v.Number()/want < 0.999999 || v.Number()/want > 1.000001 {
			t.Errorf("got %s (%v), want a real near %g", show(v), err, want)
		}
	}
}

func TestSyntaxErrorDoesNotAdvance(t *testing.T) {
	for _, src := range []string{")", "]", ">", "}", "{"} {
		p := NewParser([]byte(src+" 1"), 0, 0)
		if _, err := p.Object(); err != ErrSyntax {
			t.Errorf("%q: error %v, want ErrSyntax", src, err)
		}
		if p.Pos() != 0 {
			t.Errorf("%q: position moved to %d", src, p.Pos())
		}
	}
}

func TestDepthLimit(t *testing.T) {
	deep := strings.Repeat("[", 1_000_000)
	p := NewParser([]byte(deep), 0, 0)
	if _, err := p.Object(); err != ErrTooDeep {
		t.Errorf("a million nested arrays: error %v, want ErrTooDeep", err)
	}
	p = NewParser([]byte(strings.Repeat("<</A ", 200)+"1"), 0, 0)
	if _, err := p.Object(); err != ErrTooDeep {
		t.Errorf("200 nested dictionaries: error %v, want ErrTooDeep", err)
	}
	ok := strings.Repeat("[", 50) + "1" + strings.Repeat("]", 50)
	p = NewParser([]byte(ok), 0, 0)
	if _, err := p.Object(); err != nil {
		t.Errorf("50 nested arrays: %v", err)
	}
	p = NewParser([]byte("[[[1]]]"), 0, 2)
	if _, err := p.Object(); err != ErrTooDeep {
		t.Errorf("limit 2, depth 3: error %v, want ErrTooDeep", err)
	}
}

func TestValueAccess(t *testing.T) {
	p := NewParser([]byte("<< /Type /Page /Count 3 /Size 4.0 /Kids [1 0 R] /Type /Second >>"), 0, 0)
	v, err := p.Object()
	if err != nil {
		t.Fatal(err)
	}
	if !v.Get("Type").IsName("Page") {
		t.Errorf("Get(Type) = %s, want the first /Page", show(v.Get("Type")))
	}
	if n, ok := v.Get("Count").Integer(); !ok || n != 3 {
		t.Errorf("Count = %d, %v", n, ok)
	}
	if n, ok := v.Get("Size").Integer(); !ok || n != 4 {
		t.Errorf("a real with no fraction should read as an integer: %d, %v", n, ok)
	}
	if !v.Get("Missing").IsNull() || v.Has("Missing") || !v.Has("Kids") {
		t.Error("Get or Has is wrong for a missing or present key")
	}
	if len(v.Get("Kids").Elems()) != 1 || v.Entries() != 5 {
		t.Errorf("Kids has %d elements, the dictionary %d entries", len(v.Get("Kids").Elems()), v.Entries())
	}
	if _, ok := v.Get("Type").Integer(); ok {
		t.Error("a name read as an integer")
	}
}

func TestStreamData(t *testing.T) {
	cases := []struct {
		src  string
		want int
		ok   bool
	}{
		{"stream\ndata", 7, true},
		{"stream\r\ndata", 8, true},
		{"stream \r\ndata", 9, true},
		{"stream  \ndata", 9, true},
		{"stream data", 6, true}, // no end of line: the space is data
		{"stream\rdata", 7, true},
		{"  \n stream\ndata", 11, true},
		{"streams\n", 0, false},
		{"endobj", 0, false},
		{"stream", 6, true},
	}
	for _, c := range cases {
		got, ok := StreamData([]byte(c.src), 0)
		if got != c.want || ok != c.ok {
			t.Errorf("%q: %d, %v; want %d, %v", c.src, got, ok, c.want, c.ok)
		}
	}
}

// Names and strings without escapes must point into the input.
func TestNoCopyForPlainTokens(t *testing.T) {
	src := []byte("/Name (string) keyword 12 0 R 1.5 true")
	// With the collector off, which then cannot add to the count.
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	allocs := testing.AllocsPerRun(100, func() {
		p := NewParser(src, 0, 0)
		for {
			if _, err := p.Object(); err != nil {
				break
			}
		}
	})
	if allocs != 0 {
		t.Errorf("%v allocations for tokens that need none", allocs)
	}
}

func FuzzParser(f *testing.F) {
	f.Add([]byte("<< /Type /Page /Kids [1 0 R 2 0 R] /Name (text \\(nested\\)) /Hex <48656C6C6F> >>"))
	f.Add([]byte("[1 -2 +3.5 .25 4. true false null /Name#20with#20space]"))
	f.Add([]byte("12 0 obj\n(string) endobj"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p := NewParser(data, 0, 0)
		for {
			before := p.Pos()
			_, err := p.Object()
			if err == io.EOF {
				return
			}
			if err != nil {
				if err == ErrSyntax && (p.Pos() >= len(data) || !IsDelim(data[p.Pos()])) {
					t.Fatalf("ErrSyntax left the position at %d, which is not the offending byte", p.Pos())
				}
				p.SetPos(p.Pos() + 1)
				continue
			}
			if p.Pos() <= before {
				t.Fatalf("no progress at %d", before)
			}
			if p.Pos() > len(data) {
				t.Fatalf("position %d is past the end (%d)", p.Pos(), len(data))
			}
		}
	})
}

// The values made in place on the stack, through the paths that take the
// stack back: a dictionary's stray tokens and containers, a key whose
// value starts nothing, nesting beyond the limit inside a dictionary, a
// container after the stack was returned to the pool, and ParseNumber by
// itself.
func TestValuesInPlace(t *testing.T) {
	for _, c := range []struct {
		src, want string
		skipped   int
	}{
		{"<< 12 /A 1 [2 3] /B (x) << /C 4 >> /D [5 << /E 6 >>] >>", `<</A 1 /B ("x") /D [5 <</E 6>>]>>`, 3},
		{"<< /A ) /B 2 /C ] /D 3 >>", "<</B 2 /D 3>>", 2},
		{"<< /A /B 1 /C >>", "<</A /B /C null>>", 1},
		{"[1 ) 2 } 3]", "[1 2 3]", 2},
		{"[<< /A [1 2 R] >> 5 0 R 7 0 obj]", "[<</A [1 2 R]>> 5 0 R 7 0 kw:obj]", 0},
	} {
		p := NewParser([]byte(c.src), 0, 0)
		v, err := p.Object()
		if err != nil || show(v) != c.want || p.Skipped != c.skipped {
			t.Errorf("%q: %s, %v, %d skipped; want %s, %d", c.src, show(v), err, p.Skipped, c.want, c.skipped)
		}
	}
	// Too deep inside a dictionary, as a stray token and as a value.
	for _, src := range []string{"<< [[[1]]] >>", "<< /A [[[1]]] >>", "<< /A << /B [1] >> >>"} {
		p := NewParser([]byte(src), 0, 2)
		if _, err := p.Object(); err != ErrTooDeep {
			t.Errorf("%q, limit 2: error %v, want ErrTooDeep", src, err)
		}
	}
	// A stack larger than is kept is not returned to the pool.
	big := "[" + strings.Repeat("1 ", maxKeptStack+10) + "]"
	p := NewParser([]byte(big+" [7]"), 0, 0)
	if v, err := p.Object(); err != nil || len(v.List) != maxKeptStack+10 {
		t.Fatalf("a large array: %d elements, %v", len(v.List), err)
	}
	if v, err := p.Object(); err != nil || show(v) != "[7]" {
		t.Errorf("after it: %s, %v", show(v), err)
	}
	for _, c := range []struct {
		src  string
		want string
		end  int
	}{
		{"42 ", "42", 2}, {"-3.5]", "-3.5", 4}, {"99999999999999999999", "1.0000000000000002e+20", 20}, {"-.25", "-0.25", 4},
	} {
		v, end := ParseNumber([]byte(c.src), 0)
		if show(v) != c.want || end != c.end {
			t.Errorf("ParseNumber(%q): %s at %d, want %s at %d", c.src, show(v), end, c.want, c.end)
		}
	}
	p = NewParser([]byte("1 0 R"), 0, 0)
	p.SetPos(2)
	if v, _ := p.Object(); show(v) != "0" {
		t.Errorf("SetPos: %s", show(v))
	}
}

// referenceNumber is the float that ParseNumber gave for a real before it
// read the digits as an integer first: the digits added up one by one.
func referenceNumber(s string) (float64, bool) {
	i, neg := 0, false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
		for i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
	}
	var whole uint64
	overflow := false
	var f float64
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		d := uint64(s[i] - '0')
		if whole > (math.MaxInt64-d)/10 {
			overflow = true
		}
		whole = whole*10 + d
		f = f*10 + float64(d)
		i++
	}
	if i >= len(s) || s[i] != '.' {
		if !overflow {
			return 0, false // an Int
		}
		if neg {
			f = -f
		}
		return f, true
	}
	i++
	scale := 1.0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		if scale < 1e17 {
			f = f*10 + float64(s[i]-'0')
			scale *= 10
		}
		i++
	}
	f /= scale
	if neg {
		f = -f
	}
	return f, true
}

// A real is the same float64, to the bit, as the digits added up one by
// one give: with whole parts of every length, below 2^53 and above it,
// past int64, and with fractions of every length.
func TestRealsAsBefore(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	digits := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte('0' + r.IntN(10))
		}
		return string(b)
	}
	var cases []string
	for w := 0; w <= 25; w++ {
		for f := 0; f <= 20; f += 1 + w%3 {
			for k := range 40 {
				s := digits(w)
				if f > 0 || w == 0 {
					s += "." + digits(f)
				}
				if k%3 == 1 {
					s = "-" + s
				}
				cases = append(cases, s)
			}
		}
	}
	cases = append(cases, "9007199254740992.5", "9007199254740993.5", "9007199254740991.25", "18446744073709551616", "-9223372036854775808.0", "1.", ".", "-.")
	for _, s := range cases {
		want, real := referenceNumber(s)
		v, _ := ParseNumber([]byte(s), 0)
		if !real {
			if v.Kind != Int {
				t.Errorf("%q: %v, want an Int", s, v.Kind)
			}
			continue
		}
		if v.Kind != Real || math.Float64bits(v.Number()) != math.Float64bits(want) {
			t.Errorf("%q: %v %v, want Real %v", s, v.Kind, v.Number(), want)
		}
	}
}

// A string, an array or a dictionary that the data ends in is kept with
// what it had, and the parser says that it was not closed.
func TestUnclosed(t *testing.T) {
	for src, want := range map[string]bool{
		"(closed)":           false,
		"(not (closed)":      true,
		"(not closed":        true,
		"<0102>":             false,
		"<0102":              true,
		"[1 2]":              false,
		"[1 2":               true,
		"[1 [2] ":            true,
		"<< /A 1 >>":         false,
		"<< /A 1 ":           true,
		"<< /A [1 (two)] >>": false,
		"<< /A [1 (two":      true,
		"12":                 false,
		"/Name":              false,
	} {
		p := NewParser([]byte(src), 0, 0)
		if _, err := p.Object(); err != nil {
			t.Errorf("%q: %v", src, err)
		}
		if p.Unclosed != want {
			t.Errorf("%q: Unclosed is %v, want %v", src, p.Unclosed, want)
		}
	}
}

// TestStackHoldsNothing: the room for elements that is kept for the next
// object holds nothing of the one before.
func TestStackHoldsNothing(t *testing.T) {
	for _, in := range []string{
		"[1 (a) [/b [(c) (d)] /e] << /F [(g)] /H (i) >>]",
		"<< /A << /B [/C /D /E /F] >> /G [1 2 3",
		"[" + strings.Repeat("(a) ", 100) + strings.Repeat("[", 200),
	} {
		p := NewParser([]byte(in), 0, 0)
		p.Object()
		if p.stack != nil || p.box != nil || p.used != 0 {
			t.Errorf("%.20q: the parser kept the room", in)
		}
		box := stacks.Get().(*[]Value)
		for i, v := range (*box)[:cap(*box)] {
			if v.Kind != Null || v.Data != nil || v.List != nil {
				t.Errorf("%.20q: element %d is %v", in, i, v)
			}
		}
		stacks.Put(box)
	}
}
