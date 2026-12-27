// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

const (
	spCore = xmlscan.FirstSpace + 8 + iota
	spDC
	spDCTerms
)

var propSpaces = map[string]xmlscan.Space{
	"http://schemas.openxmlformats.org/package/2006/metadata/core-properties": spCore,
	"http://purl.org/dc/elements/1.1/":                                        spDC,
	"http://purl.org/dc/terms/":                                               spDCTerms,
}

var propOptions = xmlscan.Options{Spaces: propSpaces, Markup: true}

// maxPropertyBytes bounds the value of one core property.
const maxPropertyBytes = 64 << 10

// MaxPropertyBytes is the length in bytes past which a core property is
// cut.
const MaxPropertyBytes = maxPropertyBytes

// Properties are the core properties of the package (OPC), as written.
type Properties struct {
	Title, Creator, Subject, Keywords, Language string
	Created, Modified                           string
	Description, LastModifiedBy, Revision       string
	Category, ContentStatus                     string
	// LastPrinted is cp:lastPrinted, when the document was last printed,
	// and Identifier is dc:identifier. cp:version is not read, as
	// go-fast-ooxml does not read an Office document's.
	LastPrinted, Identifier string
	// Cut is the number of values longer than is kept.
	Cut int
	// Damaged is set when the part cannot be read to its end, and
	// Spent when the limit on decompressed bytes cuts it: the properties
	// after that are not read.
	Damaged, Spent bool
}

// Properties reads the core properties part. ok is false when the
// package has none or it cannot be opened (Damaged, Spent).
func (d *Document) Properties() (p Properties, ok bool) {
	if d.Core == "" || !d.pkg.Has(d.Core) {
		return p, false
	}
	var s xmlscan.Scanner
	closer, err := d.scanRest(d.Core, &s, &propOptions)
	if err != nil {
		p.Spent = limitCut(err)
		p.Damaged = !p.Spent
		return p, false
	}
	defer closer.Close()
	defer d.noteRefs(&s)
	var buf []byte
	for d.next(&s, d.Core) != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 {
			continue
		}
		var dst *string
		space, local := s.Space(), string(s.Local())
		switch {
		case space == spDC && local == "title":
			dst = &p.Title
		case space == spDC && local == "creator":
			dst = &p.Creator
		case space == spDC && local == "subject":
			dst = &p.Subject
		case space == spCore && local == "keywords":
			dst = &p.Keywords
		case space == spDC && local == "language":
			dst = &p.Language
		case space == spDCTerms && local == "created":
			dst = &p.Created
		case space == spDCTerms && local == "modified":
			dst = &p.Modified
		case space == spDC && local == "description":
			dst = &p.Description
		case space == spCore && local == "lastModifiedBy":
			dst = &p.LastModifiedBy
		case space == spCore && local == "revision":
			dst = &p.Revision
		case space == spCore && local == "category":
			dst = &p.Category
		case space == spCore && local == "contentStatus":
			dst = &p.ContentStatus
		case space == spCore && local == "lastPrinted":
			dst = &p.LastPrinted
		case space == spDC && local == "identifier":
			dst = &p.Identifier
		default:
			skip(&s)
			continue
		}
		// The text of the element, whatever is nested in it.
		buf, cut := d.appendText(&s, buf[:0], d.Core), false
		if len(buf) > maxPropertyBytes {
			// Not inside a character.
			buf, cut = charset.CutUTF8(buf, maxPropertyBytes), true
		}
		if cut {
			p.Cut++
		}
		*dst = string(buf)
	}
	if err := s.Err(); err != nil {
		p.Spent = limitCut(err)
		p.Damaged = !p.Spent
	}
	return p, true
}
