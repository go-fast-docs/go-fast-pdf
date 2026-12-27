// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// A CMap maps character codes to something: a ToUnicode CMap maps them
// to text, the CMap named by a composite font's /Encoding maps them to
// character identifiers (CIDs). Both also say how many bytes a code has,
// in their codespace ranges.
//
// Mappings are kept as the ranges the file states and are looked up by
// binary search. Nothing is expanded, so a range that claims four
// billion codes costs one entry.
type cmap struct {
	space   codespace
	entries []entry // sorted by length of code, then first code
	text    []byte  // the texts of the entries, UTF-8
	// over is made when a range begins inside an earlier one (finish),
	// and nil otherwise: over the entries in their order, a tree of the
	// greatest last code of each stretch of them, by which the range
	// around a code is found in as many steps as the tree is high,
	// however many ranges lie inside each other.
	over []uint32
	// leaves is the number of leaves of over, a power of two.
	leaves int
	// vertical is set by /WMode 1.
	vertical bool
	// parent is the name given to usecmap, if any.
	parent string
	// truncated is set when the CMap had more entries, or more text,
	// than are kept: the rest of it is not read.
	truncated bool
	// cutTexts counts the texts of codes cut at maxEntryText, and
	// cutBytes the bytes left out of them.
	cutTexts int
	cutBytes int64
	// spacesCut counts the codespace ranges past maxCodespaceRanges,
	// which are not read.
	spacesCut int
	// parentMap is the predefined CMap that parent names, and
	// collection the character collection whose CIDs a predefined CMap
	// gives (cjk.go).
	parentMap  *cmap
	collection string
	// utf8 is set for a predefined CMap whose codes are UTF-8 (cjk.go):
	// it has no entries of its own, and a code is looked up as UTF-16 in
	// parentMap.
	utf8 bool
	// damage counts the entries that break the rules of CMaps.
	damage damage
	// written is set when the data has a keyword of a CMap: begincmap,
	// usecmap, endcmap, or the keyword that begins a section of
	// codespace ranges, of mappings or of the codes that have no glyph
	// (beginnotdefrange, beginnotdefchar: their mappings are not read,
	// being of no text, and a CMap of nothing else is a CMap). A CMap
	// that maps nothing has one; data that is no CMap at all has none.
	// The keywords that end a section are not counted: one with no
	// beginning is not a section.
	written bool
}

// damage counts the entries of a CMap that break its rules (Message).
type damage struct {
	// mixed counts the ranges whose first and last codes are written
	// with different numbers of bytes. Each is read by the values of
	// its codes, as codes of the longer length, as poppler reads them:
	// <0041> <5A> is 0041 to 005A.
	mixed int
	// badText counts the texts that are not well-formed UTF-16: an odd
	// number of bytes, or half a surrogate pair. Each is read as
	// decodeUTF16BE reads it.
	badText int
	// unread counts the entries that could not be read at all and are
	// left out: a code that is no string of 1 to 4 bytes, a range that
	// ends before it starts, a text that is neither a string nor a glyph
	// name the Adobe Glyph List has, a CID that is no number, more texts
	// than a range has codes, an entry cut short by a keyword, a
	// codespace range whose two ends differ in length.
	unread int
	// empty counts the ranges of more than one code whose text is
	// empty: a text is counted up from code to code, and an empty one
	// cannot be. Each code of such a range is read as having no text.
	empty int
}

// Message says what d counts, of the CMap that what names, for
// input.repaired; "" when it counts nothing.
func (d damage) Message(what string) string {
	if d == (damage{}) {
		return ""
	}
	var parts []string
	if d.mixed > 0 {
		parts = append(parts, plural(d.mixed, "range whose two codes differ in length, read by the values of its codes",
			"ranges whose two codes differ in length, read by the values of their codes"))
	}
	if d.badText > 0 {
		parts = append(parts, plural(d.badText, "text that is not well-formed UTF-16", "texts that are not well-formed UTF-16")+
			" (half a surrogate pair is read as U+FFFD, a text of one byte as that character, the odd last byte of a longer one is dropped)")
	}
	if d.unread > 0 {
		parts = append(parts, plural(d.unread, "entry that could not be read, left out", "entries that could not be read, left out"))
	}
	if d.empty > 0 {
		parts = append(parts, plural(d.empty, "range whose text is empty, read as giving each of its codes no text",
			"ranges whose text is empty, read as giving each of their codes no text"))
	}
	return what + " breaks the rules of CMaps: " + strings.Join(parts, "; ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// Limits on what one CMap may hold.
const (
	maxEntries   = 1 << 19
	maxCMapText  = 16 << 20
	maxEntryText = 1 << 12
)

type entry struct {
	lo, hi uint32
	// For text: the position of the text in cmap.text. For a CID: the
	// CID of lo.
	val  uint32
	tlen uint16
	n    uint8 // bytes in the code
	kind uint8
}

const (
	kindText uint8 = iota // every code of the range has this text
	kindIncr              // the last character of the text grows with the code
	kindCID
)

// find returns the entry for a code of n bytes, or nil: of the ranges
// of that length that hold the code, the one that begins last, and of
// those that begin with the same code the one that comes last in the
// file. So a range inside another is read before the one around it, and
// a code stated twice has what was stated last.
func (c *cmap) find(code uint32, n int) *entry {
	es := c.entries
	i := sort.Search(len(es), func(i int) bool {
		e := &es[i]
		return int(e.n) > n || int(e.n) == n && e.lo > code
	}) - 1
	if i < 0 || int(es[i].n) != n {
		return nil
	}
	if code <= es[i].hi {
		return &es[i]
	}
	if c.over == nil {
		return nil // no range begins inside another
	}
	// The last entry before i that ends at the code or after it. Every
	// entry before i begins at the code or before it; those of shorter
	// codes come first and are not looked at.
	q := overQuery{c: c, from: sort.Search(i, func(k int) bool { return int(es[k].n) >= n }), to: i, code: code}
	if k := q.last(1, 0, c.leaves); k >= 0 {
		return &es[k]
	}
	return nil
}

// overQuery looks in the tree of a CMap (cmap.over) for the greatest
// index in [from, to) of an entry whose last code is code or more.
type overQuery struct {
	c        *cmap
	from, to int
	code     uint32
	// looked counts the nodes of the tree looked at.
	looked int
}

// last returns the index asked for within the node that covers the
// entries [lo, hi), or -1.
func (q *overQuery) last(node, lo, hi int) int {
	q.looked++
	if hi <= q.from || lo >= q.to || q.c.over[node] < q.code {
		return -1
	}
	if hi-lo == 1 {
		return lo
	}
	mid := (lo + hi) / 2
	if k := q.last(2*node+1, mid, hi); k >= 0 {
		return k
	}
	return q.last(2*node, lo, mid)
}

// findAny is find, and when the code has no entry of its own length, the
// entry of another length with the same value. Files disagree with
// themselves about the length of codes often enough to matter: a font
// read with two-byte codes whose ToUnicode CMap lists one-byte ones.
func (c *cmap) findAny(code uint32, n int) *entry {
	if e := c.find(code, n); e != nil {
		return e
	}
	for other := 1; other <= 4; other++ {
		if other != n {
			if e := c.find(code, other); e != nil {
				return e
			}
		}
	}
	return nil
}

// appendText appends the text of a code to dst. ok is false when the
// CMap has no text for it.
func (c *cmap) appendText(dst []byte, code uint32, n int) (out []byte, ok bool) {
	e := c.findAny(code, n)
	if e == nil || e.kind == kindCID {
		return dst, false
	}
	text := c.text[e.val : e.val+uint32(e.tlen)]
	if e.kind == kindText || code == e.lo {
		return append(dst, text...), true
	}
	// The last character counts up from the first code of the range.
	r, size := utf8.DecodeLastRune(text)
	if next := int64(r) + int64(code-e.lo); next > utf8.MaxRune || next >= 0xD800 && next <= 0xDFFF {
		r = utf8.RuneError
	} else {
		r = rune(next)
	}
	dst = append(dst, text[:len(text)-size]...)
	return utf8.AppendRune(dst, r), true
}

// cid returns the CID of a code, or 0, the CID of the glyph for an
// undefined character.
func (c *cmap) cid(code uint32, n int) uint32 {
	if e := c.find(code, n); e != nil && e.kind == kindCID {
		return e.val + (code - e.lo)
	}
	return 0
}

// codeFor returns a code whose text is exactly text, for finding the
// width of the space. Only single codes are searched.
func (c *cmap) codeFor(text string) (code uint32, n int, ok bool) {
	for i := range c.entries {
		e := &c.entries[i]
		if e.kind != kindCID && e.lo == e.hi && string(c.text[e.val:e.val+uint32(e.tlen)]) == text {
			return e.lo, int(e.n), true
		}
	}
	return 0, 0, false
}

func (c *cmap) add(e entry) {
	if len(c.entries) >= maxEntries {
		c.truncated = true
		return
	}
	c.entries = append(c.entries, e)
}

func (c *cmap) addText(lo, hi uint32, n int, text []byte, kind uint8) {
	if len(text) > maxEntryText {
		// The text of one code is kept up to the limit, at the end of a
		// character: cut, it is still the beginning of the right text,
		// where dropped the code would read by the font's encoding.
		cut := maxEntryText
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		c.cutTexts++
		c.cutBytes += int64(len(text) - cut)
		text = text[:cut]
	}
	if len(c.text)+len(text) > maxCMapText {
		c.truncated = true
		return
	}
	c.add(entry{lo: lo, hi: hi, n: uint8(n), kind: kind, val: uint32(len(c.text)), tlen: uint16(len(text))})
	c.text = append(c.text, text...)
}

// finish sorts the entries and, when a range begins inside an earlier
// one, makes the tree by which the range around a code is found (over).
func (c *cmap) finish() {
	es := c.entries
	// Stable: of two entries for the same code, the later one in the
	// file is found first.
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].n != es[j].n {
			return es[i].n < es[j].n
		}
		return es[i].lo < es[j].lo
	})
	c.over, c.leaves = nil, 0
	inside := false
	for i := 1; i < len(es) && !inside; i++ {
		// The entries are in the order of their first codes, so the one
		// before ends the latest of those that can hold this one's first
		// code, unless one before that ends later still: and then that
		// one holds the first code of the one before, which was seen.
		inside = es[i-1].n == es[i].n && es[i-1].hi >= es[i].lo
	}
	if inside {
		c.leaves = 1
		for c.leaves < len(es) {
			c.leaves *= 2
		}
		c.over = make([]uint32, 2*c.leaves)
		for i := range es {
			c.over[c.leaves+i] = es[i].hi
		}
		for k := c.leaves - 1; k >= 1; k-- {
			c.over[k] = max(c.over[2*k], c.over[2*k+1])
		}
	}
	c.space.finish()
}

// --- codespace ---

// codespace says how many bytes a character code has, from its first
// bytes.
type codespace struct {
	ranges []codeRange
	// byFirst is the length of a code that starts with a given byte when
	// that byte alone decides it; 0 when no range starts with it and
	// mixed when the following bytes must be looked at.
	byFirst [256]uint8
	// shortest is the length taken when a code matches no range.
	shortest uint8
}

type codeRange struct {
	n      uint8
	lo, hi [4]byte
}

const mixed = 0xFF

// maxCodespaceRanges is the most codespace ranges a CMap keeps.
const maxCodespaceRanges = 256

// add adds the range lo to hi, and says false when the codespace has
// maxCodespaceRanges already and the range is not kept.
func (s *codespace) add(lo, hi []byte) bool {
	if len(lo) != len(hi) || len(lo) < 1 || len(lo) > 4 {
		return true // not a range: the caller counts it
	}
	if len(s.ranges) >= maxCodespaceRanges {
		return false
	}
	r := codeRange{n: uint8(len(lo))}
	copy(r.lo[:], lo)
	copy(r.hi[:], hi)
	s.ranges = append(s.ranges, r)
	return true
}

func (s *codespace) finish() {
	s.byFirst = [256]uint8{}
	s.shortest = 0
	for _, r := range s.ranges {
		if s.shortest == 0 || r.n < s.shortest {
			s.shortest = r.n
		}
		for b := int(r.lo[0]); b <= int(r.hi[0]); b++ {
			switch s.byFirst[b] {
			case 0:
				s.byFirst[b] = r.n
			case r.n:
			default:
				s.byFirst[b] = mixed
			}
		}
	}
}

// fixed returns a codespace in which every code has n bytes.
func fixed(n int) codespace {
	var s codespace
	s.add(make([]byte, n), []byte{0xFF, 0xFF, 0xFF, 0xFF}[:n])
	s.finish()
	return s
}

// next returns the first character code of b and its length in bytes.
// b must not be empty. The length is never more than len(b).
func (s *codespace) next(b []byte) (code uint32, n int) {
	n = int(s.byFirst[b[0]])
	switch n {
	case 0:
		// No range starts like this. The specification has the reader
		// take as many bytes as the shortest code.
		n = int(s.shortest)
		if n == 0 {
			n = 1
		}
	case mixed:
		n = 0
		for i := range s.ranges {
			r := &s.ranges[i]
			if int(r.n) > len(b) {
				continue
			}
			match := true
			for k := 0; k < int(r.n); k++ {
				if b[k] < r.lo[k] || b[k] > r.hi[k] {
					match = false
					break
				}
			}
			// Of two ranges that both match, the longer code is meant:
			// the shorter one would never leave it a chance.
			if match && int(r.n) > n {
				n = int(r.n)
			}
		}
		if n == 0 {
			n = int(s.shortest)
		}
	}
	n = min(n, len(b))
	for _, c := range b[:n] {
		code = code<<8 | uint32(c)
	}
	return code, n
}

// --- parsing ---

func codeValue(b []byte) uint32 {
	if len(b) < 1 || len(b) > 4 {
		return 0
	}
	var v uint32
	for _, c := range b {
		v = v<<8 | uint32(c)
	}
	return v
}

// decodeUTF16BE appends the UTF-8 form of UTF-16BE text; whole is false
// when the text is not well-formed UTF-16. Half of a surrogate pair
// without the other half becomes U+FFFD. A single byte is taken as that
// character, which is what the files that write one mean; any other odd
// byte at the end is dropped.
func decodeUTF16BE(dst, b []byte) (out []byte, whole bool) {
	if len(b) == 1 {
		return utf8.AppendRune(dst, rune(b[0])), false
	}
	whole = len(b)%2 == 0
	for i := 0; i+1 < len(b); i += 2 {
		r := rune(b[i])<<8 | rune(b[i+1])
		if utf16.IsSurrogate(r) {
			var r2 rune = -1
			if i+3 < len(b) {
				r2 = rune(b[i+2])<<8 | rune(b[i+3])
			}
			if pair := utf16.DecodeRune(r, r2); pair != utf8.RuneError {
				r = pair
				i += 2
			} else {
				r, whole = utf8.RuneError, false
			}
		}
		dst = utf8.AppendRune(dst, r)
	}
	return dst, whole
}

// parseCMap reads the codespace ranges and the mappings of a CMap. A
// CMap is a PostScript program; everything but the sections that hold
// data is stepped over.
func parseCMap(data []byte) *cmap {
	c := &cmap{}
	p := syntax.NewParser(data, 0, 0)
	// next returns the next object, stepping over bytes that start none,
	// such as the braces of a PostScript procedure.
	next := func() (syntax.Value, bool) {
		for {
			v, err := p.Object()
			if err == nil {
				return v, true
			}
			if err == io.EOF || !errors.Is(err, syntax.ErrSyntax) {
				return syntax.Value{}, false
			}
			p.SetPos(p.Pos() + 1)
		}
	}
	isCode := func(v syntax.Value) bool { return v.Kind == syntax.String && len(v.Data) >= 1 && len(v.Data) <= 4 }
	// codes returns the first and last code of a range and the length
	// they are kept with. Two codes written with different numbers of
	// bytes are read by their values, as codes of the longer length.
	codes := func(first, last syntax.Value) (lo, hi uint32, n int, ok bool) {
		if !isCode(first) || !isCode(last) {
			return 0, 0, 0, false
		}
		lo = codeValue(first.Data)
		hi = codeValue(last.Data)
		if hi < lo {
			return 0, 0, 0, false
		}
		n = len(first.Data)
		if len(last.Data) != n {
			c.damage.mixed++
			n = max(n, len(last.Data))
		}
		return lo, hi, n, true
	}
	var scratch []byte
	// text returns the text a destination stands for: UTF-16BE in a
	// string, or a glyph name. A text that is not well-formed UTF-16 is
	// counted.
	text := func(v syntax.Value) ([]byte, bool) {
		switch v.Kind {
		case syntax.String:
			var whole bool
			if scratch, whole = decodeUTF16BE(scratch[:0], v.Data); !whole {
				c.damage.badText++
			}
			return scratch, true
		case syntax.Name:
			if t, ok := charset.GlyphText(string(v.Data)); ok {
				scratch = append(scratch[:0], t...)
				return scratch, true
			}
		}
		return nil, false
	}
	// section reads the items of a section up to its end keyword. Each
	// item has count objects; fn receives them.
	section := func(end string, count int, fn func(item []syntax.Value)) bool {
		var item [3]syntax.Value
		for {
			for i := 0; i < count; i++ {
				v, ok := next()
				if !ok {
					return false
				}
				if v.Kind == syntax.Keyword {
					if v.Equal(end) {
						if i > 0 {
							c.damage.unread++
						}
						return true
					}
					// A stray keyword: start the item again, and what
					// came of it before is not read.
					if i > 0 {
						c.damage.unread++
					}
					i = -1
					continue
				}
				item[i] = v
			}
			fn(item[:count])
		}
	}

	var prev, prev2 syntax.Value // the two objects before the current one
	for {
		v, ok := next()
		if !ok {
			break
		}
		if v.Kind != syntax.Keyword {
			prev2, prev = prev, v
			continue
		}
		switch string(v.Data) {
		case "begincmap", "usecmap", "endcmap", "begincodespacerange", "beginbfchar", "beginbfrange", "begincidchar", "begincidrange",
			"beginnotdefchar", "beginnotdefrange":
			c.written = true
		}
		switch string(v.Data) {
		case "begincodespacerange":
			ok = section("endcodespacerange", 2, func(it []syntax.Value) {
				if !isCode(it[0]) || !isCode(it[1]) || len(it[0].Data) != len(it[1].Data) {
					c.damage.unread++
					return
				}
				if !c.space.add(it[0].Data, it[1].Data) {
					c.spacesCut++
				}
			})
		case "beginbfchar":
			ok = section("endbfchar", 2, func(it []syntax.Value) {
				if !isCode(it[0]) {
					c.damage.unread++
					return
				}
				code := codeValue(it[0].Data)
				if t, ok := text(it[1]); ok {
					c.addText(code, code, len(it[0].Data), t, kindText)
				} else {
					c.damage.unread++
				}
			})
		case "beginbfrange":
			ok = section("endbfrange", 3, func(it []syntax.Value) {
				lo, hi, n, ok := codes(it[0], it[1])
				if !ok {
					c.damage.unread++
					return
				}
				if it[2].Kind == syntax.Array {
					// One text per code, for as many as the array has.
					for i, elem := range it[2].List {
						code := lo + uint32(i)
						if code > hi || code < lo {
							// More texts than the range has codes.
							c.damage.unread++
							break
						}
						if t, ok := text(elem); ok {
							c.addText(code, code, n, t, kindText)
						} else {
							c.damage.unread++
						}
					}
					return
				}
				if t, ok := text(it[2]); ok {
					kind := kindIncr
					if lo == hi || len(t) == 0 {
						kind = kindText
					}
					if lo < hi && len(t) == 0 {
						c.damage.empty++
					}
					c.addText(lo, hi, n, t, kind)
				} else {
					c.damage.unread++
				}
			})
		case "begincidchar":
			ok = section("endcidchar", 2, func(it []syntax.Value) {
				if cid, isInt := it[1].Integer(); isCode(it[0]) && isInt && cid >= 0 && cid <= 0xFFFFFF {
					code := codeValue(it[0].Data)
					c.add(entry{lo: code, hi: code, n: uint8(len(it[0].Data)), kind: kindCID, val: uint32(cid)})
				} else {
					c.damage.unread++
				}
			})
		case "begincidrange":
			ok = section("endcidrange", 3, func(it []syntax.Value) {
				cid, isInt := it[2].Integer()
				if !isInt || cid < 0 || cid > 0xFFFFFF {
					c.damage.unread++
					return
				}
				lo, hi, n, ok := codes(it[0], it[1])
				if !ok {
					c.damage.unread++
					return
				}
				c.add(entry{lo: lo, hi: hi, n: uint8(n), kind: kindCID, val: uint32(cid)})
			})
		case "usecmap":
			c.parent = prev.NameString()
		case "def":
			if prev2.IsName("WMode") {
				if mode, isInt := prev.Integer(); isInt {
					c.vertical = mode == 1
				}
			}
		}
		if !ok {
			break
		}
		prev, prev2 = syntax.Value{}, syntax.Value{}
	}
	c.finish()
	return c
}

// predefined returns what is known about a CMap the specification
// names, from its name alone: the length of its codes, and whether its
// codes are Unicode already. guess is set for a name it does not know
// that ends in -H or -V, whose codes are taken to have two bytes each,
// as most such CMaps have.
//
// The tables of the predefined CMaps that map codes to CIDs, of the
// legacy encodings of Chinese, Japanese and Korean and of Unicode, are
// in cjk.bin (cjk.go); predefinedCMap returns them, with their
// codespace ranges. The codespace returned here is for the names that
// cjk.bin does not have, and for when it cannot be read.
func predefined(name string) (space codespace, unicode unicodeCodes, vertical, known, guess bool) {
	if name == "" {
		return space, 0, false, false, false
	}
	vertical = strings.HasSuffix(name, "-V") || name == "V"
	leadByte := func(lo byte) codespace {
		var s codespace
		s.add([]byte{0x00}, []byte{lo - 1})
		s.add([]byte{lo, 0x00}, []byte{0xFF, 0xFF})
		s.finish()
		return s
	}
	switch {
	case name == "Identity-H" || name == "Identity-V":
		return fixed(2), 0, vertical, true, false
	case strings.Contains(name, "UCS2"):
		return fixed(2), unicodeUCS2, vertical, true, false
	case strings.Contains(name, "UTF8"):
		return utf8Space(), unicodeUTF8, vertical, true, false
	case strings.Contains(name, "UTF16"):
		var s codespace
		s.add([]byte{0x00, 0x00}, []byte{0xD7, 0xFF})
		s.add([]byte{0xD8, 0x00, 0xDC, 0x00}, []byte{0xDB, 0xFF, 0xDF, 0xFF})
		s.add([]byte{0xE0, 0x00}, []byte{0xFF, 0xFF})
		s.finish()
		return s, unicodeUTF16, vertical, true, false
	case strings.Contains(name, "UTF32"):
		return fixed(4), unicodeUTF32, vertical, true, false
	case strings.Contains(name, "RKSJ"):
		// Shift-JIS: 81 to 9F and E0 to FC start a two-byte code.
		var s codespace
		s.add([]byte{0x00}, []byte{0x80})
		s.add([]byte{0x81, 0x40}, []byte{0x9F, 0xFC})
		s.add([]byte{0xA0}, []byte{0xDF})
		s.add([]byte{0xE0, 0x40}, []byte{0xFC, 0xFC})
		s.add([]byte{0xFD}, []byte{0xFF})
		s.finish()
		return s, asciiOneByte, vertical, true, false
	case strings.Contains(name, "EUC"), strings.Contains(name, "B5"), strings.Contains(name, "UHC"),
		strings.Contains(name, "GBK"), strings.Contains(name, "Johab"), strings.Contains(name, "GBpc"):
		// One byte up to 80, two bytes from 81.
		return leadByte(0x81), asciiOneByte, vertical, true, false
	case name == "H", name == "V":
		return fixed(2), 0, vertical, true, false
	case strings.HasSuffix(name, "-H"), strings.HasSuffix(name, "-V"):
		return fixed(2), 0, vertical, true, true
	}
	return space, 0, false, false, false
}

// utf8Space is the codespace of Adobe's CMaps whose codes are UTF-8
// (UniJIS-UTF8-H and the others): one byte up to 7F, and two, three or
// four bytes after a byte that starts so many in UTF-8.
func utf8Space() codespace {
	var s codespace
	s.add([]byte{0x00}, []byte{0x7F})
	s.add([]byte{0xC0, 0x80}, []byte{0xDF, 0xBF})
	s.add([]byte{0xE0, 0x80, 0x80}, []byte{0xEF, 0xBF, 0xBF})
	s.add([]byte{0xF0, 0x80, 0x80, 0x80}, []byte{0xF7, 0xBF, 0xBF, 0xBF})
	s.finish()
	return s
}

// utf8Rune returns the character of a code of n bytes that is UTF-8;
// ok is false when the code is not one well-formed UTF-8 character.
func utf8Rune(code uint32, n int) (r rune, ok bool) {
	if n < 1 || n > 4 {
		return 0, false
	}
	var b [4]byte
	for i := n - 1; i >= 0; i-- {
		b[i] = byte(code)
		code >>= 8
	}
	r, size := utf8.DecodeRune(b[:n])
	if size != n || r == utf8.RuneError {
		return 0, false
	}
	return r, true
}

// utf16Code returns the UTF-16 code, of 2 or 4 bytes, of a code of n
// bytes that is UTF-8; n16 is 0 when the code is not one well-formed
// UTF-8 character.
func utf16Code(code uint32, n int) (code16 uint32, n16 int) {
	r, ok := utf8Rune(code, n)
	if !ok {
		return 0, 0
	}
	if r < 0x10000 {
		return uint32(r), 2
	}
	hi, lo := utf16.EncodeRune(r)
	return uint32(hi)<<16 | uint32(lo), 4
}

// unicodeCodes says that the character codes of a font are Unicode in
// one of its forms.
type unicodeCodes uint8

const (
	unicodeUCS2 unicodeCodes = iota + 1
	unicodeUTF16
	unicodeUTF32
	// asciiOneByte: the one-byte codes from 20 to 7E are ASCII, as they
	// are in every legacy encoding of Chinese, Japanese and Korean. The
	// other codes need the encoding's table: cjk.bin has those of the
	// CMaps the specification predefines, and a font whose CMap is one
	// of them takes its text from the CIDs instead.
	asciiOneByte
	unicodeUTF8
)
