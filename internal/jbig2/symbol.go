// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

// Symbol dictionaries (6.5, 7.4.2): the shapes that text regions put on
// the page.

// symbolDict is a decoded symbol dictionary.
type symbolDict struct {
	symbols []*bitmap // those it exports
	// kept are the contexts of its bitmaps at its end, for a dictionary
	// that goes on from them: nil unless it says that they are retained.
	kept *keptContexts
}

// keptContexts are the contexts that one symbol dictionary hands on to
// another, with what must be the same in both (7.4.2.2, step 3).
type keptContexts struct {
	generic, refine      []byte
	huffman, aggregate   bool
	template, refineWith int
	at, refineAt         []point
}

// symbolCoding is how the bitmaps of a symbol dictionary are coded.
type symbolCoding struct {
	huffman   bool // SDHUFF
	aggregate bool // SDREFAGG
	pixels    pixels
	refine    refinement

	deltaHeight, deltaWidth, bitmapSize, instances *huffTable

	exported, defined uint32 // SDNUMEXSYMS, SDNUMNEWSYMS
}

// symbols decodes the data of a symbol dictionary segment.
func (d *decoder) symbols(data []byte, refs *references) (*symbolDict, error) {
	if len(data) < 2 {
		return nil, damaged("a symbol dictionary of %d bytes", len(data))
	}
	flags := be16(data)
	data = data[2:]
	c := symbolCoding{huffman: flags&1 != 0, aggregate: flags&2 != 0}
	var err error
	if c.huffman {
		pick := tablePicker{refs: refs}
		c.deltaHeight = pick.table(flags>>2&3, 4, 5, 0)
		c.deltaWidth = pick.table(flags>>4&3, 2, 3, 0)
		c.bitmapSize = pick.table(flags>>6&1*3, 1, 0, 0)
		c.instances = pick.table(flags>>7&1*3, 1, 0, 0)
		if err := pick.done(); err != nil {
			return nil, err
		}
		if !c.deltaWidth.hasOOB {
			return nil, damaged("a table of widths without an end")
		}
	} else {
		c.pixels.template = int(flags >> 10 & 3)
		if c.pixels.at, data, err = readPoints(data, len(templates[c.pixels.template].at)); err != nil {
			return nil, err
		}
	}
	if c.aggregate {
		c.refine.template = int(flags >> 12 & 1)
		if c.refine.at, data, err = readRefinementPoints(data, c.refine.template); err != nil {
			return nil, err
		}
	}
	if len(data) < 8 {
		return nil, damaged("a symbol dictionary without its numbers of symbols")
	}
	c.exported, c.defined = be32(data), be32(data[4:])
	data = data[8:]

	generic, err := d.genericContexts(c.pixels.template)
	if err != nil {
		return nil, err
	}
	if err := d.take(refineContexts); err != nil {
		return nil, err
	}
	refine := make([]byte, refineContexts)
	if flags>>8&1 != 0 {
		kept := refs.kept
		if kept == nil {
			return nil, damaged("a symbol dictionary that goes on from another that kept nothing")
		}
		if kept.huffman != c.huffman || kept.aggregate != c.aggregate || kept.template != c.pixels.template ||
			kept.refineWith != c.refine.template || !samePoints(kept.at, c.pixels.at) || !samePoints(kept.refineAt, c.refine.at) {
			return nil, damaged("a symbol dictionary that goes on from another that is coded in another way")
		}
		copy(generic, kept.generic)
		copy(refine, kept.refine)
	}
	dict := &symbolDict{}
	if dict.symbols, err = d.symbolBitmaps(data, &c, refs.symbols, generic, refine); err != nil {
		return nil, err
	}
	if flags>>9&1 != 0 {
		n := contextsOf(c.pixels.template)
		if err := d.take(int64(n) + refineContexts); err != nil {
			return nil, err
		}
		dict.kept = &keptContexts{
			generic: append([]byte(nil), generic[:n]...), refine: refine,
			huffman: c.huffman, aggregate: c.aggregate, template: c.pixels.template, refineWith: c.refine.template,
			at: c.pixels.at, refineAt: c.refine.at,
		}
	}
	return dict, nil
}

func samePoints(a, b []point) bool {
	if len(a) != len(b) {
		return false
	}
	for i, p := range a {
		if p != b[i] {
			return false
		}
	}
	return true
}

// symbolBitmaps is the symbol dictionary decoding procedure (6.5.5). in
// are the symbols of the dictionaries it refers to.
func (d *decoder) symbolBitmaps(data []byte, c *symbolCoding, in []*bitmap, generic, refine []byte) ([]*bitmap, error) {
	// The codes of the symbols of an aggregation are as long as the
	// numbers of all there will be (6.5.8.2.3).
	total := int64(len(in)) + int64(c.defined)
	codeLen := bitsFor(total)
	var (
		r    = &bitReader{data: data}
		ar   *arith
		text *textCoding
	)
	if err := d.take(listCost*int64(len(in)) + intsCost); err != nil {
		return nil, err
	}
	all := append(make([]*bitmap, 0, len(in)), in...)
	ints := &intContexts{} // for Huffman codes the addresses of its fields only
	if !c.huffman {
		ar = newArith(data)
		if c.aggregate {
			if err := d.take(1 << codeLen); err != nil {
				return nil, err
			}
			ints.iaid = make([]byte, 1<<codeLen)
		}
	}
	if c.aggregate {
		// Table 17.
		text = &textCoding{
			huffman: c.huffman, refine: true, codeLen: codeLen, corner: topLeft, op: opOr,
			refineWith: c.refine,
		}
		if c.huffman {
			text.firstS, text.deltaS, text.deltaT = standardTable(6), standardTable(8), standardTable(11)
			text.refineW, text.refineH = standardTable(15), standardTable(15)
			text.refineX, text.refineY = standardTable(15), standardTable(15)
			text.refineSize = standardTable(1)
		}
	}
	next := func(cx *intContext, t *huffTable) (int64, bool) {
		if c.huffman {
			return t.read(r)
		}
		return ar.integer(cx)
	}
	ended := func() error {
		switch {
		case c.huffman && r.over:
			return damaged("the data of a symbol dictionary ends at symbol %d of %d", len(all)-len(in), c.defined)
		case !c.huffman && ar.short():
			return damaged("the data of a symbol dictionary ends at symbol %d of %d", len(all)-len(in), c.defined)
		}
		return nil
	}

	height := int64(0)
	for int64(len(all)) < total {
		// A height class.
		dh, ok := next(&ints.iadh, c.deltaHeight)
		if err := ended(); err != nil {
			return nil, err
		}
		if height += dh; !ok || height < 0 || height > MaxSide {
			return nil, damaged("symbols %d pixels high", height)
		}
		if err := d.work(128 + ar.codes()); err != nil {
			return nil, err
		}
		width, sum := int64(0), int64(0)
		var widths []int64 // of Huffman codes without aggregation
		for {
			dw, ok := next(&ints.iadw, c.deltaWidth)
			if err := ended(); err != nil {
				return nil, err
			}
			if !ok {
				break // the end of the class
			}
			if int64(len(all)+len(widths)) >= total {
				return nil, damaged("a symbol dictionary with more symbols than it says")
			}
			if width += dw; width < 0 || width > MaxSide {
				return nil, damaged("a symbol %d pixels wide", width)
			}
			// What a symbol takes beside its bitmap: its places in two lists.
			if err := d.take(2 * listCost); err != nil {
				return nil, err
			}
			if err := d.work(symbolCost); err != nil {
				return nil, err
			}
			if c.huffman && !c.aggregate {
				if sum += width; sum > MaxSide {
					return nil, damaged("symbols %d pixels wide together", sum)
				}
				widths = append(widths, width)
				continue
			}
			b, err := d.newBitmap(width, height)
			if err != nil {
				return nil, err
			}
			if c.aggregate {
				n, ok := next(&ints.iaai, c.instances)
				if !ok || n < 1 {
					return nil, damaged("a symbol made of no symbol")
				}
				text.symbols = all
				if n == 1 {
					err = d.refinedSymbol(b, text, r, ar, ints, refine)
				} else {
					err = d.text(b, text, n, r, ar, ints, refine)
				}
			} else {
				_, err = d.genericRows(b, 0, &c.pixels, ar, generic)
			}
			if err != nil {
				return nil, err
			}
			all = append(all, b)
		}
		if c.huffman && !c.aggregate {
			var err error
			if all, err = d.symbolsOfClass(all, widths, sum, height, c.bitmapSize, r); err != nil {
				return nil, err
			}
		}
	}

	out, err := d.exportedSymbols(all, next, ended, &ints.iaex)
	if err != nil {
		return nil, err
	}
	if int64(len(out)) != int64(c.exported) {
		// What the runs say is what is there: the numbers of the symbols
		// come from them.
		d.note(damaged("a symbol dictionary that exports %d symbols and says %d", len(out), c.exported))
	}
	if ar != nil {
		d.readAll(ar, nil)
	}
	return out, nil
}

// exportedSymbols returns the symbols that a dictionary exports (6.5.10),
// from runs of those that are not and those that are, in turn.
func (d *decoder) exportedSymbols(all []*bitmap, next func(*intContext, *huffTable) (int64, bool), ended func() error, cx *intContext) (out []*bitmap, err error) {
	export := false
	for i := int64(0); i < int64(len(all)); export = !export {
		n, ok := next(cx, standardTable(1))
		if err := ended(); err != nil {
			return nil, err
		}
		left := int64(len(all)) - i
		if !ok || n < 0 || n > left {
			return nil, damaged("%d symbols exported of the %d left", n, left)
		}
		if err := d.work(64); err != nil {
			return nil, err
		}
		if export {
			if err := d.take(listCost * n); err != nil {
				return nil, err
			}
			out = append(out, all[i:i+n]...)
		}
		i += n
	}
	return out, nil
}

// refinedSymbol decodes a symbol that is another one refined (6.5.8.2.2).
func (d *decoder) refinedSymbol(dst *bitmap, t *textCoding, r *bitReader, ar *arith, ints *intContexts, cx []byte) error {
	p := t.refineWith
	i := t.id(r, ar, ints)
	dx, ok1 := t.integer(r, ar, &ints.iardx, t.refineX)
	dy, ok2 := t.integer(r, ar, &ints.iardy, t.refineY)
	if !ok1 || !ok2 || i < 0 || i >= len(t.symbols) {
		return damaged("the symbol that a symbol is made of")
	}
	p.ref, p.dx, p.dy = t.symbols[i], dx, dy
	return d.refineCoded(dst, t, &p, r, ar, cx)
}

// symbolsOfClass decodes the bitmap of all the symbols of a height class
// and cuts it into them (6.5.9).
func (d *decoder) symbolsOfClass(all []*bitmap, widths []int64, sum, height int64, sizes *huffTable, r *bitReader) ([]*bitmap, error) {
	size, ok := sizes.read(r)
	if !ok {
		return nil, damaged("the size of the bitmap of a height class")
	}
	class, err := d.newBitmap(sum, height)
	if err != nil {
		return nil, err
	}
	if size == 0 {
		stride := (class.w + 7) / 8
		data, ok := r.bytes(int64(stride) * height)
		if !ok {
			return nil, damaged("the bitmap of a height class ends early")
		}
		for y := 0; y < class.h && stride > 0; y++ {
			row := class.row(y)
			copy(row, data[y*stride:][:stride])
			if class.w%8 != 0 {
				row[stride-1] &= 0xFF << (8 - class.w%8)
			}
		}
	} else {
		data, ok := r.bytes(size)
		if !ok {
			return nil, damaged("the bitmap of a height class ends early")
		}
		if _, _, err := d.faxRows(class, 0, data); err != nil {
			return nil, err
		}
	}
	x := 0
	for _, w := range widths {
		b, err := d.newBitmap(w, height)
		if err != nil {
			return nil, err
		}
		if err := d.columns(b, class, x); err != nil {
			return nil, err
		}
		x += b.w
		all = append(all, b)
	}
	return all, nil
}

// symbolCost is what a symbol or a pattern costs beside its pixels and the
// memory it takes, in pixels gone over: without pixels it takes time too.
const symbolCost = 128
