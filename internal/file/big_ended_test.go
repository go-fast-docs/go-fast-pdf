// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// A reader whose reading is given up changes nothing for the next reader of
// the same file. It can end wherever it is asked, also at the turn to parse a
// big object: where the object is looked at to see whether it closes
// (File.closes), that was taken for an object that does, and the next reader
// was given it cut at what reads as a header inside it, without a warning.
//
// The first reader ends at each question in turn, and the next one must read
// every object, and be told of it, as from a file that no one read before.
func TestEndedReaderOfBigObjects(t *testing.T) {
	fewBig(t)
	zeros := strings.Repeat("0 ", bigLen)
	// Each holds what reads as the header of an object, in a string after
	// more values than are parsed without the turn.
	inString := func(id int) string { return fmt.Sprintf("[%s(a\n50 0 obj\nb) 1 2 (array %d)]", zeros, id) }
	noTable := func(data []byte) []byte { return data[:strings.LastIndex(string(data), "startxref")] }
	tree := doc(func(b *pdftest.Builder) { b.ObjStm = true }, "BT ET")
	tree.Update()
	addNumberTree(tree, map[int]string{
		11: leafOf("[0 9]", "0 "+longArray(100, bigLen)+" 1 "+longArray(101, 600)),
		12: leafOf("[10 19]", "10 "+longArray(110, bigLen)+" 11 "+longArray(111, 600)),
	})
	for _, c := range []struct {
		name   string
		data   []byte
		closes bool // the file has objects that closes looks at
	}{
		{"by scanning, closed past a header", noTable(bigFile(false, inString(10), inString(11), bigArray(12, bigLen))), true},
		{"by scanning, never closed", noTable(bigFile(false, "["+zeros+"(a", inString(11))), true},
		{"by scanning, packed", noTable(bigFile(true, bigArray(10, bigLen), bigArray(11, bigLen))), false},
		{"by the table", bigFile(false, inString(10), "["+zeros+"(a", bigArray(12, bigLen)), false},
		{"packed", bigFile(true, bigArray(10, bigLen), bigArray(11, bigLen)), false},
		{"a number tree", tree.Bytes(), false},
	} {
		open := func() (*File, *NumberTree) {
			f, err := Open(c.data, small)
			if err != nil {
				t.Fatal(err)
			}
			return f, &NumberTree{Root: syntax.Value{Kind: syntax.Ref, N: 10}}
		}
		type result struct{ values, said string }
		// The object asked for last in the file comes first: closes looks at
		// those before it for it.
		read := func(f *File, tree *NumberTree, stop Stopper) (r result, ended bool) {
			v := f.View()
			v.StopBy(stop)
			var values []syntax.Value
			for n := int64(12); n >= 10; n-- {
				values = append(values, v.Object(n))
			}
			if c.name == "a number tree" {
				for _, key := range []int64{0, 11} {
					values = append(values, tree.Find(v, key))
				}
			}
			if v.GaveUp() {
				return r, true // thrown away
			}
			v.Apply()
			return result{briefs(values), fmt.Sprint(f.Warnings())}, false
		}
		f, tr := open()
		goOn := stopFunc(func() error { return nil })
		want, _ := read(f, tr, goOn)
		left, closed := f.rec.scan.past.left, len(f.rec.scan.past.closed)
		if c.closes != f.rec.scan.past.started {
			t.Fatalf("%s: closes looked at objects: %v", c.name, !c.closes)
		}
		ends := 0
		for ; ; ends++ {
			f, tr := open()
			asked := 0
			if _, ended := read(f, tr, stopFunc(func() error {
				if asked++; asked > ends {
					return errors.New("ended")
				}
				return nil
			})); !ended {
				break
			}
			got, ended := read(f, tr, goOn)
			if ended || got != want {
				t.Errorf("%s: after a reader that ended at question %d, the next one gets %s and is told %q; want %s, %q",
					c.name, ends+1, got.values, got.said, want.values, want.said)
			}
			if p := &f.rec.scan.past; p.left != left || len(p.closed) != closed {
				t.Errorf("%s: after a reader that ended at question %d, %d bytes are left to look further and %d objects close; want %d, %d",
					c.name, ends+1, p.left, len(p.closed), left, closed)
			}
		}
		if ends < 5 {
			t.Errorf("%s: the reader was asked %d times: the test shows nothing", c.name, ends)
		}
	}
}

// briefs is the kind and the length of each value, and its last element.
func briefs(values []syntax.Value) string {
	var s []string
	for _, v := range values {
		last := ""
		if n := len(v.List); n > 0 {
			last = fmt.Sprintf(" to %s %q", v.List[n-1].Kind, v.List[n-1].Data)
		}
		s = append(s, fmt.Sprintf("%s of %d%s", v.Kind, len(v.List), last))
	}
	return strings.Join(s, ", ")
}
