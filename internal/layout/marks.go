// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

// marks returns the raised marks of the page: the numbers of up to three
// digits whose glyphs, from top to bottom, stand above the baseline of
// their line, as a superscript is. They are the marks of notes, where the
// text refers to them or at the head of the notes.
func (b *builder) marks() []string {
	var out []string
	for i := range b.lines {
		ln := &b.lines[i]
		for k := ln.lo; k < ln.hi; k++ {
			p := &b.pieces[b.lidx[k]]
			if p.size <= 0 || p.bot >= ln.v {
				continue
			}
			if t := trimSpace(b.runText(p.run)); len(t) > 0 && len(t) <= 3 && digits(t) {
				out = append(out, string(t))
			}
		}
	}
	return out
}

// digits reports whether t is all ASCII digits.
func digits(t []byte) bool {
	for _, c := range t {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
