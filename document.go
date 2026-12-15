package gofastpdf

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/label"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Bounds on what the document-level structures of a file may make this
// package do. Each is far above what documents have.
const (
	maxTreeNodes   = 1 << 16 // nodes of one name tree or number tree
	maxTreeEntries = 1 << 20
	maxTreeDepth   = 32
	// maxNameBytes is the longest name of an attached file that is kept,
	// and the longest type it may state. A file can give every one of
	// its attached files one long string as its name; held to the length
	// of a name, the names need no counting against the limit on text.
	maxNameBytes    = 1024
	maxOutlineItems = 1 << 17
	maxOutlineDepth = 64
	maxAnnotations  = extract.MaxAnnotations // looked at on one page
	maxFields       = 1 << 16                // form fields looked at
	maxAttachments  = 1 << 12
	maxActionChain  = 32
)

// described is what a file says about itself, read once and without
// reading a page.
type described struct {
	meta    gofastcore.Metadata
	outline []gofastcore.OutlineItem
	// dests finds the page that a destination of the outline or of a
	// link points at.
	dests *destinations
	// structure is the structure tree of a tagged PDF, nil for none.
	structure *structure
	// label gives the label of the page with an index from 0, nil when
	// the file has no page labels.
	label func(index int) string
	// active are the places of the catalog and the form fields that hold
	// things meant to run, external those that point outside the file,
	// unread those that hold content of a kind that is not read: a clip
	// that their actions play, a dynamic XFA form.
	active   actives
	external places
	unread   unreads
	// attachments are the files attached to the document.
	attachments []attachment
	// outlineCut is set when the titles of the outline are more than
	// the limit on text, and the outline ends where the limit was
	// reached.
	outlineCut bool
	// stored is what the file holds for itself and shows on no page,
	// as the blocks of the stored part; storedCut says that there was
	// more of it than is kept.
	stored    []gofastcore.Block
	storedCut bool
	// afterEnd is the number of bytes that follow the last %%EOF of the
	// file, or the end of the archive of an XPS document, padding aside:
	// 0 when nothing does.
	afterEnd int64
}

// describedParts are the parts of the description of a document, in the
// order they are read, as the warning names those not read at all.
var describedParts = []string{"the document information", "the page labels", "the structure tree", "the outline",
	"the actions and scripts of the document", "the form fields", "the attached files", "the data that the file stores and shows on no page"}

// leftOut says what is not read of the description of a document that
// ended, at the bound on reading, in one of describedParts.
func (d *described) leftOut(ended int) string {
	what := describedParts[ended] + ": not read whole"
	switch ended {
	case 3:
		what = fmt.Sprintf("the outline ends after %d entries", len(d.outline))
	case 6:
		what = fmt.Sprintf("the attached files after the first %d are not read", len(d.attachments))
	}
	if rest := describedParts[ended+1:]; len(rest) > 0 {
		what += "; not read: " + strings.Join(rest, ", ")
	}
	return what
}

// describe reads what the document says about itself: its information,
// the labels of its pages, its outline, the files attached to it, and
// whether it holds things that are meant to run or that point outside
// it.
func (f *File) describe() *described {
	f.once.Do(func() {
		if f.x != nil {
			f.describeFixed()
			return
		}
		d, in := &f.desc, f.f
		defer func() {
			if r := recover(); r != nil {
				// A panic in what the catalog leads to: none of it is
				// read (internalError).
				*d = described{}
				in.Warn(gofastcore.SeverityError, WarnObjectUnreadable,
					"the catalog: "+internalError(r)+"; the document information, outline, page labels, structure tree and attached files are not read")
			}
		}()
		if panicHook != nil {
			panicHook("describe")
		}
		// What the bound on reading leaves out is said once, by the part
		// where it was reached and those after it (describedParts).
		in.Quiet()
		defer in.Release()
		ended := len(describedParts)
		done := func(part int) {
			if in.Spent() {
				ended = min(ended, part)
			}
		}
		catalog := in.Catalog()

		// --- document information ---
		md := &d.meta
		// Encrypted states what the file is: one with an encryption
		// dictionary, of which an encryption dictionary of null is none.
		// It was decrypted (input.decrypted), but for the file that
		// encrypts only its attached files and that nothing opened: it
		// is read all the same, and each of those files says that it
		// was not opened (child.encrypted).
		md.Encrypted = in.HasEncryption()
		if info := in.Info(); info.IsDict() {
			md.Title = text(in, info.Get("Title"), &f.controls)
			if a := text(in, info.Get("Author"), &f.controls); a != "" {
				md.Authors = []string{a} // one field, one entry: it is not split
			}
			md.Subject = text(in, info.Get("Subject"), &f.controls)
			if k := text(in, info.Get("Keywords"), &f.controls); k != "" {
				md.Keywords = []string{k}
			}
			md.Application = text(in, info.Get("Creator"), &f.controls)
			if p := text(in, info.Get("Producer"), &f.controls); p != "" {
				md.Extra = map[string]string{"producer": p}
			}
			md.Created = infoDate(in, md, info.Get("CreationDate"), "CreationDate", extraInfoCreated, &f.controls)
			md.Modified = infoDate(in, md, info.Get("ModDate"), "ModDate", extraInfoModified, &f.controls)
			infoTrapped(in, md, info.Get("Trapped"), &f.controls)
		}
		md.Language = text(in, catalog.Get("Lang"), &f.controls)
		// The lists of the metadata packet, and what the information
		// leaves out (xmp.go).
		pk := readPacket(in, catalog)
		fromPacket(in, md, pk, &f.controls)
		done(0)

		// --- page labels and outline ---
		d.label = pageLabels(in, catalog.Get("PageLabels"), &f.controls)
		done(1)
		d.dests = newDestinations(in, catalog, f.pages, &f.controls)
		d.structure = newStructure(in, catalog)
		done(2)
		if outlines := in.Resolve(catalog.Get("Outlines")); outlines.IsDict() {
			d.outline, d.outlineCut = outline(in, d.dests, outlines, f.textLimit, &f.controls)
		}
		done(3)

		// --- things that run, and things outside the file ---
		var facts pageOut
		at := &actionHost{host: hostCatalog}
		if open := catalog.Get("OpenAction"); in.Resolve(open).IsDict() {
			scanAction(in, open, &facts, at, 0)
		}
		scanActions(in, catalog.Get("AA"), &facts, at)
		names := in.Resolve(catalog.Get("Names"))
		// Each script the document names (stored.go reads them).
		n := int64(0)
		walkTree(in, names.Get("JavaScript"), "Names", func(_, val syntax.Value) bool {
			if in.Resolve(val).IsDict() {
				p := place{host: hostNames, at: n}
				if obj := file.RefNumber(val); obj != 0 {
					p = place{obj: obj}
				}
				facts.active.add(p, activeScript)
			}
			n++
			return true
		})
		done(4)
		scanFields(in, in.Resolve(catalog.Get("AcroForm")).Get("Fields"), &facts)
		if dynamicXFA(in, catalog) {
			facts.unread.add(place{host: hostXFA}, unreadXFA)
		}
		for i := range int64(xfaScripts(in, catalog)) {
			facts.unread.add(place{host: hostXFAScript, at: i}, unreadXFAScript)
		}
		d.active, d.external, d.unread = facts.active, facts.external, facts.unread
		done(5)

		// --- attached files ---
		walkTree(in, names.Get("EmbeddedFiles"), "Names", func(key, val syntax.Value) bool {
			if len(d.attachments) >= maxAttachments {
				cutDoc(in, boundAttachments, 1, 0) // and on, to count them
				return true
			}
			d.attachments = append(d.attachments, attachment{name: clipName(in, text(in, key, &f.controls)), spec: val})
			return true
		})

		// The files associated with the document as a whole (/AF): a
		// file attached and also associated is given once.
		var assoc pageOut
		associated(in, catalog.Get("AF"), &assoc)
		d.attachments = append(d.attachments, assoc.attachments...)
		done(6)

		// --- what the file holds and shows nowhere ---
		var notWhole []notRead
		d.stored, d.storedCut = stored(in, catalog, md, facts.scripts, pk, &f.storedControls, &notWhole)
		notReadWhole(&d.active, &d.unread, notWhole)
		done(7)
		_, tail, _ := afterEnd(in.AfterEnd())
		d.afterEnd = int64(tail)

		if ended < len(describedParts) {
			in.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, in.ReadLimitMessage(d.leftOut(ended)))
		}
	})
	return &f.desc
}

// attach makes a child document of every attached file of list, those
// of the catalog first and then those of the pages, each once.
func (st *state) attach(ctx context.Context, doc *gofastcore.Document, list []attachment) {
	seen := map[int64]bool{}
	// Where a file stands on a page, for one listed in the catalog too.
	onPage := map[int64]*attachment{}
	for i := range list {
		if n := file.RefNumber(list[i].spec); n != 0 && list[i].page > 0 && onPage[n] == nil {
			onPage[n] = &list[i]
		}
	}
	for i := range list {
		if ctx.Err() != nil {
			break
		}
		if len(doc.Children) >= maxAttachments {
			cutDoc(st.f.f, boundAttachments, int64(len(list)-i), 0)
			break
		}
		if st.pdf != nil && st.pdf.Spent() {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				st.pdf.ReadLimitMessage(fmt.Sprintf("attached files after it are not read (%d, of %d)", len(list)-i, len(list))))
			break
		}
		a := &list[i]
		if n := file.RefNumber(a.spec); n != 0 {
			if seen[n] {
				continue // attached to a page and listed in the catalog
			}
			seen[n] = true
		}
		if child := st.child(ctx, a); child != nil {
			// Where it stands: the page and the box of the annotation that
			// attaches it, where one does, and its data's bytes in the
			// file (a file attached to the whole document has only those).
			where := a
			if p := onPage[file.RefNumber(a.spec)]; p != nil {
				where = p
			}
			if (where.page > 0 || a.n > 0) && child.Source.Origin == nil {
				box := where.box
				roundRect(&box)
				child.Source.Origin = &gofastcore.ChildPlace{Part: where.page,
					Loc: gofastcore.Location{BBox: box, Offset: a.at, Length: a.n}}
				if label := st.f.describe().label; label != nil && where.page > 0 {
					// The page's label, as its blocks have it (labelPlaces).
					if l := label(where.page - 1); len(l) <= maxPageLabelBytes {
						child.Source.Origin.Loc.PageLabel = l
					}
				}
			}
			doc.Children = append(doc.Children, child)
		}
	}
}

// clipName holds a name to maxNameBytes, cutting between characters,
// and counts the cut for f (none when f is nil).
func clipName(f *file.File, s string) string {
	c, cutBytes := clipped(s)
	if cutBytes > 0 {
		cutOnce(f, boundName, nameID(c, s), 1, cutBytes)
	}
	return c
}

// clipped is s held to maxNameBytes, and the bytes cut from it.
func clipped(s string) (string, int64) {
	if len(s) <= maxNameBytes {
		return s, 0
	}
	n := maxNameBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimSpace(s[:n]), int64(len(s) - n)
}

// nameID tells a cut name apart from others, to count it once however
// often it is read: what is kept of it and the length it had.
func nameID(kept, whole string) string { return kept + "\x00" + strconv.Itoa(len(whole)) }

// text returns a text string of the file, cleaned for the shared model.
// The control characters it removes are counted in rm, which may be
// nil.
func text(f *file.File, v syntax.Value, rm *removed) string {
	if v = f.Resolve(v); v.Kind != syntax.String {
		return ""
	}
	data := v.Data
	if plainASCII(data) {
		return string(data) // as the encoding and the cleaning would leave it
	}
	if !(len(data) >= 2 && (data[0] == 0xFE && data[1] == 0xFF || data[0] == 0xFF && data[1] == 0xFE)) {
		// Zero bytes at the end are what a C program leaves there. In
		// UTF-16 they are found after decoding.
		n := len(data)
		data = bytes.TrimRight(data, "\x00")
		rm.add(n - len(data))
	}
	return cleanText(charset.Text(data), rm)
}

// plainASCII reports whether a string of the file is printable ASCII,
// which PDFDocEncoding gives as ASCII and cleaning leaves alone.
func plainASCII(data []byte) bool {
	for _, c := range data {
		if c < 0x20 || c > 0x7E {
			return false
		}
	}
	return true
}

// cleanText makes a string from outside the pages fit the shared
// model's text rules: no control characters but line breaks and tabs.
// A carriage return is a line break; a vertical tab, a form feed and
// U+0085 are white space, as on a page, and become a space. Any other
// control character (U+0000 to U+001F, U+007F to U+009F) has no meaning
// as text and is removed, zero bytes at the end, which C programs leave
// there, among them; rm, which may be nil, counts them. Bytes that are
// not UTF-8 become U+FFFD.
func cleanText(s string, rm *removed) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	clean := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\n' && c != '\t' || c == 0x7F || c == 0xC2 {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	n := 0
	for i, r := range s {
		switch {
		case r == '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				continue
			}
			sb.WriteByte('\n')
		case r == '\n' || r == '\t':
			sb.WriteRune(r)
		case r == '\v' || r == '\f' || r == 0x85:
			sb.WriteByte(' ')
		case r < 0x20 || r >= 0x7F && r <= 0x9F:
			n++
		default:
			sb.WriteRune(r)
		}
	}
	rm.add(n)
	return sb.String()
}

// cleanString is cleanText for a string that is not counted: a message,
// which can quote the file.
func cleanString(s string) string { return cleanText(s, nil) }

// parseDate reads a PDF date: D:YYYYMMDDHHmmSSOHH'mm', of which
// everything after the year may be missing (the prefix D: too), O being
// Z, + or -, and the apostrophes. It returns the zero time for anything
// else, a string with more after the date than this included.
func parseDate(v syntax.Value) time.Time {
	if v.Kind != syntax.String {
		return time.Time{}
	}
	// Zero bytes at the end are what a C program leaves there; in UTF-16
	// they are found after decoding.
	data := v.Data
	if !(len(data) >= 2 && (data[0] == 0xFE && data[1] == 0xFF || data[0] == 0xFF && data[1] == 0xFE)) {
		data = bytes.TrimRight(data, "\x00")
	}
	s := strings.Trim(charset.TextString(data), " \t\r\n\f\x00")
	s = strings.TrimPrefix(s, "D:")
	num := func(n int) (int, bool) {
		if len(s) < n {
			return 0, false
		}
		v := 0
		for i := 0; i < n; i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, false
			}
			v = v*10 + int(s[i]-'0')
		}
		s = s[n:]
		return v, true
	}
	year, ok := num(4)
	if !ok || year < 1 {
		return time.Time{}
	}
	// Each field after the year is two digits, there or not.
	month, day, hour, minute, second := 1, 1, 0, 0, 0
	for _, field := range []*int{&month, &day, &hour, &minute, &second} {
		v, ok := num(2)
		if !ok {
			break
		}
		*field = v
	}
	if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 || second > 60 {
		return time.Time{}
	}
	loc := time.UTC
	if len(s) > 0 && (s[0] == 'Z' || s[0] == '+' || s[0] == '-') {
		sign := 0 // Z: the time is UTC, and an offset after it is 0
		switch s[0] {
		case '+':
			sign = 1
		case '-':
			sign = -1
		}
		s = s[1:]
		h, mm := 0, 0
		if v, ok := num(2); ok {
			h = v
			s = strings.TrimPrefix(s, "'")
			if v, ok := num(2); ok {
				mm = v
				s = strings.TrimPrefix(s, "'")
			}
		}
		if h > 23 || mm > 59 {
			return time.Time{}
		}
		if off := sign * (h*3600 + mm*60); off != 0 {
			loc = time.FixedZone("", off)
		}
	}
	if s != "" {
		return time.Time{} // more than a date
	}
	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, loc)
	if t.Day() != day {
		return time.Time{} // the 31st of a month that has 30 days
	}
	return t
}

// The keys of Metadata.Extra that hold, as written, a date of the
// document information or of the metadata packet that is not a date
// that can be read: the name of its entry or property, in lower case.
const (
	extraInfoCreated  = "creationdate"
	extraInfoModified = "moddate"
	extraXMPCreated   = "createdate"
	extraXMPModified  = "modifydate"
)

// infoDate reads the date of the entry name of the document information,
// v. A string that is not a date that can be read is kept as written in
// Metadata.Extra under key (keepDate). The control characters removed
// from it are counted in rm.
func infoDate(f *file.File, md *gofastcore.Metadata, v syntax.Value, name, key string, rm *removed) time.Time {
	v = f.Resolve(v)
	if t := parseDate(v); !t.IsZero() {
		return t
	}
	if s := strings.TrimSpace(text(f, v, rm)); s != "" {
		keepDate(f, md, key, s, "the "+name+" of the document information")
	}
	return time.Time{}
}

// extraTrapped is the key of Metadata.Extra that holds the Trapped of
// the document information as written: whether the document was
// trapped for printing (ISO 32000-1, table 317: the names True, False
// and Unknown).
const extraTrapped = "trapped"

// infoTrapped keeps the Trapped of the document information, v, as
// written in Metadata.Extra: a name without its slash, a string, a
// boolean as true or false, a number. Any value but the names True,
// False and Unknown is said (input.repaired); one that has no text (an
// empty string, an array, a dictionary) is not kept.
func infoTrapped(f *file.File, md *gofastcore.Metadata, v syntax.Value, rm *removed) {
	var s string
	switch v = f.Resolve(v); v.Kind {
	case syntax.Null:
		return // none, or null, which is none
	case syntax.Name:
		s = v.NameString()
		if s == "True" || s == "False" || s == "Unknown" {
			break
		}
		fallthrough
	default:
		switch v.Kind {
		case syntax.String:
			s = strings.TrimSpace(text(f, v, rm))
		case syntax.Bool:
			s = strconv.FormatBool(v.N != 0)
		case syntax.Int, syntax.Real:
			s = strconv.FormatFloat(v.Number(), 'f', -1, 64)
		}
		if s == "" {
			f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
				"the Trapped of the document information is not one of the names True, False and Unknown, and has no text; it is not kept")
			return
		}
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			fmt.Sprintf("the Trapped of the document information is not one of the names True, False and Unknown; it is kept as written in Metadata.Extra[%q]", extraTrapped))
	}
	if md.Extra == nil {
		md.Extra = map[string]string{}
	}
	md.Extra[extraTrapped] = s
}

// keepDate keeps the text s of a date that cannot be read, what, in
// Metadata.Extra under key, and says so in a warning of the document of
// f, when f is not nil: the date is read as written, and its field of
// the metadata is not filled from it.
func keepDate(f *file.File, md *gofastcore.Metadata, key, s, what string) {
	if md.Extra == nil {
		md.Extra = map[string]string{}
	}
	md.Extra[key] = s
	if f != nil {
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired, dateMessage(what, key))
	}
}

// dateMessage is the message of input.repaired for a date, what, that
// is kept as written under key.
func dateMessage(what, key string) string {
	return fmt.Sprintf("%s is not a date that can be read; it is kept as written in Metadata.Extra[%q]", what, key)
}

// walkTree calls fn for every entry of a name tree (leaf is "Names") or
// a number tree ("Nums"), in the order of the tree, until fn returns
// false. A tree that refers back to itself, or is larger than any real
// one, is cut short.
func walkTree(f *file.File, root syntax.Value, leaf string, fn func(key, val syntax.Value) bool) {
	seen := map[int64]bool{}
	nodes, entries := 0, 0
	cutOff := false
	cutTree := func() {
		if !cutOff {
			cutDoc(f, boundTree, 1, 0)
			cutOff = true
		}
	}
	var walk func(v syntax.Value, depth int) bool
	walk = func(v syntax.Value, depth int) bool {
		if n := file.RefNumber(v); n != 0 {
			if seen[n] {
				return true
			}
			seen[n] = true
		}
		node := f.Resolve(v)
		if nodes++; !node.IsDict() {
			return true
		}
		if nodes > maxTreeNodes || depth > maxTreeDepth {
			cutTree()
			return true
		}
		list := f.Resolve(node.Get(leaf)).Elems()
		for i := 0; i+1 < len(list); i += 2 {
			if entries++; entries > maxTreeEntries {
				cutTree()
				return false
			}
			if !fn(f.Resolve(list[i]), list[i+1]) {
				return false
			}
		}
		for _, kid := range f.Resolve(node.Get("Kids")).Elems() {
			if !walk(kid, depth+1) {
				return false
			}
		}
		return true
	}
	walk(root, 0)
}

// findName looks one key up in a name tree, which is in the order of
// its keys: each node says which keys its branches hold, and the keys
// of a leaf are sorted. It follows one path and searches one leaf, and
// can miss a key in a tree that is not in order.
func findName(f *file.File, root syntax.Value, name string) (syntax.Value, bool) {
	node := f.Resolve(root)
	for depth := 0; depth < 32 && node.IsDict(); depth++ {
		if list := f.Resolve(node.Get("Names")).Elems(); len(list) > 1 {
			// The leaf holds key and value by turns.
			lo, hi := 0, len(list)/2
			for lo < hi {
				mid := (lo + hi) / 2
				key := f.Resolve(list[2*mid])
				switch {
				case key.Kind != syntax.String:
					return syntax.Value{}, false
				case string(key.Data) == name:
					return list[2*mid+1], true
				case string(key.Data) < name:
					lo = mid + 1
				default:
					hi = mid
				}
			}
			return syntax.Value{}, false
		}
		kids := f.Resolve(node.Get("Kids")).Elems()
		lo, hi := 0, len(kids)
		var next syntax.Value
		for lo < hi {
			mid := (lo + hi) / 2
			kid := f.Resolve(kids[mid])
			limits := f.Resolve(kid.Get("Limits")).Elems()
			if len(limits) != 2 {
				return syntax.Value{}, false
			}
			first, last := f.Resolve(limits[0]), f.Resolve(limits[1])
			switch {
			case first.Kind != syntax.String || last.Kind != syntax.String:
				return syntax.Value{}, false
			case name < string(first.Data):
				hi = mid
			case name > string(last.Data):
				lo = mid + 1
			default:
				next, lo = kid, hi
			}
		}
		if next.IsNull() {
			return syntax.Value{}, false
		}
		node = next
	}
	return syntax.Value{}, false
}

// maxPageLabelBytes is the longest page label given to the places on
// its page (Loc.PageLabel), as go-fast-html bounds an e-book's: a file
// can give every page one long prefix, which would be written again
// with every block. A longer label is still the part's name; it is not
// cut, since a cut label would name another page.
const maxPageLabelBytes = 256

// pageLabels returns the function from a page's index, counted from 0,
// to its label, or nil if the document has no page labels.
func pageLabels(f *file.File, tree syntax.Value, rm *removed) func(index int) string {
	type span struct {
		from   int
		style  byte
		prefix string
		start  int
	}
	var spans []span
	walkTree(f, tree, "Nums", func(key, val syntax.Value) bool {
		from, ok := key.Integer()
		d := f.Resolve(val)
		if !ok || from < 0 || !d.IsDict() {
			return true
		}
		s := span{from: int(from), prefix: text(f, d.Get("P"), rm), start: 1}
		if style := f.Resolve(d.Get("S")).NameString(); len(style) == 1 {
			s.style = style[0]
		}
		if st, ok := f.Resolve(d.Get("St")).Integer(); ok && st >= 1 && st < 1<<31 {
			s.start = int(st)
		}
		spans = append(spans, s)
		return true
	})
	if len(spans) == 0 {
		return nil
	}
	// The tree is in order of page index. One that is not is read as
	// written, each entry for the page it names, and the document says
	// so; of entries that name the same page, the first in the tree is
	// used, and the document says how many are not.
	byPage := func(a, b span) int { return cmp.Compare(a.from, b.from) }
	if !slices.IsSortedFunc(spans, byPage) {
		slices.SortStableFunc(spans, byPage)
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			"the page labels (/PageLabels) are not in the order of the pages; each is read for the page it names")
	}
	n := len(spans)
	if spans = slices.CompactFunc(spans, func(a, b span) bool { return a.from == b.from }); n > len(spans) {
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired,
			fmt.Sprintf("entries of the page labels (/PageLabels) that name a page an entry before them names are not used (%d entries)", n-len(spans)))
	}
	return func(index int) string {
		lo, hi := 0, len(spans)
		for lo < hi {
			if mid := (lo + hi) / 2; spans[mid].from <= index {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo == 0 {
			return ""
		}
		s := &spans[lo-1]
		n := s.start + index - s.from
		switch s.style {
		case 'D':
			return s.prefix + strconv.Itoa(n)
		case 'R':
			return s.prefix + roman(n)
		case 'r':
			return s.prefix + strings.ToLower(roman(n))
		case 'A':
			return s.prefix + letters(n, 'A')
		case 'a':
			return s.prefix + letters(n, 'a')
		}
		return s.prefix
	}
}

// maxLabelThousands and maxLabelRepeats bound the page labels written
// in Roman numerals and in letters: a label is at most 64 Ms before the
// rest of its number, or one letter repeated 64 times. A number past
// them, or below 1, is written in digits: a label that long is no label
// a reader would see, and a cut one would name another page.
const (
	maxLabelThousands = 64
	maxLabelRepeats   = 64
)

// roman returns the label of the Roman styles, in capitals.
func roman(n int) string {
	if s := label.RomanN(n, maxLabelThousands); s != "" {
		return s
	}
	return strconv.Itoa(n)
}

// letters returns the label of the letter styles: A to Z, then AA to
// ZZ, and so on, in the case of first ('A' or 'a').
func letters(n int, first byte) string {
	if n < 1 {
		return ""
	}
	s := label.LettersN(n, maxLabelRepeats)
	if s == "" {
		return strconv.Itoa(n)
	}
	if first == 'a' {
		return strings.ToLower(s)
	}
	return s
}

// outline reads the document's bookmarks.
//
// most bounds the titles, taken together: every entry can name one long
// string of the file as its title, so the outline of a small file can
// be very large. cut reports that the outline ends for that reason.
func outline(f *file.File, dests *destinations, outlines syntax.Value, most int64, rm *removed) (items []gofastcore.OutlineItem, cut bool) {
	target := dests.target
	var out []gofastcore.OutlineItem
	seen := map[int64]bool{}
	type entry struct {
		ref   syntax.Value
		level int
	}
	stack := []entry{{outlines.Get("First"), 1}}
	looped := false
	for len(stack) > 0 {
		if len(out) >= maxOutlineItems {
			cutDoc(f, boundOutline, 1, 0)
			break
		}
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n := file.RefNumber(e.ref); n != 0 {
			if seen[n] {
				// The list leads back into itself, or to an entry of
				// another: each entry is read once.
				if !looped {
					looped = true
					f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
						"the outline leads back to an entry read before; each entry is read once")
				}
				continue
			}
			seen[n] = true
		}
		item := f.Resolve(e.ref)
		if !item.IsDict() {
			continue
		}
		title := text(f, item.Get("Title"), rm)
		if most -= int64(len(title)); most < 0 {
			return out, true
		}
		part, y := target(item)
		out = append(out, gofastcore.OutlineItem{Title: title, Level: e.level, Part: part, Y: round2(y)})
		// The entries under this one come before the one after it.
		if next := item.Get("Next"); !next.IsNull() {
			stack = append(stack, entry{next, e.level})
		}
		if first := item.Get("First"); !first.IsNull() {
			if e.level < maxOutlineDepth {
				stack = append(stack, entry{first, e.level + 1})
			} else {
				cutDoc(f, boundOutlineDepth, 1, 0)
			}
		}
	}
	return out, false
}

// attachment is a file attached to the document or to a page.
type attachment struct {
	name string
	spec syntax.Value // the file specification
	// page and box: where an annotation that attaches it stands (its page
	// from 1, its rectangle as displayed); page 0 for a file attached to
	// the document.
	page int
	box  gofastcore.Rect
	// at and n: where the file's data is in the input, as written (its
	// embedded file stream's data), once child has found it.
	at, n int64
}

// childKey is a private key of the caller's (Options.Keys) as a child
// extractor is given it: a panic of its methods is raised again as a
// childKeyPanic, which child knows for the caller's.
type childKey struct{ k crypto.Decrypter }

// childKeyPanic is the value of a panic of a childKey: value is what the
// key raised.
type childKeyPanic struct{ value any }

func (c childKey) Public() crypto.PublicKey {
	defer markKeyPanic()
	return c.k.Public()
}

func (c childKey) Decrypt(r io.Reader, msg []byte, opts crypto.DecrypterOpts) ([]byte, error) {
	defer markKeyPanic()
	return c.k.Decrypt(r, msg, opts)
}

// markKeyPanic, deferred in a method of a childKey, marks a panic of it.
func markKeyPanic() {
	if r := recover(); r != nil {
		panic(childKeyPanic{r})
	}
}

// child makes the child document of one attached file. The file's data
// is decoded only when there is a child extractor to give it to.
func (st *state) child(ctx context.Context, a *attachment) (doc *gofastcore.Document) {
	defer func() {
		if r := recover(); r != nil {
			if k, ok := r.(childKeyPanic); ok {
				// A private key of the caller's panicked while the child
				// was opened with it (Options.Keys): no defect of either
				// document, and handed on as the key raised it, as for
				// the document itself (openBytes).
				panic(k.value)
			}
			// A panic in reading the file or in extracting it: the child
			// is listed as one that failed (internalError).
			doc = gofastcore.New("")
			doc.Source.Name = a.name
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnChildFailed, "the attached file could not be read: "+internalError(r))
		}
	}()
	if panicHook != nil {
		panicHook("child")
	}
	f := st.pdf
	spec := f.Resolve(a.spec)
	if !spec.IsDict() {
		return nil
	}
	name := a.name
	for _, key := range []string{"UF", "F", "Unix", "Mac", "DOS"} {
		if s := text(f, spec.Get(key), &st.f.controls); s != "" {
			name = clipName(st.f.f, s)
			break
		}
	}
	ef := f.Resolve(spec.Get("EF"))
	var stream syntax.Value
	for _, key := range []string{"UF", "F", "Unix", "Mac", "DOS"} {
		if stream = f.Resolve(ef.Get(key)); stream.Kind == syntax.Stream {
			break
		}
	}
	if stream.Kind != syntax.Stream {
		return nil // a reference to a file that is not in the document
	}
	if at, n, ok := f.StreamPlace(stream); ok {
		a.at, a.n = at, n
	}
	mime := ""
	if sub := f.Resolve(stream.Get("Subtype")); sub.Kind == syntax.Name {
		mime = clipName(st.f.f, cleanText(strings.ToValidUTF8(sub.NameString(), "�"), &st.f.controls))
	}
	size, _ := f.Resolve(f.Resolve(stream.Get("Params")).Get("Size")).Integer()
	if size < 0 {
		size = 0
	}

	opts := &st.f.opts
	if len(opts.Keys) > 0 {
		// The child extractor is given the caller's keys marked, so that
		// a panic of one of them that comes back out of the child
		// extractor is known here for the caller's. (A child extractor
		// that recovers panics itself keeps what it made of one.)
		marked := *opts
		marked.Keys = make([]crypto.Decrypter, len(opts.Keys))
		for i, k := range opts.Keys {
			if k != nil { // nil stays nil: an extractor may look for it
				marked.Keys[i] = childKey{k}
			}
		}
		opts = &marked
	}
	if why := f.UnopenedAttached(stream); why != nil {
		// The file encrypts its attached files, and no password or key
		// opened it. The file is listed, as an embedded document that
		// its own extractor could not open is (Options.ExtractChild),
		// with or without an extractor for it: nothing of it is handed
		// on, and nothing could be.
		d := gofastcore.New("")
		d.Source.Name, d.Source.MIME, d.Source.Size = name, mime, size
		code, msg := gofastcore.WarnChildEncrypted, "the attached file is encrypted by the file that holds it, which was not opened: "
		if !isLocked(why) {
			code, msg = gofastcore.WarnChildFailed, "the attached file is encrypted by the file that holds it, which cannot be opened: "
		}
		d.Warn(gofastcore.SeverityError, code, cleanString(msg+why.Error()))
		st.attachmentsLocked++
		return d
	}
	if opts.Child == nil || int64(opts.Depth) >= gofastcore.ResolveLimit(int64(opts.Limits.MaxDepth), gofastcore.DefaultMaxDepth) {
		// Listed, not extracted: nothing is decoded.
		return opts.ExtractChild(ctx, name, mime, bytes.NewReader(nil), size)
	}
	failed := func(why string) *gofastcore.Document {
		d := gofastcore.New("")
		d.Source.Name, d.Source.MIME, d.Source.Size = name, mime, size
		d.Warn(gofastcore.SeverityError, gofastcore.WarnChildFailed, why)
		return d
	}
	// A limit that was reached before this file: it is listed and not
	// read. The document says which limit.
	if st.text.Spent() {
		st.unread = true
		return opts.ExtractChild(ctx, name, mime, nil, size)
	}
	if st.budget <= 0 {
		st.attachmentsCut = true
		return opts.ExtractChild(ctx, name, mime, nil, size)
	}
	perStream := f.Limits().MaxStreamBytes < st.budget
	data, err := f.DecodeAttached(stream, []byte{}, min(st.budget, f.Limits().MaxStreamBytes))
	st.budget -= int64(len(data))
	if err != nil {
		switch {
		case err == file.ErrTruncated && perStream:
			st.attachmentsLong++
		case err == file.ErrTruncated:
			st.attachmentsCut = true
		}
		return failed(cleanString("the attached file could not be decoded: " + err.Error()))
	}
	// The extractor of the attached file counts what it decodes and the
	// text it makes against what this document has left of both, which
	// the context tells it, and what it used is gone when it returns.
	st.settle()
	// So is what reading the objects of an attached PDF takes.
	var left atomic.Int64
	before := f.ReadsLeft()
	left.Store(before)
	ctx = context.WithValue(ctx, readsLeft{}, &left)
	defer func() { f.SpendReads(before - left.Load()) }()
	// Decode made data for the file alone (dst is not nil), so the child
	// is given it, not a copy.
	child := opts.ExtractChild(ctx, name, mime, gofastcore.OwnedBytes(data), int64(len(data)))
	st.budget = min(st.budget, st.dec.Left())
	return child
}

// isLocked reports whether err is one of the errors of an input that
// was not opened for want of its password or its key.
func isLocked(err error) bool {
	return errors.Is(err, gofastcore.ErrPasswordRequired) || errors.Is(err, gofastcore.ErrWrongPassword) || errors.Is(err, gofastcore.ErrKeyRequired)
}

// annotActions looks at annotation a of a page for two things: a file
// attached to the page, and actions, which at says the annotation holds.
// What the annotations say is read by pageAnnots.note.
func annotActions(f *file.File, a syntax.Value, out *pageOut, at *actionHost) {
	if !a.IsDict() {
		return
	}
	// The files associated with the annotation (/AF).
	associated(f, a.Get("AF"), out)
	if f.Resolve(a.Get("Subtype")).IsName("FileAttachment") {
		if len(out.attachments) < maxAttachments {
			out.attachments = append(out.attachments, attachment{spec: a.Get("FS")})
		} else {
			cutDoc(f, boundAttachments, 1, 0)
		}
		return
	}
	if act := a.Get("A"); !act.IsNull() {
		scanAction(f, act, out, at, 0)
	}
	if aa := a.Get("AA"); !aa.IsNull() {
		scanActions(f, aa, out, at)
	}
}

// associated adds the files of an array of associated files (/AF, ISO
// 32000-2, 14.13: the data a part of the document is made from, as a
// Factur-X invoice's XML) to the files attached to a page or the
// document. The document gives each file once (state.attach).
func associated(f *file.File, af syntax.Value, out *pageOut) {
	files := f.Resolve(af).Elems()
	for i, fs := range files {
		if len(out.attachments) >= maxAttachments {
			cutDoc(f, boundAttachments, int64(len(files)-i), 0)
			return
		}
		out.attachments = append(out.attachments, attachment{spec: fs})
	}
}

// scanActions looks at a dictionary of additional actions (/AA): each
// of its values is an action, held by at.
func scanActions(f *file.File, v syntax.Value, out *pageOut, at *actionHost) {
	aa := f.Resolve(v)
	if !aa.IsDict() {
		return
	}
	for i := 0; i < aa.Entries() && i < 64; i++ {
		_, act := aa.Entry(i)
		scanAction(f, act, out, at, 0)
	}
}

// A place is a place of the document that points outside it, as core's
// README counts them for input.external_reference: each object that
// does, once however often it is drawn or named, by its number (obj);
// an action written inside another object, by the object that
// holds it (host, at) and its order among those actions of it that
// point outside (n). An annotation that is also a form field is read
// twice, as each, in the same order: its actions count once.
type place struct {
	obj, host, at int64
	n             int32
}

// actionHost is the object that holds the actions being looked at: its
// number, or for one that is no object of its own a code (one of the
// host constants) and where it is; n counts the actions written in it
// that are places: that point outside, or that hold a clip of their own.
type actionHost struct {
	host, at int64
	n        int32
}

// Codes of the places that are not objects of their own, negative to
// stand apart from object numbers.
const (
	hostCatalog    = -1 - iota // the catalog: OpenAction, AA
	hostPage                   // a page written in the page tree (at: its number)
	hostAnnotation             // an annotation written in a page's list (at: page<<32 | its place)
	hostField                  // a form field written in its parent's Kids (at: its order in the walk)
	hostStream                 // a stream that is no object, on a page (at: the page's number)
	hostXFA                    // the XFA form of the catalog's AcroForm
	hostNames                  // a script of the JavaScript name tree written in it (at: its order)
	hostXFAScript              // a script of the template of the XFA form (at: its order)
)

// placeKind is what a place points to, for the message.
type placeKind uint8

const (
	placeData   placeKind = iota // a stream whose data is in another file
	placePage                    // a page of another document drawn on this one
	placeGo                      // an action that goes to another file or starts one
	placeSubmit                  // an action that sends a form
	placeImport                  // an action that loads data
	placeXPS                     // an element of an XPS page that names a resource outside the package
	placeKinds
)

// kindNames are the names of each kind of place, one and several.
var kindNames = [placeKinds][2]string{
	placeData:   {"a stream whose data is in another file", "streams whose data is in other files"},
	placePage:   {"a page of another document drawn on a page", "pages of other documents drawn on pages"},
	placeGo:     {"an action that goes to another file or starts one", "actions that go to other files or start them"},
	placeSubmit: {"an action that sends a form", "actions that send forms"},
	placeImport: {"an action that loads data from a file", "actions that load data from files"},
	placeXPS:    {"a resource outside the package", "resources outside the package"},
}

// A placeSet holds places of a document, each once, with what it is.
type placeSet[K any] map[place]K

// add adds place p of kind k, which keeps the kind it was first given.
func (ps *placeSet[K]) add(p place, k K) {
	if _, ok := (*ps)[p]; ok {
		return
	}
	if *ps == nil {
		*ps = placeSet[K]{}
	}
	(*ps)[p] = k
}

// addAll adds the places of q.
func (ps *placeSet[K]) addAll(q placeSet[K]) {
	for p, k := range q {
		ps.add(p, k)
	}
}

// places are places of a document that point outside it, each with what
// it points to.
type places = placeSet[placeKind]

// externalMessage is the message of input.external_reference for the
// places of all the sets, each counted once; ok is false when there are
// none. It is worded by core's ExternalReferenceMessage, as in every
// go-fast library, with what they point to as its detail.
func externalMessage(sets ...places) (msg string, ok bool) {
	var all places
	for _, ps := range sets {
		all.addAll(ps)
	}
	if len(all) == 0 {
		return "", false
	}
	var count [placeKinds]int
	for _, k := range all {
		count[k]++
	}
	var detail []string
	for k, n := range count {
		switch {
		case n == 1:
			detail = append(detail, kindNames[k][0])
		case n > 1:
			detail = append(detail, kindNames[k][1])
		}
	}
	return gofastcore.ExternalReferenceMessage(len(all), strings.Join(detail, ", ")), true
}

// activeKind is a kind of thing meant to run, for input.active_content.
type activeKind uint8

const (
	activeScript        activeKind = iota // a JavaScript action, or a script the document names
	activeLaunch                          // a Launch action: it starts a program or opens a file
	activeScriptDamaged                   // a script whose stream could not be decoded whole
	activeLaunchNotText                   // a Launch action that names what it starts by other than text
	activeKinds
)

// activeNames name each kind. A script, and the instruction of a launch,
// is read as text into the stored part (or onto its page, stored there);
// of a script whose stream is damaged, what could be decoded is, and of a
// launch, what is text: those are counted in input.unread_content too.
var activeNames = [activeKinds]gofastcore.Active{
	activeScript:        {One: "script", Many: "scripts", Stored: true},
	activeLaunch:        {One: "action that starts a program or opens a file", Many: "actions that start a program or open a file", Stored: true},
	activeScriptDamaged: {One: "script whose stream could not be decoded whole", Many: "scripts whose streams could not be decoded whole"},
	activeLaunchNotText: {One: "action that starts a program or opens a file named by other than text", Many: "actions that start a program or open a file named by other than text"},
}

// notReadWhole marks in as and us the scripts and Launch actions not
// read whole: active content of their own kind, and unread content.
func notReadWhole(as *actives, us *unreads, nr []notRead) {
	for _, n := range nr {
		a, u := activeScriptDamaged, unreadScript
		if n.launch {
			a, u = activeLaunchNotText, unreadLaunch
		}
		if *as == nil {
			*as = actives{}
		}
		(*as)[n.at] = a
		us.add(n.at, u)
	}
}

// actives are the places of a document that hold things meant to run,
// each once however often it is named.
type actives = placeSet[activeKind]

// activeMessage is the message of input.active_content for the places of
// all the sets, each counted once, worded by core's ActiveContentMessage;
// "" when there are none.
func activeMessage(sets ...actives) string {
	var all actives
	for _, as := range sets {
		all.addAll(as)
	}
	if len(all) == 0 {
		return ""
	}
	items := make([]gofastcore.Active, activeKinds)
	for k := range items {
		items[k] = activeNames[k]
	}
	for _, k := range all {
		items[k].N++
	}
	return gofastcore.ActiveContentMessage(items)
}

// unreadKind is a kind of content that the document holds and that is
// not read, for input.unread_content.
type unreadKind uint8

const (
	unreadClip      unreadKind = iota // a sound or movie annotation, a screen a rendition plays in, a sound an action holds
	unreadRichMedia                   // a RichMedia annotation (Flash, video, 3D, by a player of its own)
	unread3D                          // a 3D annotation: a model in U3D or PRC
	unreadXFA                         // the template of a dynamic XFA form
	unreadXFAScript                   // a script of the template of an XFA form
	unreadScript                      // a script whose stream could not be decoded whole
	unreadLaunch                      // a Launch action that names what it starts by other than text
	unreadKinds
)

// unreadNames name each kind, for one and for any other number. A sound
// or a video is an "audio or video clip", as go-fast-ooxml and
// go-fast-msbin name one on a slide.
var unreadNames = [unreadKinds]gofastcore.Unread{
	unreadClip:      {One: "audio or video clip", Many: "audio or video clips"},
	unreadRichMedia: {One: "RichMedia annotation", Many: "RichMedia annotations"},
	unread3D:        {One: "3D model", Many: "3D models"},
	unreadXFA:       {One: "XFA form template (dynamic form text not read)", Many: "XFA form templates (dynamic form text not read)"},
	unreadXFAScript: {One: "XFA form script", Many: "XFA form scripts"},
	unreadScript:    {One: "script whose stream could not be decoded whole", Many: "scripts whose streams could not be decoded whole"},
	unreadLaunch:    {One: "launch action whose target is not text", Many: "launch actions whose targets are not text"},
}

// unreads are the places of a document that hold content of a kind that
// is not read: an annotation or a form, each once however often it is
// listed or named.
type unreads = placeSet[unreadKind]

// unreadMessage is the message of input.unread_content for the places of
// all the sets, each counted once, worded by core's UnreadContentMessage;
// "" when there are none.
func unreadMessage(sets ...unreads) string {
	var all unreads
	for _, us := range sets {
		all.addAll(us)
	}
	if len(all) == 0 {
		return ""
	}
	items := make([]gofastcore.Unread, unreadKinds)
	for k := range items {
		items[k] = unreadNames[k]
	}
	for _, k := range all {
		items[k].N++
	}
	return gofastcore.UnreadContentMessage(items)
}

// unreadAnnot adds annotation a, at p, to us when it holds content of a
// kind that is not read: a sound, a movie, a RichMedia or a 3D
// annotation. The text of its Contents is read all the same (pageAnnots.note).
// A screen annotation is counted by the rendition that plays in it
// (scanAction), and one that plays none holds nothing.
func unreadAnnot(f *file.File, a syntax.Value, p place, us *unreads) {
	if !a.IsDict() {
		return
	}
	switch f.Resolve(a.Get("Subtype")).NameString() {
	case "Sound", "Movie":
		us.add(p, unreadClip)
	case "RichMedia":
		us.add(p, unreadRichMedia)
	case "3D":
		us.add(p, unread3D)
	}
}

// xfaScripts counts the scripts of the template of the catalog's XFA
// form: the script elements with code in them, which a viewer of XFA
// forms runs when something happens to the form, to calculate a field or
// to check its value. The template is not read (stored.go reads the
// form's data), and neither are they. The template is the packet of
// that name: an element of the stream of the whole form, or the stream
// that an array of the packets names. One too large to be read
// (packetMost) is not looked at, and limit.exceeded says so.
func xfaScripts(f *file.File, catalog syntax.Value) int {
	xfa := f.Resolve(f.Resolve(catalog.Get("AcroForm")).Get("XFA"))
	var packet syntax.Value
	switch xfa.Kind {
	case syntax.Stream:
		packet = xfa
	case syntax.Array:
		el := xfa.Elems()
		for i := 0; i+1 < len(el); i += 2 {
			if name := f.Resolve(el[i]); name.Kind == syntax.String && string(name.Data) == "template" {
				packet = f.Resolve(el[i+1])
				break
			}
		}
	}
	if packet.Kind != syntax.Stream {
		return 0
	}
	r := &reader{f: f, room: maxStoredBytes}
	src, ok := r.packet(packet)
	if !ok {
		most, of := packetMost(f)
		f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the XFA form's template decodes to more than %d bytes, %s; it is not read, and its scripts are not counted (1 template)", most, of))
		return 0
	}
	r.packetDamaged(xfaLabel)
	if !strings.Contains(src, "script") {
		return 0
	}
	// Nothing of the template is given, so the bounds of the reading cut
	// nothing of the output.
	x := &xmlScan{s: src, cut: func(*file.Bound, string, int64, int64) {}, note: xmlNote{f, xfaLabel}}
	defer x.close()
	n := 0
	depth := 0 // inside the template element, from 1
	script, code := false, false
	for {
		t := x.next()
		switch t.kind {
		case tokEnd:
			return n
		case tokOpen:
			name := local(t.name)
			switch {
			case depth == 0:
				if name == "template" && !t.closed {
					depth = 1
				}
			case !t.closed:
				depth++
				script, code = name == "script", false
			}
		case tokText:
			code = code || script && strings.TrimSpace(t.text) != ""
		case tokClose:
			if depth == 0 {
				continue
			}
			if script && code {
				n++
			}
			script, code = false, false
			depth--
		}
	}
}

// dynamicXFA reports whether the catalog's form is a dynamic XFA form:
// the catalog says that the document is to be made anew from its XFA
// form when it is opened (NeedsRendering true, ISO 32000-1, table 28),
// and the form has a template, which a stream of the whole form holds
// and an array of its packets names. The pages of such a form show what
// a viewer that cannot do it shows; the text of the form is in its
// template, which is not read. A static XFA form (NeedsRendering false)
// is drawn on its pages and read there.
func dynamicXFA(f *file.File, catalog syntax.Value) bool {
	if nr := f.Resolve(catalog.Get("NeedsRendering")); nr.Kind != syntax.Bool || nr.N != 1 {
		return false
	}
	xfa := f.Resolve(f.Resolve(catalog.Get("AcroForm")).Get("XFA"))
	switch xfa.Kind {
	case syntax.Stream:
		return true
	case syntax.Array:
		el := xfa.Elems()
		for i := 0; i+1 < len(el); i += 2 {
			if name := f.Resolve(el[i]); name.Kind == syntax.String && string(name.Data) == "template" {
				return f.Resolve(el[i+1]).Kind == syntax.Stream
			}
		}
	}
	return false
}

// streamPlaces adds the streams through which page number page draws from
// outside the file to ps.
func streamPlaces(ps *places, page int, streams []extract.ExternalStream) {
	for _, s := range streams {
		p := place{obj: s.Obj}
		if s.Obj == 0 {
			p = place{host: hostStream, at: int64(page)}
		}
		k := placeData
		if s.Ref {
			k = placePage
		}
		ps.add(p, k)
	}
}

// scanAction notes what an action, and the actions chained to it, would
// do. Nothing is done. A script is kept to be read as text.
//
// JavaScript and Launch make something run. Launch, GoToR, SubmitForm
// and ImportData reach outside the document. A URI action is an
// ordinary link and is neither.
//
// raw is the action as it is written: a reference gives the place its
// object number; an action written in the object that holds it (at) is
// a place of that object.
//
// An action object is looked at once for out, however many actions or
// annotations name it: what it does is the same each time, and a chain
// that names one object many times (/Next [6 0 R 6 0 R] in object 6, or
// two actions naming each other twice) would otherwise be walked as
// often as there are paths through it, twice as often for each level.
// A list of next actions that is an object of its own is looked at once
// too: the actions written in it are reached only through it.
func scanAction(f *file.File, raw syntax.Value, out *pageOut, at *actionHost, depth int) {
	if depth > maxActionChain {
		cutDoc(f, boundActions, 1, 0)
		return
	}
	if !out.firstAction(raw) {
		return
	}
	act := f.Resolve(raw)
	if !act.IsDict() {
		return
	}
	// self is the place of the action itself.
	self := func() place {
		if obj := file.RefNumber(raw); obj != 0 {
			return place{obj: obj}
		}
		at.n++
		return place{host: at.host, at: at.at, n: at.n}
	}
	outside := func(k placeKind) { out.external.add(self(), k) }
	switch f.Resolve(act.Get("S")).NameString() {
	case "JavaScript":
		p := self()
		out.active.add(p, activeScript)
		if len(out.scripts) < maxScripts {
			out.scripts = append(out.scripts, script{js: act.Get("JS"), at: p})
		} else {
			cutDoc(f, boundScripts, 1, 0)
		}
	case "Launch":
		p := self()
		out.active.add(p, activeLaunch)
		if act.Has("F") || act.Has("Win") || act.Has("Mac") || act.Has("Unix") {
			// outside, at the same place.
			out.external.add(p, placeGo)
		}
		// What it would start, read as text as a script is.
		if len(out.scripts) < maxScripts {
			out.scripts = append(out.scripts, script{js: raw, at: p, launch: true})
		} else {
			cutDoc(f, boundScripts, 1, 0)
		}
	case "GoToR":
		outside(placeGo)
	case "SubmitForm":
		outside(placeSubmit)
	case "ImportData":
		outside(placeImport)
	case "Rendition":
		// A rendition (R) is a media clip, or a choice of them, played in
		// the screen annotation the action names (AN): counted once for
		// that annotation, however many actions play in it. One that names
		// none is counted as itself. An action that only stops, pauses or
		// resumes a clip, or runs a script, has no rendition.
		var p place
		if f.Resolve(act.Get("R")).IsDict() {
			if an := file.RefNumber(act.Get("AN")); an != 0 {
				out.unread.add(place{obj: an}, unreadClip)
			} else {
				p = self()
				out.unread.add(p, unreadClip)
			}
		}
		// Its script (JS, ISO 32000-1, table 214), read as a JavaScript
		// action's is.
		if js := f.Resolve(act.Get("JS")); js.Kind == syntax.String || js.Kind == syntax.Stream {
			if p == (place{}) {
				p = self()
			}
			out.active.add(p, activeScript)
			if len(out.scripts) < maxScripts {
				out.scripts = append(out.scripts, script{js: act.Get("JS"), at: p})
			} else {
				cutDoc(f, boundScripts, 1, 0)
			}
		}
	case "Sound":
		// A sound that the action plays, held in it.
		if f.Resolve(act.Get("Sound")).Kind == syntax.Stream {
			out.unread.add(self(), unreadClip)
		}
	}
	switch next := act.Get("Next"); f.Resolve(next).Kind {
	case syntax.Dict:
		scanAction(f, next, out, at, depth+1)
	case syntax.Array:
		if !out.firstAction(next) {
			return
		}
		list := f.Resolve(next).List
		for i, n := range list {
			if i >= maxActionChain {
				cutDoc(f, boundActions, int64(len(list)-i), 0)
				break
			}
			scanAction(f, n, out, at, depth+1)
		}
	}
}

// firstAction says whether raw, an action or a list of next actions, is
// met for the first time by the actions looked at for out. One written
// in the object that names it has no number of its own, and is reached
// only through that object: it is always new.
func (out *pageOut) firstAction(raw syntax.Value) bool {
	obj := file.RefNumber(raw)
	if obj == 0 {
		return true
	}
	if out.actions[obj] {
		return false
	}
	if out.actions == nil {
		out.actions = map[int64]bool{}
	}
	out.actions[obj] = true
	return true
}

// scanFields looks at the actions of the document's form fields.
func scanFields(f *file.File, fields syntax.Value, out *pageOut) {
	var w fieldWalk
	// A stack of its own: the elements of a parsed array belong to the
	// file's cache of objects, and pushing onto them would change the
	// array for everything that reads it later.
	var stack []syntax.Value
	w.kids(f, fields, func(v syntax.Value) { stack = append(stack, v) })
	for n := 0; len(stack) > 0 && n < maxFields; n++ {
		ref := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		field := f.Resolve(ref)
		if !field.IsDict() {
			continue
		}
		at := &actionHost{host: file.RefNumber(ref)}
		if at.host == 0 {
			at.host, at.at = hostField, int64(n)
		}
		if act := field.Get("A"); !act.IsNull() {
			scanAction(f, act, out, at, 0)
		}
		scanActions(f, field.Get("AA"), out, at)
		w.kids(f, field.Get("Kids"), func(v syntax.Value) { stack = append(stack, v) })
	}
	if len(stack) > 0 {
		cutOnce(f, boundFields, "the form", 1, 0) // read twice: here and for the stored part
	}
}

// fieldWalk is the walk down the fields of a form, which meets each
// field once: a field is put on the walk's stack the first time a list
// of kids names it, and a list of kids that is an object of its own is
// read the first time a field names it. A field named again, or a list
// named again, is passed over before it is put on the stack, so that
// the stack holds no more than the fields of the file, however often
// they are named. (Passed over when taken off the stack, a list of many
// kids that every one of them names was put on it again for each.)
//
// A list named again is not read again either to tell whether it is
// empty: what it held is kept (lists). A file can name one long list
// from every field, and the cache of parsed objects need not hold it
// from one field to the next.
type fieldWalk struct {
	seen map[int64]bool
	// lists says, of each list of kids that is an object of its own,
	// whether it holds anything.
	lists map[int64]bool
}

// first says whether v, a field or a list of kids, is met for the
// first time. One written in the object that names it has no number of
// its own and is met only through that object: it is always new.
func (w *fieldWalk) first(v syntax.Value) bool {
	obj := file.RefNumber(v)
	if obj == 0 {
		return true
	}
	if w.seen[obj] {
		return false
	}
	if w.seen == nil {
		w.seen = map[int64]bool{}
	}
	w.seen[obj] = true
	return true
}

// kids calls push for each field of the list of kids list (or of the
// form's /Fields) that is met for the first time, in the list's order,
// and says whether the list holds anything, met before or not.
func (w *fieldWalk) kids(f *file.File, list syntax.Value, push func(syntax.Value)) bool {
	obj := file.RefNumber(list)
	if !w.first(list) {
		return w.lists[obj]
	}
	elems := f.Resolve(list).Elems()
	if obj != 0 {
		if w.lists == nil {
			w.lists = map[int64]bool{}
		}
		w.lists[obj] = len(elems) > 0
	}
	for _, v := range elems {
		if w.first(v) {
			push(v)
		}
	}
	return len(elems) > 0
}
