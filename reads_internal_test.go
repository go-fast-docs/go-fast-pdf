// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// packedPages is a file of pages with everything in one compressed
// object stream: objects from 10 on as given, each at the place in the
// stream's body where it is written, and pages that have the entries.
func packedPages(pages int, entries string, objects ...string) []byte {
	return packedPagesWith(pages, func(int) string { return entries }, objects...)
}

// packedPagesWith is packedPages with entries of its own for each page.
func packedPagesWith(pages int, entries func(int) string, objects ...string) []byte {
	var b, head, body bytes.Buffer
	n, size := 0, 10+len(objects)+pages+2
	rows := make([][3]int, size)
	obj := func(k int, s string) {
		fmt.Fprintf(&head, "%d %d ", k, body.Len())
		body.WriteString(s + " ")
		rows[k] = [3]int{2, size - 2, n}
		n++
	}
	var kids strings.Builder
	first := 10 + len(objects)
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", first+i)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] >>", kids.String(), pages))
	for i := range pages {
		obj(first+i, "<</Type/Page/Parent 2 0 R"+entries(i)+">>")
	}
	for i, s := range objects {
		obj(10+i, s)
	}
	b.WriteString("%PDF-1.7\n")
	rows[size-2] = [3]int{1, b.Len(), 0}
	fmt.Fprintf(&b, "%d 0 obj\n", size-2)
	flateStream(&b, fmt.Sprintf("/Type /ObjStm /N %d /First %d", n, head.Len()), head.String()+body.String())
	at := b.Len()
	rows[size-1] = [3]int{1, at, 0}
	var raw []byte
	for _, r := range rows {
		raw = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint32(append(raw, byte(r[0])), uint32(r[1])), uint16(r[2]))
	}
	fmt.Fprintf(&b, "%d 0 obj\n", size-1)
	flateStream(&b, fmt.Sprintf("/Type /XRef /Size %d /W [1 4 2] /Root 1 0 R", size), string(raw))
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", at)
	return b.Bytes()
}

// flateStream writes a stream object after its header.
func flateStream(b *bytes.Buffer, dict, data string) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	io.WriteString(w, data)
	w.Close()
	fmt.Fprintf(b, "<< %s /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj\n", dict, z.Len(), z.Bytes())
}

// endsAfter is a context that ends when its error has been asked for n
// times.
type endsAfter struct {
	context.Context
	end  func()
	left atomic.Int64
}

func endAfter(n int64) *endsAfter {
	ctx, cancel := context.WithCancel(context.Background())
	c := &endsAfter{Context: ctx, end: cancel}
	c.left.Store(n)
	return c
}

func (c *endsAfter) Err() error {
	if c.left.Add(-1) <= 0 {
		c.end()
		return context.Canceled
	}
	return c.Context.Err()
}

// A deadline ends the reading wherever it comes, in what the document
// says about itself (its outline, destinations, fields, labels, attached
// files and structure) as in the pages, and nothing of a reading that was
// ended is kept: the next one of the same file gives all of it.
func TestDeadlineEndsEveryReading(t *testing.T) {
	s := outlined(6, 40, 8, 3)
	content := 10 + len(s.objs) + len(s.pages)
	s.cat = strings.Replace(s.cat, "/Names<<", fmt.Sprintf("/Names<</EmbeddedFiles<</Names[(a)<</Type/Filespec/F(a.txt)/EF<</F %d 0 R>>>>]>>", content), 1) +
		"/AcroForm<</Fields[<</FT/Tx/T(total)/V(stored value 42)>>]>>/PageLabels<</Nums[0<</S/r>>3<</S/D>>]>>"
	for _, c := range []struct {
		name  string
		data  []byte
		holds []string
	}{
		{"described", s.write(), []string{"stored value 42", "a.txt", "Section 40", `"iii"`}},
		{"structured", structured().write(), []string{`"table"`, "A note in a layer"}},
	} {
		read := func(f *File, ctx context.Context) (string, error) {
			doc, err := f.Document(ctx)
			if err != nil {
				if doc != nil || err != context.Canceled {
					t.Errorf("%s: a reading that was ended gives %v, %v", c.name, doc, err)
				}
				return "", err
			}
			b, err := json.Marshal(doc)
			return string(b), err
		}
		open := func() *File {
			f, err := OpenBytes(c.data, &gofastcore.Options{Workers: 1, Spans: true})
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
		want, err := read(open(), context.Background())
		for _, held := range c.holds {
			if err != nil || !strings.Contains(want, held) {
				t.Fatalf("%s: %v: no %s in %.2000s", c.name, err, held, want)
			}
		}
		ctx := endAfter(1 << 40)
		if _, err := read(open(), ctx); err != nil {
			t.Fatal(err)
		}
		all := 1<<40 - ctx.left.Load()
		for n := int64(1); n < all; n++ {
			f, ctx := open(), endAfter(n)
			if _, err := read(f, ctx); err == nil || ctx.left.Load() < -10 {
				t.Errorf("%s: ended at %d: %v, and asked %d times after", c.name, n, err, -ctx.left.Load())
			}
			if n < 50 && c.name == "described" && f.desc.dests != nil {
				t.Errorf("%s: ended at %d: what the document says of itself was read again without the context", c.name, n)
			}
			if got, err := read(f, context.Background()); err != nil || got != want {
				t.Errorf("%s: ended at %d of %d: the next reading gives %d bytes of %d, %v", c.name, n, all, len(got), len(want), err)
			}
		}
	}
}

// So is where the content of an element stands among its kids.
func TestContentMapGivenUpIsNotKept(t *testing.T) {
	f, err := OpenBytes(structured().write(), nil)
	if err != nil {
		t.Fatal(err)
	}
	s, v := f.describe().structure, f.f.View()
	el := f.f.Object(72)
	list := el.Get("K").List
	v.StopBy(endAfter(1))
	s.on(v).contentMap(72, el, list)
	got := 0
	for _, at := range s.on(f.f.View()).contentMap(72, el, list) {
		got += len(at)
	}
	if !v.GaveUp() || got != len(list) {
		t.Errorf("given up: %v; the next reading has %d contents of %d", v.GaveUp(), got, len(list))
	}
}

// What a file that stays open holds of the objects it read is bounded
// with their strings: 100 objects of one string of 1 MB, in a file of 3
// KB, held 100 MB.
func TestObjectsHeldByAnOpenFileAreBounded(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("the memory of one worker, which the race detector changes")
	}
	const n, long = 60, 1 << 20
	objects := make([]string, n)
	var annots strings.Builder
	for i := range objects {
		objects[i] = `(\(`
		fmt.Fprintf(&annots, "%d 0 R ", 10+i)
	}
	objects[n-1] += strings.Repeat("a", long)
	data := packedPages(1, "/Annots ["+annots.String()+"]", objects...)
	live := func() int64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := live()
	f, err := OpenBytes(data, &gofastcore.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for range 2 {
		if _, err := f.Document(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// 4 MB of objects, 16 MB of those read again, and the stream.
	if got := live() - before; got > 24<<20 {
		t.Errorf("the open file holds %d MB of %d objects", got>>20, n)
	}
	runtime.KeepAlive(f)
}

// structured is a shape of three pages whose structure tree has a table
// over the first two, and one element with all the content of the third
// and more. Its names are out of order, some are in a dictionary, and it
// has settings for layers.
func structured() *shape {
	const root, table, para = 10, 11, 72
	const names, old, mcr, layers, layer = para + 1, para + 2, para + 3, para + 4, para + 5
	const n = layer - root + 1 // objects
	s := &shape{}
	run := func(a, b int) string {
		var nums []int
		for ; a < b; a++ {
			nums = append(nums, a)
		}
		return refsTo(nums)
	}
	const rows, cells = table + 1, table + 21
	s.add(fmt.Sprintf("<</Type/StructTreeRoot/K[%d 0 R %d 0 R]/ParentTree<</Nums[0[%s]1[%s]2[%s]]>>>>", table, para,
		run(cells, cells+20), run(cells+20, cells+40), strings.Repeat(fmt.Sprintf("%d 0 R ", para), 20)))
	s.add(fmt.Sprintf("<</Type/StructElem/S/Table/P %d 0 R/K[%s]>>", root, run(rows, rows+20)))
	for i := range 20 {
		s.add(fmt.Sprintf("<</Type/StructElem/S/TR/P %d 0 R/K[%d 0 R %d 0 R]>>", table, cells+i/10*20+i%10, cells+i/10*20+i%10+10))
	}
	for i := range 40 {
		s.add(fmt.Sprintf("<</Type/StructElem/S/TD/P %d 0 R/Pg %d 0 R/K %d>>", rows+i/20*10+i%10, s.page(n, i/20), i%20))
	}
	s.add(fmt.Sprintf("<</Type/StructElem/S/P/P %d 0 R/Pg %d 0 R/K[0 %d 0 R%s]>>", root, s.page(n, 2), mcr,
		strings.Repeat(" 1 11 2 12 3 13 4 14 5 15 6 16 7 17 8 18 9 19", manyContents/16))) // line by line, over the columns
	s.add(fmt.Sprintf("<</Names[(z)[%d 0 R/Fit](b)[%d 0 R/Fit](a)[%d 0 R/XYZ 40 700 0]]>>", s.page(n, 2), s.page(n, 1), s.page(n, 0)))
	s.add(fmt.Sprintf("<</old[%d 0 R/Fit]>>", s.page(n, 1)))
	s.add("<</Type/MCR/MCID 10>>")
	s.add("<</BaseState/OFF/ON[]>>")
	s.add("<</Type/OCG/Name(Notes)>>")
	s.cat = fmt.Sprintf("/StructTreeRoot %d 0 R/MarkInfo<</Marked true>>/OCProperties<</OCGs[]/D %d 0 R>>/Names<</Dests %d 0 R>>/Dests %d 0 R", root, layers, names, old)
	for i := range 3 {
		an := fmt.Sprintf("<</Type/Annot/Subtype/FreeText/Contents(A note in a layer)/Rect[40 10 300 30]/OC %d 0 R>>", layer)
		for k, name := range []string{"(a)", "/old", "(z)"} {
			an += fmt.Sprintf("<</Type/Annot/Subtype/Link/Rect[40 %d 300 %d]/Dest%s>>", 755-72*k, 770-72*k, name)
		}
		s.pages = append(s.pages, fmt.Sprintf("/StructParents %d/Annots[%s]", i, an))
	}
	return s
}

// A page that was given up leaves nothing that another page then reads:
// the fonts, the layers, the names and the tables that are read once for
// all the pages are read again.
func TestPageGivenUpLeavesNothing(t *testing.T) {
	data := structured().write()
	whole := func(f *File) string {
		doc, err := f.Document(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(doc)
		return string(b)
	}
	open := func() *File {
		f, err := OpenBytes(data, &gofastcore.Options{Workers: 1, Spans: true})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	all := whole(open())
	if !strings.Contains(all, `"table"`) || strings.Count(all, `"href"`) < 9 || strings.Count(all, "Line ") < 60 {
		t.Fatalf("the document is not the one meant: %.600s", all)
	}
	for page := range 3 {
		for n, last := int64(1), int64(2); n < last; n++ {
			f := open()
			ctx := endAfter(n)
			v, out := f.f.View(), new(pageOut)
			v.StopBy(ctx)
			d := f.describe()
			f.e.page(out, v, &f.pages[page], &f.opts, want{dests: d.dests, structure: d.structure}, new(workState))
			if v.GaveUp() {
				last = n + 2
			}
			if got := whole(f); got != all {
				t.Fatalf("page %d given up at %d: the document is another", page+1, n)
			}
			if n > 10000 {
				t.Fatal("no end")
			}
		}
	}
}

// A page whose reading was given up while its images were read is not
// handed on: they are read through its view when the page itself is done.
func TestPageGivenUpAtItsImagesIsNotWhole(t *testing.T) {
	f, err := OpenBytes(structured().write(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, st := f.begin(context.Background())
	defer st.end()
	for _, ended := range []bool{false, true} {
		out := f.readPage(0, want{}, nil)
		if ended {
			out.view.StopBy(endAfter(1))
		}
		out.view.Object(3)
		if whole := st.finish(&out); whole == ended {
			t.Errorf("ended: %v, and the page is whole: %v", ended, whole)
		}
	}
}

// The prefix of a page label is held to the length of other names, and
// what was cut of it is not kept: 600 of 1 MiB each, in a file of 9 KB,
// were all held.
func TestLabelPrefixesAreHeldToALength(t *testing.T) {
	long := strings.Repeat("a", maxNameBytes+500)
	f, err := OpenBytes(packedPages(1, ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := clipName(f.f, long); got != long[:maxNameBytes] || unsafe.StringData(got) == unsafe.StringData(long) {
		t.Errorf("a name of %d bytes is cut to %d, of the same memory: %v", len(long), len(got), unsafe.StringData(got) == unsafe.StringData(long))
	}
	p := syntax.NewParser([]byte("<</Nums[0<</S/D/P("+long+")>>]>>"), 0, 10)
	tree, err := p.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pageLabels(f.f, tree, nil)(1), long[:maxNameBytes]+"2"; got != want {
		t.Errorf("the label has %d bytes; want %d", len(got), len(want))
	}
}
