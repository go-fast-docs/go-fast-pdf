// Package font turns a font dictionary into what text extraction needs:
// how a string splits into character codes, the text of each code, and
// how far each glyph advances.
//
// Where the text comes from, in order of preference:
//
//   - the font's ToUnicode CMap;
//   - for a simple font, its encoding: one of the encodings the
//     specification names, changed by /Differences, whose glyph names
//     are read by the rules of the Adobe Glyph List;
//   - for a composite font whose character codes are Unicode already
//     (the predefined CMaps with UCS2, UTF16 or UTF32 in their name, and
//     Adobe's with UTF8), the codes themselves.
//
// A simple font can leave a glyph without any of these: its name is one
// some program made up ("g23", "a192"), or it has none. Such a glyph is
// read as the character its code stands for in ASCII, when the code is
// one: fonts made by subsetting keep the codes of the characters far
// more often than not, and every reader of PDF relies on it. A name
// that is a number equal to the code extends this to Latin-1. These
// characters are counted as assumed (Shown.Assumed), so that a caller
// can say how much of a page rests on the assumption.
//
// A code with no text by any of these is reported as unmapped and
// appears as U+FFFD. Font programs are not read.
//
// A ligature (U+FB00 to U+FB06) is written as its letters, whether the
// text comes from a glyph name or a CMap states the ligature character.
package font

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Font is immutable once loaded and is shared by every page that uses it.
type Font struct {
	// BaseFont is the font's name, with a subset tag if it has one.
	BaseFont string
	// Composite is true for a Type0 font, whose codes can have several
	// bytes.
	Composite bool
	// Vertical is true for a composite font that writes downwards.
	Vertical bool
	// Type3 is true for a font whose glyphs are content streams.
	Type3 bool
	// SpaceWidth is the advance of the space, as a fraction of the font
	// size. It is 0.25 when the font does not say.
	SpaceWidth float64
	// Truncated is set when a table of the font was larger than is kept:
	// its ToUnicode or encoding CMap, its widths, or its program. Of
	// these, what the text of the font is made from is in cuts (Cuts).
	Truncated bool
	cuts      Cuts
	// rtl says whether a code of the font can stand for a letter of a
	// script written from right to left: 0 before it is known, 1 for no,
	// 2 for yes (MayRightToLeft).
	rtl atomic.Uint32
	// Bold is set for a font whose strokes are heavier than a regular
	// font's: its descriptor says so (a weight of 600 or more, or the
	// flag that forces bold), or its name does.
	Bold bool
	// Italic is set for a font whose letters slant: its name says so, or
	// its descriptor does (an italic angle, or the flag of italic fonts).
	Italic bool
	// placed is set for a font whose strings are not character codes:
	// each is its text, with what its glyphs are (Placed, face.go).
	placed bool
	// Obj is the object number of the font dictionary, 0 for a font
	// that is no object of its own.
	Obj int64
	// decoded is the number of bytes its streams decoded to when it was
	// loaded: its CMaps and its program (Decoded).
	decoded int64

	// A simple font: the text and the advance of each of its 256 codes.
	// An empty text is a code with no mapping, unless the code is blank:
	// then the font has no glyph for it and draws nothing.
	text    [256]string
	one     [256]byte // the text of a code when it is one ASCII byte, else 0
	blank   [256]bool
	widths  [256]float32
	assumed *[256]bool // codes read by the ASCII assumption; nil if none

	// A composite font.
	space   codespace
	toUni   *cmap         // ToUnicode
	cids    *cmap         // code to CID; nil when the CID is the code
	noCIDs  bool          // the widths of the CIDs are not used
	cidsOK  bool          // the CID of each code is known: the code, or by cids
	coll    *cmap         // the CIDs of the font's collection to Unicode (cjk.go)
	tt      *trueTypeText // the characters of a TrueType program's glyphs
	unicode unicodeCodes  // the codes are Unicode
	dw      float32       // default advance
	w       []cidWidth    // sorted by first
	wArr    []float32
}

// cidWidth gives the advance of the CIDs first to last: all w, or, when
// arr is not negative, wArr[arr], wArr[arr+1] and so on.
type cidWidth struct {
	first, last uint32
	w           float32
	arr         int32
}

// Shown describes a string after Append.
type Shown struct {
	// Advance is the sum of the glyph advances, as a fraction of the
	// font size. For a vertical font it is negative: down the page.
	Advance float64
	// Glyphs is the number of character codes.
	Glyphs int
	// Spaces is the number of one-byte codes with the value 32, the only
	// ones word spacing applies to.
	Spaces int
	// Unmapped is the number of codes with no text. Each is U+FFFD in
	// the output.
	Unmapped int
	// Assumed is the number of codes whose text is taken from the code
	// itself, because the font does not say what its glyph is.
	Assumed int
	// ByOutline is the number of codes whose text is that of a glyph of a
	// known font with the same outline (glyphs.go): the file gives their
	// glyphs none. It is an int32, so that Program fits beside it: a
	// Shown is returned for every code of every string, and its size
	// costs time.
	ByOutline int32
	// Program is set when the text of a code was asked of the font's
	// program, which is read then if it was not before (ProgramBytes).
	Program bool
}

const replacement = "�"

// Append appends the text of the string s, as shown in this font, to
// dst. The result is valid UTF-8 whatever s holds.
func (f *Font) Append(dst, s []byte) ([]byte, Shown) {
	var sh Shown
	if !f.Composite {
		var adv float32
		for _, c := range s {
			if b := f.one[c]; b != 0 {
				// Most text is this: one code, one ASCII character.
				dst = append(dst, b)
			} else if t := f.text[c]; t != "" {
				dst = append(dst, t...)
			} else if !f.blank[c] {
				dst = append(dst, replacement...)
				sh.Unmapped++
			}
			adv += f.widths[c]
			if c == ' ' {
				sh.Spaces++
			}
		}
		sh.Advance, sh.Glyphs = float64(adv), len(s)
		if f.assumed != nil {
			for _, c := range s {
				if f.assumed[c] {
					sh.Assumed++
				}
			}
		}
		return dst, sh
	}
	if f.placed {
		return appendPlaced(dst, s)
	}
	start := len(dst)
	for len(s) > 0 {
		code, n := f.space.next(s)
		s = s[n:]
		sh.Glyphs++
		if n == 1 && code == ' ' {
			sh.Spaces++
		}
		cid, cidOK := code, f.cidsOK
		if f.cids != nil {
			cid, cidOK = f.cids.cidOf(code, n)
		}
		// The text: by the ToUnicode CMap, the code itself where it is
		// Unicode, the CID's character in its collection, the glyph's in
		// the TrueType program.
		ok := false
		if f.toUni != nil {
			if f.tt == nil {
				dst, ok = f.toUni.appendText(dst, code, n)
			} else {
				before := len(dst)
				dst, ok = f.toUni.appendText(dst, code, n)
				if ok && len(dst) == before+1 && dst[before] == 0 {
					// U+0000, which Firefox writes for a glyph it has no
					// text for: the program's glyph may have some.
					dst, ok = dst[:before], false
				}
			}
		}
		if !ok && f.unicode != 0 {
			dst, ok = appendUnicode(dst, code, n, f.unicode)
		}
		if !ok && cidOK && f.coll != nil && cid > 0 {
			before := len(dst)
			if dst, ok = f.coll.appendText(dst, cid, 2); ok && string(dst[before:]) == replacement {
				dst, ok = dst[:before], false
			}
		}
		if !ok && cidOK && f.tt != nil {
			sh.Program = true
			var outline bool
			if dst, ok, outline = f.tt.appendText(dst, cid); outline {
				sh.ByOutline++
			}
		}
		if !ok {
			dst = append(dst, replacement...)
			sh.Unmapped++
		}
		if f.noCIDs {
			sh.Advance += float64(f.dw)
		} else {
			sh.Advance += float64(f.cidWidth(cid))
		}
	}
	return charset.LettersIn(dst, start), sh
}

// StopEvery is how many bytes of a string of a composite font are read
// between two looks at whether the string was called off (AppendUntil):
// 2,048 to 8,192 codes, of four bytes to one.
const StopEvery = 8192

// AppendUntil is Append that can be called off, for a string longer than
// StopEvery bytes of a composite font, each code of which is looked up
// in the font's CMaps: stop is looked at every StopEvery bytes, and once
// it holds true the rest of the string is not read and *stopped is set.
// One string can hold millions of codes. For any other string, or with a
// nil stop, it is Append.
//
// It repeats the loop of Append over the codes, and must be kept the
// same (TestAppendUntilIsAppend): Append is called for every code of
// every string where the codes are gone through one by one, and what it
// is handed and hands back is counted in registers. A field more in
// Shown to say that the string was called off cost 0.8 percent of the
// instructions of reading a PDF file, and two parameters more 0.5
// percent; called as one function from Append, the loop would cost a
// call more for each code.
func (f *Font) AppendUntil(dst, s []byte, stop *atomic.Bool, stopped *bool) ([]byte, Shown) {
	if stop == nil || !f.Composite || f.placed || len(s) <= StopEvery {
		return f.Append(dst, s)
	}
	var sh Shown
	start := len(dst)
	for len(s) > 0 {
		if stop.Load() {
			*stopped = true
			break
		}
		// The stretch read before stop is looked at again.
		until := max(len(s)-StopEvery, 0)
		for len(s) > until {
			code, n := f.space.next(s)
			s = s[n:]
			sh.Glyphs++
			if n == 1 && code == ' ' {
				sh.Spaces++
			}
			cid, cidOK := code, f.cidsOK
			if f.cids != nil {
				cid, cidOK = f.cids.cidOf(code, n)
			}
			// The text: by the ToUnicode CMap, the code itself where it is
			// Unicode, the CID's character in its collection, the glyph's in
			// the TrueType program.
			ok := false
			if f.toUni != nil {
				if f.tt == nil {
					dst, ok = f.toUni.appendText(dst, code, n)
				} else {
					before := len(dst)
					dst, ok = f.toUni.appendText(dst, code, n)
					if ok && len(dst) == before+1 && dst[before] == 0 {
						// U+0000, which Firefox writes for a glyph it has no
						// text for: the program's glyph may have some.
						dst, ok = dst[:before], false
					}
				}
			}
			if !ok && f.unicode != 0 {
				dst, ok = appendUnicode(dst, code, n, f.unicode)
			}
			if !ok && cidOK && f.coll != nil && cid > 0 {
				before := len(dst)
				if dst, ok = f.coll.appendText(dst, cid, 2); ok && string(dst[before:]) == replacement {
					dst, ok = dst[:before], false
				}
			}
			if !ok && cidOK && f.tt != nil {
				sh.Program = true
				var outline bool
				if dst, ok, outline = f.tt.appendText(dst, cid); outline {
					sh.ByOutline++
				}
			}
			if !ok {
				dst = append(dst, replacement...)
				sh.Unmapped++
			}
			if f.noCIDs {
				sh.Advance += float64(f.dw)
			} else {
				sh.Advance += float64(f.cidWidth(cid))
			}
		}
	}
	return charset.LettersIn(dst, start), sh
}

// HasPieces reports whether a code of the font may stand for a piece of
// a letter of a known font (IsPiece), which the interpreter puts
// together into letters (Compose). It is known once a code of the font
// has had no text but its glyph's.
func (f *Font) HasPieces() bool {
	return f.tt != nil && f.tt.pieces.Load()
}

// CodeLen returns the number of bytes of the first character code of s,
// which must not be empty.
func (f *Font) CodeLen(s []byte) int {
	if !f.Composite {
		return 1
	}
	_, n := f.space.next(s)
	return n
}

// appendUnicode appends a character code that is Unicode already.
func appendUnicode(dst []byte, code uint32, n int, form unicodeCodes) ([]byte, bool) {
	if form == asciiOneByte {
		if n == 1 && code >= 0x20 && code <= 0x7E {
			return append(dst, byte(code)), true
		}
		return dst, false
	}
	if form == unicodeUTF8 {
		r, ok := utf8Rune(code, n)
		if !ok || r == 0 {
			return dst, false
		}
		return utf8.AppendRune(dst, r), true
	}
	r := rune(code)
	if form == unicodeUTF16 && n == 4 {
		r = utf16.DecodeRune(rune(code>>16), rune(code&0xFFFF))
	}
	if r == 0 || r > utf8.MaxRune || r >= 0xD800 && r <= 0xDFFF || r == utf8.RuneError {
		return dst, false
	}
	return utf8.AppendRune(dst, r), true
}

func (f *Font) cidWidth(cid uint32) float32 {
	// The ranges do not overlap (parseW): the one that starts last at or
	// before the CID is the only one that can hold it.
	ws := f.w
	i := sort.Search(len(ws), func(i int) bool { return ws[i].first > cid }) - 1
	if i >= 0 {
		if e := &ws[i]; cid <= e.last {
			if e.arr >= 0 {
				return f.wArr[e.arr+int32(cid-e.first)]
			}
			return e.w
		}
	}
	return f.dw
}

// Default is the font used when a page names one that does not exist:
// StandardEncoding and glyphs half as wide as they are high.
var Default = func() *Font {
	f := &Font{SpaceWidth: 0.25}
	f.text = *charset.Standard()
	for i := range f.widths {
		f.widths[i] = 0.5
	}
	f.index()
	return f
}()

type cacheKey struct{ obj int64 }

// Cut reports whether a table of the font was larger than is kept, and
// the text or the advance of some of its codes may be missing or wrong:
// Cut reports whether a bound left out something that the text of the
// font is made from (Cuts).
func (f *Font) Cut() bool {
	c := f.Cuts()
	return c.Texts > 0 || c.Map || c.Program || c.Spaces > 0
}

// Cuts are what bounds left out of the tables that the text of a font is
// made from. The widths are not among them: they place the text and are
// not in it.
type Cuts struct {
	// Texts counts the texts of codes in its ToUnicode map cut at
	// MaxCodeText bytes, and TextBytes the bytes left out of them.
	Texts     int
	TextBytes int64
	// Map is set when its ToUnicode map, or the CMap of its codes, has
	// more entries or text than are kept.
	Map bool
	// Program is set when its program is longer than MaxProgramBytes
	// and its text is read from it.
	Program bool
	// Spaces counts the codespace ranges of its ToUnicode map and of the
	// CMap of its codes past MaxCodespaceRanges, which are not read: a
	// code they would give a length is read with the length of another
	// range, or of the shortest.
	Spaces int
}

// MaxCodeText and MaxProgramBytes are bounds of Cuts.
const (
	MaxCodeText     = maxEntryText
	MaxProgramBytes = maxProgramBytes
	MaxCMapEntries  = maxEntries
	MaxCMapBytes    = maxCMapText
	// MaxCodespaceRanges is the most codespace ranges a CMap keeps.
	MaxCodespaceRanges = maxCodespaceRanges
)

// Cuts reports what bounds left out of the tables that the font's text
// is made from, a program read when text is first asked of it included.
func (f *Font) Cuts() Cuts {
	c := f.cuts
	c.Program = c.Program || f.tt != nil && f.tt.cut.Load()
	return c
}

// Load returns the font that ref refers to, or nil if it is not a font
// dictionary. Fonts that are indirect objects are parsed once per file,
// by the first goroutine that asks for one; the others that ask for it
// meanwhile wait for it.
func Load(f *file.File, ref syntax.Value) *Font {
	font, _ := LoadParsed(f, ref)
	return font
}

// Lookup returns the font that ref refers to if it has been loaded and
// is kept, and false if it has not.
func Lookup(f *file.File, ref syntax.Value) (*Font, bool) {
	if num := file.RefNumber(ref); num != 0 {
		if e, ok := f.Cache.Load(cacheKey{num}); ok && e.(*cacheEntry).done.Load() {
			e := e.(*cacheEntry)
			f.Use(e.rec)
			return e.get(), true
		}
	}
	return nil, false
}

// cacheEntry is a font of the file, parsed once. The font is held in
// the entry, which takes one allocation for both; ok says whether there
// is one. rec is what parsing it read and found, which each reader of
// the font notes (file.File.Use): the font is the same whoever parsed
// it.
type cacheEntry struct {
	once file.Once
	done atomic.Bool
	ok   bool
	rec  *file.Record
	font Font
}

// get returns the font of the entry, or nil.
func (e *cacheEntry) get() *Font {
	if !e.ok {
		return nil
	}
	return &e.font
}

// LoadParsed is Load, and reports whether this call parsed the font,
// rather than finding it parsed.
func LoadParsed(f *file.File, ref syntax.Value) (_ *Font, parsed bool) {
	num := file.RefNumber(ref)
	if num == 0 {
		dict := f.Resolve(ref)
		if dict.Kind != syntax.Dict {
			return nil, false
		}
		return parse(f, dict), true
	}
	v, ok := f.Cache.Load(cacheKey{num})
	if !ok {
		var loaded bool
		v, loaded = f.Cache.LoadOrStore(cacheKey{num}, &cacheEntry{})
		if !loaded {
			// A file can have a font of its own on every page. What is
			// kept is bounded: beyond it everything is let go, and a font
			// that is still wanted is parsed again. A page keeps the
			// fonts it is using by itself.
			counter, _ := f.Cache.LoadOrStore(countKey{}, new(atomic.Int64))
			if n := counter.(*atomic.Int64); n.Add(1) > maxCachedFonts {
				f.Cache.Range(func(key, _ any) bool {
					if _, ok := key.(cacheKey); ok {
						f.Cache.Delete(key)
					}
					return true
				})
				n.Store(0)
			}
		}
	}
	e := v.(*cacheEntry)
	e.once.Do(func() bool {
		e.rec = f.Record(func(f *file.File) {
			if dict := f.Resolve(ref); dict.Kind == syntax.Dict {
				parseInto(&e.font, f, dict, num)
				e.ok = true
			}
		})
		if f.GaveUp() {
			e.ok, e.font = false, Font{}
			return false
		}
		e.done.Store(true)
		parsed = true
		return true
	})
	if !e.done.Load() {
		return nil, false // given up: another reader may be reading it now
	}
	f.Use(e.rec)
	return e.get(), parsed
}

// Decoded returns the number of bytes that the streams of the font
// decoded to when it was loaded: its ToUnicode and encoding CMaps and
// the program read for its text. A program read later, the first time
// its text is wanted (Shown.Program), is not among them (ProgramBytes).
func (f *Font) Decoded() int64 { return f.decoded }

// ProgramPending reports whether the font reads its program the first
// time a code of it has no text otherwise, and has not read it yet.
func (f *Font) ProgramPending() bool { return f.tt != nil && !f.tt.done.Load() }

// ProgramRecord returns what reading the program for the text of the
// font's glyphs read and found, once it has been read (Shown.Program),
// for the page that asks for the text to note (file.File.Use); nil
// before.
func (f *Font) ProgramRecord() *file.Record {
	if f.tt == nil || !f.tt.done.Load() {
		return nil
	}
	return f.tt.rec
}

// ProgramBytes returns the number of bytes that the program read for the
// text of the font's glyphs decoded to, once it has been read
// (Shown.Program); 0 before.
func (f *Font) ProgramBytes() int64 {
	if f.tt == nil || !f.tt.done.Load() {
		return 0
	}
	return f.tt.decoded
}

// bold reports whether a font is bold: by the weight or the flags of
// its descriptor (that of its descendant, for a composite font), or by
// the name of the font.
func bold(f *file.File, dict syntax.Value, name string) bool {
	// The name first: it settles most fonts without reading more. Arial-
	// BoldMT, TimesNewRomanPS-BoldItalicMT, Helvetica-Black,
	// MyriadPro-Semibold, NimbusSans-Heavy, CMBX10 (TeX's bold extended).
	for _, w := range []string{"bold", "black", "heavy", "demi"} { // "semibold" has "bold"
		if containsFold(name, w) {
			return true
		}
	}
	if i := strings.IndexByte(name, '+'); i >= 0 {
		name = name[i+1:]
	}
	if strings.HasPrefix(name, "CMB") {
		return true
	}
	descriptor := f.Resolve(dict.Get("FontDescriptor"))
	if !descriptor.IsDict() {
		if kids := f.Resolve(dict.Get("DescendantFonts")).Elems(); len(kids) > 0 {
			descriptor = f.Resolve(f.Resolve(kids[0]).Get("FontDescriptor"))
		}
	}
	if weight, ok := f.Resolve(descriptor.Get("FontWeight")).Float(); ok && weight >= 600 {
		return true
	}
	const forceBold = 1 << 18
	flags, _ := f.Resolve(descriptor.Get("Flags")).Integer()
	return flags&forceBold != 0
}

// italic reports whether a font is italic: by its name, or by the
// italic angle or the flags of its descriptor (that of its descendant,
// for a composite font).
func italic(f *file.File, dict syntax.Value, name string) bool {
	// Times-Italic, Helvetica-Oblique, Arial-ItalicMT, MinionPro-It,
	// MinionPro-BoldIt, CMTI10 and CMSL10 (TeX's italic and slanted).
	if containsFold(name, "italic") || containsFold(name, "oblique") || strings.HasSuffix(name, "It") || strings.Contains(name, "-It") {
		return true
	}
	if i := strings.IndexByte(name, '+'); i >= 0 {
		name = name[i+1:]
	}
	if strings.HasPrefix(name, "CMTI") || strings.HasPrefix(name, "CMSL") || strings.HasPrefix(name, "CMMI") {
		return true
	}
	descriptor := f.Resolve(dict.Get("FontDescriptor"))
	if !descriptor.IsDict() {
		if kids := f.Resolve(dict.Get("DescendantFonts")).Elems(); len(kids) > 0 {
			descriptor = f.Resolve(f.Resolve(kids[0]).Get("FontDescriptor"))
		}
	}
	if !descriptor.IsDict() {
		return false
	}
	// A slant of a degree or two is how some upright fonts are drawn.
	if angle, ok := f.Resolve(descriptor.Get("ItalicAngle")).Float(); ok && (angle <= -4 || angle >= 4) {
		return true
	}
	const italicFlag = 1 << 6
	flags, _ := f.Resolve(descriptor.Get("Flags")).Integer()
	return flags&italicFlag != 0
}

// containsFold reports whether s contains the lower-case ASCII word w,
// in any case, without making a copy of s.
func containsFold(s, w string) bool {
	for i := 0; i+len(w) <= len(s); i++ {
		j := 0
		for j < len(w) && s[i+j]|0x20 == w[j] {
			j++
		}
		if j == len(w) {
			return true
		}
	}
	return false
}

// maxCachedFonts is the number of fonts of a file that are kept at a
// time.
const maxCachedFonts = 1024

type countKey struct{}

// maxAdvance bounds a glyph advance, as a fraction of the font size. A
// file can state any number; no glyph is a hundred times wider than it
// is high.
const maxAdvance = 100

func advance(v float64) float32 {
	if !(v > -maxAdvance) { // also catches NaN
		return -maxAdvance
	}
	if v > maxAdvance {
		return maxAdvance
	}
	return float32(v)
}

func parse(f *file.File, dict syntax.Value) *Font {
	font := new(Font)
	parseInto(font, f, dict, 0)
	return font
}

// parseInto parses a font dictionary into font; obj is its object
// number, 0 for a font that is no object of its own.
func parseInto(font *Font, f *file.File, dict syntax.Value, obj int64) {
	*font = Font{SpaceWidth: 0.25, Obj: obj}
	font.BaseFont = f.Resolve(dict.Get("BaseFont")).NameString()

	var toUni *cmap
	tu := f.Resolve(dict.Get("ToUnicode"))
	// /ToUnicode /Identity-H says that the codes are Unicode already.
	font.unicode = 0
	if tu.IsName("Identity-H") || tu.IsName("Identity-V") {
		font.unicode = unicodeUCS2
	}
	if tu.Kind == syntax.Stream {
		data, took, err := f.DecodeCounted(tu, nil, 0)
		font.decoded += took
		written := false
		if err == nil || len(data) > 0 {
			c := parseCMap(data)
			written = c.written
			font.repaired(f, c.damage.Message("the ToUnicode CMap of "+font.name()))
			font.cuts.Spaces += c.spacesCut
			if len(c.entries) > 0 {
				toUni = c
				font.Truncated = c.truncated
				font.cuts.Texts, font.cuts.TextBytes, font.cuts.Map = c.cutTexts, c.cutBytes, c.truncated
			}
		}
		font.toUnicodeUnread(f, len(data), err, written)
	}

	font.Bold = bold(f, dict, font.BaseFont)
	font.Italic = italic(f, dict, font.BaseFont)
	if f.Resolve(dict.Get("Subtype")).IsName("Type0") {
		font.parseComposite(f, dict, toUni)
	} else {
		font.parseSimple(f, dict, toUni)
		font.index()
	}
}

// name names the font in a warning.
func (font *Font) name() string {
	if font.Obj == 0 {
		return "a font that is no object of its own"
	}
	return "the font of object " + strconv.FormatInt(font.Obj, 10)
}

// quoteName writes a name of the file for a warning, as a name is
// written in PDF, what is not a printable character of it as U+FFFD.
func quoteName(name string) string {
	return "/" + strings.Map(func(r rune) rune {
		if unicode.IsGraphic(r) {
			return r
		}
		return utf8.RuneError
	}, strings.ToValidUTF8(name, string(utf8.RuneError)))
}

// toUnicodeUnread says, of the font's ToUnicode stream, that it was not
// read as a whole CMap: it decoded to read bytes with the error err, and
// written says whether what was decoded has a keyword of a CMap. A
// stream cut at the limit for one stream is limit.exceeded; one that is
// damaged, or decodes and holds no CMap, is input.stream_damaged. What
// was decoded is read as far as it goes, and a code it gives no text
// is read as one of a font without the stream: its text is not changed
// by saying so. A CMap that maps nothing is a CMap, and is not said.
func (font *Font) toUnicodeUnread(f *file.File, read int, err error, written bool) {
	if err == nil && written {
		return // the name is put together only when something is said
	}
	what := "the ToUnicode CMap of " + font.name()
	switch {
	case err == file.ErrTruncated:
		f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf(
			"%s decodes to more than the limit of %d bytes on one stream; it was cut there: its first %d bytes are read, and a code whose text it gives after them is read as if it gave none",
			what, f.Limits().MaxStreamBytes, read))
	case err != nil && read > 0:
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			what+" is damaged: what could be decoded before the damage was read, and a code whose text it gives after that is read as if it gave none")
	case err != nil:
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			what+" could not be decoded, and the text of the font is read without it: "+err.Error())
	case !written:
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			"the ToUnicode stream of "+font.name()+" holds no CMap, and the text of the font is read without it")
	}
}

// encodingUnread says, of the font's encoding CMap stream, that it was
// not decoded as a whole, as toUnicodeUnread does of the ToUnicode
// stream: one cut at the limit for one stream is limit.exceeded, one
// that is damaged input.stream_damaged, and what was decoded is read as
// far as it goes. Of a stream of which nothing could be decoded it
// returns the error, to be said with how the codes of the font were
// read without it; "" otherwise. The error was dropped: such a font was
// read as one with two-byte codes, with nothing said.
func (font *Font) encodingUnread(f *file.File, read int, err error) (undecoded string) {
	what := "the encoding CMap of " + font.name()
	switch {
	case err == file.ErrTruncated:
		f.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf(
			"%s decodes to more than the limit of %d bytes on one stream; it was cut there: its first %d bytes are read, and a code that it maps after them is read as one it does not map",
			what, f.Limits().MaxStreamBytes, read))
	case err != nil && read > 0:
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			what+" is damaged: what could be decoded before the damage was read, and a code that it maps after that is read as one it does not map")
	case err != nil:
		return err.Error()
	}
	return ""
}

// repaired says msg, unless it is "", with input.repaired: a part of the
// font breaks the rules of its format and was read as it is written, or
// as other readers read it.
func (font *Font) repaired(f *file.File, msg string) {
	if msg != "" {
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, msg)
	}
}

// The scripts written from right to left: Hebrew, Arabic and the others
// of U+0590 to U+08FF, their presentation forms, and those beyond the
// Basic Multilingual Plane.
var rightToLeftRanges = [][2]rune{{0x0590, 0x08FF}, {0xFB1D, 0xFDFF}, {0xFE70, 0xFEFC}, {0x10800, 0x10FFF}, {0x1E800, 0x1EFFF}}

// MayRightToLeft reports whether a code of the font can stand for a
// letter of a script written from right to left: text in a font without
// one is not looked at for such letters. It is worked out at the first
// asking, which is for a font that has shown text of more bytes than
// codes.
func (f *Font) MayRightToLeft() bool {
	switch f.rtl.Load() {
	case 1:
		return false
	case 2:
		return true
	}
	may := f.unicode != 0 || f.tt != nil
	if c := f.toUni; c != nil && !may {
		// The texts of the entries, all at once; then the ranges whose
		// last character grows with the code.
		may = HasRightToLeft(c.text)
		for i := range c.entries {
			e := &c.entries[i]
			if may {
				break
			}
			if e.kind != kindIncr || e.tlen == 0 || int(e.val)+int(e.tlen) > len(c.text) {
				continue
			}
			t := c.text[e.val : e.val+uint32(e.tlen)]
			r := rune(t[len(t)-1])
			if r >= 0x80 {
				r, _ = utf8.DecodeLastRune(t)
			}
			may = rangeRightToLeft(r, r+rune(min(e.hi-e.lo, 1<<21)))
		}
	}
	if !f.Composite {
		for _, t := range f.text {
			if may = may || HasRightToLeft(t); may {
				break
			}
		}
	}
	f.rtl.Store(1 + uint32(btoi(may)))
	return may
}

func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}

// HasRightToLeft reports whether t has a letter of a script written from
// right to left (rightToLeftRanges). Those letters are a few ranges of
// UTF-8 sequences, told by their first two or three bytes: text is
// shown by the thousand strings, and nothing is decoded.
func HasRightToLeft[T string | []byte](t T) bool {
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c < 0xD6 {
			continue
		}
		var b, b2 byte
		if i+1 < len(t) {
			b = t[i+1]
		}
		if i+2 < len(t) {
			b2 = t[i+2]
		}
		switch {
		case c == 0xD6: // U+0590 to U+05BF
			if b >= 0x90 {
				return true
			}
		case c <= 0xDF: // U+05C0 to U+07FF
			return true
		case c == 0xE0: // U+0800 to U+08FF
			if b >= 0xA0 && b <= 0xA3 {
				return true
			}
		case c == 0xEF: // U+FB1D to U+FDFF, U+FE70 to U+FEFC
			if b == 0xAC && b2 >= 0x9D || b >= 0xAD && b <= 0xB7 || b == 0xB9 && b2 >= 0xB0 || b == 0xBA || b == 0xBB && b2 <= 0xBC {
				return true
			}
		case c == 0xF0: // U+10800 to U+10FFF, U+1E800 to U+1EFFF
			if (b == 0x90 || b == 0x9E) && b2 >= 0xA0 {
				return true
			}
		}
	}
	return false
}

// rangeRightToLeft reports whether the characters lo to hi meet such a
// script.
func rangeRightToLeft(lo, hi rune) bool {
	for _, g := range rightToLeftRanges {
		if lo <= g[1] && hi >= g[0] {
			return true
		}
	}
	return false
}

// index fills the table of one-byte texts from the texts of the codes.
func (f *Font) index() {
	for code, t := range f.text {
		// A ToUnicode map can state a ligature character.
		t = charset.Letters(t)
		f.text[code] = t
		f.one[code] = 0
		if len(t) == 1 && t[0] < 0x80 && t[0] != 0 {
			f.one[code] = t[0]
		}
	}
}

// --- simple fonts ---

func (font *Font) parseSimple(f *file.File, dict syntax.Value, toUni *cmap) {
	subtype := f.Resolve(dict.Get("Subtype"))
	font.Type3 = subtype.IsName("Type3")
	descriptor := f.Resolve(dict.Get("FontDescriptor"))
	flags, _ := f.Resolve(descriptor.Get("Flags")).Integer()
	const fixedPitch, symbolic = 1 << 0, 1 << 2
	core := charset.Core(font.BaseFont)

	// The encoding the differences apply to. A font that names none has
	// the encoding built into its program, which is not read here: a
	// standard font has the one the specification gives it, and for any
	// other the usual one for its kind is assumed.
	var base *charset.Encoding
	enc := f.Resolve(dict.Get("Encoding"))
	switch {
	case enc.Kind == syntax.Name:
		base = charset.Named(enc.NameString())
	case enc.Kind == syntax.Dict:
		base = charset.Named(f.Resolve(enc.Get("BaseEncoding")).NameString())
	}
	// certain: the encoding is the one the file names, or the one of a
	// font that is not embedded and so can only be a standard one. A
	// code it has no character for has no glyph and draws nothing. In an
	// embedded font without a named encoding such a code may well have a
	// glyph, of which nothing is known.
	embedded := descriptor.Has("FontFile") || descriptor.Has("FontFile2") || descriptor.Has("FontFile3")
	certain := base != nil || !embedded
	glyphText := charset.GlyphText
	if core != nil && core.Dingbats() {
		glyphText = charset.DingbatText
	}
	var unknown [256]string // glyph names that say nothing
	// The font's program, read once when it is needed (program.go).
	var program *simpleProgram
	programRead := false
	readProgram := func() *simpleProgram {
		// A font with a ToUnicode CMap has its text from it.
		if !programRead && embedded && !font.Type3 && toUni == nil {
			programRead = true
			var cut bool
			program, cut = readSimpleProgram(f, descriptor, &font.decoded)
			font.Truncated = font.Truncated || cut
			font.cuts.Program = font.cuts.Program || cut
		}
		return program
	}
	if base == nil {
		// A Type 1 font program states its encoding in clear text, and a
		// CFF one in its own tables.
		names, standard, ok := type1Encoding(f, descriptor, &font.decoded)
		if !ok {
			if p := readProgram(); p != nil && p.cff {
				names, standard, ok = &p.names, p.standard, true
			}
		}
		if ok {
			certain = true
			if standard {
				base = charset.Standard()
			} else {
				base = &charset.Encoding{}
				for code, name := range names {
					if name == "" || name == ".notdef" {
						continue
					}
					t, ok := glyphText(name)
					base[code] = t
					if !ok {
						unknown[code] = name
					}
				}
			}
		}
	}
	// A symbolic TrueType program that names no encoding: its cmap says
	// which glyph each code is, and of some glyphs their character. The
	// others keep the encoding that is assumed below.
	var programText *[256]string
	if base == nil && (flags&symbolic != 0 || !subtype.IsName("TrueType")) {
		if p := readProgram(); p != nil && p.mapped {
			programText = &p.text
		}
	}
	if base == nil {
		switch {
		case font.Type3:
			base, certain = &charset.Encoding{}, true
		case subtype.IsName("TrueType") && program != nil && program.windows:
			base = charset.WinAnsi()
		case core != nil:
			base = core.Builtin
		case subtype.IsName("TrueType") && flags&symbolic == 0:
			base = charset.WinAnsi()
		default:
			base = charset.Standard()
		}
	}
	font.text = *base
	for code, t := range font.text {
		font.blank[code] = certain && t == "" && unknown[code] == ""
	}
	if programText != nil {
		for code, t := range programText {
			if t != "" {
				font.text[code], font.blank[code] = t, false
			}
		}
	}

	// /Differences: a number sets the code, each name that follows is
	// the glyph of the next code.
	if enc.Kind == syntax.Dict {
		code := -1
		for _, item := range f.Resolve(enc.Get("Differences")).Elems() {
			item = f.Resolve(item)
			switch item.Kind {
			case syntax.Int, syntax.Real:
				code = -1
				if f := item.Number(); f >= 0 && f < 256 {
					code = int(f)
				}
			case syntax.Name:
				if code >= 0 && code < 256 {
					// .notdef is what producers write for a code they
					// do not use; it changes nothing.
					if name := string(item.Data); name != ".notdef" {
						t, ok := glyphText(name)
						font.text[code], font.blank[code], unknown[code] = t, false, ""
						if !ok {
							unknown[code] = name
						}
					}
					code++
				}
			}
		}
	}

	// Names that say nothing by themselves, looked up in the program.
	for code, name := range unknown {
		if name == "" || font.text[code] != "" {
			continue
		}
		if p := readProgram(); p != nil {
			if r, ok := p.nameChar(name); ok {
				font.text[code], unknown[code] = string(r), ""
			}
		}
	}

	// Names that are character codes in hexadecimal: G61 is an a.
	if codeNames(&unknown) {
		ansi := charset.WinAnsi()
		for code, name := range unknown {
			if name == "" || font.text[code] != "" {
				continue
			}
			v, _ := codeName(name)
			if t := ansi[v]; t != "" {
				if font.assumed == nil {
					font.assumed = new([256]bool)
				}
				font.text[code], unknown[code], font.assumed[code] = t, "", true
			}
		}
	}

	// Glyphs the font says nothing about: read by their codes.
	for code := range font.text {
		if font.text[code] != "" || !font.blank[code] && unknown[code] == "" {
			continue
		}
		t := ""
		switch {
		case code >= 0x20 && code <= 0x7E:
			t = string(rune(code))
		case code >= 0xA1 && unknown[code] != "" && nameNumber(unknown[code]) == code:
			t = string(rune(code))
		}
		if t != "" {
			if font.assumed == nil {
				font.assumed = new([256]bool)
			}
			font.text[code], font.blank[code], font.assumed[code] = t, false, true
		}
	}

	// ToUnicode has the last word, code by code.
	if toUni != nil {
		var buf []byte
		for code := range font.text {
			// An entry with no text at all leaves the encoding's text.
			if t, ok := toUni.appendText(buf[:0], uint32(code), 1); ok && len(t) > 0 {
				buf = t
				font.text[code] = string(t)
				if font.assumed != nil {
					font.assumed[code] = false
				}
			}
		}
	}

	// Widths. /Widths is in units of a thousandth of the font size, or,
	// for a Type3 font, in the units of its /FontMatrix.
	unit := 0.001
	if font.Type3 {
		if m := f.Resolve(dict.Get("FontMatrix")).Elems(); len(m) == 6 {
			if a, ok := f.Resolve(m[0]).Float(); ok && a != 0 && !math.IsNaN(a) {
				unit = math.Abs(a)
			}
		}
	}
	missing, _ := f.Resolve(descriptor.Get("MissingWidth")).Float()
	widths := f.Resolve(dict.Get("Widths")).Elems()
	first, hasFirst := f.Resolve(dict.Get("FirstChar")).Float()
	var stated [256]bool // codes whose width the font states
	switch {
	case len(widths) > 0 && hasFirst:
		for code := range font.widths {
			font.widths[code] = advance(missing * unit)
		}
		for i, w := range widths {
			width, ok := f.Resolve(w).Float()
			if code := first + float64(i); ok && code >= 0 && code < 256 {
				font.widths[int(code)] = advance(width * unit)
				stated[int(code)] = true
			}
		}
	default:
		// No widths: a standard font has known ones, and any other is
		// taken to be of average width.
		fallback := 500.0
		if missing > 0 {
			fallback = missing
		} else if flags&fixedPitch != 0 {
			fallback = 600
		}
		for code := range font.widths {
			width := fallback
			if core != nil {
				if w, ok := core.Width(byte(code), font.text[code]); ok {
					width, stated[code] = w, true
				} else if w, ok := core.Width(byte(code), base[code]); ok {
					width, stated[code] = w, true
				}
			}
			font.widths[code] = advance(width * 0.001)
		}
	}

	// The space: code 32 if it is one, else whichever code is. Only a
	// width the font states for it counts: many fonts have no space at
	// all, and what stands in for a missing width says nothing.
	space := -1
	if font.text[' '] == " " {
		space = ' '
	} else {
		for code, t := range font.text {
			if t == " " {
				space = code
				break
			}
		}
	}
	if space >= 0 && stated[space] && font.widths[space] > 0 {
		font.SpaceWidth = float64(font.widths[space])
	}
}

// codeName returns the character code a glyph name of the form G61
// holds: a G and two hexadecimal digits, as printer drivers of Windows
// name the glyphs of the fonts they make.
func codeName(name string) (byte, bool) {
	if len(name) != 3 || name[0] != 'G' {
		return 0, false
	}
	v := 0
	for _, c := range []byte(name[1:]) {
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 | int(c-'0')
		case c >= 'A' && c <= 'F':
			v = v<<4 | int(c-'A'+10)
		default:
			return 0, false
		}
	}
	return byte(v), true
}

// codeNames reports whether the glyph names a font leaves unexplained
// are character codes (codeName). All of them have the form, and none is
// the code of a control character: names that count the glyphs of the
// font, G00, G01 and on, have the same form and begin with those.
func codeNames(names *[256]string) bool {
	n := 0
	for _, name := range names {
		if name == "" {
			continue
		}
		if v, ok := codeName(name); !ok || v < 0x20 {
			return false
		}
		n++
	}
	return n > 0
}

// nameNumber returns the number a made-up glyph name ends in, when the
// name is up to three letters followed by digits ("a192", "g65", "c7"),
// or -1.
func nameNumber(name string) int {
	i := 0
	for i < len(name) && i < 3 && (name[i] >= 'a' && name[i] <= 'z' || name[i] >= 'A' && name[i] <= 'Z') {
		i++
	}
	if i == len(name) || len(name)-i > 5 {
		return -1
	}
	n := 0
	for ; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return -1
		}
		n = n*10 + int(name[i]-'0')
	}
	return n
}

// --- composite fonts ---

func (font *Font) parseComposite(f *file.File, dict syntax.Value, toUni *cmap) {
	font.Composite = true
	font.toUni = toUni

	// /Encoding names a predefined CMap or is a CMap stream. collection
	// is the character collection of a predefined CMap it is or uses.
	known, guess := false, false
	// unknown names the CMap that the encoding is or uses when this
	// library does not know it, for the warning that says how its codes
	// were read.
	unknown, undecoded := "", ""
	collection := ""
	switch enc := f.Resolve(dict.Get("Encoding")); enc.Kind {
	case syntax.Name:
		name := enc.NameString()
		var codes unicodeCodes
		font.space, codes, font.Vertical, known, guess = predefined(name)
		if codes != 0 {
			font.unicode = codes
		}
		// For the identity CMaps the CID is the code; the others map
		// codes to CIDs by tables (cjk.go).
		identity := name == "Identity-H" || name == "Identity-V"
		font.noCIDs, font.cidsOK = !identity, identity
		m := predefinedCMap(name)
		if m != nil && !identity {
			font.cids, font.noCIDs, font.cidsOK = m, false, true
			if len(m.space.ranges) > 0 {
				font.space, known = m.space, true
			}
			if font.unicode == asciiOneByte {
				// The table says what each code is, the one-byte ones too.
				font.unicode = 0
			}
			collection = m.collection
		}
		if m == nil && (guess || !known) {
			unknown = "names " + quoteName(name) + " as its encoding, a CMap this library does not have"
		}
	case syntax.Stream:
		data, took, err := f.DecodeCounted(enc, nil, 0)
		font.decoded += took
		undecoded = font.encodingUnread(f, len(data), err)
		if err == nil || len(data) > 0 {
			c := parseCMap(data)
			font.repaired(f, c.damage.Message("the encoding CMap of "+font.name()))
			font.cuts.Spaces += c.spacesCut
			font.Truncated = font.Truncated || c.truncated
			font.cuts.Map = font.cuts.Map || c.truncated
			font.Vertical = c.vertical
			if wmode, ok := f.Resolve(enc.Get("WMode")).Integer(); ok {
				font.Vertical = wmode == 1
			}
			font.space = c.space
			known = len(c.space.ranges) > 0
			parent := c.parent
			if parent == "" {
				parent = f.Resolve(enc.Get("UseCMap")).NameString()
			}
			if !known && parent != "" {
				var codes unicodeCodes
				font.space, codes, _, known, guess = predefined(parent)
				if codes != 0 {
					font.unicode = codes
				}
			}
			pm := predefinedCMap(parent)
			if pm != nil && parent != "Identity-H" && parent != "Identity-V" {
				c.parentMap, collection = pm, pm.collection
				if (!known || guess) && len(pm.space.ranges) > 0 {
					font.space, known, guess = pm.space, true, false
				}
			}
			if !known || guess {
				unknown = "has an encoding CMap without codespace ranges"
				if parent != "" {
					unknown += " that uses " + quoteName(parent) + ", a CMap this library does not have"
				}
			}
			switch {
			case len(c.entries) > 0 || c.parentMap != nil:
				font.cids, font.cidsOK = c, true
			case parent != "Identity-H" && parent != "Identity-V":
				font.noCIDs = true
			default:
				font.cidsOK = true
			}
		}
	default:
		unknown = "has no encoding: its /Encoding is neither a name nor a CMap stream"
	}
	how := "as two bytes each"
	if !known {
		// The lengths of the codes are not known from the encoding. The
		// ToUnicode CMap states them too; failing that, two bytes is by
		// far the most common.
		if toUni != nil && len(toUni.space.ranges) > 0 {
			font.space = toUni.space
			how = "by the codespace ranges of its ToUnicode CMap"
		} else {
			font.space = fixed(2)
		}
		font.noCIDs = font.cids == nil
		font.cidsOK = font.cids != nil
	}
	if unknown != "" {
		font.repaired(f, font.name()+" "+unknown+"; its codes were read "+how)
	}
	if undecoded != "" {
		f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			"the encoding CMap of "+font.name()+" could not be decoded, and its codes were read "+how+": "+undecoded)
	}

	// Advances are in the descendant CIDFont.
	font.dw = 1
	descendant := syntax.Value{}
	if list := f.Resolve(dict.Get("DescendantFonts")).Elems(); len(list) > 0 {
		descendant = f.Resolve(list[0])
	}
	// What the CIDs stand for: the characters of their collection, by
	// the CIDFont's CIDSystemInfo or else by the CMap's; for a TrueType
	// program whose collection is not one of those, its glyphs'.
	info := f.Resolve(descendant.Get("CIDSystemInfo"))
	str := func(v syntax.Value) string {
		if v = f.Resolve(v); v.Kind == syntax.Name {
			return v.NameString()
		}
		return string(v.Data)
	}
	font.coll = collectionUnicode(str(info.Get("Registry")), str(info.Get("Ordering")))
	if font.coll == nil && collection != "" {
		font.coll = collectionUnicode("Adobe", strings.TrimPrefix(collection, "Adobe-"))
	}
	if program := f.Resolve(descendant.Get("FontDescriptor")).Get("FontFile2"); font.coll == nil && !program.IsNull() &&
		f.Resolve(descendant.Get("Subtype")).IsName("CIDFontType2") {
		font.tt = &trueTypeText{f: f.Root(), program: f.Resolve(program), gidMap: f.Resolve(descendant.Get("CIDToGIDMap"))}
	}
	if dw, ok := f.Resolve(descendant.Get("DW")).Float(); ok {
		font.dw = advance(dw * 0.001)
	}
	if font.Vertical {
		// Down the page by /DW2's second number, -1000 if absent. The
		// individual vertical advances of /W2 are not read.
		font.dw = -1
		if dw2 := f.Resolve(descendant.Get("DW2")).Elems(); len(dw2) == 2 {
			if v, ok := f.Resolve(dw2[1]).Float(); ok {
				font.dw = advance(v * 0.001)
			}
		}
		font.noCIDs = true
	} else {
		font.parseW(f, f.Resolve(descendant.Get("W")).Elems())
	}

	// The space: the code whose text is a space.
	if toUni != nil {
		if code, n, ok := toUni.codeFor(" "); ok {
			cid := code
			if font.cids != nil {
				cid, _ = font.cids.cidOf(code, n)
			}
			if w := font.cidWidth(cid); !font.noCIDs && w > 0 {
				font.SpaceWidth = float64(w)
			}
		}
	}
}

// parseW reads /W: "c [w1 w2 ...]" gives the advances of the CIDs from
// c on, "first last w" gives one advance to a range.
func (font *Font) parseW(f *file.File, items []syntax.Value) {
	const maxWidths = 1 << 20
	for i := 0; i < len(items); {
		first, ok := f.Resolve(items[i]).Float()
		if !ok || first < 0 || first > 0xFFFFFF || i+1 >= len(items) {
			i++
			continue
		}
		second := f.Resolve(items[i+1])
		if second.Kind == syntax.Array {
			start := len(font.wArr)
			for _, w := range second.List {
				width, _ := f.Resolve(w).Float()
				font.wArr = append(font.wArr, advance(width*0.001))
			}
			if n := len(font.wArr) - start; n > 0 && len(font.wArr) <= maxWidths {
				font.w = append(font.w, cidWidth{first: uint32(first), last: uint32(first) + uint32(n) - 1, arr: int32(start)})
			} else {
				font.wArr = font.wArr[:start]
				font.Truncated = font.Truncated || n > 0
			}
			i += 2
			continue
		}
		last, ok1 := second.Float()
		if i+2 >= len(items) {
			break
		}
		width, ok2 := f.Resolve(items[i+2]).Float()
		if ok1 && ok2 && last >= first && last <= 0xFFFFFF && len(font.w) < maxWidths {
			font.w = append(font.w, cidWidth{first: uint32(first), last: uint32(last), w: advance(width * 0.001), arr: -1})
		}
		i += 3
	}
	sort.SliceStable(font.w, func(i, j int) bool { return font.w[i].first < font.w[j].first })
	font.w = disjoint(font.w)
}

// disjoint returns the ranges of widths w, sorted by their first CIDs,
// as ranges that do not overlap. The specification does not say which
// of two entries of /W that give a CID a width is meant; here it is the
// one that starts at the greater CID, the narrower range inside a wider
// one whatever their order, and of two that start at the same CID the
// later in /W. A CID that no range holds keeps none.
func disjoint(w []cidWidth) []cidWidth {
	overlap := false
	for i := 1; i < len(w) && !overlap; i++ {
		overlap = w[i].first <= w[i-1].last
	}
	if !overlap {
		// Ranges sorted by their first CIDs that do not overlap their
		// neighbours overlap none.
		return w
	}
	// A sweep over the CIDs, from range to range. The ranges that hold
	// the CID x are among those started at or before it (open); of
	// them, the one that comes last in w gives its width, up to where it
	// ends or the next range starts.
	out := make([]cidWidth, 0, len(w)+len(w)/2)
	var open indexHeap
	next := 0
	x := w[0].first
	for {
		for next < len(w) && w[next].first <= x {
			open.push(int32(next))
			next++
		}
		for len(open) > 0 && w[open[0]].last < x {
			open.pop()
		}
		if len(open) == 0 {
			if next == len(w) {
				return out
			}
			x = w[next].first
			continue
		}
		e := w[open[0]]
		end := e.last
		if next < len(w) && w[next].first-1 < end {
			end = w[next].first - 1
		}
		seg := cidWidth{first: x, last: end, w: e.w, arr: -1}
		if e.arr >= 0 {
			seg.arr = e.arr + int32(x-e.first)
		}
		if n := len(out); n > 0 && out[n-1].last+1 == x && out[n-1].arr < 0 && seg.arr < 0 && out[n-1].w == seg.w {
			out[n-1].last = end
		} else {
			out = append(out, seg)
		}
		x = end + 1 // CIDs are at most FFFFFF: no overflow
	}
}

// indexHeap is a heap of indexes, the greatest first.
type indexHeap []int32

func (h *indexHeap) push(i int32) {
	*h = append(*h, i)
	s := *h
	for k := len(s) - 1; k > 0; {
		p := (k - 1) / 2
		if s[p] >= s[k] {
			break
		}
		s[p], s[k] = s[k], s[p]
		k = p
	}
}

func (h *indexHeap) pop() {
	s := *h
	n := len(s) - 1
	s[0] = s[n]
	s = s[:n]
	for k := 0; ; {
		c := 2*k + 1
		if c >= n {
			break
		}
		if c+1 < n && s[c+1] > s[c] {
			c++
		}
		if s[k] >= s[c] {
			break
		}
		s[k], s[c] = s[c], s[k]
		k = c
	}
	*h = s
}
