// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package xps reads XPS and OpenXPS documents: packages (OPC) whose pages
// are fixed layouts of positioned glyph runs. A page is handed to the
// interpreter's place for such pages (extract.Fixed) as strings at their
// places, so that what is made of a PDF page is made of it.
//
// The container, its XML and its limits on decompression are those of
// go-fast-core (opc, xmlscan).
package xps

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/opc"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// The namespaces of the two formats. Their markup is the same.
const (
	nsXPS     = "http://schemas.microsoft.com/xps/2005/06"
	nsOpenXPS = "http://schemas.openxps.org/oxps/v1.0"

	relCore = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"

	// The content type of a font whose first 32 bytes are obfuscated.
	typeObfuscated = "application/vnd.ms-package.obfuscated-opentype"
	// The content type of a FixedDocument part, in XPS and OpenXPS alike,
	// and that of a FixedDocumentSequence part.
	typeFixedDocument = "application/vnd.ms-package.xps-fixeddocument+xml"
	typeFixedSequence = "application/vnd.ms-package.xps-fixeddocumentsequence+xml"
	// The content type of the core properties part of a package.
	typeCore = "application/vnd.openxmlformats-package.core-properties+xml"
)

// otherMain are the types of the relationships by which a package of
// another kind names its main part: an Office document (as ECMA-376
// has it, transitional and strict), a Visio drawing, a 3MF model, a
// NuGet package's manifest. They are compared as normType writes them.
//
// The rule they are for: a package whose relationships are whole, name
// no fixed representation, and lead to the main part of a document of
// another kind, by one of these types (whatever it names) or to a part
// it holds with the content type of such a main part (otherMainContent),
// is that kind of document, and no XPS document: it is not read by the
// names or the types of its parts (RelsOther, RelsElsewhere). It is so
// only when none of its relationships leads to a part of an XPS document
// (leadsToXPS), by the part's content type or its root element: real
// XPS content is never refused by this rule. A relationship of any other
// type says nothing of what the package is: the core and extended
// properties, a thumbnail, digital signatures, a type that nothing knows,
// whatever it leads to. The table of content types and the relationship
// parts are no parts (isPart).
var otherMain = map[string]bool{
	"http://schemas.openxmlformats.org/officedocument/2006/relationships/officedocument": true,
	"http://purl.oclc.org/ooxml/officedocument/relationships/officedocument":             true,
	"http://schemas.microsoft.com/visio/2010/relationships/document":                     true,
	"http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel":                       true,
	"http://schemas.microsoft.com/packaging/2010/07/manifest":                            true,
}

// normType writes a relationship type for comparing it with those this
// reader knows: in small letters, without white space or a slash after
// it, and with http for https. A type is a URI, compared character by
// character; a writer that gets its case or its scheme wrong still says
// what it means, and the reading of one so written is said (LooseType).
func normType(t string) string {
	t = strings.ToLower(strings.TrimRight(strings.TrimSpace(t), "/"))
	if rest, ok := strings.CutPrefix(t, "https://"); ok {
		t = "http://" + rest
	}
	return t
}

// otherMainType reports whether a relationship type is one of otherMain.
func otherMainType(t string) bool { return otherMain[normType(t)] }

// fixedRepresentation returns the namespace of the format whose fixed
// representation a relationship type is, nsXPS or nsOpenXPS, and "" for
// another type: compared as normType writes them.
func fixedRepresentation(t string) string {
	switch normType(t) {
	case nsXPS + "/fixedrepresentation":
		return nsXPS
	case nsOpenXPS + "/fixedrepresentation":
		return nsOpenXPS
	}
	return ""
}

// otherMainContent reports whether a content type is that of the main
// part of a document of another kind: an Office document or a Visio
// drawing (their types end in .main+xml, or .main for a binary
// workbook), a 3MF model.
func otherMainContent(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	return strings.HasSuffix(ct, ".main+xml") || strings.HasSuffix(ct, ".main") ||
		ct == "application/vnd.ms-package.3dmanufacturing-3dmodel+xml"
}

// isPart reports whether the package holds name as a part: the table of
// content types and the relationship parts are members of the archive,
// and no parts (Open Packaging Conventions, ECMA-376 Part 2).
func (d *Document) isPart(name string) bool {
	lower := strings.ToLower(strings.TrimPrefix(name, "/"))
	if lower == "[content_types].xml" || strings.HasSuffix(lower, ".rels") && (strings.HasPrefix(lower, "_rels/") || strings.Contains(lower, "/_rels/")) {
		return false
	}
	return d.pkg.Has(name)
}

// xpsTypes are the content types of the parts of an XPS document that a
// relationship leading to one shows the package to be one.
var xpsTypes = map[string]bool{
	typeFixedSequence: true,
	typeFixedDocument: true,
	"application/vnd.ms-package.xps-fixedpage+xml": true,
}

// leadsToXPS reports whether a relationship of the package leads to a
// part of an XPS document that it holds: by the part's content type, or
// else by its root element, a FixedDocumentSequence, a FixedDocument or
// a FixedPage in the namespace of XPS or OpenXPS. Each part is looked at
// once, and only as far as its root element.
func (d *Document) leadsToXPS(rels []opc.Rel) bool {
	seen := map[string]bool{}
	var s xmlscan.Scanner
	for i := range rels {
		rel := &rels[i]
		if rel.External || seen[rel.Target] || !d.isPart(rel.Target) {
			continue
		}
		seen[rel.Target] = true
		if xpsTypes[strings.ToLower(d.pkg.ContentType(rel.Target))] || d.xpsRoot(&s, rel.Target) {
			return true
		}
	}
	return false
}

// rootOptions are the options a part is read with for its root element
// only (xpsRoot): what comes before it is passed over, and not noted, as
// the part is read again if it is read for the document.
var rootOptions = xmlscan.Options{Spaces: spaces}

// xpsRoot reports whether the root element of the part name is a list
// of documents, a list of pages or a page of XPS or OpenXPS.
func (d *Document) xpsRoot(s *xmlscan.Scanner, name string) bool {
	closer, err := d.pkg.Scan(name, s, &rootOptions)
	if err != nil {
		return false
	}
	defer closer.Close()
	for {
		switch s.Next() {
		case xmlscan.EOF:
			return false
		case xmlscan.Start:
			return s.Is(spFixed, "FixedDocumentSequence") || s.Is(spFixed, "FixedDocument") || s.Is(spFixed, "FixedPage")
		}
	}
}

// The media types of the two formats.
const (
	MIMEXPS     = "application/vnd.ms-xpsdocument"
	MIMEOpenXPS = "application/oxps"
)

const (
	spFixed = xmlscan.FirstSpace + iota
	spCompat
)

var spaces = map[string]xmlscan.Space{nsXPS: spFixed, nsOpenXPS: spFixed,
	"http://schemas.openxmlformats.org/markup-compatibility/2006": spCompat}

// scanOptions are the options the parts of the document are read with
// but the core properties, the structure parts and the relationships of
// a page (propOptions, structureOptions, signatureOptions, relsOptions),
// which are read with Markup too: comments, processing instructions and
// document type declarations are tokens, which next passes over
// (doctype.go). They are read without Spans, which costs the reading of
// every piece of text: an element that names a resource outside the
// package is known by the offset just past its start tag
// (Scanner.Offset, reader.outside), which the scanner gives without it.
var scanOptions = xmlscan.Options{Spaces: spaces, Markup: true}

// pageOptions are scanOptions for a page and for the resource
// dictionaries of other parts that it draws on: elements nested deeper
// than the scanner's bound are given as elements, their end tags counted
// and not matched to their start tags (xmlscan's DeepNames), so that the
// text of a Glyphs element in them is read; the reader reads what is
// nested past its own bounds without recursion (flat).
var pageOptions = xmlscan.Options{Spaces: spaces, Markup: true, DeepNames: true}

// Bounds on what a package may hold. They are far above what a document
// has and stand between a made-up package and the memory of the reader.
const (
	// maxDocuments bounds the fixed documents of a sequence.
	maxDocuments = 1 << 16
	// maxPages bounds the pages of a package.
	maxPages = 1 << 20
	// maxMembers bounds the members of the archive.
	maxMembers = 1 << 20
	// maxTargets bounds the addressable names of a package that are kept.
	maxTargets = 1 << 18
	// MaxName is the longest name of an element that is kept: a name cut
	// short names nothing.
	MaxName = 512
	// unbounded is the budget the package is left with once it is open:
	// more than can be read, so that it bounds nothing (Open).
	unbounded = math.MaxInt64 / 2
)

// ErrNotXPS is the error of an input that is not a zip archive, and so
// no XPS document.
var ErrNotXPS = errors.New("not an XPS document")

// ErrNoDocument is the error of a zip archive that holds no XPS
// document: its relationships name no fixed representation, and it has
// no part that lists documents and no FixedDocument part. ErrNothingLeft
// is the same of an archive that is cut short or damaged, of which the
// members that could be recovered are read.
var (
	ErrNoDocument  = errors.New("a zip archive that holds no XPS document")
	ErrNothingLeft = errors.New("a zip archive cut short or damaged, with no XPS document in what is left of it")
)

// NoDocumentError is ErrNoDocument with what is the case in the
// archive: errors.Is(err, ErrNoDocument) holds for it.
type NoDocumentError struct {
	// Rels is what its relationships are: RelsMissing, RelsSilent or
	// RelsOther.
	Rels string
	// NoPage is set when the archive has a part that is named or typed
	// as a list of documents or as a fixed document, and none of them
	// leads to a page.
	NoPage bool
}

func (e *NoDocumentError) Error() string        { return ErrNoDocument.Error() }
func (e *NoDocumentError) Is(target error) bool { return target == ErrNoDocument }

// How the part that lists the documents of the sequence was found when
// the relationships of the package do not name it (Document.StartBy).
const (
	// StartByType: by its content type.
	StartByType = "type"
	// StartByName: by its name, which ends in .fdseq.
	StartByName = "name"
	// StartNone: the archive has no such part; its FixedDocument parts
	// are the documents (SequenceMissing).
	StartNone = "none"
)

// What is wrong with the relationships of the package (Document.Rels).
const (
	// RelsMissing: the package has no relationships part (_rels/.rels).
	RelsMissing = "missing"
	// RelsUnread: the part cannot be read to its end.
	RelsUnread = "unread"
	// RelsSilent: the part is read and names no fixed representation.
	RelsSilent = "silent"
	// RelsOther: the part is read, names no fixed representation nor
	// any part of an XPS document, and names the main part of a
	// document of another kind (otherMain).
	// Such a package is not opened; the value is that of a
	// NoDocumentError only.
	RelsOther = "other"
	// RelsElsewhere: the part is read, names no fixed representation,
	// leads to no part of an XPS document, and leads to a part that the
	// package holds with the content type of the main part of a
	// document of another kind (otherMainContent), in a package that
	// has parts named or typed as those of an XPS document. Such a
	// package is not opened; the value is that of a NoDocumentError
	// only.
	RelsElsewhere = "elsewhere"
)

// How the core properties part was found when the relationships of the
// package do not lead in and do not name it (Document.CoreBy).
const (
	// CoreByType: by its content type.
	CoreByType = "type"
	// CoreByName: by its name, which ends in .psmdcp.
	CoreByName = "name"
	// CoreSeveral: several parts have its content type, or else its
	// kind of name, and nothing says which of them it is: none is read
	// (Document.CoreSeveral is how many).
	CoreSeveral = "several"
)

// Limits bounds what reading a document may cost.
type Limits struct {
	// MaxDecodedBytes is the number of bytes that may be decompressed
	// from the package, over all its parts.
	MaxDecodedBytes int64
}

// Document is an open XPS or OpenXPS document.
type Document struct {
	pkg *opc.Package
	// OpenXPS is set for an OpenXPS document (ECMA-388); otherwise it is
	// XPS 1.0. The start part's relationship says which, never the name
	// of the file; where no relationship names the start part (StartBy),
	// the namespace of the first list of documents or of pages read.
	OpenXPS bool
	// Rels says what is wrong with the relationships of the package, ""
	// for nothing (RelsMissing, RelsUnread, RelsSilent), and StartBy how
	// the part that lists the documents was found when they do not name
	// it, "" when they do (StartByType, StartByName, StartNone). The
	// core properties, which the relationships name too, are then found
	// as that part is when they are not named before the damage: CoreBy
	// says how (CoreByType, CoreByName), "" when the relationships name
	// them or the package has none.
	Rels, StartBy, CoreBy string
	// CoreSeveral is the number of parts that could be the core
	// properties, when CoreBy is CoreSeveral.
	CoreSeveral int
	// LooseType is set when the relationship that names the fixed
	// representation has its type written otherwise than the format
	// has it, in other letters, with https, or with white space or a
	// slash after it (normType): it is read as that type.
	LooseType bool
	// formatOpen is set while the format is not known (OpenXPS).
	formatOpen bool
	// rooted is set, while the package is opened, when a part that
	// lists documents or pages had the root element of one, in the
	// namespace of XPS or of OpenXPS; listUnread when one of them could
	// not be read to its end.
	rooted, listUnread bool
	// Pages are the pages of all fixed documents of the sequence, in
	// order.
	Pages []Page
	// PagesCut is the number of pages past maxPages, which are not read.
	PagesCut int
	// DocsCut is the number of fixed documents of the sequence past
	// maxDocuments, whose pages are not read; DocsMissing the number of
	// those it names that the package does not have.
	DocsCut, DocsMissing int
	// SequenceDamaged is set when the part that lists the documents of
	// the sequence breaks off, and DocsDamaged is the number of fixed
	// documents whose lists of pages break off or cannot be read at all:
	// the documents and the pages listed before the damage are read.
	SequenceDamaged bool
	DocsDamaged     int
	// SequenceUnused is set when the part that lists the documents leads
	// to no fixed document that the package holds, and the FixedDocument
	// parts the archive stores were read in its place, as for
	// SequenceMissing; SequenceOther when that part is of another kind
	// (its root element is no FixedDocumentSequence of XPS or OpenXPS).
	SequenceUnused, SequenceOther bool
	// SequenceMissing is set when the package does not have the part
	// that lists the documents of the sequence: the FixedDocument parts
	// of the archive are then the documents, in the order the archive
	// stores them (stored).
	SequenceMissing bool
	// RelsCut is the number of fixed documents whose relationships the
	// limit on decompressed bytes cut, and RelsDamaged the number whose
	// relationships break off: the relationships before the cut or the
	// damage are kept, and an outline or signature definitions named
	// after it are not read.
	RelsCut, RelsDamaged int
	// Core is the name of the core properties part, "" for none.
	Core string
	// noFragments is set when the package has a table of content types
	// and no part of it is story fragments by that table: no page then
	// has any, and none is looked for.
	noFragments bool
	// limit is the number of bytes that may be decompressed for the
	// document, which one page by itself may not pass either.
	limit int64
	// rest is what is left of the limit for the parts that belong to no
	// page and are read once the package is open: the outline, the core
	// properties, the signature definitions and the beginnings of images
	// (openRest).
	rest atomic.Int64
	// Docs are the fixed documents of the sequence, in order, or those
	// the archive stores when it has no sequence (SequenceMissing).
	Docs []Doc
	// docIndex is the first document of each FixedDocument part (pageOf).
	docIndex map[string]int
	// targets are the names that the documents list as addressable, each
	// with the page it is on: by the document and the name.
	targets map[target]int32
	// TargetsCut is the number of such names past maxTargets, which are
	// not kept; LongTargets those longer than MaxName, with their bytes.
	TargetsCut                   int
	LongTargets, LongTargetBytes int64

	mu sync.Mutex
	// fonts is what has been read of the fonts of the document
	// (fonts.go).
	fonts  fontCache
	images map[string]ImageInfo
	// imageBytes is what was read of the images to find their sizes.
	imageBytes int64
	// charRefs counts the character references to no character read in
	// the parts that belong to no page, and xmlCuts what the bounds of
	// the XML scanner cut of them and what it read past in them that
	// breaks a rule of XML (its Malformed).
	charRefs, invalidUTF8 int
	xmlCuts               xmlscan.Stats
	// doctypes are the document type declarations with an internal
	// subset passed over in those parts (Doctypes), and pkgDoctypes how
	// many the package passed over in each part it reads itself
	// (PackageDoctypes).
	doctypes    Doctypes
	pkgDoctypes map[string]int

	// What the signature definitions say, read once: by page.
	intentsOnce    sync.Once
	intents        map[int][]Intent
	intentsCut     bool
	intentsDamaged bool
	intentsSpent   bool
}

// Doc is one fixed document of the sequence.
type Doc struct {
	// Part is the name of the FixedDocument part.
	Part string
	// Structure is the name of its DocumentStructure part, "" for none.
	Structure string
	// Signatures is the name of its SignatureDefinitions part, "" for
	// none.
	Signatures string
}

// target is a name that a fixed document lists as addressable on one of
// its pages (LinkTarget).
type target struct {
	doc  int
	name string
}

// Page is one page of a document.
type Page struct {
	// Part is the name of the fixed page part.
	Part string
	// Doc is the fixed document the page is in, from 0.
	Doc int
}

// Open opens a document. The error is ErrNotXPS when the input is not a
// zip archive, ErrNoDocument or ErrNothingLeft when it is one and holds
// no XPS document, and otherwise wraps an error of gofastcore.
func Open(r io.ReaderAt, size int64, lim Limits) (*Document, error) {
	// The package counts every byte it decompresses, whichever worker
	// asks for it, and so cannot say which page of a document is the one
	// that reaches a limit. What a page costs is therefore counted page
	// by page, in the order of the pages, by who puts the document
	// together (PageInfo.Decoded, Fonts): a document is then cut at the
	// same page for any number of workers. The package bounds what is
	// read to open it: its table of content types, its relationships,
	// the lists of its documents and pages, which the limit does not cut
	// but refuses whole. What belongs to no page and
	// is read after that is counted against what it left (rest).
	pkg, err := opc.Open(r, size, opc.Limits{MaxDecodedBytes: lim.MaxDecodedBytes, MaxMembers: maxMembers})
	if err != nil {
		switch {
		case errors.Is(err, opc.ErrNotZip):
			return nil, ErrNotXPS
		case errors.Is(err, opc.ErrBudget), errors.Is(err, opc.ErrTooManyParts):
			return nil, fmt.Errorf("%w: %v", gofastcore.ErrLimitExceeded, err)
		}
		return nil, fmt.Errorf("%w: %v", unread(err), err)
	}
	d := &Document{pkg: pkg, limit: lim.MaxDecodedBytes}
	// Asked once, here: the answer takes a look at every part of the
	// package, and every page asks for it (marks).
	d.noFragments = pkg.Typed() && !pkg.HasContentType(typeFragments)
	pkg.SetDoctypesFunc(d.notePackageDoctypes)
	// The relationships of the package name the part that lists its
	// documents. Writers often store them last, so an archive that is cut
	// has none, or part of them: what they name before the damage is
	// read, and a package they do not lead into is read by the part that
	// lists its documents, found by its content type or its name, or
	// else by the FixedDocument parts it holds. Only the limit on
	// decompressed bytes and an encrypted member end the reading here.
	rels, err := pkg.Rels("")
	switch {
	case err == nil && !pkg.Has(opc.RelsName("")):
		d.Rels = RelsMissing
	case err == nil:
	case limitCut(err), errors.Is(err, opc.ErrEncryptedMember):
		return nil, partError("the relationships of the package", err)
	default:
		d.Rels = RelsUnread
	}
	relsErr := err
	start, other, elsewhere := "", false, false
	for i := range rels {
		rel := &rels[i]
		if otherMainType(rel.Type) {
			// Whatever it names, in the package or outside it: the
			// type says what the package is.
			other = true
			continue
		}
		if rel.External {
			continue // nothing outside the package is a part of it
		}
		switch fixed := fixedRepresentation(rel.Type); {
		case fixed != "" && start == "":
			start, d.OpenXPS = rel.Target, fixed == nsOpenXPS
			d.LooseType = rel.Type != fixed+"/fixedrepresentation"
		case rel.Type == relCore && d.Core == "":
			d.Core = rel.Target
		case d.isPart(rel.Target) && otherMainContent(pkg.ContentType(rel.Target)):
			elsewhere = true
		}
	}
	if start == "" {
		if d.Rels == "" && (other || elsewhere) && !d.leadsToXPS(rels) {
			if other {
				// The relationships are whole and say what the package
				// is: a document of another kind. A part of it that is
				// named as XPS names its parts does not make it one.
				return nil, &NoDocumentError{Rels: RelsOther}
			}
			// They are whole, and lead to a part that the package
			// holds with the content type of the main part of a
			// document of another kind: that is what the package says
			// it is. Parts of it that are named or typed as those of an
			// XPS document are not read in the place of what its
			// relationships name.
			if _, by := d.sequence(); by != StartNone || d.hasStored() {
				return nil, &NoDocumentError{Rels: RelsElsewhere}
			}
		}
		if d.Rels == "" {
			d.Rels = RelsSilent
		}
		start, d.StartBy = d.sequence()
		d.formatOpen = true
		if d.Core == "" {
			d.Core, d.CoreBy, d.CoreSeveral = d.coreProperties()
		}
	}
	// nothing is the error of a package in which no document is found:
	// noPage says that it has parts named or typed as those of a
	// document, which lead to no page.
	nothing := func(noPage bool) error {
		switch {
		case d.Rels == RelsUnread:
			return partError("the relationships of the package", relsErr)
		case pkg.Recovered() != nil:
			return ErrNothingLeft
		}
		return &NoDocumentError{Rels: d.Rels, NoPage: noPage}
	}
	var s xmlscan.Scanner
	// What of the lists of documents and of pages stands before damage
	// is read, the damage counted; the first damage is the error of a
	// document of which nothing can be read. A package without the list
	// of documents (an archive cut before it, as writers often store it
	// last) has for its documents the FixedDocument parts it stores.
	var docs []string
	var damage error
	if d.StartBy != StartNone && pkg.Has(start) {
		docs, damage, err = d.sources(&s, start, "FixedDocumentSequence", "DocumentReference", maxDocuments, &d.DocsCut)
		if err != nil {
			return nil, err
		}
		d.SequenceDamaged = damage != nil && !d.SequenceOther
		// A list read to its end that leads to no fixed document that
		// the package holds (it is empty, lists none, or names only
		// parts that are not there), or a part of another kind in its
		// place, leaves the package with the FixedDocument parts it
		// stores, as one without the list has: they are read, and that
		// is said (SequenceUnused). A list that breaks off before its
		// first document is the damage of the document, with its place.
		if (damage == nil || d.SequenceOther) && !slices.ContainsFunc(docs, d.pkg.Has) {
			if stored := d.stored(); len(stored) > 0 {
				docs, d.SequenceUnused = stored, true
			}
		}
	} else {
		d.SequenceMissing = true
		docs = d.stored()
		if len(docs) == 0 && d.StartBy == StartNone {
			return nil, nothing(false)
		}
		if len(docs) == 0 {
			return nil, fmt.Errorf("%w: the package names %q as the list of its documents and has no such part, and the archive holds no fixed document to read in its place",
				gofastcore.ErrMalformed, pkg.Label(start))
		}
	}
	d.docIndex = make(map[string]int, len(docs))
	for i, doc := range docs {
		d.Docs = append(d.Docs, Doc{Part: doc})
		if _, ok := d.docIndex[doc]; !ok {
			d.docIndex[doc] = i
		}
		if !pkg.Has(doc) {
			d.DocsMissing++ // a document that is not there has no pages
			continue
		}
		bad, err := d.document(&s, i)
		if err != nil {
			return nil, err
		}
		if bad != nil {
			d.DocsDamaged++
			if damage == nil {
				damage = bad
			}
		}
		// The structure the document declares, its outline, and its
		// signature definitions: what its relationships name before a cut
		// or damage is read, and the cut or the damage counted.
		rels, err := pkg.RelsWith(doc, &s)
		switch {
		case errors.Is(err, opc.ErrBudget):
			d.RelsCut++
		case err != nil:
			d.RelsDamaged++
		}
		for k := range rels {
			rel := &rels[k]
			if rel.External || !pkg.Has(rel.Target) {
				continue
			}
			switch rel.Type {
			case nsXPS + "/documentstructure", nsOpenXPS + "/documentstructure":
				if d.Docs[i].Structure == "" {
					d.Docs[i].Structure = rel.Target
				}
			case nsXPS + "/signature-definitions", nsOpenXPS + "/signature-definitions":
				if d.Docs[i].Signatures == "" {
					d.Docs[i].Signatures = rel.Target
				}
			}
		}
	}
	d.formatOpen = false
	if len(d.Pages) == 0 {
		if d.StartBy != "" && d.Rels != RelsUnread && pkg.Recovered() == nil && !d.rooted && !d.listUnread {
			// Nothing said that this is an XPS document but the name or
			// the content type of a part, and no page was found by
			// them: a whole archive with a part named .fdoc is no XPS
			// document for that. One that is cut short, or whose
			// relationships break off, is told what it lacks, below.
			//
			// A part of them that has the root element of an XPS list
			// of documents or of pages does say it: the package is an
			// XPS document, and one with no page a malformed one, as
			// a package whose relationships lead in is. So is one of
			// them that could not be read to its end: what is wrong
			// with it, and where, is the error (damage), and not that
			// there is no document.
			return nil, nothing(true)
		}
		if d.SequenceMissing {
			found := "the fixed document found in the archive lists no page before its end or its damage"
			if len(docs) > 1 {
				found = fmt.Sprintf("the %d fixed documents found in the archive list no page before their end or their damage", len(docs))
			}
			what := "the package has no part that lists its documents"
			if d.StartBy != StartNone {
				what = fmt.Sprintf("the package names %q as the list of its documents and has no such part", pkg.Label(start))
			}
			if damage != nil {
				// The damage, with its class, its part and its place,
				// is the error; what was looked for is said after it.
				return nil, fmt.Errorf("%w (%s, and %s)", damage, what, found)
			}
			return nil, fmt.Errorf("%w: %s, and %s", gofastcore.ErrMalformed, what, found)
		}
		if damage != nil {
			return nil, damage
		}
		return nil, fmt.Errorf("%w: the document has no pages", gofastcore.ErrMalformed)
	}
	// From here on the package bounds nothing. Its count is one for all
	// workers: a part read for a page, a font that pages share, would
	// find it as the other workers had left it at that moment, and be
	// cut there or not by when it was read. A page counts what it reads
	// itself (counted), a font is counted with the first page that uses
	// it, and what belongs to no page is counted against rest.
	d.rest.Store(pkg.Budget())
	pkg.Restore(unbounded)
	return d, nil
}

// partError is the error of a part of the package itself that cannot be
// read: the document is not read without it.
func partError(what string, err error) error {
	if errors.Is(err, opc.ErrBudget) {
		return fmt.Errorf("%w: %s: %v", gofastcore.ErrLimitExceeded, what, err)
	}
	return fmt.Errorf("%w: %s: %v", unread(err), what, err)
}

// unread is the error of the shared model for a part that cannot be
// read for err: ErrUnsupported for a member of the archive that is
// encrypted, which is whole and is not read (zip encryption is not), as
// go-fast-ooxml has it, and ErrMalformed for the rest.
func unread(err error) error {
	if errors.Is(err, opc.ErrEncryptedMember) {
		return gofastcore.ErrUnsupported
	}
	return gofastcore.ErrMalformed
}

// sources reads the part name, whose root element is root, and returns
// the parts that the Source attributes of its elements item name, at
// most room of them; the rest are counted in cut. When the part breaks
// off, those named before the damage are returned, with the damage. err
// is that of a part that is not read at all, or is cut by the limit on
// decompressed bytes.
func (d *Document) sources(s *xmlscan.Scanner, name, root, item string, room int, cut *int) (out []string, damage, err error) {
	closer, err := d.pkg.Scan(name, s, &scanOptions)
	if err != nil {
		return nil, nil, partError(d.pkg.Label(name), err)
	}
	defer closer.Close()
	defer d.noteCuts(s)
	for {
		k := d.next(s, name)
		if k == xmlscan.EOF {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		if s.Depth() == 1 && !s.Is(spFixed, root) {
			// A part of another kind where the list is expected is
			// damage of the list, as one in the place of a list of
			// pages is (document): it says nothing of XPS, and the
			// error class is decided where the package is (Open).
			d.SequenceOther = true
			return nil, fmt.Errorf("%w: %s is not a %s", gofastcore.ErrMalformed, d.pkg.Label(name), root), nil
		}
		if s.Depth() == 1 {
			d.rooted = true
			d.noteFormat(s)
		}
		if !s.Is(spFixed, item) {
			continue
		}
		src, ok := s.Attr(xmlscan.NoSpace, "Source")
		if !ok || len(src) == 0 {
			continue
		}
		if len(out) >= room {
			if cut != nil {
				*cut++
			}
			continue
		}
		out = append(out, opc.Resolve(name, string(src)))
	}
	if err := s.Err(); limitCut(err) {
		return nil, nil, partError(d.pkg.Label(name), err)
	} else if err != nil {
		d.listUnread = true
		return out, partError(d.pkg.Label(name), err), nil
	}
	return out, nil, nil
}

// sequence returns the part that lists the documents of the package when
// its relationships do not name it, and how it was found: the first part
// of the archive that its table of content types declares a
// FixedDocumentSequence, else the first named .fdseq, else none
// (StartNone).
func (d *Document) sequence() (name, by string) {
	names := d.pkg.Names()
	for _, name := range names {
		if d.pkg.ContentType(name) == typeFixedSequence {
			return name, StartByType
		}
	}
	for _, name := range names {
		if strings.HasSuffix(name, ".fdseq") {
			return name, StartByName
		}
	}
	return "", StartNone
}

// coreProperties finds the core properties part when the relationships
// of the package do not name it, as sequence finds the list of
// documents: by its content type, or else by its name, which ends in
// .psmdcp as the writers of XPS documents name it. It is the part only
// when it is the one part of that type, or of that kind of name: a
// table of content types can give the type to every part of an
// extension, and nothing then says which of them holds the properties
// (CoreSeveral, with how many).
func (d *Document) coreProperties() (name, by string, several int) {
	names := d.pkg.Names()
	pick := func(by string, is func(name string) bool) (string, string, int) {
		found, n := "", 0
		for _, name := range names {
			// The table of content types is no part, whatever type its
			// own extension has in it.
			if strings.EqualFold(name, "[Content_Types].xml") || !is(name) {
				continue
			}
			if n++; n == 1 {
				found = name
			}
		}
		switch n {
		case 0:
			return "", "", 0
		case 1:
			return found, by, 0
		}
		return "", CoreSeveral, n
	}
	if name, by, several = pick(CoreByType, func(name string) bool { return d.pkg.ContentType(name) == typeCore }); by != "" {
		return name, by, several
	}
	return pick(CoreByName, func(name string) bool { return strings.HasSuffix(name, ".psmdcp") })
}

// noteFormat takes the format of the document from the root element of
// a list of documents or of pages, the scanner's current element, when
// no relationship of the package said it: OpenXPS when the element
// declares that namespace its default.
func (d *Document) noteFormat(s *xmlscan.Scanner) {
	if !d.formatOpen {
		return
	}
	d.formatOpen = false
	if ns, ok := s.Attr(xmlscan.NoSpace, "xmlns"); ok && string(ns) == nsOpenXPS {
		d.OpenXPS = true
	}
}

// hasStored reports whether the archive has a FixedDocument part, as
// stored finds them.
func (d *Document) hasStored() bool {
	for _, name := range d.pkg.Names() {
		if d.pkg.ContentType(name) == typeFixedDocument || strings.HasSuffix(name, ".fdoc") {
			return true
		}
	}
	return false
}

// stored returns the FixedDocument parts of the archive, in the order it
// stores them: those its table of content types declares FixedDocuments,
// by name or by extension, and those named .fdoc. At most maxDocuments
// are returned; the rest are counted in DocsCut.
func (d *Document) stored() []string {
	var out []string
	for _, name := range d.pkg.Names() {
		if d.pkg.ContentType(name) != typeFixedDocument && !strings.HasSuffix(name, ".fdoc") {
			continue
		}
		if len(out) >= maxDocuments {
			d.DocsCut++
			continue
		}
		out = append(out, name)
	}
	return out
}

// document reads the FixedDocument part of document i: its pages, and
// the names it lists as addressable on each. A part that breaks off
// gives the pages it lists before the damage, and one that cannot be
// read or is no FixedDocument none: damage says why. err is that of the
// limit on decompressed bytes, which ends the reading of the package.
func (d *Document) document(s *xmlscan.Scanner, i int) (damage, err error) {
	name := d.Docs[i].Part
	closer, err := d.pkg.Scan(name, s, &scanOptions)
	if limitCut(err) {
		return nil, partError(d.pkg.Label(name), err)
	} else if err != nil {
		d.listUnread = true
		return partError(d.pkg.Label(name), err), nil
	}
	defer closer.Close()
	defer d.noteCuts(s)
	page := int32(-1) // the page whose PageContent is open
	for {
		k := d.next(s, name)
		if k == xmlscan.EOF {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		if s.Depth() == 1 && !s.Is(spFixed, "FixedDocument") {
			return fmt.Errorf("%w: %s is not a FixedDocument", gofastcore.ErrMalformed, d.pkg.Label(name)), nil
		}
		if s.Depth() == 1 {
			d.rooted = true
			d.noteFormat(s)
		}
		switch {
		case s.Is(spFixed, "PageContent"):
			page = -1
			src, ok := s.Attr(xmlscan.NoSpace, "Source")
			if !ok || len(src) == 0 {
				continue
			}
			if len(d.Pages) >= maxPages {
				d.PagesCut++
				continue
			}
			page = int32(len(d.Pages))
			d.Pages = append(d.Pages, Page{Part: opc.Resolve(name, string(src)), Doc: i})
		case s.Is(spFixed, "LinkTarget") && page >= 0:
			v, ok := s.Attr(xmlscan.NoSpace, "Name")
			if !ok || len(v) == 0 {
				continue
			}
			if len(v) > MaxName {
				d.LongTargets++
				d.LongTargetBytes += int64(len(v))
				continue
			}
			if len(d.targets) >= maxTargets {
				d.TargetsCut++
				continue
			}
			if d.targets == nil {
				d.targets = map[target]int32{}
			}
			// The first page that lists a name has it.
			key := target{i, string(v)}
			if _, ok := d.targets[key]; !ok {
				d.targets[key] = page
			}
		}
	}
	if err := s.Err(); limitCut(err) {
		return nil, partError(d.pkg.Label(name), err)
	} else if err != nil {
		d.listUnread = true
		return partError(d.pkg.Label(name), err), nil
	}
	return nil, nil
}

// Package returns the package of the document.
func (d *Document) Package() *opc.Package { return d.pkg }

// MIME returns the media type of the document's format.
func (d *Document) MIME() string {
	if d.OpenXPS {
		return MIMEOpenXPS
	}
	return MIMEXPS
}

// errSpent is the error of a part that is longer than a document may be.
var errSpent = errors.New("the limit on decompressed bytes was reached")

// limitCut reports whether err, of opening or reading a part, is the
// limit on decompressed bytes reached rather than damage.
func limitCut(err error) bool {
	return errors.Is(err, opc.ErrBudget) || errors.Is(err, errSpent)
}

// counted reads a part for a page and counts what it reads to the page,
// up to a bound.
type counted struct {
	r     io.Reader
	n     *int64
	left  int64
	spent *bool
}

func (c *counted) Read(p []byte) (int, error) {
	if c.left <= 0 {
		*c.spent = true
		return 0, errSpent
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	*c.n += int64(n)
	c.left -= int64(n)
	return n, err
}

// rested reads a part that belongs to no page and counts what it reads
// against what is left for such parts (Document.rest). Past that it
// hands on what there was room for, with opc.ErrBudget, as a part read
// through the package is cut by its budget.
type rested struct {
	io.ReadCloser
	rest *atomic.Int64
}

func (r *rested) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		if left := r.rest.Add(-int64(n)); left < 0 {
			return max(n+int(max(left, -int64(n))), 0), opc.ErrBudget
		}
	}
	return n, err
}

// openRest opens a part that belongs to no page (rested).
func (d *Document) openRest(name string) (io.ReadCloser, error) {
	rc, err := d.pkg.Open(name)
	if err != nil {
		return nil, err
	}
	return &rested{rc, &d.rest}, nil
}

// scanRest is the package's Scan for a part that belongs to no page
// (rested). The caller closes the closer when it is done.
func (d *Document) scanRest(name string, s *xmlscan.Scanner, opts *xmlscan.Options) (io.Closer, error) {
	rc, err := d.openRest(name)
	if err != nil {
		return nil, err
	}
	s.Reset(rc, d.pkg.Window(name, opts))
	return scanned{rc, s}, nil
}

// scanned closes a part and hands the window of its scanner back.
type scanned struct {
	io.Closer
	s *xmlscan.Scanner
}

func (r scanned) Close() error {
	r.s.Release()
	return r.Closer.Close()
}

// released closes a part and hands the window of its scanner back,
// once what the scanner counted of the part is counted to the page.
type released struct {
	io.Closer
	s    *xmlscan.Scanner
	info *PageInfo
}

func (r released) Close() error {
	r.info.CharRefs += r.s.Stats.CharRefsReplaced
	r.info.InvalidUTF8 += r.s.Stats.InvalidUTF8
	addCuts(&r.info.XMLCuts, &r.s.Stats)
	r.s.Release()
	return r.Closer.Close()
}

// scan opens the part name for the page that info describes and returns
// a scanner over it: what is read of it is counted to the page, which
// may read no more than a document may in all; past that the reading
// ends and the page is marked spent.
func (d *Document) scan(name string, s *xmlscan.Scanner, opts *xmlscan.Options, info *PageInfo) (io.Closer, error) {
	rc, err := d.pkg.Open(name)
	if err != nil {
		info.Spent = info.Spent || errors.Is(err, opc.ErrBudget)
		return nil, err
	}
	left := int64(math.MaxInt64)
	if info.limit < math.MaxInt64/2 {
		left = info.limit + 1 - info.Decoded
	}
	s.Reset(&counted{r: rc, n: &info.Decoded, left: left, spent: &info.Spent}, d.pkg.Window(name, opts))
	return released{rc, s, info}, nil
}

// noteRefs counts what the scanner read as U+FFFD in a part that
// belongs to no page: character references to no character, and bytes
// that are part of no character.
func (d *Document) noteRefs(s *xmlscan.Scanner) {
	if refs, invalid := s.Stats.CharRefsReplaced, s.Stats.InvalidUTF8; refs > 0 || invalid > 0 {
		d.mu.Lock()
		d.charRefs += refs
		d.invalidUTF8 += invalid
		d.mu.Unlock()
	}
	d.noteCuts(s)
}

// noteCuts counts what the bounds of the scanner cut of a part that
// belongs to no page, and what it read past that breaks a rule of XML.
func (d *Document) noteCuts(s *xmlscan.Scanner) {
	if s.Stats.Cuts() > 0 || s.Stats.Malformed.Total() > 0 {
		d.mu.Lock()
		addCuts(&d.xmlCuts, &s.Stats)
		d.mu.Unlock()
	}
}

// XMLCuts returns what the bounds of the XML scanner cut of the parts
// that belong to no page and have been read so far, and what it read
// past in them that breaks a rule of XML (its Malformed), with what
// go-fast-core's package read itself breaks of those rules: the table of
// content types and the relationships parts read so far, a page's too
// (opc's Package.Malformed).
func (d *Document) XMLCuts() xmlscan.Stats {
	d.mu.Lock()
	st := d.xmlCuts
	d.mu.Unlock()
	if d.pkg != nil {
		m := d.pkg.Malformed()
		st.Malformed.Add(&m)
	}
	return st
}

// addCuts adds the cuts that src counts to dst, every count that
// xmlscan.Stats.Cuts adds up (Stats.AddCuts), and what breaks a rule of
// XML (Stats.Malformed).
func addCuts(dst, src *xmlscan.Stats) {
	dst.AddCuts(src)
	dst.Malformed.Add(&src.Malformed)
}

// Unmapped returns how many character references to no character, and
// how many bytes that are part of no character, were read as U+FFFD in
// the parts of the document that belong to no page and have been read so
// far: its properties, its outline, its signature definitions.
func (d *Document) Unmapped() (refs, invalid int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.charRefs, d.invalidUTF8
}

// sfnt reports whether data begins as a TrueType or OpenType program
// does.
func sfnt(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	switch string(data[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "ttcf", "true":
		return true
	}
	return false
}

// deobfuscate returns the font program data of the part name with its
// first 32 bytes restored (clearHead), in a copy; data is returned as it
// is when the name is no such identifier.
func deobfuscate(data []byte, name string) []byte {
	head, ok := clearHead(data, name)
	if !ok {
		return data
	}
	out := append([]byte(nil), data...)
	copy(out, head[:])
	return out
}

// clearHead returns the first 32 bytes of the font program data of the
// part name restored: they are combined with the 16 bytes that the 32
// hexadecimal digits of the name's last segment spell, the last of them
// first, twice over. ok is false when the name is no such identifier or
// data is shorter.
func clearHead(data []byte, name string) (head [32]byte, ok bool) {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.IndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	var key [16]byte
	n := 0
	for i := 0; i < len(name); i++ {
		c := name[i]
		var v byte
		switch {
		case c >= '0' && c <= '9':
			v = c - '0'
		case c >= 'a' && c <= 'f':
			v = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			v = c - 'A' + 10
		case c == '-' || c == '{' || c == '}':
			continue
		default:
			return head, false
		}
		if n >= 32 {
			return head, false
		}
		if n%2 == 0 {
			key[n/2] = v << 4
		} else {
			key[n/2] |= v
		}
		n++
	}
	if n != 32 || len(data) < 32 {
		return head, false
	}
	copy(head[:], data)
	for i := range 16 {
		head[i] ^= key[15-i]
		head[i+16] ^= key[15-i]
	}
	return head, true
}
