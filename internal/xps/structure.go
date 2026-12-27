// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/opc"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// The structure a document declares: its outline (the DocumentStructure
// part of each fixed document), and the addresses inside it that its
// outline and its links name.

const (
	spStructure = xmlscan.FirstSpace + 16 + iota
)

var structureOptions = xmlscan.Options{Spaces: map[string]xmlscan.Space{
	nsXPS + "/documentstructure":     spStructure,
	nsOpenXPS + "/documentstructure": spStructure,
}, Markup: true}

// MaxOutline is the number of entries of the outline that are read.
const MaxOutline = maxOutline

const (
	// maxOutline bounds the entries of the outline that are read.
	maxOutline = 1 << 17
	// maxOutlineLevel bounds the level of an entry.
	maxOutlineLevel = 64
	// maxTitle bounds the title of one entry.
	maxTitle = 64 << 10
)

// OutlineEntry is an entry of the outline of a document, as written.
type OutlineEntry struct {
	Title string
	Level int
	// Page is the number of the page the entry points at, from 1 over
	// all documents of the sequence; 0 when it names none that is known.
	Page int
}

// MaxTitle is the length in bytes past which a title of the outline is
// cut.
const MaxTitle = maxTitle

// MaxOutlineLevel is the deepest level of an entry of the outline.
const MaxOutlineLevel = maxOutlineLevel

// OutlineInfo is what reading the outline found.
type OutlineInfo struct {
	Entries []OutlineEntry
	// Cut is set when the titles take more than the limit given to
	// Outline, and Many when there are more entries than are read.
	// Damaged is set when a structure part breaks off, and Spent when
	// the limit on decompressed bytes cuts one; what stands before the
	// damage or the cut is read.
	Cut, Many, Damaged, Spent bool
	// TitlesCut is the number of titles longer than MaxTitle, each cut
	// there, and Levels the number of entries whose OutlineLevel is not
	// a whole number from 1 to MaxOutlineLevel: one above it is read as
	// MaxOutlineLevel, a fraction between 1 and it as the whole number
	// below it, and anything else as 1.
	TitlesCut, Levels int
}

// Outline reads the outlines of the fixed documents, in their order,
// until the titles take more than limit bytes.
func (d *Document) Outline(limit int64) (o OutlineInfo) {
	var s xmlscan.Scanner
	entries, cut, many, damaged, spent := &o.Entries, &o.Cut, &o.Many, &o.Damaged, &o.Spent
	for i := range d.Docs {
		name := d.Docs[i].Structure
		if name == "" {
			continue
		}
		closer, err := d.scanRest(name, &s, &structureOptions)
		if err != nil {
			if limitCut(err) {
				*spent = true
			} else {
				*damaged = true
			}
			continue
		}
		for !*cut && !*many {
			k := d.next(&s, name)
			if k == xmlscan.EOF {
				break
			}
			if k != xmlscan.Start || !s.Is(spStructure, "OutlineEntry") {
				continue
			}
			if len(*entries) >= maxOutline {
				*many = true
				break
			}
			e := OutlineEntry{Level: 1}
			if v, ok := s.Attr(xmlscan.NoSpace, "OutlineLevel"); ok {
				// The level the entry states, which it keeps when it is
				// one; the nearest that is one otherwise, and said.
				n, good := parseNumber(v)
				switch {
				case !good || n < 1:
				case n > maxOutlineLevel:
					e.Level = maxOutlineLevel
				default:
					e.Level = int(n)
				}
				if !good || float64(e.Level) != n {
					o.Levels++
				}
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "Description"); ok {
				if len(v) > maxTitle {
					o.TitlesCut++
				}
				e.Title = string(charset.CutUTF8(v, maxTitle))
			}
			if limit -= int64(len(e.Title)); limit < 0 {
				*cut = true
				break
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "OutlineTarget"); ok {
				e.Page = d.pageOf(string(v), name, i) + 1
			}
			*entries = append(*entries, e)
		}
		if err := s.Err(); limitCut(err) {
			*spent = true
		} else if err != nil {
			*damaged = true
		}
		d.noteRefs(&s)
		closer.Close()
		if *cut || *many {
			break
		}
	}
	return o
}

// pageOf returns the index of the page that an address inside the
// package names, -1 for none: a page by its number over all documents
// ("…#12"), or a name that a fixed document lists as addressable
// ("…FixedDoc.fdoc#name"). The address is written in the part from, of
// the document doc; without a part of its own it is of that document.
func (d *Document) pageOf(address, from string, doc int) int {
	i := strings.IndexByte(address, '#')
	if i < 0 || i+1 >= len(address) {
		return -1
	}
	path, frag := address[:i], address[i+1:]
	number, digits := 0, true
	for _, c := range frag {
		if c < '0' || c > '9' || number > maxPages {
			digits = false
			break
		}
		number = number*10 + int(c-'0')
	}
	if digits {
		if number >= 1 && number <= len(d.Pages) {
			return number - 1
		}
		return -1
	}
	if path != "" {
		// The documents by their parts, not each looked at for every
		// address: a sequence may name 65,536.
		k, ok := d.docIndex[opc.Resolve(from, path)]
		if !ok {
			return -1
		}
		doc = k
	}
	if p, ok := d.targets[target{doc, frag}]; ok {
		return int(p)
	}
	return -1
}

// Target reports whether name is a name that document doc lists as
// addressable on the page with index page.
func (d *Document) Target(doc int, name []byte, page int) bool {
	p, ok := d.targets[target{doc, string(name)}]
	return ok && int(p) == page
}

// Signature definitions say who is asked to sign a document, where on
// which page, by when, and what the signature is to mean: the Intent, a
// sentence the author of the document wrote, which is text to be read.

const (
	spSignature = xmlscan.FirstSpace + 24 + iota
)

var signatureOptions = xmlscan.Options{Spaces: map[string]xmlscan.Space{
	nsXPS + "/signature-definitions":     spSignature,
	nsOpenXPS + "/signature-definitions": spSignature,
}, Markup: true}

const (
	// maxIntents bounds the signature definitions that are read, and
	// maxIntentBytes the text of all their intents together.
	maxIntents     = 1 << 10
	maxIntentBytes = 1 << 20
)

// Intent is what a signature definition says its signature is to mean.
type Intent struct {
	Text string
	// X and Y are where its SpotLocation says the signature goes on the
	// page, the left and the top of the spot in points from the top left
	// of the page, when Spot is set: the location names a page of the
	// document and states StartX and StartY as numbers.
	X, Y float64
	Spot bool
}

// Intents returns what the signature definitions say the signatures
// asked for on the page with index page are to mean, in the order of
// the definitions. A definition that names no page of the document is
// on the first page of its fixed document. cut is set when there are
// more definitions, or more text, than are read, damaged when a part of
// them breaks off, and spent when the limit on decompressed bytes cuts
// one.
func (d *Document) Intents(page int) (intents []Intent, cut, damaged, spent bool) {
	d.intentsOnce.Do(d.readIntents)
	return d.intents[page], d.intentsCut, d.intentsDamaged, d.intentsSpent
}

func (d *Document) readIntents() {
	var s xmlscan.Scanner
	count, room := 0, maxIntentBytes
	// The first page of each document, and of each page part, found once:
	// not each page looked at for every definition and location, of which
	// a part may hold any number.
	var first []int
	var pageOf map[string]int
	for i := range d.Docs {
		name := d.Docs[i].Signatures
		if name == "" {
			continue
		}
		if first == nil {
			first = make([]int, len(d.Docs))
			for k := range first {
				first[k] = -1
			}
			pageOf = make(map[string]int, len(d.Pages))
			for k := range d.Pages {
				p := &d.Pages[k]
				if first[p.Doc] < 0 {
					first[p.Doc] = k
				}
				if _, ok := pageOf[p.Part]; !ok {
					pageOf[p.Part] = k
				}
			}
		}
		if first[i] < 0 {
			continue
		}
		closer, err := d.scanRest(name, &s, &signatureOptions)
		if err != nil {
			if limitCut(err) {
				d.intentsSpent = true
			} else {
				d.intentsDamaged = true
			}
			continue
		}
		page := first[i]
		var spot Intent
		var buf []byte
		for {
			k := d.next(&s, name)
			if k == xmlscan.EOF {
				break
			}
			if k != xmlscan.Start || s.Space() != spSignature {
				continue
			}
			switch string(s.Local()) {
			case "SignatureDefinition":
				page, spot = first[i], Intent{}
			case "SpotLocation":
				if v, ok := s.Attr(xmlscan.NoSpace, "PageURI"); ok {
					if k, ok := pageOf[opc.Resolve(name, string(v))]; ok {
						page = k
						x, okX := parseNumber(attrValue(&s, "StartX"))
						y, okY := parseNumber(attrValue(&s, "StartY"))
						spot = Intent{X: x * unit, Y: y * unit, Spot: okX && okY}
					}
				}
			case "Intent":
				buf = d.appendText(&s, buf[:0], name)
				text := strings.TrimSpace(string(buf))
				if text == "" {
					continue
				}
				if count >= maxIntents || len(text) > room {
					d.intentsCut = true
					continue
				}
				count++
				room -= len(text)
				if d.intents == nil {
					d.intents = map[int][]Intent{}
				}
				spot.Text = text
				d.intents[page] = append(d.intents[page], spot)
			}
		}
		if err := s.Err(); limitCut(err) {
			d.intentsSpent = true
		} else if err != nil {
			d.intentsDamaged = true
		}
		d.noteRefs(&s)
		closer.Close()
	}
}

// attrValue returns the value of an attribute of no namespace of the
// current element, nil for none.
func attrValue(s *xmlscan.Scanner, name string) []byte {
	v, _ := s.Attr(xmlscan.NoSpace, name)
	return v
}
