// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// warned returns the warnings of f whose message contains part.
func warned(f *File, part string) []gofastcore.Warning {
	var out []gofastcore.Warning
	for _, w := range f.Warnings() {
		if strings.Contains(w.Message, part) {
			out = append(out, w)
		}
	}
	return out
}

const (
	saidShort = "is not closed where the next object begins; they were read as far as there"
	// saidTableShort is that of objects that cross-reference data leads to.
	saidTableShort = "is not closed where the cross-reference data puts another object; they were read as far as there"
	saidLost       = "what they have after it is left out"
)

// A string can hold what reads as the header of an object. In a file
// read by scanning, the object was cut at that "header": its title lost
// its end, and the keys after it were not read at all. It is read to
// where it closes, as it is in a file read by its cross-reference data,
// and nothing is said of it: it is as the format has it.
func TestScannedObjectWithAHeaderInAString(t *testing.T) {
	const object = "10 0 obj << /Title (as written in\n9 0 obj of the old file) /Author (Someone) /Keep [1 2 3] >>"
	for _, c := range []struct{ name, tail string }{
		{"endobj follows", object + "\nendobj\n11 0 obj << /After 10 0 R >>\nendobj\n"},
		{"the next header follows", object + "\n11 0 obj << /After 10 0 R >>\nendobj\n"},
		{"the end of the file follows", object + "\n"},
		{"the last object of the file", "11 0 obj << /After 10 0 R >>\nendobj\n" + object + "\nendobj\n"},
		{"a stream", strings.Replace(object, ">>", "/Length 4 >>\nstream\nabcd\nendstream\nendobj\n", 1)},
		{"two headers in it", strings.Replace(object, "old file", "old file, and 8 0 obj too", 1) + "\nendobj\n12 0 obj null\nendobj\n"},
	} {
		f, err := Open(noXRef(c.tail), Limits{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		v := f.Object(10)
		title := strings.Replace("as written in\n9 0 obj of the old file", "old file", "old file, and 8 0 obj too", strings.Count(c.tail, "8 0 obj"))
		if got := string(v.Get("Title").Data); got != title {
			t.Errorf("%s: /Title is %q", c.name, got)
		}
		if got := string(v.Get("Author").Data); got != "Someone" {
			t.Errorf("%s: /Author is %q", c.name, got)
		}
		if keep := v.Get("Keep"); len(keep.List) != 3 {
			t.Errorf("%s: /Keep is %v", c.name, keep)
		}
		if c.name == "a stream" {
			if data, err := f.Decode(v, nil, 0); err != nil || string(data) != "abcd" {
				t.Errorf("%s: the data of the stream is %q, %v", c.name, data, err)
			}
		}
		for num := int64(1); num <= 12; num++ {
			f.Object(num)
		}
		if ws := append(warned(f, saidShort), warned(f, saidLost)...); len(ws) != 0 {
			t.Errorf("%s: said %v, of an object that is closed", c.name, ws)
		}
		// What reads as a header inside the string is still the header
		// of an object, as it was: here of one that is nothing.
		if v := f.Object(9); !v.IsNull() {
			t.Errorf("%s: object 9 is %v", c.name, v)
		}
		if content(t, f, 0) != "BT /F1 12 Tf 72 720 Td (A file read by scanning) Tj ET" {
			t.Errorf("%s: the page is not read", c.name)
		}
	}
}

// An object that closes past the next header and does not end there as
// an object does is damaged, not a string with a header in it: it is
// read as far as the next header, and that is said.
func TestScannedObjectClosedByChance(t *testing.T) {
	for _, c := range []struct{ name, tail, want string }{
		// The hexadecimal string ends at the first > of the dictionary
		// of the next object.
		{"a hex string", "10 0 obj <0102\n11 0 obj << /After 10 0 R >>\nendobj\n", "\x01\x02"},
		// The string ends at the parenthesis of another, and the name
		// follows.
		{"a string", "10 0 obj (never closed\n11 0 obj << /After 10 0 R >>\nendobj\n12 0 obj ) /Name\nendobj\n", "never closed\n"},
	} {
		f, err := Open(noXRef(c.tail), Limits{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := string(f.Object(10).Data); got != c.want {
			t.Errorf("%s: object 10 is %q, want %q", c.name, got, c.want)
		}
		if f.Object(11).Get("After").Kind != syntax.Ref {
			t.Errorf("%s: object 11 is %v", c.name, f.Object(11))
		}
		if ws := warned(f, saidShort); len(ws) != 1 || ws[0].Severity != gofastcore.SeverityInfo || !strings.HasSuffix(ws[0].Message, "(1 objects)") {
			t.Errorf("%s: said %v", c.name, ws)
		}
	}
}

// headerInString is n objects, numbered from 100, that each hold a
// string with a header in it and pad bytes of text after it.
func headerInString(n, pad int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%d 0 obj << /T (see\n7 0 obj there%s) /K %d >>\nendobj\n", 100+i, strings.Repeat(".", pad), i)
	}
	return b.String()
}

// What is parsed past the next header is bounded for the file: twice
// its size, and 4,096 objects. Objects past the bound are read as far
// as the next header, and the file says that the bound left content of
// theirs out (limit.exceeded). Which objects those are depends on the file
// alone: on their order in it, and not on the order they are asked for.
func TestScannedObjectsPastTheBound(t *testing.T) {
	// More objects than are read past the next header.
	const n = pastObjects + 100
	data := noXRef(headerInString(n, 0))
	for _, order := range []string{"forward", "backward"} {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		whole := 0
		for i := range n {
			num := int64(100 + i)
			if order == "backward" {
				num = int64(100 + n - 1 - i)
			}
			v := f.Object(num)
			k, ok := v.Get("K").Integer()
			first := num-100 < pastObjects
			if ok && k == num-100 {
				whole++
			}
			if first != ok {
				t.Fatalf("%s: object %d: /K read %v; the first %d of the file are read whole, and no other", order, num, ok, pastObjects)
			}
			if got := string(v.Get("T").Data); !first && got != "see\n" {
				t.Fatalf("%s: object %d: /T is %q, want it as far as the next header", order, num, got)
			}
		}
		if whole != pastObjects {
			t.Errorf("%s: %d objects read whole, want %d", order, whole, pastObjects)
		}
		ws := warned(f, saidLost)
		if len(ws) != 1 || ws[0].Code != gofastcore.WarnLimitExceeded || ws[0].Severity != gofastcore.SeverityError || !strings.HasSuffix(ws[0].Message, fmt.Sprintf("(%d objects)", 100)) {
			t.Errorf("%s: said %v, want one warning for 100 objects", order, ws)
		}
		if ws := warned(f, saidShort); len(ws) != 0 {
			t.Errorf("%s: also said %v", order, ws)
		}
	}

	// Objects that each open a string and never close it: each is
	// parsed to the end of the file until twice its size was parsed
	// that way, and those after are read as far as the next header
	// without a look further.
	data = noXRef(unclosed(3000, "text"))
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3000 {
		if got := string(f.Object(int64(10 + i)).Data); got != "text\n" {
			t.Fatalf("object %d is %q", 10+i, got)
		}
	}
	short, lost := warned(f, saidShort), warned(f, saidLost)
	if len(short) != 1 || len(lost) != 1 || !strings.HasSuffix(short[0].Message, "(2 objects)") || !strings.HasSuffix(lost[0].Message, "(2997 objects)") {
		t.Errorf("said %v and %v; want 2 objects looked at to the end of the file, and 2997 not", short, lost)
	}
	// The last object ends with the file, as it does in a file read by
	// its cross-reference data: 2 + 2997 + 1.
	if parsed, most := f.rec.scan.parsed.Load(), int64(scanTimes*len(data)); parsed > most {
		t.Errorf("a file of %d bytes, and %d bytes parsed; want at most %d", len(data), parsed, most)
	}
}

// A file with more headers than are kept: where the next header is, is
// found by searching the file from the object, and what is read is the
// same.
func TestScanWithMoreHeadersThanKept(t *testing.T) {
	var b strings.Builder
	n := headsKept(0) + 5000
	for i := range n {
		fmt.Fprintf(&b, "%d 0 obj %d\nendobj\n", 10+i, i)
	}
	b.WriteString("9 0 obj (never closed\n8 0 obj << /Title (as written in\n7 0 obj of the old file) /Author (Someone) >>\nendobj\n6 0 obj (the last)\nendobj\n")
	b.WriteString(strings.Repeat("trailer(", 2000))
	data := noXRef(b.String())
	if most := headsKept(len(data)); n <= most {
		t.Fatalf("%d headers, and %d are kept: the test needs more", n, most)
	}
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	s := &f.rec.scan
	if got, want := len(s.small), headsKept(len(data)); got != want || cap(s.small) != want || s.large != nil || s.all {
		t.Errorf("%d headers kept with room for %d, want %d", got, cap(s.small), want)
	}
	for _, i := range []int{0, 1, headsKept(len(data)) - 1, headsKept(len(data)), headsKept(len(data)) + 1, n - 1} {
		if got, ok := f.Object(int64(10 + i)).Integer(); !ok || got != int64(i) {
			t.Errorf("object %d is %v", 10+i, f.Object(int64(10+i)))
		}
	}
	if got := string(f.Object(9).Data); got != "never closed\n" {
		t.Errorf("object 9 is %q", got)
	}
	if v := f.Object(8); string(v.Get("Author").Data) != "Someone" || string(v.Get("Title").Data) != "as written in\n7 0 obj of the old file" {
		t.Errorf("object 8 is %v", v)
	}
	if got := string(f.Object(6).Data); got != "the last" {
		t.Errorf("object 6 is %q", got)
	}
	for i := range n {
		f.Object(int64(10 + i))
	}
	// Every object past those kept is searched for once as it is read,
	// and the trailers together once.
	if got, most := s.searched.Load(), int64(3*len(data)); got > most {
		t.Errorf("%d bytes searched for headers in a file of %d, want at most %d", got, len(data), most)
	}
	if parsed, most := s.parsed.Load(), int64(scanTimes*len(data)); parsed > most {
		t.Errorf("a file of %d bytes, and %d bytes parsed; want at most %d", len(data), parsed, most)
	}
}
