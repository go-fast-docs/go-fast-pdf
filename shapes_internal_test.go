// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// shape is a file as ordinary programs write a long document: its
// objects in object streams of a hundred, the content of its pages
// apart. A page has two columns, for the order of the structure tree is
// looked up only where it can differ from that of the page.
type shape struct {
	pages []string // the entries of each page
	objs  []string // objects from number 10 on
	cat   string   // the entries of the catalog
}

// add adds an object, and returns its number.
func (s *shape) add(obj string) int {
	s.objs = append(s.objs, obj)
	return 9 + len(s.objs)
}

// page returns the number of page i, from 0, of a shape to which n
// objects are added.
func (s *shape) page(n, i int) int { return 10 + n + i }

func refsTo(nums []int) string {
	var b strings.Builder
	for _, n := range nums {
		fmt.Fprintf(&b, "%d 0 R ", n)
	}
	return b.String()
}

func (s *shape) write() []byte {
	const perStream = 100
	var b bytes.Buffer
	size := 10 + len(s.objs) + len(s.pages)
	contents := size
	size += len(s.pages)
	rows := map[int][3]int{}
	type packed struct {
		num  int
		text string
	}
	all := []packed{{1, "<</Type/Catalog/Pages 2 0 R" + s.cat + ">>"}}
	var kids []int
	for i := range s.pages {
		kids = append(kids, s.page(len(s.objs), i))
	}
	all = append(all, packed{2, fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]/MediaBox[0 0 612 792]>>", len(s.pages), refsTo(kids))},
		packed{3, "<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>"})
	for i, o := range s.objs {
		all = append(all, packed{10 + i, o})
	}
	for i, p := range s.pages {
		all = append(all, packed{kids[i], fmt.Sprintf("<</Type/Page/Parent 2 0 R/Resources<</Font<</F1 3 0 R>>>>/Contents %d 0 R%s>>", contents+i, p)})
	}
	b.WriteString("%PDF-1.7\n")
	stream := func(num int, dict, data string) {
		rows[num] = [3]int{1, b.Len(), 0}
		fmt.Fprintf(&b, "%d 0 obj\n", num)
		flateStream(&b, dict, data)
	}
	for i := range s.pages {
		var c strings.Builder
		for k := range 20 {
			fmt.Fprintf(&c, "/P <</MCID %d>> BDC BT /F1 9 Tf %d %d Td (Line %d of page %d, with some words) Tj ET EMC\n", k, 40+270*(k/10), 760-72*(k%10), k, i+1)
		}
		stream(contents+i, "", c.String())
	}
	for at := 0; at < len(all); at += perStream {
		var head, body strings.Builder
		some := all[at:min(at+perStream, len(all))]
		for i, o := range some {
			fmt.Fprintf(&head, "%d %d ", o.num, body.Len())
			body.WriteString(o.text + "\n")
			rows[o.num] = [3]int{2, size, i}
		}
		stream(size, fmt.Sprintf("/Type/ObjStm/N %d/First %d", len(some), head.Len()), head.String()+body.String())
		size++
	}
	at := b.Len()
	rows[size] = [3]int{1, at, 0}
	var raw strings.Builder
	for k := range size + 1 {
		r := rows[k]
		raw.Write([]byte{byte(r[0]), byte(r[1] >> 24), byte(r[1] >> 16), byte(r[1] >> 8), byte(r[1]), byte(r[2])})
	}
	fmt.Fprintf(&b, "%d 0 obj\n", size)
	flateStream(&b, fmt.Sprintf("/Type/XRef/Size %d/W[1 4 1]/Root 1 0 R", size+1), raw.String())
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", at)
	return b.Bytes()
}

// outlined has an outline of entries that each name a destination of a
// name tree with per names in a leaf (all in its root for 0), and links
// on each page to such names.
func outlined(pages, entries, per, links int) *shape {
	s := &shape{}
	nodes := 1
	if per > 0 {
		nodes = 1 + (entries+per-1)/per
	}
	n := 1 + entries + nodes // the objects that are added here
	root := 10
	items := make([]string, entries)
	for i := range items {
		items[i] = fmt.Sprintf("<</Title(Section %d)/Parent %d 0 R/Dest(sec%06d)", i+1, root, i)
		if i+1 < entries {
			items[i] += fmt.Sprintf("/Next %d 0 R", root+2+i)
		}
		items[i] += ">>"
	}
	s.add(fmt.Sprintf("<</Type/Outlines/First %d 0 R/Last %d 0 R/Count %d>>", root+1, root+entries, entries))
	for _, it := range items {
		s.add(it)
	}
	names := func(a, b int) string {
		var t strings.Builder
		for i := a; i < b; i++ {
			fmt.Fprintf(&t, "(sec%06d)[%d 0 R/XYZ 40 700 0]", i, s.page(n, i*pages/entries))
		}
		return t.String()
	}
	tree := 0
	if per == 0 {
		tree = s.add("<</Names[" + names(0, entries) + "]>>")
	} else {
		var leaves []int
		for a := 0; a < entries; a += per {
			b := min(a+per, entries)
			leaves = append(leaves, s.add(fmt.Sprintf("<</Limits[(sec%06d)(sec%06d)]/Names[%s]>>", a, b-1, names(a, b))))
		}
		tree = s.add("<</Kids[" + refsTo(leaves) + "]>>")
	}
	s.cat = fmt.Sprintf("/Outlines %d 0 R/Names<</Dests %d 0 R>>", root, tree)
	for p := range pages {
		var an strings.Builder
		for i := range links {
			fmt.Fprintf(&an, "<</Type/Annot/Subtype/Link/Rect[40 %d 300 %d]/Dest(sec%06d)>>", 755-72*i, 770-72*i, (p*7919+i*104729)%entries)
		}
		s.pages = append(s.pages, "/Annots["+an.String()+"]")
	}
	return s
}

// Long documents as programs write them look up the same objects again
// and again: the node of a name tree for every entry of the outline and
// every link, the parent of an element for each of its kids, the field
// above each widget. They are read whole: a bound on what reading the
// objects takes cut them.
func TestLongDocumentsAreReadWhole(t *testing.T) {
	outline := func(name string, pages, entries, per, links int) (string, *shape, func(t *testing.T, doc *gofastcore.Document)) {
		return name, outlined(pages, entries, per, links), func(t *testing.T, doc *gofastcore.Document) {
			if len(doc.Outline) != entries {
				t.Errorf("the outline has %d entries of %d", len(doc.Outline), entries)
			}
			for i, it := range doc.Outline {
				if want := 1 + i*pages/entries; it.Part != want {
					t.Fatalf("entry %d leads to part %d; want %d", i, it.Part, want)
				}
			}
			got := 0
			for _, p := range doc.Parts {
				for _, b := range p.Blocks {
					for _, s := range b.Spans {
						if s.Href != "" {
							got++
						}
					}
				}
			}
			if got < pages*links {
				t.Errorf("%d links of %d", got, pages*links)
			}
		}
	}
	// An outline over one node of names, with attached files and a form
	// field besides.
	withFiles := func(name string, pages, entries, per int) (string, *shape, func(t *testing.T, doc *gofastcore.Document)) {
		_, s, check := outline(name, pages, entries, per, 0)
		var n string
		// What is added is in the catalog itself, for the names have the
		// numbers of the pages. The files are the content of page 1.
		content := 10 + len(s.objs) + len(s.pages)
		for i := range 3 {
			n += fmt.Sprintf("(a%d)<</Type/Filespec/F(a%d.txt)/EF<</F %d 0 R>>>>", i, i, content)
		}
		s.cat = strings.Replace(s.cat, "/Names<<", "/Names<</EmbeddedFiles<</Names["+n+"]>>/JavaScript<</Names[(s)<</S/JavaScript/JS(app.alert\\(1\\))>>]>>", 1) +
			"/AcroForm<</Fields[<</FT/Tx/T(total)/V(stored value 42)>>]>>"
		return name, s, func(t *testing.T, doc *gofastcore.Document) {
			check(t, doc)
			if len(doc.Children) != 3 {
				t.Errorf("%d attached files of 3", len(doc.Children))
			}
			if last := doc.Parts[len(doc.Parts)-1]; last.Kind != gofastcore.PartStored || !strings.Contains(fmt.Sprint(last.Blocks), "stored value 42") {
				t.Error("the form field is not read")
			}
		}
	}
	// Elements of per paragraphs each, as a tagged document has them.
	tagged := func(name string, pages, per int) (string, *shape, func(t *testing.T, doc *gofastcore.Document)) {
		s := &shape{}
		const lines = 20
		total := pages * lines
		sects := (total + per - 1) / per
		n := total + sects + pages + 3
		first := 10
		sect, arr := first+total, first+total+sects
		root := arr + pages
		for i := range total {
			s.add(fmt.Sprintf("<</Type/StructElem/S/P/P %d 0 R/Pg %d 0 R/K %d>>", sect+i/per, s.page(n, i/lines), i%lines))
		}
		run := func(a, b int) string {
			var nums []int
			for ; a < b; a++ {
				nums = append(nums, a)
			}
			return refsTo(nums)
		}
		for i := range sects {
			s.add(fmt.Sprintf("<</Type/StructElem/S/Sect/P %d 0 R/K[%s]>>", root, run(first+i*per, first+min((i+1)*per, total))))
		}
		var nums strings.Builder
		for p := range pages {
			s.add("[" + run(first+p*lines, first+(p+1)*lines) + "]")
			fmt.Fprintf(&nums, "%d %d 0 R ", p, arr+p)
			s.pages = append(s.pages, fmt.Sprintf("/StructParents %d", p))
		}
		s.add(fmt.Sprintf("<</Type/StructElem/S/Document/P %d 0 R/K[%s]>>", root+1, run(sect, sect+sects)))
		s.add(fmt.Sprintf("<</Type/StructTreeRoot/K %d 0 R/ParentTree %d 0 R>>", root, root+2))
		s.add("<</Nums[" + nums.String() + "]>>")
		s.cat = fmt.Sprintf("/StructTreeRoot %d 0 R/MarkInfo<</Marked true>>", root+1)
		return name, s, func(t *testing.T, doc *gofastcore.Document) {
			got := 0
			for _, p := range doc.Parts {
				for _, b := range p.Blocks {
					got += strings.Count(b.Text, "Line ")
				}
			}
			if got != total {
				t.Errorf("%d lines of %d", got, total)
			}
		}
	}
	// A form whose fields are all under one.
	form := func(name string, pages, perPage int) (string, *shape, func(t *testing.T, doc *gofastcore.Document)) {
		s := &shape{}
		total := pages * perPage
		var all []int
		for p := range pages {
			var an []int
			for i := range perPage {
				an = append(an, s.add(fmt.Sprintf("<</Type/Annot/Subtype/Widget/FT/Tx/T(C%d)/V(value%d)/F 4/Parent %d 0 R/Rect[%d %d %d %d]>>",
					len(all)+i, len(all)+i, 10+total, 20+55*(i%10), 300-20*(i/10), 70+55*(i%10), 315-20*(i/10))))
			}
			all = append(all, an...)
			s.pages = append(s.pages, fmt.Sprintf("/StructParents %d/Annots[%s]", p, refsTo(an)))
		}
		s.add("<</T(Table)/Kids[" + refsTo(all) + "]>>")
		s.cat = fmt.Sprintf("/AcroForm<</Fields[%d 0 R]>>", 10+total)
		return name, s, func(t *testing.T, doc *gofastcore.Document) {
			got := strings.Count(fmt.Sprint(doc.Parts), "value")
			if got < total {
				t.Errorf("%d fields of %d", got, total)
			}
		}
	}

	child := func(_ context.Context, name, _ string, r io.ReaderAt, size int64, _ *gofastcore.Options) (*gofastcore.Document, error) {
		doc := gofastcore.New("txt")
		doc.Source.Name, doc.Source.Size = name, size
		return doc, nil
	}
	run := func(name string, s *shape, check func(t *testing.T, doc *gofastcore.Document)) {
		t.Run(name, func(t *testing.T) {
			data := s.write()
			for _, workers := range []int{1, 4} {
				if workers == 1 && pdftest.RaceEnabled {
					continue
				}
				doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers, Spans: true, Child: child})
				if err != nil {
					t.Fatal(err)
				}
				pages := 0
				for _, p := range doc.Parts {
					if p.Kind != gofastcore.PartStored {
						pages++
					}
				}
				if pages != len(s.pages) {
					t.Errorf("%d workers: %d pages of %d", workers, pages, len(s.pages))
				}
				for _, w := range doc.Warnings {
					if w.Code == gofastcore.WarnLimitExceeded {
						t.Errorf("%d workers: %s", workers, w.Message)
					}
				}
				check(t, doc)
			}
		})
	}
	run(outline("names in one node", 1000, 2000, 0, 0))
	run(outline("names in one node, linked", 300, 3000, 0, 5))
	run(outline("names in leaves", 500, 5000, 64, 10))
	run(outline("names in long leaves", 300, 6000, 1000, 5))
	run(withFiles("attached files", 300, 2000, 0))
	run(withFiles("20,000 entries", 1000, 20000, 1000))
	run(tagged("short sections", 400, 50))
	run(tagged("sections of 800", 800, 800))
	run(tagged("long sections", 300, 3000))
	run(tagged("one section", 400, 1<<20))
	run(form("form", 60, 100))
	run(form("form of 800 fields", 8, 100))
}
