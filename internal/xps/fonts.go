// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"bytes"
	"cmp"
	"io"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/go-fast-docs/go-fast-core/opc"
	"github.com/go-fast-docs/go-fast-pdf/internal/font"
)

// The fonts of a document.
//
// A page names its fonts by their parts (FontUri), and the face of a
// collection by its fragment. A font is read once for the document and
// shared by the pages that use it, within bounds on what the document
// keeps of its fonts: the font parts it reads (maxFontParts), the faces
// it reads from them (maxFaces), and the bytes of the programs and the
// faces it keeps, all together (maxFontBytes). A font past a bound is not
// read, and the text set in it is placed by the advances the page states,
// as for one the package does not have.
//
// Which fonts the bounds leave out is decided in the order of the pages:
// the fonts named by the first page come first, in the order the page
// first names them, then those of the second page that no page before
// it named, and so on (Ledger). Pages are read side by side, each with
// the fonts the document has read so far (fontCache), and when the
// document is put together in page order each page's fonts are checked
// against that order: a page that was given a font the order leaves out,
// or not given one it keeps, is read again with the fonts the order
// gives it (Document.Settle). Below the bounds nothing is left out and no
// page is read again. So what a page shows does not depend on the number
// of workers or on when each page was read.

// Bounds on the fonts of a document, and of one page. They are variables
// so that the tests can reach them with small documents
// (SetFontBounds).
var (
	// maxFontParts bounds the font parts of the package that are read.
	maxFontParts = 1 << 12
	// maxFaces bounds the faces read from them.
	maxFaces = 1 << 12
	// maxFontBytes bounds what is kept of them: the programs read, and
	// what each face keeps (font.Face.Bytes), all together.
	maxFontBytes int64 = 256 << 20
	// maxPageFonts bounds the fonts that one page names that are looked
	// up: past them, its text is placed by the advances the page states.
	maxPageFonts = 1 << 12
	// maxPageFallbacks bounds the fonts of one page that cannot be read
	// that are told apart by their names; past them, one font stands for
	// the rest.
	maxPageFallbacks = 64
)

// FontBounds are the bounds on the fonts of a document and of a page.
type FontBounds struct {
	Parts, Faces int
	Bytes        int64
	PageFonts    int
	Fallbacks    int
}

// Bounds returns the bounds on fonts in force.
func Bounds() FontBounds {
	return FontBounds{Parts: maxFontParts, Faces: maxFaces, Bytes: maxFontBytes, PageFonts: maxPageFonts, Fallbacks: maxPageFallbacks}
}

// SetFontBounds sets the bounds on fonts, for a test that reaches them
// without large files, and returns what sets them back. It is not safe
// while a document is being read.
func SetFontBounds(b FontBounds) (restore func()) {
	old := Bounds()
	maxFontParts, maxFaces, maxFontBytes, maxPageFonts, maxPageFallbacks = b.Parts, b.Faces, b.Bytes, b.PageFonts, b.Fallbacks
	return func() { SetFontBounds(old) }
}

// fontResult is what a page was given for a font it names.
type fontResult uint8

const (
	fontUsed       fontResult = iota + 1 // the face was read
	fontUnreadable                       // the package does not have it, or it cannot be read
	fontRefused                          // a bound left it out
)

// FontAsk is a font that a page names, as the page first names it: the
// part and the face its fragment numbers, and what the page was given.
type FontAsk struct {
	part  string
	index int
	// slot is set when the part was read for the document: its bytes
	// (size) are counted with the first page that uses it (FontUse).
	slot   bool
	size   int64
	result fontResult
}

// askKey is a font as a page names it.
type askKey struct {
	part  string
	index int
}

// fontKey is a face of a part: the index is 0 but for a collection.
type fontKey struct {
	part  string
	index int
}

// programFacts is what reading a font part gives, which depends on the
// part alone (and on the document's limit on decompressed bytes).
type programFacts struct {
	size int64 // the bytes read, counted with the first page that uses it
	ok   bool  // a program that may be used
	cut  bool  // longer than font.MaxFaceBytes, read as far as that
	ttc  bool  // a collection: its faces are told apart by their index
}

// faceFacts is what reading a face from its program gives.
type faceFacts struct {
	ok   bool  // a face was read
	past bool  // a table it reads lies past the first MaxFaceBytes of the program
	cost int64 // font.Face.Bytes
}

// fontCache is what the document has read of its fonts, for all the
// pages read side by side: the fonts given out first come first, within
// the bounds. It never lets go of what it keeps.
type fontCache struct {
	programs map[string]*cachedProgram
	faces    map[fontKey]*cachedFace
	bytes    int64
}

type cachedProgram struct {
	once  sync.Once
	facts programFacts
	data  []byte // the program, when it is kept
	kept  bool
}

type cachedFace struct {
	once  sync.Once
	facts faceFacts
	face  *font.Face // when it is kept
	kept  bool
}

// fontName returns the part a FontUri written in the part source names,
// and the face its fragment numbers.
func fontName(source string, uri []byte) (part string, index int) {
	target := string(uri)
	if i := strings.IndexByte(target, '#'); i >= 0 {
		for _, c := range target[i+1:] {
			if c < '0' || c > '9' || index > 1<<16 {
				index = 0
				break
			}
			index = index*10 + int(c-'0')
		}
		target = target[:i]
	}
	return opc.Resolve(source, target), index
}

// cachedFont returns what the document has read of the font that a page
// names, reading it if it may: the face, when it is used, and the ask
// with what the page was given. A part that the package does not have
// takes no room.
func (d *Document) cachedFont(part string, index int) (*font.Face, FontAsk) {
	a := FontAsk{part: part, index: index}
	if !d.pkg.Has(part) {
		a.result = fontUnreadable
		return nil, a
	}
	c := &d.fonts
	d.mu.Lock()
	p := c.programs[part]
	if p == nil {
		if len(c.programs) >= maxFontParts {
			d.mu.Unlock()
			a.result = fontRefused
			return nil, a
		}
		if c.programs == nil {
			c.programs = map[string]*cachedProgram{}
		}
		p = &cachedProgram{}
		c.programs[part] = p
	}
	d.mu.Unlock()
	p.once.Do(func() { d.loadProgram(p, part) })
	a.slot, a.size = true, p.facts.size
	switch {
	case !p.facts.ok:
		a.result = fontUnreadable
		return nil, a
	case !p.kept:
		a.result = fontRefused
		return nil, a
	}
	key := fontKey{part, 0}
	if p.facts.ttc {
		key.index = index
	}
	d.mu.Lock()
	e := c.faces[key]
	if e == nil {
		if len(c.faces) >= maxFaces {
			d.mu.Unlock()
			a.result = fontRefused
			return nil, a
		}
		if c.faces == nil {
			c.faces = map[fontKey]*cachedFace{}
		}
		e = &cachedFace{}
		c.faces[key] = e
	}
	d.mu.Unlock()
	e.once.Do(func() { d.loadFace(e, p, key.index) })
	a.result = faceResult(e.facts, e.kept)
	return e.face, a
}

// loadProgram reads the program of a part into the cache, and keeps it
// if there is room.
func (d *Document) loadProgram(p *cachedProgram, part string) {
	facts, data := d.readProgram(part)
	c := &d.fonts
	d.mu.Lock()
	defer d.mu.Unlock()
	p.facts = facts
	if facts.ok && c.bytes+facts.size <= maxFontBytes {
		c.bytes += facts.size
		p.data, p.kept = data, true
	}
}

// loadFace reads face index of a program the cache keeps into the
// cache, and keeps it if there is room.
func (d *Document) loadFace(e *cachedFace, p *cachedProgram, index int) {
	face, facts := readFace(p.data, index, p.facts)
	c := &d.fonts
	d.mu.Lock()
	defer d.mu.Unlock()
	e.facts = facts
	if facts.ok && c.bytes+facts.cost <= maxFontBytes {
		c.bytes += facts.cost
		e.face, e.kept = face, true
	}
}

// faceResult is what a page is given for a face: used when it is kept,
// refused when a bound left it out, unreadable when it cannot be read.
func faceResult(f faceFacts, kept bool) fontResult {
	switch {
	case kept:
		return fontUsed
	case f.ok || f.past:
		return fontRefused
	}
	return fontUnreadable
}

// readFace reads face index of a program.
func readFace(data []byte, index int, p programFacts) (*font.Face, faceFacts) {
	face, past := font.NewFaceOf(data, index, p.cut)
	if face == nil {
		return nil, faceFacts{past: past}
	}
	return face, faceFacts{ok: true, cost: face.Bytes()}
}

// readProgram reads the font program of a part: no more of it than one
// byte past font.MaxFaceBytes, or than one byte past the limit on
// decompressed bytes. A program longer than the limit is not used (the
// page that uses it is the one at which the document ends); one longer
// than MaxFaceBytes is used only for the faces whose tables all lie in
// its first MaxFaceBytes (font.NewFaceOf). What is read does not depend
// on what else the document has read.
func (d *Document) readProgram(part string) (programFacts, []byte) {
	var f programFacts
	most := int64(font.MaxFaceBytes) + 1
	if d.limit < math.MaxInt64/2 {
		most = min(most, d.limit+1)
	}
	if most <= 0 {
		return f, nil
	}
	rc, err := d.pkg.Open(part)
	if err != nil {
		return f, nil
	}
	defer rc.Close()
	// Read into a buffer of the size the archive declares, when that is
	// less, so that what is kept is what was read.
	n := most
	if size := d.pkg.Size(part); size >= 0 && size < most {
		n = size + 1
	}
	data := make([]byte, n)
	k, err := io.ReadFull(rc, data)
	switch {
	case err == nil && n < most:
		// More than the archive declares.
		var more []byte
		more, err = io.ReadAll(io.LimitReader(rc, most-n))
		data = append(data, more...)
		k = len(data)
	case err == io.ErrUnexpectedEOF || err == io.EOF:
		err = nil
	}
	data = data[:k]
	if cap(data)-k > 64 {
		data = append(make([]byte, 0, k), data...)
	}
	f.size = int64(k)
	if d.limit < math.MaxInt64/2 && f.size > d.limit {
		return f, nil
	}
	if err != nil && k < 64 {
		return f, nil
	}
	if f.size > int64(font.MaxFaceBytes) {
		data, f.cut = data[:font.MaxFaceBytes], true
	}
	// The first 32 bytes of an obfuscated font are combined with the
	// identifier that is the name of its part. The content type says
	// which fonts are; a program that is one as it stands is left alone,
	// and one that is not is tried the other way, whatever the type says.
	if !sfnt(data) || d.pkg.ContentType(part) == typeObfuscated {
		if head, ok := clearHead(data, part); ok && sfnt(head[:]) {
			copy(data, head[:])
		}
	}
	f.ok = true
	f.ttc = bytes.HasPrefix(data, []byte("ttcf"))
	return f, data
}

// Ledger decides which fonts the pages of a document are given, page
// after page in the order of the pages, by the bounds on the fonts of a
// document: those that the pages before a page and the page itself, as
// it first names them, bring under the bounds are given, the others not.
// What it gives and the document's cache does not keep (the cache keeps
// what the pages read side by side asked for first), it keeps itself,
// within the same bounds, for the pages read again. The zero Ledger is
// ready; one is used for one reading of the pages, in their order.
type Ledger struct {
	parts map[string]*ledgerPart
	faces map[fontKey]*ledgerFace
	bytes int64
}

type ledgerPart struct {
	facts programFacts
	kept  bool
	data  []byte // the program, when it is kept here and not in the cache
}

type ledgerFace struct {
	facts faceFacts
	kept  bool
	face  *font.Face // when it is kept here and not in the cache
}

// Answers are the fonts a Ledger gives one page, for reading it again
// (PageInfo.Answers).
type Answers struct {
	// list holds an answer for each font the page names, in the order of
	// their parts and indexes (find).
	list []answer
}

// find returns the answer for the face index of part, and whether there
// is one.
func (a *Answers) find(part string, index int) (answer, bool) {
	i, ok := slices.BinarySearchFunc(a.list, askKey{part, index}, compareAnswer)
	if !ok {
		return answer{}, false
	}
	return a.list[i], true
}

// compareAnswer orders the answers by their parts, then their indexes.
func compareAnswer(an answer, k askKey) int {
	if c := strings.Compare(an.ask.part, k.part); c != 0 {
		return c
	}
	return cmp.Compare(an.ask.index, k.index)
}

type answer struct {
	ask  FontAsk
	face *font.Face
}

// Settle decides the fonts of the next page, in page order, that named
// asks when it was read (PageInfo.Asks), and returns them. same is set
// when the page was given what the ledger gives it; otherwise it is to
// be read again with the answers. The answers are the page's whichever:
// a page read again for another reason is read with them.
func (d *Document) Settle(l *Ledger, asks []FontAsk) (a *Answers, same bool) {
	if len(asks) == 0 {
		return nil, true
	}
	a = &Answers{list: make([]answer, 0, len(asks))}
	same = true
	for _, ask := range asks {
		got := FontAsk{part: ask.part, index: ask.index}
		var face *font.Face
		lp, data := d.settlePart(l, ask.part)
		switch {
		case lp == nil && !d.pkg.Has(ask.part):
			got.result = fontUnreadable
		case lp == nil:
			got.result = fontRefused
		case !lp.facts.ok:
			got.slot, got.size, got.result = true, lp.facts.size, fontUnreadable
		case !lp.kept:
			got.slot, got.size, got.result = true, lp.facts.size, fontRefused
		default:
			got.slot, got.size = true, lp.facts.size
			face, got.result = d.settleFace(l, ask.part, ask.index, lp.facts, data)
		}
		same = same && got == ask
		a.list = append(a.list, answer{ask: got, face: face})
	}
	// A page names each font once (pageFonts).
	slices.SortFunc(a.list, func(x, y answer) int { return compareAnswer(x, askKey{y.ask.part, y.ask.index}) })
	return a, same
}

// cachedProgram returns the cache's program of a part, read if it was
// not: nil when the cache has none.
func (d *Document) cachedProgram(part string) *cachedProgram {
	d.mu.Lock()
	p := d.fonts.programs[part]
	d.mu.Unlock()
	if p != nil {
		// Read by a page being read now or before, or here.
		p.once.Do(func() { d.loadProgram(p, part) })
	}
	return p
}

// settlePart is the part of the next font in the ledger's order: nil
// when the package does not have it or the bound on parts leaves it out.
// data is the program, when the ledger keeps it.
func (d *Document) settlePart(l *Ledger, part string) (*ledgerPart, []byte) {
	if !d.pkg.Has(part) {
		return nil, nil
	}
	lp := l.parts[part]
	if lp == nil {
		if len(l.parts) >= maxFontParts {
			return nil, nil
		}
		lp = &ledgerPart{}
		var data []byte
		if p := d.cachedProgram(part); p != nil {
			lp.facts = p.facts
		} else {
			lp.facts, data = d.readProgram(part)
		}
		if lp.facts.ok && l.bytes+lp.facts.size <= maxFontBytes {
			l.bytes += lp.facts.size
			lp.kept, lp.data = true, data
		}
		if l.parts == nil {
			l.parts = map[string]*ledgerPart{}
		}
		l.parts[part] = lp
	}
	switch {
	case !lp.kept:
		return lp, nil
	case lp.data != nil:
		return lp, lp.data
	}
	if p := d.cachedProgram(part); p != nil && p.kept {
		return lp, p.data
	}
	// Kept by the ledger and not by the cache.
	_, lp.data = d.readProgram(part)
	return lp, lp.data
}

// settleFace is the face of the next font in the ledger's order, of a
// part it keeps: the face, when it is given, and what is given.
func (d *Document) settleFace(l *Ledger, part string, index int, p programFacts, data []byte) (*font.Face, fontResult) {
	key := fontKey{part, 0}
	if p.ttc {
		key.index = index
	}
	d.mu.Lock()
	e := d.fonts.faces[key]
	cp := d.fonts.programs[part]
	d.mu.Unlock()
	if e != nil {
		// The cache has a face only of a program it keeps.
		e.once.Do(func() { d.loadFace(e, cp, key.index) })
	}
	lf := l.faces[key]
	if lf == nil {
		if len(l.faces) >= maxFaces {
			return nil, fontRefused
		}
		lf = &ledgerFace{}
		var face *font.Face
		if e != nil {
			lf.facts = e.facts
		} else {
			face, lf.facts = readFace(data, key.index, p)
		}
		if lf.facts.ok && l.bytes+lf.facts.cost <= maxFontBytes {
			l.bytes += lf.facts.cost
			lf.kept, lf.face = true, face
		}
		if l.faces == nil {
			l.faces = map[fontKey]*ledgerFace{}
		}
		l.faces[key] = lf
	}
	switch {
	case !lf.kept:
		return nil, faceResult(lf.facts, false)
	case e != nil && e.kept:
		return e.face, fontUsed
	case lf.face == nil:
		// Kept by the ledger and not by the cache.
		lf.face, _ = readFace(data, key.index, p)
	}
	return lf.face, fontUsed
}

// pageFonts is what the reader of one page keeps of the fonts the page
// names: each once, with what it was given, so that a font is the same
// font everywhere on the page.
type pageFonts struct {
	index map[askKey]int32
	faces []*font.Face
	parts map[string]bool // the parts counted in PageInfo.Fonts
	// The fonts of the text set in fonts that cannot be read, by the
	// names the page gives them, and the one past maxPageFallbacks.
	fallback map[string]*font.Font
	rest     *font.Font
}

// reset makes p ready for another page.
func (p *pageFonts) reset() {
	clear(p.index)
	clear(p.faces)
	p.faces = p.faces[:0]
	clear(p.parts)
	p.fallback, p.rest = nil, nil
}

// face returns the font of a FontUri written in the part source, as the
// page is given it (nil for none), and notes it in the page's asks and
// its fonts (PageInfo).
func (r *reader) face(source string, uri []byte) *font.Face {
	part, index := fontName(source, uri)
	pf := &r.w.fonts
	if i, ok := pf.index[askKey{part, index}]; ok {
		return pf.faces[i]
	}
	info := r.info
	if len(info.Asks) >= maxPageFonts {
		info.PageFontsCut++
		return nil
	}
	var face *font.Face
	var ask FontAsk
	if info.Answers != nil {
		an, ok := info.Answers.find(part, index)
		if !ok {
			// The page names no other fonts when it is read again.
			an.ask = FontAsk{part: part, index: index, result: fontRefused}
		}
		face, ask = an.face, an.ask
	} else {
		face, ask = r.d.cachedFont(part, index)
	}
	if pf.index == nil {
		pf.index = map[askKey]int32{}
	}
	pf.index[askKey{part, index}] = int32(len(info.Asks))
	pf.faces = append(pf.faces, face)
	info.Asks = append(info.Asks, ask)
	switch {
	case ask.result == fontRefused:
		info.FontsCut++
	case face != nil && face.CmapCut():
		info.CmapsCut++
	}
	// The program, counted once for the page.
	if ask.slot && ask.size > 0 && !pf.parts[part] {
		if pf.parts == nil {
			pf.parts = map[string]bool{}
		}
		pf.parts[part] = true
		info.Fonts = append(info.Fonts, FontUse{Part: part, Bytes: ask.size})
	}
	return face
}

// unknownFont returns the font of the text set in a font that cannot be
// read, one for each name the page gives such fonts: the text is read
// all the same, from what the page says it is. Past maxPageFallbacks
// names, one font stands for the rest of the page's.
func (r *reader) unknownFont(name []byte) *font.Font {
	pf := &r.w.fonts
	if f := pf.fallback[string(name)]; f != nil {
		return f
	}
	if len(pf.fallback) >= maxPageFallbacks {
		if pf.rest == nil {
			pf.rest = font.NewPlaced("", 0.25, false, false)
		}
		return pf.rest
	}
	if pf.fallback == nil {
		pf.fallback = map[string]*font.Font{}
	}
	f := font.NewPlaced("", 0.25, false, false)
	pf.fallback[string(name)] = f
	return f
}
