// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"fmt"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/font"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
)

// What a fixed bound of this library leaves out of what reaches the
// output (text, names, values, addresses) is reported as limit.exceeded,
// an error, once for each bound on the part or the document it was cut
// from, with a count: go-fast-core's rule. What is cut is counted while
// it is read (file.Cuts) and the warning made at the end, so that it does
// not depend on the order of reading. A bound on what is used only inside
// the library is not reported, and an ordinary file does not reach a
// bound: those that files of the corpus reached were raised.

// Bounds of the reading of XML: XFA forms and the metadata packet.
const (
	maxXFAPieces = 4096 // pieces of text of one field
	maxXFADepth  = 64
	// A program's list in the packet, such as Illustrator's swatches,
	// has hundreds of values: 512 is the most in the corpus.
	maxXMPValues = 1 << 14 // values of one property
	maxXMPTotal  = 1 << 16 // values of the whole packet
	maxXMLAttrs  = 256     // attributes of one element
)

// The bounds, by what they leave out.
var (
	// Of the document.
	boundName        = &file.Bound{Key: "names", Message: file.CutMessage("names", "names", maxNameBytes)}
	boundAttachments = &file.Bound{Key: "attached files", Message: file.PastMessage("attached files", "files", maxAttachments)}
	boundScripts     = &file.Bound{Key: "scripts", Message: file.PastMessage("scripts", "scripts", maxScripts)}
	boundActions     = &file.Bound{Key: "chained actions", Message: func(n, _ int64) string {
		return fmt.Sprintf("actions past %d levels of a chain of actions, or past the first %d of one list of next actions, were not looked at, nor the actions chained to them (%d actions)", maxActionChain, maxActionChain, n)
	}}
	boundFields     = &file.Bound{Key: "form fields", Message: file.MoreMessage("the form", "fields", maxFields)}
	boundFieldDepth = &file.Bound{Key: "form field levels", Message: func(n, _ int64) string {
		return fmt.Sprintf("the names of form fields past %d levels of fields above them were not read (%d fields)", maxFieldDepth, n)
	}}
	boundChoices      = &file.Bound{Key: "choice options", Message: file.PastMessage("options of choice fields", "options", maxChoices)}
	boundOutline      = &file.Bound{Key: "outline entries", Message: file.MoreMessage("the outline", "entries", maxOutlineItems)}
	boundOutlineDepth = &file.Bound{Key: "outline levels", Message: file.MoreMessage("the outline", "levels", maxOutlineDepth)}
	boundTree         = &file.Bound{Key: "name trees", Message: func(n, _ int64) string {
		return fmt.Sprintf("name trees and number trees past %d nodes, %d entries or %d levels were not read further: attached files, scripts, destinations or page labels (%d trees)", maxTreeNodes, maxTreeEntries, maxTreeDepth, n)
	}}
	boundInfo      = &file.Bound{Key: "information entries", Message: file.PastMessage("entries of the document information", "entries", maxVariables)}
	boundXMPProps  = &file.Bound{Key: "metadata properties", Message: file.PastMessage("properties of the metadata packet", "properties", maxVariables)}
	boundXMPValues = &file.Bound{Key: "metadata values", Message: file.PastMessage("values of one property of the metadata packet", "values", maxXMPValues)}
	boundXMPTotal  = &file.Bound{Key: "metadata values, all", Message: file.PastMessage("values of the metadata packet", "values", maxXMPTotal)}
	boundXMLAttrs  = &file.Bound{Key: "xml attributes", Message: file.PastMessage("attributes of one XML element", "attributes", maxXMLAttrs)}
	// What the other bounds of the XML scanner cut, in its own words.
	boundXMLValues   = &file.Bound{Key: "xml values", Message: func(n, _ int64) string { return (&xmlscan.Stats{ValuesCut: int(n)}).CutMessage() }}
	boundXMLNames    = &file.Bound{Key: "xml names", Message: func(n, _ int64) string { return (&xmlscan.Stats{NamesCut: int(n)}).CutMessage() }}
	boundXMLBindings = &file.Bound{Key: "xml namespaces", Message: func(n, _ int64) string { return (&xmlscan.Stats{BindingsCut: int(n)}).CutMessage() }}
	boundXMLEntities = &file.Bound{Key: "xml entities", Message: func(n, _ int64) string { return (&xmlscan.Stats{EntitiesCut: int(n)}).CutMessage() }}
	boundXMLDepth    = &file.Bound{Key: "xml depth", Message: func(n, _ int64) string { return (&xmlscan.Stats{Flattened: int(n)}).CutMessage() }}
	boundXMLDoctypes = &file.Bound{Key: "xml doctypes", Message: func(n, _ int64) string { return (&xmlscan.Stats{DoctypesCut: int(n)}).CutMessage() }}
	boundXMLTags     = &file.Bound{Key: "xml tags", Message: func(n, _ int64) string { return (&xmlscan.Stats{TagsCut: int(n)}).CutMessage() }}
	boundXMLPIs      = &file.Bound{Key: "xml processing instructions", Message: func(n, _ int64) string { return (&xmlscan.Stats{PIsCut: int(n)}).CutMessage() }}
	boundXMLRefs     = &file.Bound{Key: "xml references", Message: func(n, _ int64) string { return (&xmlscan.Stats{RefsCut: int(n)}).CutMessage() }}
	boundXMLDeep     = &file.Bound{Key: "xml deep names", Message: func(n, _ int64) string { return (&xmlscan.Stats{DeepNamed: int(n)}).CutMessage() }}
	boundXMLDeepNS   = &file.Bound{Key: "xml deep bindings", Message: func(n, _ int64) string { return (&xmlscan.Stats{DeepBindings: int(n)}).CutMessage() }}
	boundXFAPieces   = &file.Bound{Key: "xfa pieces", Message: file.PastMessage("pieces of text of one field of the XFA form's data", "pieces", maxXFAPieces)}
	boundXFADepth    = &file.Bound{Key: "xfa levels", Message: file.MoreMessage("the XFA form's data", "levels", maxXFADepth)}

	// Of a page.
	boundHref = &file.Bound{Key: "link addresses", Message: func(n, _ int64) string {
		return fmt.Sprintf("links whose address is longer than %d bytes were not kept (%d links)", maxHrefBytes, n)
	}}
	boundAnchors = &file.Bound{Key: "anchor names", Message: func(n, bytes int64) string {
		return fmt.Sprintf("names of places longer than %d bytes are not anchors (%d names, %d bytes)", maxAnchorBytes, n, bytes)
	}}
	// Counted once on the part of the page it labels.
	boundPageLabel = &file.Bound{Key: "page labels", Message: func(_, bytes int64) string {
		return fmt.Sprintf("the page's label is longer than %d bytes and is not given as the page label of the blocks on the page (%d bytes)", maxPageLabelBytes, bytes)
	}}
	// Without a count: the file can declare a grid where the page has one of
	// another size.
	boundTableCells = &file.Bound{Key: "table cells", Message: func(_, _ int64) string {
		return fmt.Sprintf("a grid of more than %d cells (rows times columns) is not given as a table; its text is laid out as the rest of the page is", maxTableCells)
	}}
	boundUnder = &file.Bound{Key: "text under images", Message: func(n, _ int64) string {
		return fmt.Sprintf("the page has too many images to compare each with its text: its smallest images do not say how much text is under them (%d images)", n)
	}}
	// Of a page of an XPS document.
	boundXPSLinks = &file.Bound{Key: "links", Message: func(n, _ int64) string {
		return fmt.Sprintf("links of a page past %d were not kept (%d links)", xps.MaxLinks, n)
	}}
	boundXPSAnchors = &file.Bound{Key: "anchors", Message: func(n, _ int64) string {
		return fmt.Sprintf("addressable names of a page past %d are not anchors (%d names)", xps.MaxAnchors, n)
	}}
	boundXPSMarks = &file.Bound{Key: "named elements", Message: func(n, _ int64) string {
		return fmt.Sprintf("what the story fragments of a page declare of named elements past %d, or of names longer than %d bytes, was not read: their paragraphs, list items, table cells, order and headers and footers; their text is read (%d elements)", xps.MaxMarks, xps.MaxName, n)
	}}
	boundXPSCells = &file.Bound{Key: "story table cells", Message: func(n, _ int64) string {
		return fmt.Sprintf("table cells of the story fragments of a page past %d were not read as cells (%d cells)", xps.MaxCells, n)
	}}
	boundXPSFonts = &file.Bound{Key: "fonts", Message: func(n, _ int64) string {
		b := xps.Bounds()
		return fmt.Sprintf("fonts of a page past the bounds on the fonts of a document (%d font parts, %d faces, %d MiB of programs and faces kept), or with a table past the first %d MiB of a longer program, were not read; the text set in them is placed by the advances the page states (%d fonts)",
			b.Parts, b.Faces, b.Bytes>>20, font.MaxFaceBytes>>20, n)
	}}
	boundXPSPageFonts = &file.Bound{Key: "page fonts", Message: func(n, _ int64) string {
		return fmt.Sprintf("fonts a page names past %d were not looked up; the text set in them is placed by the advances the page states (%d elements)", xps.Bounds().PageFonts, n)
	}}
	// What is read of an image of an XPS document to find its size.
	boundXPSImageLimit = &file.Bound{Key: "image sizes", Message: func(n, _ int64) string {
		if n == 1 {
			return gofastcore.DecodeLimitMessage("the size of 1 image on the page is not read")
		}
		return gofastcore.DecodeLimitMessage(fmt.Sprintf("the sizes of %d images on the page are not read", n))
	}}
	boundXPSImageHeader = &file.Bound{Key: "image headers", Message: func(n, _ int64) string {
		return fmt.Sprintf("images whose size is not in their first %d bytes, all that is read of one to find it, are given no size (%d images)", xps.MaxImageHeader, n)
	}}
	boundXPSImageHeaders = &file.Bound{Key: "image headers, all", Message: func(n, _ int64) string {
		return fmt.Sprintf("the sizes of images are not read once %d bytes of the images of the document have been read to find them; these are given no size (%d images)", xps.MaxImageHeaders, n)
	}}
	boundAlt     = &file.Bound{Key: "figure descriptions", Message: file.CutMessage("descriptions of figures and formulas", "descriptions", maxAltBytes)}
	boundPageAlt = &file.Bound{Key: "figure descriptions, all", Message: func(n, _ int64) string {
		return fmt.Sprintf("descriptions of figures and formulas are not read once those of the page have %d bytes (%d descriptions)", maxPageAltBytes, n)
	}}
	boundMCIDs = &file.Bound{Key: "marked-content identifiers", Message: func(n, _ int64) string {
		return fmt.Sprintf("marked-content identifiers of a page past %d were not looked up in the structure tree, for their roles, headings, table cells and the descriptions of figures and formulas; their text is read (%d identifiers)", maxPageMCIDs, n)
	}}
	boundImagePixels = &file.Bound{Key: "image pixels", Message: func(n, _ int64) string {
		return fmt.Sprintf("images of more than %d pixels, or %d on a side, were not given their data (%d images)", maxImagePixels, 1<<20, n)
	}}
	boundPictures = &file.Bound{Key: "pictures", Message: func(n, _ int64) string {
		return fmt.Sprintf("images were given as the file holds them, or with fewer pixels than their mask has, not as the page shows them: one is made only up to %d pixels, %d scans of a JPEG and %d bytes of memory, and all of them up to %d times the limit on decoded bytes (%d images)", maxImagePixels, corepicture.MaxScans, corepicture.MaxBytes, pictureWork, n)
	}}
	boundPictureRoom = &file.Bound{Key: "pictures, all", Message: func(n, _ int64) string {
		return gofastcore.DecodeLimitMessage(fmt.Sprintf("the data of images is not included, for which %d times as much is decoded as for the pages (%d images)", pictureWork, n))
	}}
	boundPictureFiles = &file.Bound{Key: "pictures, files", Message: func(n, _ int64) string {
		return gofastcore.DecodeLimitMessage(fmt.Sprintf("images that are files of their own, as JPEG is, are read up to as many bytes, and the data of those after them is not included (%d images)", n))
	}}
	boundPictureData = &file.Bound{Key: "pictures, data", Message: func(n, _ int64) string {
		return gofastcore.DecodeLimitMessage(fmt.Sprintf("the data of images is given up to as many bytes, and that of the images after them is not included (%d images)", n))
	}}
	boundPictureStream = &file.Bound{Key: "pictures, one stream", Message: func(n, _ int64) string {
		return fmt.Sprintf("images that decode to more than the limit for one stream were not given their data (%d images)", n)
	}}
	boundImageWork = &file.Bound{Key: "image work", Message: func(n, _ int64) string {
		return fmt.Sprintf("images whose colour space's function would take more than %d operations, or more than the %d of a document, were not given their data (%d images)", maxFunctionWork, maxFunctionWorkAll, n)
	}}
)

// cutDoc counts what a bound left out of the document; f may be nil, where
// nothing is counted.
func cutDoc(f *file.File, b *file.Bound, n, bytes int64) {
	if f != nil && n > 0 {
		f.Cut(b, n, bytes)
	}
}

// cutOnce counts what a bound left out of what id names, once.
func cutOnce(f *file.File, b *file.Bound, id string, n, bytes int64) {
	if f != nil && n > 0 {
		f.CutOnce(b, id, n, bytes)
	}
}

// xmlScanCuts are the bounds of the XML scanner that the reading of a
// packet counts when it ends (xmlScan.close), each with its count in the
// scanner's Stats: every count that xmlscan.Stats.Cuts adds up but
// AttrsCut, which is counted as the attributes are met (boundXMLAttrs).
// TestXMLScanCutsAll holds that none is left out.
var xmlScanCuts = []struct {
	b *file.Bound
	n func(*xmlscan.Stats) int
}{
	{boundXMLValues, func(st *xmlscan.Stats) int { return st.ValuesCut }},
	{boundXMLNames, func(st *xmlscan.Stats) int { return st.NamesCut }},
	{boundXMLBindings, func(st *xmlscan.Stats) int { return st.BindingsCut }},
	{boundXMLEntities, func(st *xmlscan.Stats) int { return st.EntitiesCut }},
	{boundXMLDepth, func(st *xmlscan.Stats) int { return st.Flattened }},
	{boundXMLDoctypes, func(st *xmlscan.Stats) int { return st.DoctypesCut }},
	{boundXMLTags, func(st *xmlscan.Stats) int { return st.TagsCut }},
	{boundXMLPIs, func(st *xmlscan.Stats) int { return st.PIsCut }},
	{boundXMLRefs, func(st *xmlscan.Stats) int { return st.RefsCut }},
	{boundXMLDeep, func(st *xmlscan.Stats) int { return st.DeepNamed }},
	{boundXMLDeepNS, func(st *xmlscan.Stats) int { return st.DeepBindings }},
}

// cutFunc counts what a bound left out; id, when it is not "", names
// what it was left out of, to count it once. The readers of XML count
// through one.
type cutFunc func(b *file.Bound, id string, n, bytes int64)

// cutter is the cutFunc of the document of f.
func cutter(f *file.File) cutFunc {
	return func(b *file.Bound, id string, n, bytes int64) {
		if id == "" {
			cutDoc(f, b, n, bytes)
		} else {
			cutOnce(f, b, id, n, bytes)
		}
	}
}

// warnCuts gives the part the warnings of what bounds left out of it.
func warnCuts(part *gofastcore.Part, c *file.Cuts) {
	for _, w := range c.Warnings() {
		part.Warn(w.Severity, w.Code, w.Message)
	}
	c.Reset()
}
