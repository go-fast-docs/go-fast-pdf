// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"maps"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// Document type declarations.
//
// The parts of a document are read with Markup (scanOptions and the
// options of the other parts): the scanner hands comments, processing
// instructions and document type declarations over as tokens, which
// next passes over. Without Markup the scanner passed over the first two
// itself, and what it reads of a part with no document type declaration
// is the same either way: the same tokens, offsets and counts
// (TestMarkupSame). But it stopped at a declaration with an internal
// subset, one inside the root element or a second one (xmlscan.ErrDTD),
// and what followed was not read: the rest of a page, with
// input.stream_damaged, and the whole document where the part was one it
// is not read without.
//
// Passed over as a token, a declaration is not acted on: the scanner
// declares nothing by it, expands no entity but the five of XML (Resolve
// is nil) and fetches nothing. A reference to an entity it declares is
// kept as written and counted as one to an entity not declared
// (xmlscan.RuleEntity), and one out of place is counted as such
// (xmlscan.RuleDoctype), in what the scanner read past that breaks a
// rule of XML. One with an internal subset is counted to its part
// (PageInfo.Doctypes, Document.Doctypes), so that the document can say
// that what it declares was not read. Inside an element that the reader
// passes over unread (skip), it is passed over with the rest of the
// element, as everything in it is, and not counted.

// next returns the next token of s that is not a comment, a processing
// instruction or a document type declaration: it passes over those, as
// the scanner does without Markup. A document type declaration with an
// internal subset is counted in *seen, to part.
//
// The scanner reads the text of such a token, and the target of a
// processing instruction, only to make the token: it counts their bytes
// that are part of no character, read as U+FFFD (Stats.InvalidUTF8),
// which it does not count without Markup, where it passes over them.
// Nothing of them is read here, and those bytes are not counted: the
// count is what it was before the token.
//
// Most loops of the reader of a page write next out in place, as
//
//	inv := r.s.Stats.InvalidUTF8
//	k := r.s.Next()
//	if k > xmlscan.Text {
//		k = r.markup(inv)
//	}
//
// as a call to next for each token costs about a third of a percent of
// the instructions of reading the XPS files of the shared corpus, and
// next, with its two calls, is too large for the compiler to inline.
func next(s *xmlscan.Scanner, part string, seen *Doctypes) xmlscan.Kind {
	invalid := s.Stats.InvalidUTF8
	if k := s.Next(); k <= xmlscan.Text {
		return k
	}
	return nextMarkup(s, part, seen, invalid)
}

// nextMarkup is next where the current token is not a start tag, an end
// tag or text, read with Stats.InvalidUTF8 at invalid before it.
func nextMarkup(s *xmlscan.Scanner, part string, seen *Doctypes, invalid int) xmlscan.Kind {
	for k := s.Kind(); ; k = s.Next() {
		switch k {
		case xmlscan.Comment, xmlscan.PI:
		case xmlscan.Doctype:
			if xmlscan.InternalSubset(s.Text()) {
				at, _ := s.Span()
				seen.note(part, at)
			}
		default:
			return k
		}
		s.Stats.InvalidUTF8 = invalid
	}
}

// appendText reads to the end of the element whose start tag is current
// and appends the text in it, at any depth, to dst, as
// Scanner.AppendText does, but by next: what it passes over is noted as
// next notes it.
func appendText(s *xmlscan.Scanner, dst []byte, part string, seen *Doctypes) []byte {
	for depth := s.Depth(); s.Depth() >= depth; {
		switch next(s, part, seen) {
		case xmlscan.Text:
			dst = append(dst, s.Text()...)
		case xmlscan.EOF:
			return dst
		}
	}
	return dst
}

// skip passes over the element whose start tag is current, to its end
// (Scanner.Skip): nothing in it is read, and nothing in it is counted.
// The scanner keeps from counting what breaks a rule of XML there, and
// does not decode its text and attribute values; here the bytes it reads
// as U+FFFD in it are not counted either (Stats.InvalidUTF8): those of
// the names of the elements in it, and, with Markup, those of the text
// of its comments and processing instructions, which it makes tokens of.
func skip(s *xmlscan.Scanner) bool {
	invalid := s.Stats.InvalidUTF8
	ok := s.Skip()
	s.Stats.InvalidUTF8 = invalid
	return ok
}

// Doctypes counts the document type declarations with an internal subset
// passed over in parts, by part. What is kept of a part is one count,
// however many declarations it holds: a place kept for each made a part
// of declarations of 16 bytes each cost some 370 bytes of memory for
// each.
//
// A part can be read more than once, by one page or by several that
// share it, and its declarations count once: a declaration is counted
// when it lies after every declaration of its part counted so far (N,
// Last), and of two counts of a part made apart, the one that reached
// further stands (Merge). A part is read from its start each time, so
// that is each declaration once.
type Doctypes map[string]DoctypeCount

// Externals counts the elements that name a resource outside the
// package, by part, in the same way: an element is met where its part
// is read, in the order of the part, so one that lies after every
// element of its part counted so far is a new one. Each was kept as a
// place of its own, in a list on the page and a set on the document,
// with no bound.
type Externals = Doctypes

// DoctypeCount is how many document type declarations with an internal
// subset were passed over in a part, and the offset of the last of them.
type DoctypeCount struct {
	N    int
	Last int64
}

// note counts the declaration at offset at of part.
func (d *Doctypes) note(part string, at int64) {
	c, ok := (*d)[part]
	if ok && at <= c.Last {
		return // counted when the part was read before
	}
	if *d == nil {
		*d = Doctypes{}
	}
	(*d)[part] = DoctypeCount{N: c.N + 1, Last: at}
}

// Merge adds what o counted: of a part both counted, the count that
// reached further stands.
func (d *Doctypes) Merge(o Doctypes) {
	for part, c := range o {
		if have, ok := (*d)[part]; ok && have.Last >= c.Last {
			continue
		}
		if *d == nil {
			*d = Doctypes{}
		}
		(*d)[part] = c
	}
}

// Total returns how many declarations are counted, in all the parts.
func (d Doctypes) Total() int {
	n := 0
	for _, c := range d {
		n += c.N
	}
	return n
}

// next is next for a part that belongs to no page: what it passes over
// is noted on the document.
func (d *Document) next(s *xmlscan.Scanner, part string) xmlscan.Kind {
	invalid := s.Stats.InvalidUTF8
	if k := s.Next(); k <= xmlscan.Text {
		return k
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return nextMarkup(s, part, &d.doctypes, invalid)
}

// appendText is appendText for a part that belongs to no page.
func (d *Document) appendText(s *xmlscan.Scanner, dst []byte, part string) []byte {
	for depth := s.Depth(); s.Depth() >= depth; {
		switch d.next(s, part) {
		case xmlscan.Text:
			dst = append(dst, s.Text()...)
		case xmlscan.EOF:
			return dst
		}
	}
	return dst
}

// Doctypes returns the count of the document type declarations with an
// internal subset passed over in the parts that belong to no page and
// have been read so far, by part.
func (d *Document) Doctypes() Doctypes {
	d.mu.Lock()
	defer d.mu.Unlock()
	return maps.Clone(d.doctypes)
}

// notePackageDoctypes notes n document type declarations with an
// internal subset passed over in one reading of the part name by the
// package itself (opc's Package.SetDoctypesFunc): the most one reading
// counted.
func (d *Document) notePackageDoctypes(name string, n int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pkgDoctypes == nil {
		d.pkgDoctypes = map[string]int{}
	}
	d.pkgDoctypes[name] = max(d.pkgDoctypes[name], n)
}

// PackageDoctypes returns how many document type declarations with an
// internal subset the package passed over in each part it reads itself,
// by part: the table of content types and the relationships of the
// package and of its fixed documents (opc's Package.Doctypes, part by
// part). The parts the reader reads itself are in Doctypes.
func (d *Document) PackageDoctypes() map[string]int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return maps.Clone(d.pkgDoctypes)
}

// next is next for the part the reader is reading: what it passes over
// is noted on the page (PageInfo.Doctypes).
func (r *reader) next() xmlscan.Kind {
	return next(r.s, r.name, &r.info.Doctypes)
}

// next is next for the story fragments being read: what it passes over
// is noted on the page.
func (f *fragments) next() xmlscan.Kind {
	if f.stopped {
		return xmlscan.EOF
	}
	if f.tokens++; f.tokens%stopEvery == 0 && f.stop != nil && f.stop.Load() {
		f.stopped = true
		return xmlscan.EOF
	}
	return next(f.s, f.part, f.doctypes)
}

// markup is nextMarkup for the part the reader is reading, where next is
// written out in place (next).
func (r *reader) markup(invalid int) xmlscan.Kind {
	return nextMarkup(r.s, r.name, &r.info.Doctypes, invalid)
}
