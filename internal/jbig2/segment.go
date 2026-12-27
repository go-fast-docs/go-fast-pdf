// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The segments of the data, their headers (7.2) and what each does to the
// page (8.2).

func be16(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

// The types of segments (7.3).
const (
	segSymbols = 0

	// Regions: intermediate, immediate, and immediate and lossless.
	segTextKept, segText, segTextLossless             = 4, 6, 7
	segPatterns                                       = 16
	segHalftoneKept, segHalftone, segHalftoneLossless = 20, 22, 23
	segGenericKept, segGeneric, segGenericLossless    = 36, 38, 39
	segRefineKept, segRefine, segRefineLossless       = 40, 42, 43

	segPage      = 48
	segPageEnd   = 49
	segStripeEnd = 50
	segFileEnd   = 51
	segProfiles  = 52
	segTable     = 53
	segColours   = 54
	segExtension = 62
)

// unknownLength is the length of a segment that was written before its
// end was known.
const unknownLength = 0xFFFFFFFF

// unknownHeight is the height of a page of which the same is true.
const unknownHeight = 0xFFFFFFFF

// header is the header of a segment.
type header struct {
	number uint32
	kind   int
	refs   []byte // the numbers of the segments it refers to
	width  int    // the bytes of each
	length uint32
}

// readHeader reads a segment header (7.2) and returns what follows it.
func readHeader(b []byte) (h header, rest []byte, err error) {
	short := damaged("the header of a segment ends early")
	if len(b) < 6 {
		return h, nil, short
	}
	h.number = be32(b)
	flags := b[4]
	h.kind = int(flags & 0x3F)
	count := int64(b[5] >> 5)
	b = b[5:]
	switch {
	case count <= 4:
		b = b[1:]
	case count == 7:
		// The long form: 4 bytes, then a bit for this segment and for each
		// it refers to.
		if len(b) < 4 {
			return h, nil, short
		}
		count = int64(be32(b) & 0x1FFFFFFF)
		skip := 4 + (count+8)/8
		if int64(len(b)) < skip {
			return h, nil, short
		}
		b = b[skip:]
	default:
		return h, nil, damaged("a segment that refers to %d others in the short form", count)
	}
	switch {
	case h.number <= 256:
		h.width = 1
	case h.number <= 65536:
		h.width = 2
	default:
		h.width = 4
	}
	refs := count * int64(h.width)
	page := int64(1)
	if flags&0x40 != 0 {
		page = 4
	}
	if int64(len(b)) < refs+page+4 {
		return h, nil, short
	}
	h.refs = b[:refs]
	b = b[refs+page:]
	h.length = be32(b)
	return h, b[4:], nil
}

// maxTables is the most tables of its own that a segment can use: a text
// region, which has 8 kinds of them.
const maxTables = 8

// references is what the segments that a segment refers to have made, in
// the order in which it refers to them.
type references struct {
	symbols  []*bitmap
	kept     *keptContexts // of the last symbol dictionary
	tables   []*huffTable
	patterns *patternDict
	region   *bitmap
	number   uint32 // of region
	count    int
}

// each calls f with the number of each segment that the segment refers to.
func (h *header) each(f func(n uint32) error) error {
	for b := h.refs; len(b) > 0; b = b[h.width:] {
		var n uint32
		switch h.width {
		case 1:
			n = uint32(b[0])
		case 2:
			n = uint32(be16(b))
		default:
			n = be32(b)
		}
		if err := f(n); err != nil {
			return err
		}
	}
	return nil
}

func (d *decoder) references(h *header) (*references, error) {
	refs := &references{count: len(h.refs) / h.width}
	var total int64 // of their symbols
	err := h.each(func(n uint32) error {
		if err := d.work(64); err != nil {
			return err
		}
		switch r := d.result(n).(type) {
		case *symbolDict:
			if total += int64(len(r.symbols)); len(r.symbols) > 0 {
				refs.symbols = r.symbols
			}
			refs.kept = r.kept
		case *huffTable:
			if len(refs.tables) == maxTables {
				return damaged("segment %d refers to more than the %d tables that one can use", h.number, maxTables)
			}
			refs.tables = append(refs.tables, r)
		case *patternDict:
			refs.patterns = r
		case *bitmap:
			refs.region, refs.number = r, n
		default:
			return damaged("segment %d refers to segment %d, which is not there", h.number, n)
		}
		return nil
	})
	if err != nil || total == int64(len(refs.symbols)) {
		return refs, err // the symbols are those of one dictionary, or none
	}
	// The whole list is paid for, and made once.
	if err := d.take(8 * total); err != nil {
		return nil, err
	}
	refs.symbols = make([]*bitmap, 0, total)
	return refs, h.each(func(n uint32) error {
		if r, ok := d.result(n).(*symbolDict); ok {
			refs.symbols = append(refs.symbols, r.symbols...)
		}
		return nil
	})
}

// tablePicker picks the Huffman tables of a segment: those of the file's
// own are used in the order in which the segment refers to them.
type tablePicker struct {
	refs *references
	next int
	err  error
}

// table returns the table that a field of the flags selects: one of the
// standard ones for 0, 1 and 2, or one of the file's own for 3.
func (p *tablePicker) table(selected uint16, zero, one, two int) *huffTable {
	n := [...]int{zero, one, two, 0}[selected&3]
	switch {
	case selected == 3 && p.next < len(p.refs.tables):
		p.next++
		return p.refs.tables[p.next-1]
	case n == 0:
		if p.err == nil {
			p.err = damaged("a segment that uses a table there is not")
		}
		return standardTable(1)
	}
	return standardTable(n)
}

func (p *tablePicker) done() error { return p.err }

// segments goes through the segments of one of the two streams, in the
// order in which they are there. The error is one after which nothing
// more can be read.
func (d *decoder) segments(data []byte, global bool) error {
	if rest, ok := bytes.CutPrefix(data, []byte("\x97JB2\r\n\x1a\n")); ok && len(rest) >= 5 && rest[0]&1 != 0 {
		// The header of a file (D.4) whose segments follow each other as
		// they do in a PDF: flags, and the number of pages if it is known.
		d.note(damaged("the header of a JBIG2 file, which the data of a PDF does not have"))
		if data = rest[1:]; rest[0]&2 == 0 {
			data = rest[5:]
		}
	}
	for len(data) > 0 {
		h, rest, err := readHeader(data)
		if err != nil {
			if len(data) < 16 && len(bytes.Trim(data, "\x00\t\n\r ")) == 0 {
				return nil // the end of line before endstream, or padding
			}
			return err
		}
		if err := d.work(segmentCost); err != nil {
			return err
		}
		body := rest
		rows := int64(-1)
		switch {
		case h.length == unknownLength && (h.kind == segGeneric || h.kind == segGenericLossless):
			n, err := d.lengthOf(rest)
			if err != nil {
				return err
			}
			if n < 0 {
				d.note(damaged("a region of unknown length that does not end"))
				rest = nil
				break
			}
			body, rest = rest[:n], rest[n+4:]
			rows = int64(be32(data[len(data)-len(rest)-4:]))
		case int64(h.length) > int64(len(rest)):
			d.note(damaged("segment %d has %d bytes of %d", h.number, len(rest), h.length))
			rest = nil
		default:
			body, rest = rest[:h.length], rest[h.length:]
		}
		if h.kind == segFileEnd || h.kind == segPageEnd && !global {
			return nil
		}
		if h.kind == segPage && global {
			d.note(damaged("a page among the segments that belong to none"))
			return nil
		}
		if h.kind == segPage && d.page != nil {
			return damaged("a second page")
		}
		if err := d.segment(&h, body, rows); err != nil {
			d.note(err)
			if d.ended != nil {
				return d.ended
			}
		}
		data = rest
	}
	return nil
}

// segmentCost is what a segment takes beside what is in it: the time to
// read its header, and to say what is wrong with it.
const segmentCost = 512

// lengthOf finds the length of the data of a generic region that does not
// say it (7.2.7), without the number of its rows that comes after; -1 if
// it does not end.
func (b *budget) lengthOf(data []byte) (int, error) {
	const flags = 17 // after the region information
	if len(data) <= flags {
		return -1, nil
	}
	end := []byte{0xFF, 0xAC}
	if data[flags]&1 != 0 {
		end = []byte{0, 0}
	}
	const step = 1 << 18
	for from := flags + 1; from < len(data); from += step {
		if err := b.work(int64(min(step, len(data)-from)/8 + 16)); err != nil {
			return -1, err
		}
		// One byte more than the step, for an end that is in two of them.
		if i := bytes.Index(data[from:min(from+step+1, len(data))], end); i >= 0 {
			if n := from + i + 2; n+4 <= len(data) {
				return n, nil
			}
			break
		}
	}
	return -1, nil
}

// segment decodes one segment. rows is the number of rows that a region
// of unknown length says it has, and -1 for all others.
func (d *decoder) segment(h *header, data []byte, rows int64) error {
	switch h.kind {
	case segPage:
		return d.pageInformation(data)
	case segPageEnd, segStripeEnd, segProfiles, segColours:
		// The end of a stripe says that nothing above it changes any more;
		// the profiles, what a decoder needs. Colours are for regions that
		// are not read.
		return nil
	case segExtension:
		if len(data) >= 4 && data[0]&0x80 != 0 {
			return unsupported("an extension that the picture needs")
		}
		return nil // a comment
	case segTable:
		t, err := d.readTable(data)
		if err != nil {
			return err
		}
		return d.keep(h, t)
	case segSymbols, segTextKept, segText, segTextLossless, segPatterns, segHalftoneKept, segHalftone, segHalftoneLossless,
		segGenericKept, segGeneric, segGenericLossless, segRefineKept, segRefine, segRefineLossless:
	default:
		return damaged("a segment of type %d", h.kind)
	}

	refs, err := d.references(h)
	if err != nil {
		return err
	}
	switch h.kind {
	case segSymbols:
		dict, err := d.symbols(data, refs)
		if err != nil {
			return err
		}
		return d.keep(h, dict)
	case segPatterns:
		dict, err := d.patterns(data)
		if err != nil {
			return err
		}
		return d.keep(h, dict)
	}
	return d.region(h, data, refs, rows)
}

// maxLeft is how many bytes of arithmetically coded data can be left
// unread by what is decoded from it: more than the marker, of which the
// second byte is.
const maxLeft = 8

// readAll says it when more of the data of a segment is left than that, or
// when what is decoded goes on far after its end: the size of what is coded
// is known, so then it was not what was decoded. That is how damage inside
// the data shows, after which any bits still mean something. Data that only
// lacks the second byte of its marker is whole, and where it was cut there
// the length of the segment says it. err is the error of the decoding, which
// says more.
func (d *decoder) readAll(ar *arith, err error) {
	switch n := ar.left(); {
	case err != nil:
	case n > maxLeft:
		d.note(damaged("a segment of which %d bytes are left when all it codes is decoded", n))
	case ar.far():
		d.note(damaged("a segment whose data ends long before what it codes: it was changed, or bytes were left out of it on purpose"))
	}
}

// keep keeps what a segment made for those that refer to it.
func (d *decoder) keep(h *header, made any) error {
	if err := d.take(keepCost); err != nil {
		return err
	}
	d.results[h.number] = made
	return nil
}

// result is what segment n made, of this stream or else of the globals; nil
// if there is none.
func (d *decoder) result(n uint32) any {
	if r, ok := d.results[n]; ok || d.params.Globals == nil {
		return r
	}
	return d.params.Globals.results[n]
}

// keepCost is what a kept result takes beside its pixels: more than its
// place in the map, and than the codes of a table.
const keepCost = 1 << 10

func unsupported(what string) error { return fmt.Errorf("%w: %s", ErrUnsupported, what) }

// pageInformation makes the page (7.4.8).
func (d *decoder) pageInformation(data []byte) error {
	if len(data) < 19 {
		return damaged("a page information segment of %d bytes", len(data))
	}
	// The bitmap is of the size of the image, and the page the part of it
	// at the top left. Its resolution and the sizes of its stripes say
	// nothing that is needed.
	b, err := d.newBitmap(int64(d.params.Width), int64(d.params.Height))
	if err != nil {
		return err
	}
	w, h := be32(data), be32(data[4:])
	b.w = int(min(int64(b.w), int64(w)))
	if h != unknownHeight {
		b.h = int(min(int64(b.h), int64(h)))
	}
	if h == unknownHeight {
		d.open, h = true, uint32(b.h)
	}
	// A page that is a few pixels wider, within the last byte of the rows of
	// the picture, is what some encoders make of it.
	if int64(h) != int64(d.params.Height) || int64(w) < int64(d.params.Width) || (int64(w)+7)/8 != (int64(d.params.Width)+7)/8 {
		d.note(damaged("a page of %d by %d pixels for a picture of %d by %d", w, h, d.params.Width, d.params.Height))
	}
	if data[16]&4 != 0 {
		if err := d.fill(b); err != nil {
			return err
		}
		d.blank = b.h
	}
	d.page = b
	return nil
}

// regionInfo is the region segment information field (7.4.1).
type regionInfo struct {
	w, h, x, y int64
	op         operator
	kept       bool // not put on the page, but kept for a refinement
}

// canvas makes the bitmap of a region. For one that is all of a page on
// which there is nothing yet, as that of most text is, it is the page.
func (d *decoder) canvas(info *regionInfo) (*bitmap, error) {
	if !info.kept && d.blank == 0 && info.onBlank() && info.x == 0 && info.y == 0 &&
		info.w == int64(d.page.w) && info.h == int64(d.page.h) {
		d.blank = d.page.h
		return d.page, nil
	}
	return d.newBitmap(info.w, info.h)
}

// onBlank says whether the region, put where all is 0, is what it was.
func (info *regionInfo) onBlank() bool {
	return info.op == opOr || info.op == opXor || info.op == opReplace
}

// region decodes a region segment and puts it on the page, or keeps it
// for the refinement that refers to it.
func (d *decoder) region(h *header, data []byte, refs *references, rows int64) error {
	if len(data) < 17 {
		return damaged("a region without its size")
	}
	info := regionInfo{
		w: int64(be32(data)), h: int64(be32(data[4:])),
		// The standard has no place to the left of the page or above it.
		// Read with a sign, a place that could not be on any page is one.
		x: int64(int32(be32(data[8:]))), y: int64(int32(be32(data[12:]))),
		op: operator(data[16] & 7),
	}
	if data[16]&8 != 0 {
		return unsupported("a region with a colour")
	}
	if info.op > opReplace {
		return damaged("a region with operator %d", info.op)
	}
	if rows >= 0 {
		info.h = min(info.h, rows)
	}
	data = data[17:]

	// The types are made of two parts: what is coded, and whether it is
	// put on the page at once.
	info.kept = h.kind&2 == 0
	if d.page == nil && !info.kept {
		return damaged("a region before the page it is on")
	}
	if !info.kept && d.open && info.y+info.h > int64(d.page.h) {
		d.note(damaged("a region down to row %d of a picture of %d", info.y+info.h, d.page.h))
	}
	var b *bitmap
	var err error
	done := -1 // the rows decoded, for a region of which that can be fewer
	switch h.kind {
	case segTextKept, segText, segTextLossless:
		b, err = d.textRegion(data, &info, refs)
	case segHalftoneKept, segHalftone, segHalftoneLossless:
		b, err = d.halftone(data, &info, refs)
	case segGenericKept, segGeneric, segGenericLossless:
		b, done, err = d.genericRegion(data, &info)
	default:
		b, done, err = d.refinementRegion(data, &info, refs)
	}
	if b == nil {
		return err
	}
	if done < 0 {
		done = b.h
	}
	if info.kept {
		if err == nil {
			err = d.keep(h, b)
		}
		return err
	}
	if done == 0 && err != nil {
		return err
	}
	if b != d.page {
		if err := d.draw(d.page, b, info.x, info.y, done, info.op); err != nil {
			return err
		}
		d.blank = max(d.blank, int(min(max(info.y+int64(done), 0), int64(d.page.h))))
	}
	d.regions++
	return err
}

// genericRegion decodes the data of a generic region segment after its
// region information (7.4.6). Where nothing is on the rows of the page
// that it covers, it is decoded into them, and b is the page.
func (d *decoder) genericRegion(data []byte, info *regionInfo) (b *bitmap, done int, err error) {
	if len(data) < 1 {
		return nil, 0, damaged("a generic region without its flags")
	}
	flags := data[0]
	data = data[1:]
	fax := flags&1 != 0
	p := pixels{template: int(flags >> 1 & 3), typical: flags>>3&1 != 0}
	if !fax {
		if flags>>4&1 != 0 && p.template == 0 {
			return nil, 0, unsupported("a region in the extended template, which has 12 movable pixels")
		}
		if p.at, data, err = readPoints(data, len(templates[p.template].at)); err != nil {
			return nil, 0, err
		}
	}
	first := 0
	direct := !info.kept && info.onBlank() && info.x == 0 && info.w == int64(d.page.w) &&
		info.y >= int64(d.blank) && info.y+info.h <= int64(d.page.h)
	if direct {
		first = int(info.y)
		end := first + int(info.h)
		b = &bitmap{w: d.page.w, h: end, stride: d.page.stride, pix: d.page.pix}
	} else if b, err = d.newBitmap(info.w, info.h); err != nil {
		return nil, 0, err
	}
	if fax {
		done, _, err = d.faxRows(b, first, data)
	} else {
		var cx contexts
		if cx, err = d.genericContexts(p.template); err == nil {
			ar := newArith(data)
			done, err = d.genericRows(b, first, &p, ar, cx)
			d.readAll(ar, err)
		}
	}
	if direct {
		d.blank = b.h
		b = d.page
	}
	return b, done, err
}

// refinementRegion decodes the data of a generic refinement region
// segment after its region information (7.4.7).
func (d *decoder) refinementRegion(data []byte, info *regionInfo, refs *references) (b *bitmap, done int, err error) {
	if len(data) < 1 {
		return nil, 0, damaged("a refinement region without its flags")
	}
	p := refinement{template: int(data[0] & 1), typical: data[0]>>1&1 != 0}
	if p.at, data, err = readRefinementPoints(data[1:], p.template); err != nil {
		return nil, 0, err
	}
	switch {
	case refs.region != nil:
		// The region is used up.
		p.ref = refs.region
		delete(d.results, refs.number)
		if int64(p.ref.w) != info.w || int64(p.ref.h) != info.h {
			return nil, 0, damaged("a refinement of %d by %d pixels of a region of %d by %d", info.w, info.h, p.ref.w, p.ref.h)
		}
	case refs.count > 0 || d.page == nil:
		return nil, 0, damaged("a refinement of what is no region")
	default:
		// What is on the page there is refined. The operator is to be the
		// one that replaces it.
		if p.ref, err = d.newBitmap(info.w, info.h); err != nil {
			return nil, 0, err
		}
		if err := d.draw(p.ref, d.page, -info.x, -info.y, d.page.h, opReplace); err != nil {
			return nil, 0, err
		}
	}
	if b, err = d.newBitmap(info.w, info.h); err != nil {
		return nil, 0, err
	}
	if err := d.take(refineContexts); err != nil {
		return nil, 0, err
	}
	ar := newArith(data)
	done, err = d.refine(b, &p, ar, make([]byte, refineContexts))
	d.readAll(ar, err)
	return b, done, err
}
