package gofastpdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"maps"
	"math"
	"strings"
	"sync/atomic"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-core/envelope"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/font"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
	"github.com/go-fast-docs/go-fast-pdf/internal/xps"
)

// XPS and OpenXPS.
//
// An XPS document is a package (a zip archive of parts, as a Word file
// is) whose pages are fixed layouts: runs of glyphs at stated places,
// paths and images, on pages of a stated size. That is what a PDF page
// is once its content stream is interpreted, and from there on the two
// are read by the same code: the text is put in reading order and made
// into paragraphs, headings, lists and tables, the pages are compared
// for their running lines, and a paragraph that goes on over a page
// break is found, all as for a PDF without tags.
//
// What differs is in internal/xps: the package, the pages' markup, the
// fonts. The package itself, its XML and the limits on what it may
// decompress to are go-fast-core's (opc, xmlscan).

// WarnFontUnreadable: text of a page of an XPS document is set in a
// font that the package does not have or that cannot be read. The text
// is what the page says it is; it is placed by the advances the page
// states, and by half the font size for a glyph without one.
const WarnFontUnreadable = xps.WarnFontUnreadable

var compoundSignature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// noFixedError is the error of a zip archive in which no XPS document is
// found. Such an input is still read as a PDF file, which may have a zip
// archive around it or before it; when it is none either, this is its
// error, and not what a PDF file lacks.
type noFixedError struct{ err error }

func (e *noFixedError) Error() string { return e.err.Error() }
func (e *noFixedError) Unwrap() error { return e.err }

// openFixed opens data when it is an XPS or OpenXPS document. It returns
// nil and no error for what is no zip archive, which is then read as a
// PDF file; a noFixedError for a zip archive that holds no XPS document
// (OpenBytes); and another error for an XPS document that cannot be
// read, or for the envelope that holds an encrypted package, which an
// XPS document under rights management is in.
func openFixed(data []byte, budget int64) (*xps.Document, error) {
	switch {
	case bytes.HasPrefix(data, compoundSignature):
		cf, err := cfb.OpenDirectory(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, nil
		}
		// What protects the package, and the words for it, are
		// go-fast-core's: the same test and the same text as for an
		// encrypted Office document.
		if p := envelope.Detect(cf); p != envelope.None {
			return nil, fmt.Errorf("gofastpdf: %s: %w", envelope.Message(p, "package"), gofastcore.ErrUnsupported)
		}
		return nil, nil
	case bytes.HasPrefix(data, []byte("PK")):
		d, err := xps.Open(bytes.NewReader(data), int64(len(data)), xps.Limits{MaxDecodedBytes: budget})
		switch {
		case errors.Is(err, xps.ErrNotXPS):
			return nil, nil
		case errors.Is(err, xps.ErrNoDocument):
			return nil, &noFixedError{fmt.Errorf("gofastpdf: %w: the input is a zip archive that holds no XPS document: %s",
				gofastcore.ErrUnsupported, noDocument(err))}
		case errors.Is(err, xps.ErrNothingLeft):
			return nil, &noFixedError{fmt.Errorf("gofastpdf: %w: the input is a zip archive that is cut short or damaged, and what is left of it holds no XPS document: no relationships that name a fixed representation, no part that lists documents and no fixed document",
				gofastcore.ErrMalformed)}
		case err != nil:
			return nil, fmt.Errorf("gofastpdf: %w", err)
		}
		return d, nil
	}
	return nil, nil
}

// noDocument says what is the case in a zip archive that holds no XPS
// document (xps.ErrNoDocument): what its relationships are, and what
// was looked for in their place.
func noDocument(err error) string {
	var e *xps.NoDocumentError
	errors.As(err, &e)
	if e == nil {
		e = &xps.NoDocumentError{Rels: xps.RelsSilent}
	}
	rels := map[string]string{
		xps.RelsMissing:   "it has no relationships part (_rels/.rels)",
		xps.RelsSilent:    "its relationships (_rels/.rels) name no fixed representation",
		xps.RelsOther:     "its relationships (_rels/.rels) name no fixed representation, and name the main part of a document of another kind",
		xps.RelsElsewhere: "its relationships (_rels/.rels) name no fixed representation, and lead to a part that it holds with the content type of the main part of a document of another kind; what it has that is named or typed as a list of documents or as a fixed document is not read in the place of that",
	}[e.Rels]
	switch {
	case e.Rels == xps.RelsOther, e.Rels == xps.RelsElsewhere:
		return rels
	case e.NoPage:
		return rels + ", and what it has that is named or typed as a list of documents or as a fixed document leads to no page"
	}
	return rels + ", and it has no part that lists documents and no fixed document"
}

// Format returns the name of the file's format, as Source.Format has
// it: Format for a PDF file, FormatXPS or FormatOpenXPS.
func (f *File) Format() string {
	switch {
	case f.x == nil:
		return Format
	case f.x.OpenXPS:
		return FormatOpenXPS
	}
	return FormatXPS
}

// mime returns the media type of the file's format.
func (f *File) mime() string {
	if f.x != nil {
		return f.x.MIME()
	}
	return "application/pdf"
}

// describeFixed reads what an XPS document says about itself: the core
// properties of its package.
func (f *File) describeFixed() {
	d := &f.desc
	defer func() {
		if r := recover(); r != nil {
			*d = described{}
		}
	}()
	// What follows the end of the archive: its text, when it is text, in
	// the stored part, as go-fast-ooxml keeps it (input.trailing_data).
	if data, total := f.x.Package().Trailing(); total > 0 {
		text, n, _ := afterEnd(data)
		// The package reads what follows the end whole: it finds the end
		// in the last 64 KiB and some, and reads up to opc.MaxTrailing.
		if n > 0 {
			d.afterEnd = total
		}
		if text != "" {
			d.stored = []gofastcore.Block{{Kind: gofastcore.KindParagraph, Text: text, Origin: gofastcore.OriginNative,
				Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredAfterEnd}}}
		}
	}
	// The outline: the entries of the structure of each fixed document.
	o := f.x.Outline(f.textLimit)
	for _, e := range o.Entries {
		d.outline = append(d.outline, gofastcore.OutlineItem{Title: fixedText(e.Title, &f.controls), Level: e.Level, Part: e.Page})
	}
	d.outlineCut = o.Cut
	f.fixedOutlineMany, f.fixedStructureDamaged, f.fixedStructureSpent = o.Many, o.Damaged, o.Spent
	f.fixedTitlesCut, f.fixedLevels = o.TitlesCut, o.Levels
	// The signature definitions, which a page would read otherwise: what
	// they decompress to is counted against what is left for the parts
	// that belong to no page, as the outline's is, and so are read in the
	// same place whichever page is read first.
	f.x.Intents(0)
	p, ok := f.x.Properties()
	f.fixedPropsDamaged, f.fixedPropsSpent, f.fixedPropsCut = p.Damaged, p.Spent, p.Cut
	if !ok {
		return
	}
	md := &d.meta
	val := func(s string) string { return fixedText(s, &f.controls) }
	md.Title, md.Subject, md.Language = val(p.Title), val(p.Subject), val(p.Language)
	// One field, one entry: it is free text and is not split.
	if a := val(p.Creator); a != "" {
		md.Authors = []string{a}
	}
	if k := val(p.Keywords); k != "" {
		md.Keywords = []string{k}
	}
	md.Created, md.Modified = f.fixedDate(md, p.Created, "created"), f.fixedDate(md, p.Modified, "modified")
	// When the document was last printed is kept as the file writes it,
	// under the key go-fast-rtf gives an RTF file's \printim, and the
	// identifier under the key go-fast-html gives an e-book's
	// dc:identifier, as go-fast-ooxml keeps an Office document's. A
	// value that is not a date that can be read is kept as written too,
	// and the document says so, as of the other dates (fixedWarnings).
	printed := strings.TrimSpace(val(p.LastPrinted))
	if printed != "" && packageTime(p.LastPrinted).IsZero() {
		f.fixedBadDates = append(f.fixedBadDates, "printed")
	}
	for _, e := range [][2]string{{"description", p.Description}, {"last_modified_by", p.LastModifiedBy}, {"revision", p.Revision},
		{"category", p.Category}, {"content_status", p.ContentStatus}, {"printed", printed}, {"identifier", p.Identifier}} {
		if v := val(e[1]); v != "" {
			if md.Extra == nil {
				md.Extra = map[string]string{}
			}
			md.Extra[e[0]] = v
		}
	}
}

// charRefsWarning is the warning for n character references that name
// no character, in the words the go-fast libraries share for it. It is a
// warning of its own, beside any other of its code: the count takes in
// every such reference that was read, also one whose value is in no
// block.
func charRefsWarning(n int) gofastcore.Warning {
	message := fmt.Sprintf("%d character references name no character (&#0;, a surrogate or a number past U+10FFFF) and are read as U+FFFD", n)
	if n == 1 {
		message = "1 character reference names no character (&#0;, a surrogate or a number past U+10FFFF) and is read as U+FFFD"
	}
	return gofastcore.Warning{Code: gofastcore.WarnTextUnmappedGlyphs, Severity: gofastcore.SeverityWarning, Message: message}
}

// invalidUTF8Warning is the warning for n bytes of a part written in
// UTF-8 that are part of no character, in the words the go-fast
// libraries share for it. The scanner of go-fast-core reads each as
// U+FFFD and counts it.
func invalidUTF8Warning(n int) gofastcore.Warning {
	message := fmt.Sprintf("%d byte sequences are not valid UTF-8 and are read as U+FFFD", n)
	if n == 1 {
		message = "1 byte sequence is not valid UTF-8 and is read as U+FFFD"
	}
	return gofastcore.Warning{Code: gofastcore.WarnTextUnmappedGlyphs, Severity: gofastcore.SeverityWarning, Message: message}
}

// fixedDocuments says "1 fixed document" or "n fixed documents".
func fixedDocuments(n int) string {
	if n == 1 {
		return "1 fixed document"
	}
	return fmt.Sprintf("%d fixed documents", n)
}

// fixedText returns a string of an XPS document that is text to be read,
// such as a title, as the strings of a PDF are given: without control
// characters, which rm counts, and with ligatures and presentation forms
// written as their letters.
func fixedText(s string, rm *removed) string {
	return charset.Letters(cleanText(s, rm))
}

// describedImages reports of each image of a page whether the file says
// what it shows (AutomationProperties.HelpText, or Name): whether the
// text of its block, as it is made, is not empty. nil when none does.
func describedImages(images []extract.Image) []bool {
	var says []bool
	for i := range images {
		// The control characters are counted where the text is used.
		if images[i].Alt == "" || strings.TrimSpace(fixedText(images[i].Alt, nil)) == "" {
			continue
		}
		if says == nil {
			says = make([]bool, len(images))
		}
		says[i] = true
	}
	return says
}

// packageTime reads a date of the core properties: the W3C profile of
// ISO 8601, of which everything after the year may be missing. It
// returns the zero time for anything else.
func packageTime(s string) time.Time {
	s = string(bytes.TrimSpace([]byte(s)))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04Z07:00", "2006-01-02T15:04", "2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// fixedDate reads the date s of the core properties, dcterms:created or
// dcterms:modified as key names it. A date that cannot be read is kept
// as written in Metadata.Extra under key, as a PDF's is (keepDate), and
// the document says so (fixedWarnings).
func (f *File) fixedDate(md *gofastcore.Metadata, s, key string) time.Time {
	if t := packageTime(s); !t.IsZero() {
		return t
	}
	if v := strings.TrimSpace(fixedText(s, &f.controls)); v != "" {
		keepDate(nil, md, key, v, "")
		f.fixedBadDates = append(f.fixedBadDates, key)
	}
	return time.Time{}
}

// doctypeCounts counts the document type declarations with an internal
// subset passed over in the parts of an XPS document, by part: those of
// a part that several pages share count once (xps.Doctypes).
type doctypeCounts = xps.Doctypes

// fixedWarnings returns the warnings of an XPS document as a whole.
// doctypes are the document type declarations passed over in the parts
// read for its pages.
func (f *File) fixedWarnings(outside xps.Externals, doctypes doctypeCounts) []gofastcore.Warning {
	var ws []gofastcore.Warning
	add := func(severity gofastcore.Severity, code, message string) {
		ws = append(ws, gofastcore.Warning{Code: code, Severity: severity, Message: cleanString(message)})
	}
	// What is damaged in the package, each kind said in the document's one
	// input.stream_damaged (core's rule: a shared code once per document).
	damage := func(message string) {
		ws = merged(ws, gofastcore.WarnInputStreamDamaged, gofastcore.SeverityWarning, cleanString(message))
	}
	pkg := f.x.Package()
	if rec := pkg.Recovered(); rec != nil {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, rec.Message(pkg.Label))
	}
	// A package must have its table of content types; one without it is
	// read by what leads to its parts, and says so (as go-fast-ooxml does).
	if !pkg.Typed() {
		ws = merged(ws, gofastcore.WarnInputRepaired, gofastcore.SeverityInfo,
			"the package has no table of content types ([Content_Types].xml); its parts were read by the relationships and references that lead to them and by their names")
	}
	// A fixed representation named by a type written otherwise than the
	// format has it.
	if f.x.LooseType {
		ws = repaired(ws, "the relationships of the package (_rels/.rels) name the fixed representation by a type written otherwise than the format has it (in other letters, with https, or with white space or a slash after it); it was read as that type")
	}
	// A package whose relationships do not lead to the part that lists
	// its documents: how that part was found, or that there is none.
	if by := f.x.StartBy; by != "" {
		why := map[string]string{
			xps.RelsMissing: "the package has no relationships part (_rels/.rels), which names the part that lists its documents",
			xps.RelsUnread:  "the relationships of the package (_rels/.rels), which name the part that lists its documents, cannot be read to their end and name no such part before the damage",
			xps.RelsSilent:  "the relationships of the package (_rels/.rels) name no part that lists its documents (no fixed representation)",
		}[f.x.Rels]
		how := map[string]string{
			xps.StartByType: "that part was found by its content type",
			xps.StartByName: "that part was found by its name (.fdseq)",
			xps.StartNone:   "the archive has no part of that content type or named .fdseq either",
		}[by]
		// The core properties, which the relationships name too: found
		// as that part was, when the package has them.
		switch f.x.CoreBy {
		case xps.CoreByType:
			how += "; the core properties were found by their content type"
		case xps.CoreByName:
			how += "; the core properties were found by their name (.psmdcp)"
		case xps.CoreSeveral:
			how += fmt.Sprintf("; %d parts have the content type or the name of the core properties, and nothing says which of them holds them: they are not read", f.x.CoreSeveral)
		}
		ws = repaired(ws, why+"; "+how)
	} else if f.x.Rels == xps.RelsUnread {
		damage("the relationships of the package (_rels/.rels) cannot be read to their end; what they name after the damage is not read")
	}
	if n := pkg.Ambiguous(); n > 0 {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputAmbiguous,
			fmt.Sprintf("%d members of the archive can be read in more than one way (a name written twice, or sizes that disagree); each was read as the directory of the archive says", n))
	}
	if n := pkg.BrokenPieces(); n > 0 {
		damage(
			fmt.Sprintf("%d parts of the package are stored in pieces that do not make a whole; they are not read", n))
	}
	// What reading the structure found, when it has been read.
	f.describe()
	if f.fixedStructureDamaged {
		damage(
			"the part that holds the outline of the document is damaged; the entries after the damage are not read")
	}
	if f.fixedStructureSpent {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("the outline of the document is read as far as the limit goes; the entries after that are not read"))
	}
	if f.fixedOutlineMany {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the outline has more than %d entries; the rest are not read", xps.MaxOutline))
	}
	if n := f.fixedTitlesCut; n == 1 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("1 outline title is longer than %d bytes and is cut there", xps.MaxTitle))
	} else if n > 1 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("%d outline titles are longer than %d bytes and are cut there", n, xps.MaxTitle))
	}
	if n := f.fixedLevels; n > 0 {
		what := "1 outline entry states a level"
		if n > 1 {
			what = fmt.Sprintf("%d outline entries state a level", n)
		}
		ws = repaired(ws, fmt.Sprintf("%s that is not a whole number from 1 to %d (OutlineLevel): a level above %d is read as %d, a fraction between 1 and %d as the whole number below it, anything else as 1",
			what, xps.MaxOutlineLevel, xps.MaxOutlineLevel, xps.MaxOutlineLevel, xps.MaxOutlineLevel))
	}
	// The relationships of the fixed documents, which name their outline
	// and their signature definitions: what they name before a cut or
	// damage is read.
	if n := f.x.RelsDamaged; n > 0 {
		damage(
			fmt.Sprintf("the relationships of %s cannot be read to their end; an outline or signature definitions named after the damage are not read", fixedDocuments(n)))
	}
	if n := f.x.RelsCut; n > 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(fmt.Sprintf("the relationships of %s are read as far as the limit goes; an outline or signature definitions named after that are not read", fixedDocuments(n))))
	}
	if f.fixedPropsDamaged {
		damage(
			"the part that holds the core properties of the document is damaged; the properties after the damage are not read")
	}
	if f.fixedPropsSpent {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("the core properties of the document are read as far as the limit goes; the properties after that are not read"))
	}
	for _, key := range f.fixedBadDates {
		what := "the dcterms:" + key + " of the core properties"
		if key == "printed" {
			what = "the cp:lastPrinted of the core properties"
		}
		ws = merged(ws, gofastcore.WarnInputRepaired, gofastcore.SeverityInfo, dateMessage(what, key))
	}
	if n := f.fixedPropsCut; n == 1 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("1 core property is longer than %d bytes and is cut there", xps.MaxPropertyBytes))
	} else if n > 1 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("%d core properties are longer than %d bytes and are cut there", n, xps.MaxPropertyBytes))
	}
	if _, cut, damaged, spent := f.x.Intents(0); cut || damaged || spent {
		if damaged {
			damage(
				"a part that holds the signature definitions of the document is damaged; what stands after the damage is not read")
		}
		if spent {
			add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				gofastcore.DecodeLimitMessage("the signature definitions of the document are read as far as the limit goes; what stands after that is not read"))
		}
		if cut {
			add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				"the signature definitions of the document say more than is read of what their signatures are to mean")
		}
	}
	// Data after the end of the archive is told where its text is, in
	// the stored part, and here when there is no such part to tell it.
	if w, ok := f.trailingData(); ok && !f.storedComes() {
		ws = append(ws, w)
	}
	refs, invalid := f.x.Unmapped()
	if refs > 0 {
		ws = append(ws, charRefsWarning(refs))
	}
	if invalid > 0 {
		ws = append(ws, invalidUTF8Warning(invalid))
	}
	cuts := f.x.XMLCuts()
	if cuts.Cuts() > 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, cuts.CutMessage())
	}
	// The document type declarations with an internal subset passed over
	// in the parts read, those of the pages too, each once, and what the
	// XML scanner read past that breaks a rule of XML in the parts that
	// belong to no page, in the document's one input.repaired warning
	// (core's rule: a shared code once per document).
	all := maps.Clone(doctypes)
	all.Merge(f.x.Doctypes())
	// Those the package passed over in the parts it reads itself, its
	// table of content types and relationships, each part once: a part
	// the reader read too (one a made-up package names as a page) counts
	// with the most either reading counted.
	n := all.Total()
	for part, k := range f.x.PackageDoctypes() {
		n += max(k-all[part].N, 0)
	}
	if msg := xmlscan.InternalSubsetMessage(n); msg != "" {
		ws = repaired(ws, msg)
	}
	if msg := cuts.Malformed.Message(); msg != "" {
		ws = repaired(ws, cleanString(msg))
	}
	if n := f.x.LongTargets; n > 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, boundAnchors.Message(n, f.x.LongTargetBytes))
	}
	if n := f.x.TargetsCut; n > 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the document lists %d addressable names more than are kept; links to them lead nowhere", n))
	}
	// The lists of documents and of pages, read up to their damage.
	if f.x.SequenceDamaged {
		damage(
			"the part that lists the documents of the sequence cannot be read to its end; the documents it names after the damage are not read")
	}
	if f.x.SequenceUnused {
		why := "leads to no fixed document that the package holds"
		if f.x.SequenceOther {
			why = "is not a FixedDocumentSequence"
		}
		if n := len(f.x.Docs); n == 1 {
			ws = repaired(ws, "the part that lists the documents of the sequence "+why+"; the 1 fixed document found in the archive is read in its place")
		} else {
			ws = repaired(ws, fmt.Sprintf("the part that lists the documents of the sequence %s; the %d fixed documents found in the archive are read in its place, in the order it stores them", why, n))
		}
	}
	if f.x.SequenceMissing {
		if n := len(f.x.Docs); n == 1 {
			damage(
				"the part that lists the documents of the sequence is missing; the 1 fixed document found in the archive is read")
		} else {
			damage(
				fmt.Sprintf("the part that lists the documents of the sequence is missing; the %d fixed documents found in the archive are read in the order it stores them", n))
		}
	}
	if n := f.x.DocsDamaged; n == 1 {
		damage(
			"the list of pages of 1 fixed document cannot be read to its end; the pages it names after the damage are not read")
	} else if n > 1 {
		damage(
			fmt.Sprintf("the lists of pages of %d fixed documents cannot be read to their end; the pages they name after the damage are not read", n))
	}
	if n := f.x.DocsCut; n > 0 && (f.x.SequenceMissing || f.x.SequenceUnused) {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the archive holds %d fixed documents more than the %d that are read; their pages are not read", n, len(f.x.Docs)))
	} else if n > 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the document sequence names %d documents more than the %d that are read; their pages are not read", n, len(f.x.Docs)))
	}
	if n := f.x.DocsMissing; n == 1 {
		damage(
			"the document sequence names a document that the package does not have; its pages are not read")
	} else if n > 1 {
		damage(
			fmt.Sprintf("the document sequence names %d documents that the package does not have; their pages are not read", n))
	}
	if n := f.x.PagesCut; n > 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the document names %d pages more than the %d that are read", n, len(f.x.Pages)))
	}
	// The elements that name a resource outside the package, each once:
	// counted by part, and not kept (xps.Externals).
	if n := outside.Total(); n > 0 {
		detail := kindNames[placeXPS][0]
		if n > 1 {
			detail = kindNames[placeXPS][1]
		}
		add(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference, gofastcore.ExternalReferenceMessage(n, detail))
	}
	if w, ok := f.controls.warning("the strings of the document: its properties and outline"); ok {
		ws = append(ws, w)
	}
	return ws
}

// fixedPage reads page i, from 0, of an XPS document into a part. As
// for a PDF page it never fails: a page that cannot be read is a part
// with part.failed.
func (e *Extractor) fixedPage(out *pageOut, f *File, i int, w want, ws *workState) {
	opts := &f.opts
	*out = pageOut{done: true}
	part := &out.part
	part.Kind, part.Number = gofastcore.PartPage, i+1
	defer part.Finish()
	defer roundPart(part) // before Finish, after a recovered panic
	defer func() {
		if r := recover(); r != nil {
			width, height := part.Width, part.Height
			*out = pageOut{done: true}
			part.Kind, part.Number, part.Width, part.Height = gofastcore.PartPage, i+1, width, height
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, internalError(r))
		}
	}()
	if panicHook != nil {
		panicHook("page")
	}
	if ws == nil {
		ws = new(workState)
		defer ws.release()
	}
	if ws.xps == nil {
		ws.xps = new(fixedState)
	}
	// What reading the page gives, made afresh in ws for each page: what
	// the part keeps of it (its blocks, its fonts) is in slices of its own.
	xs := ws.xps
	xs.lay, xs.info, xs.res = layout.Result{}, xps.PageInfo{Answers: w.answers}, extract.Result{}
	lay, info, res := &xs.lay, &xs.info, &xs.res
	var controls removed
	// What fixed bounds leave out of the page, reported at its end.
	var limits file.Cuts
	images := 0
	// linked is set when an image of the page was given a link: the
	// links reach the output without spans too.
	linked := false
	var tags []tag
	var tables *pageTables
	err := f.x.ReadPage(i, extract.Options{Words: w.lines, Rules: !e.NoRuledTables, Stop: w.stop, Worker: &ws.ex, MaxDecodedBytes: w.limit,
		MaxTextBytes: w.textLimit, TextTicket: w.textTicket,
		Use: func(c *extract.Content) {
			// The page as the interpreter of PDF hands one over: in
			// points, from the bottom left.
			page := layout.Page{M: [6]float64{1, 0, 0, -1, 0, info.Height}, Width: info.Width, Height: info.Height}
			// With no image blocks, only the images of which the file says
			// what they show have a block, which holds that as text.
			noImages := opts.Images == gofastcore.ImagesNone
			var placed func(int) bool
			if noImages {
				if says := describedImages(c.Images); says != nil {
					placed = func(i int) bool { return says[i] }
				}
			}
			lopts := layout.Options{
				Worker: &ws.lay, Images: !noImages || placed != nil, Placed: placed, Lines: w.lines,
				Spans: opts.Spans, Stop: w.stop, OnPage: e.NoOffPageText,
			}
			// The links of the page, where they are as it is displayed:
			// for spans when they are asked for, and for an image that is
			// a link (Image.Href) whatever Options.Spans says.
			// An address is cleaned where it is used.
			var links []layout.Link
			for i := range info.Links {
				l := &info.Links[i]
				links = append(links, layout.Link{Href: l.Href,
					Boxes: []gofastcore.Rect{{X0: l.Box[0], Y0: info.Height - l.Box[3], X1: l.Box[2], Y1: info.Height - l.Box[1]}}})
			}
			if opts.Spans {
				lopts.Links = make([]layout.Link, len(links))
				for i, l := range links {
					l.Href = cleanText(l.Href, &controls)
					lopts.Links[i] = l
				}
			}
			// What the story fragments of the page declare of its
			// elements, used as the structure tree of a tagged PDF is.
			if m := info.Marks; m != nil {
				tags, tables = fixedTags(m, &limits)
				lopts.Item = func(mcid int32) (int64, bool) {
					if mcid >= 0 && int(mcid) < len(tags) {
						return tags[mcid].item, tags[mcid].label
					}
					return 0, false
				}
				lopts.Rank = func(mcid int32) int32 {
					if mcid >= 0 && int(mcid) < len(tags) {
						return tags[mcid].rank
					}
					return 0
				}
				// No heading is declared; asking makes the layout say of
				// each block which element it begins with.
				lopts.Heading = func(int32) uint8 { return 0 }
				lopts.Para = func(mcid int32) int32 {
					if mcid >= 0 && int(mcid) < len(m.Marks) {
						return m.Marks[mcid].Para
					}
					return 0
				}
				tables.options(tags, &lopts)
			}
			if panicHook != nil {
				panicHook("layout")
			}
			*lay = layout.Build(page, c, lopts)
			if tables.drop(lay) {
				// Tables that the page does not bear out are its text again.
				*lay = layout.Build(page, c, lopts)
			}
			if lay.BigGrid {
				limits.Add(boundTableCells, 1, 0)
			}
			images = len(c.Images)
			for k, i := range lay.Images {
				if i < 0 {
					continue
				}
				// What the file says the image shows, where it draws it.
				// It is the text of the block: without white space around it.
				if alt := c.Images[i].Alt; alt != "" {
					lay.Blocks[k].Text = strings.TrimSpace(fixedText(alt, &controls))
				}
				if noImages {
					// No image blocks: what the file says the image shows
					// stands where the image would, as text the file keeps
					// in an attribute and does not draw (a note of type
					// attribute, with the attribute's name, as the
					// description of a figure of a PDF is).
					b := &lay.Blocks[k]
					b.Kind, b.Image, b.Origin = gofastcore.KindNote, nil, gofastcore.OriginNative
					b.Attrs = map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute, attrAttribute: c.Images[i].AltName}
					continue
				}
				if img := lay.Blocks[k].Image; img != nil {
					linked = true
					if stopped(w.stop) {
						return // each image is compared with every link
					}
					if href := imageLink(lay.Blocks[k].Loc.BBox, links); href != "" {
						img.Href = cleanText(href, &controls)
					}
				}
				out.images = append(out.images, imageRef{block: int32(k), part: c.Images[i].Name, turn: turnOf(c.Images[i].Axes, [6]float64{1, 0, 0, -1, 0, 0})})
			}
		}}, res, &xs.w, info, true)
	if res.Err == extract.ErrStopped {
		*lay, out.images = layout.Result{}, nil // not whole
	}
	out.outside.Merge(info.External)
	out.doctypes.Merge(info.Doctypes)
	out.fonts, out.asks, out.answers = info.Fonts, info.Asks, w.answers
	// What the bounds on the links, the names and the structure of the
	// page left out, where the links and the names are used: the links
	// with spans or for an image, as those of a PDF are read; the names
	// with spans.
	cut := func(b *file.Bound, n int) {
		if n > 0 {
			limits.Add(b, int64(n), 0)
		}
	}
	if opts.Spans || linked {
		cut(boundHref, info.HrefsCut)
		cut(boundXPSLinks, info.LinksCut)
	}
	if opts.Spans {
		cut(boundXPSAnchors, info.AnchorsCut)
	}
	cut(boundXPSMarks, info.MarksCut)
	cut(boundXPSFonts, info.FontsCut)
	cut(boundXPSPageFonts, info.PageFontsCut)
	cut(boundXPSCells, info.CellsCut)
	// The names the document lists as addressable on the page, each
	// once, where they are as the page is displayed, with spans.
	var seen map[string]bool
	for i := range info.Anchors {
		if !opts.Spans {
			break
		}
		a := &info.Anchors[i]
		name := cleanText(a.Name, &controls)
		if len(name) > maxAnchorBytes {
			limits.AddOnce(boundAnchors, name, 1, int64(len(name)))
			continue
		}
		if name == "" || seen[name] {
			continue
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		seen[name] = true
		out.anchors = append(out.anchors, named{name: name, x: a.X, y: info.Height - a.Y})
	}
	part.Width, part.Height = info.Width, info.Height
	out.decoded, out.textCut = info.Decoded, res.TextCut
	if info.Spent {
		// The limit on decompressed bytes was reached in this page: the
		// document ends here, as it does when the pages before it have
		// used the limit up.
		out.decoded = math.MaxInt64 / 4
	}
	out.lines, out.styles, out.marks = lay.Lines, lay.Styles, lay.Marks
	tables.fill(lay.Blocks, lay, w.textLimit)
	part.Blocks = lay.Blocks
	out.items = treeItems(lay.Styles, tags)
	if m := info.Marks; m != nil {
		// What stands in a fragment that the file declares to be the
		// header or the footer of the page is that.
		for k := range min(len(part.Blocks), len(lay.Styles)) {
			b := &part.Blocks[k]
			mc := lay.Styles[k].Marked - 1
			if mc < 0 || int(mc) >= len(m.Marks) || b.Kind != gofastcore.KindParagraph || !layout.PageText(b.Display) {
				continue
			}
			switch m.Marks[mc].Kind {
			case xps.FragmentHeader:
				b.Kind, b.Origin = gofastcore.KindHeader, gofastcore.OriginNative
			case xps.FragmentFooter:
				b.Kind, b.Origin = gofastcore.KindFooter, gofastcore.OriginNative
			}
		}
	}
	part.Warnings = append(part.Warnings, res.Warnings...)
	// What the signature definitions of the document say a signature
	// asked for on this page is to mean: a note of the page, after its
	// content, as what an annotation of a PDF says is.
	var extras []extra
	if err == nil {
		intents, _, _, _ := f.x.Intents(i)
		for _, intent := range intents {
			if text := strings.TrimSpace(fixedText(intent.Text, &controls)); text != "" {
				b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
					Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteComment}}
				if intent.Spot {
					// Where the signature goes: the point its location
					// states, the spot having no size of its own.
					b.Loc.BBox = gofastcore.Rect{X0: intent.X, Y0: intent.Y, X1: intent.X, Y1: intent.Y}
				}
				extras = append(extras, extra{block: b})
			}
		}
		out.addNotes(extras, nil)
	}
	switch {
	case err != nil && info.Spent:
		// The limit was reached before the page began: nothing of it is
		// read, which is no failure of the page.
		part.Blocks, out.lines, out.styles, out.images = nil, nil, nil, nil
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("nothing of the page is read"))
	case err != nil:
		part.Blocks, out.lines, out.styles, out.images = nil, nil, nil, nil
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, err.Error())
	case res.Err != nil:
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, res.Err.Error())
	case lay.HasText || len(extras) > 0:
		// Text drawn on the page. What the file says an image shows is
		// the image's: a page of images alone is one whether they say
		// it or not, and whatever Options.Images is.
	case images > 0:
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, fmt.Sprintf("the page has %d images and no text", images))
	default:
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "the page has no text and no images")
	}
	if lay.Controls > 0 && !part.Has(gofastcore.WarnTextUnmappedGlyphs) {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			fmt.Sprintf("%d characters on the page are control characters and appear as U+FFFD", lay.Controls))
	}
	controls.add(lay.Removed)
	if n := info.CharRefs; n > 0 && err == nil {
		part.Warnings = append(part.Warnings, charRefsWarning(n))
	}
	if n := info.InvalidUTF8; n > 0 && err == nil {
		part.Warnings = append(part.Warnings, invalidUTF8Warning(n))
	}
	// What the bounds of the XML scanner cut of the page's parts, and
	// what it read past in them that breaks a rule of XML.
	if info.XMLCuts.Cuts() > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, info.XMLCuts.CutMessage())
	}
	if msg := info.XMLCuts.Malformed.Message(); msg != "" {
		part.Warnings = repaired(part.Warnings, msg)
	}
	if n := info.CmapsCut; n > 0 {
		what := "1 font of the page says in its cmap that it has"
		if n > 1 {
			what = fmt.Sprintf("%d fonts of the page say in their cmaps that they have", n)
		}
		part.Warnings = repaired(part.Warnings, fmt.Sprintf("%s more than %d groups of characters, more than a cmap can have (one for each character); those past them are not read", what, font.MaxCmapGroups))
	}
	fixedPageWarnings(part, info)
	warnCuts(part, &limits)
	for k := range part.Warnings {
		part.Warnings[k].Message = cleanString(part.Warnings[k].Message)
	}
	if w, ok := controls.warning("the strings of the page"); ok {
		part.Warnings = append(part.Warnings, w)
	}
}

// fixedImage completes one image block of a page of an XPS document: its
// ID, which is the name of its part, its media type and size, and, when
// data is asked for, its bytes as the package holds them, on the first
// block that shows the image.
func (st *state) fixedImage(out *pageOut, ref imageRef) {
	part := &out.part
	x := st.f.x
	img := part.Blocks[ref.block].Image
	if img == nil || ref.part == "" {
		// An image the package does not have, or one outside it: nothing
		// is known of it but what the page says (fixedPageWarnings).
		return
	}
	var given *givenImage
	defer func() {
		if r := recover(); r != nil {
			if given != nil {
				given.pic, given.failed = picture{}, internalError(r)
				return
			}
			img.MIME, img.Data = "", nil
			imageFailed(part, internalError(r))
		}
	}()
	if panicHook != nil {
		panicHook("image")
	}
	info := x.Image(ref.part)
	img.ID, img.MIME, img.Width, img.Height = info.ID, info.MIME, info.Width, info.Height
	// PNG and JPEG are given as the page shows them, as the images of a
	// PDF are (state.image); the others as the package holds them.
	drawing := info.ID + turnNames[ref.turn]
	shown := info.MIME == mimePNG || info.MIME == mimeJPEG
	if shown {
		img.ID = drawing
		img.Width, img.Height = ref.turn.size(info.Width, info.Height)
	}
	// A size that is not read is not given (0, which the JSON leaves
	// out), and the page says why, each image once.
	switch info.Unsized {
	case xps.SizeDamaged:
		if st.unsizedDamaged == nil {
			st.unsizedDamaged = map[string]bool{}
		}
		st.unsizedDamaged[info.ID] = true
	case xps.SizeLimit:
		st.partCuts.AddOnce(boundXPSImageLimit, info.ID, 1, 0)
	case xps.SizeTooFar:
		st.partCuts.AddOnce(boundXPSImageHeader, info.ID, 1, 0)
	case xps.SizeHeadersCap:
		st.partCuts.AddOnce(boundXPSImageHeaders, info.ID, 1, 0)
	}
	if st.f.opts.Images != gofastcore.ImagesData {
		return
	}
	if was, ok := st.images[drawing]; ok {
		out.shown = append(out.shown, shownImage{img: img, given: was})
		return
	}
	of := st.storedImage(info.ID)
	given = &givenImage{of: of}
	st.images[drawing] = given
	at := len(out.shown)
	out.shown = append(out.shown, shownImage{img: img, given: given, first: true})
	if !shown && info.MIME != "" {
		// The same data in every position, and it is given once; what the
		// page does with it is said of each.
		if ref.turn != 0 {
			given.pic = picture{mime: info.MIME, stored: "the page turns or mirrors it, and its format is not decoded here: " + info.MIME}
		}
		if !of.reads(given) {
			given.pic.mime, out.shown[at].first = info.MIME, false
			return
		}
	}
	if st.making.next(given, *st.pictures) {
		return
	}
	room := st.pictures
	from := room.again(of.took)
	if *from <= 0 {
		given.pic, given.bound = picture{}, boundPictureFiles
		return
	}
	data, read, err := x.ImageData(ref.part, *from)
	switch {
	case data == nil:
		// What was read for nothing counts for work while there is any: the
		// images after it are read for as much as if it were not there.
		if room.work > 0 {
			from = &room.work
		}
		*from -= read
		if given.pic = (picture{}); err != nil {
			given.why = err.Error()
		} else {
			given.bound = boundPictureFiles
		}
	default:
		*from -= read
		of.took = max(read, 1)
		if info.MIME == mimeJPEG {
			uprightEXIF(data)
		}
		given.pic.mime, given.pic.data, given.pic.file = info.MIME, data, true
		// As the package holds it, and said to be of that size.
		given.pic.width, given.pic.height = info.Width, info.Height
		if !shown || ref.turn == 0 {
			st.givePicture(given, nil)
			return
		}
		todo, err := turnFile(given.pic, ref.turn, &room.work)
		if err != nil {
			given.pic.stored, given.pic.limit = notTurned+err.Error(), err == errPictureLimit
		}
		st.givePicture(given, todo)
	}
}

const notTurned = "the page turns or mirrors it, and it is not decoded: "

// turnFile returns what makes of a PNG or JPEG file one of the same
// format in the position t: the file itself where it proves damaged. What
// decoding it takes is taken from room: for a JPEG as in a PDF
// (jpegHeader.cost), for a PNG the bytes of its pixels and its rows.
func turnFile(file picture, t turn, room *int64) (*making, error) {
	var need, counts, rows int64 // rows is what the encoder of PNG keeps
	if file.mime == mimeJPEG {
		h, ok := readJPEGHeader(file.data)
		if !ok {
			return nil, errors.New("a JPEG whose header cannot be read")
		}
		// Turned as it is decoded, which takes as much again.
		made := int64(h.n) * int64(h.width) * int64(h.height)
		if !h.fits(made, *room) {
			return nil, errPictureLimit
		}
		need, counts = h.cost(made)
	} else {
		cfg, err := png.DecodeConfig(bytes.NewReader(file.data))
		if err != nil {
			return nil, err
		}
		// The bytes of a pixel as it is decoded, at the most: by bit depth
		// and colour type, which stand after the size (gray and colour get
		// alpha where one value is declared transparent).
		size := int64(4)
		switch depth, colour := file.data[24], file.data[25]; {
		case colour == 3:
			size = 1
		case depth == 16:
			size = 8
		}
		px := int64(cfg.Width) * int64(cfg.Height)
		// Decoded, the passes of an interlaced one, and turned.
		counts, need = pictureFloor+size*px+rowBytes(0, cfg.Width, cfg.Height)+rowBytes(t, cfg.Width, cfg.Height), 3*size*px
		if px > maxImagePixels || max(need, counts) > min(*room, maxPictureBytes) {
			return nil, errPictureLimit
		}
		w, _ := t.size(cfg.Width, cfg.Height)
		rows = 2 * pngRowsHeld(w)
	}
	*room -= counts
	return &making{held: need + int64(len(file.data)) + rows, run: func(stop *atomic.Bool) (picture, error) {
		turned, err := turnedFile(file, t, stop)
		if errors.Is(err, errStopped) {
			return picture{}, err
		}
		if err != nil {
			file.stored = notTurned + err.Error()
			return file, nil
		}
		var out bytes.Buffer
		b := turned.Bounds()
		made := picture{mime: file.mime, width: b.Dx(), height: b.Dy()}
		if file.mime == mimePNG {
			err = encodePNG(&pngEncoder, &out, turned, stop)
			made.data = out.Bytes()
			return made, err
		}
		err = jpeg.Encode(&stopWriter{&out, stop}, turned, &jpeg.Options{Quality: jpegQuality})
		if made.data = out.Bytes(); err == nil {
			if h, ok := readJPEGHeader(file.data); ok && h.n != 4 {
				made.data = withProfile(made.data, file.data) // it has the same colours
			}
		}
		return made, err
	}}, nil
}

// turnedFile decodes a PNG or JPEG file into the position t. A JPEG of
// four inks is made RGB as those of a PDF are (cmyk.go).
func turnedFile(file picture, t turn, stop *atomic.Bool) (image.Image, error) {
	if file.mime == mimePNG {
		img, err := png.Decode(&stopReader{bytes.NewReader(file.data), stop})
		if err != nil {
			return nil, err
		}
		return t.file(img, stop)
	}
	// An end is put after it: a JPEG that has all its pixels and no end is
	// whole.
	img, err := jpeg.Decode(io.MultiReader(&stopReader{bytes.NewReader(file.data), stop}, bytes.NewReader([]byte{0xFF, 0xD9})))
	if err != nil {
		return nil, err
	}
	m, ok := img.(*image.CMYK)
	if !ok {
		return t.file(img, stop)
	}
	cs := deviceSpace(4)
	s := samples{width: m.Rect.Dx(), height: m.Rect.Dy(), bpc: 8, n: 4}
	s.data = packRows(m.Pix, m.Stride, 4*s.width, s.height)
	made, _, err := raster([][2]float64{{0, 1}, {0, 1}, {0, 1}, {0, 1}}, &s, &cs, false, nil, t, nil, stop)
	if err != nil {
		return nil, err
	}
	return opaqueImage(made), nil
}

// fixedTags turns what the story fragments of a page say of its named
// elements into what the structure tree of a tagged PDF says of marked
// content, by identifier: the list item and the place in the order of
// each, and the tables with their cells, which are then laid out, held
// against the page and filled as those of a tagged PDF are (tables.go).
// The cells and the tables are numbered from 1, in their order.
func fixedTags(m *xps.Marks, limits *file.Cuts) ([]tag, *pageTables) {
	tags := make([]tag, len(m.Marks))
	// A table larger than a table may be is not one: its text is laid
	// out as the page sets it, and the page says so (tables.go).
	usable := make([]bool, len(m.Tables))
	any := false
	for t, g := range m.Tables {
		usable[t] = g.Rows > 0 && g.Cols > 0 && int64(g.Rows)*int64(g.Cols) <= maxTableCells
		if g.Rows > 0 && g.Cols > 0 && !usable[t] {
			limits.Add(boundTableCells, 1, 0)
		}
		any = any || usable[t]
	}
	for i := range m.Marks {
		mk, t := &m.Marks[i], &tags[i]
		t.item, t.label, t.rank = mk.Item, mk.Label, mk.Rank
		if c := mk.Cell; c >= 0 && int(c) < len(m.Cells) && usable[m.Cells[c].Table] {
			t.cell, t.table = int64(c)+1, int64(m.Cells[c].Table)+1
		}
	}
	if !any {
		return tags, nil
	}
	pt := &pageTables{cellOf: map[int64]int32{}}
	index := make([]int32, len(m.Tables)) // of each table, its place among those kept
	for t, g := range m.Tables {
		index[t] = -1
		if !usable[t] {
			continue
		}
		index[t] = int32(len(pt.tables))
		pt.tables = append(pt.tables, int64(t)+1)
		pt.grids = append(pt.grids, &tableGrid{cells: map[int64]gridCell{}, rows: g.Rows, cols: g.Cols, header: make([]bool, g.Rows)})
	}
	for i := range m.Cells {
		c := &m.Cells[i]
		k := index[c.Table]
		if k < 0 {
			continue
		}
		id := int64(i) + 1
		pt.grids[k].cells[id] = gridCell{row: c.Row, col: c.Col, rows: c.Rows, cols: c.Cols}
		pt.cellOf[id] = int32(len(pt.cells))
		pt.cells, pt.cellTable = append(pt.cells, id), append(pt.cellTable, k)
	}
	return tags, pt
}

// newFonts returns the bytes of the fonts that a page uses and no page
// before it used: a font is read once for a document, and is counted
// with the first of the pages that use it, in the order of the pages, so
// that where the limit on decoded bytes cuts a document does not depend
// on which worker read the font. A font of a PDF that is no object of
// its own is read again by every page that uses it, and counted with
// each.
func (st *state) newFonts(out *pageOut) int64 {
	var n int64
	if st.f.hi-st.f.lo == 1 {
		// One page: its fonts are each once in its list already, and no
		// other page is to be compared with it.
		for _, f := range out.fonts {
			n += f.Bytes
		}
		for _, f := range out.pdfFonts {
			n += f.Bytes
		}
		return n
	}
	for _, f := range out.fonts {
		if st.fonts[f.Part] {
			continue
		}
		if st.fonts == nil {
			st.fonts = map[string]bool{}
		}
		st.fonts[f.Part] = true
		n += f.Bytes
	}
	for _, f := range out.pdfFonts {
		if f.Obj != 0 {
			k := pdfFontKey{f.Obj, f.Program}
			if st.pdfFonts[k] {
				continue
			}
			if st.pdfFonts == nil {
				st.pdfFonts = map[pdfFontKey]bool{}
			}
			st.pdfFonts[k] = true
		}
		n += f.Bytes
	}
	return n
}

// pdfFontKey names what a font of a PDF is counted for: its loading, or
// the reading of its program (extract.FontUse).
type pdfFontKey struct {
	obj     int64
	program bool
}

// repaired says msg with input.repaired at severity warning in ws, in the
// one warning of that code (core's rule: a shared code once per document),
// after the message of one said before.
func repaired(ws []gofastcore.Warning, msg string) []gofastcore.Warning {
	return merged(ws, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, msg)
}

// merged says msg with code at severity in ws, in the one warning of that
// code, after the message of one said before, at the higher severity of
// the two.
func merged(ws []gofastcore.Warning, code string, severity gofastcore.Severity, msg string) []gofastcore.Warning {
	for i := range ws {
		if w := &ws[i]; w.Code == code {
			w.Message += "; " + msg
			w.Severity = max(w.Severity, severity)
			return ws
		}
	}
	return append(ws, gofastcore.Warning{Code: code, Severity: severity, Message: msg})
}

// counted says "1 <one>" or "n <many>".
func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// fixedPageWarnings says what reading a page of an XPS document read as
// written though it is not what the format allows, what it found
// missing, and what it placed past the bound on coordinates, each with
// how many: input.repaired and input.stream_damaged in the one warning
// of each code that the page has.
func fixedPageWarnings(part *gofastcore.Part, info *xps.PageInfo) {
	unit := 72.0 / 96
	switch w, h := info.WidthMade, info.HeightMade; {
	case w && h:
		part.Warnings = repaired(part.Warnings, fmt.Sprintf("the page states no width and no height that is a number above 0 (Width, Height): it is read as %d units wide (%g points) and %d units high (%g points)",
			xps.DefaultWidth, xps.DefaultWidth*unit, xps.DefaultHeight, xps.DefaultHeight*unit))
	case w:
		part.Warnings = repaired(part.Warnings, fmt.Sprintf("the page states no width that is a number above 0 (Width): it is read as %d units wide (%g points)", xps.DefaultWidth, xps.DefaultWidth*unit))
	case h:
		part.Warnings = repaired(part.Warnings, fmt.Sprintf("the page states no height that is a number above 0 (Height): it is read as %d units high (%g points)", xps.DefaultHeight, xps.DefaultHeight*unit))
	}
	if n := info.Unresolved; n > 0 {
		part.Warnings = repaired(part.Warnings, counted(n,
			"reference to a resource ({StaticResource name}) names none that is defined where it is used: it is read as if it were not there, but text whose fill it names is read as painted, its brush not known",
			"references to resources ({StaticResource name}) name none that is defined where they are used: each is read as if it were not there, but text whose fill one names is read as painted, its brush not known"))
	}
	if n := info.FontSizes; n > 0 {
		part.Warnings = repaired(part.Warnings, counted(n,
			"Glyphs element states no font size, or one that is not a number of 0 or more (FontRenderingEmSize): its text is read at size 0, at its origin",
			"Glyphs elements state no font size, or one that is not a number of 0 or more (FontRenderingEmSize): their text is read at size 0, at its origin"))
	}
	if n := info.DictsMissing; n > 0 {
		part.Warnings = merged(part.Warnings, gofastcore.WarnInputStreamDamaged, gofastcore.SeverityWarning, counted(n,
			"resource dictionary that the page draws on is not in the package; the resources it would define are not read",
			"resource dictionaries that the page draws on are not in the package; the resources they would define are not read"))
	}
	if n := info.ImagesMissing; n > 0 {
		part.Warnings = merged(part.Warnings, gofastcore.WarnInputStreamDamaged, gofastcore.SeverityWarning, counted(n,
			"image on the page is in a part that the package does not have: its block has what the page says of it",
			"images on the page are in parts that the package does not have: their blocks have what the page says of them"))
	}
	if n := info.Far; n > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, counted(n,
			"Glyphs element is drawn through a transformation with numbers past 1e9 or that are not numbers: its text is read, and a coordinate of its boxes beyond 1e9 or -1e9 points is given as that bound, one that is not a number as 0",
			"Glyphs elements are drawn through a transformation with numbers past 1e9 or that are not numbers: their text is read, and a coordinate of their boxes beyond 1e9 or -1e9 points is given as that bound, one that is not a number as 0"))
	}
}
