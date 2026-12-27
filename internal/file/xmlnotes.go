// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"slices"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// xmlNoted is what the scanner of one XML packet of the file read that
// breaks the rules of XML (NoteXML).
type xmlNoted struct {
	label     string
	malformed xmlscan.Malformed
	lenient   int
	doctypes  int
}

// XMLNotes are the counts of the XML packets read of one kind, summed
// (XMLNotes).
type XMLNotes struct {
	// Label says what was read: "the XMP metadata".
	Label string
	// Malformed: the places that break a rule of XML which the scanner
	// read past, keeping what is written (xmlscan's Stats.Malformed).
	Malformed xmlscan.Malformed
	// Lenient: the places where the markup is not well formed that the
	// scanner read past as its Recover does (its Stats.Repairs, less the
	// references it counts in Malformed or reads as U+FFFD).
	Lenient int
	// Doctypes: the document type declarations with an internal subset
	// passed over, nothing they declare read.
	Doctypes int
}

// NoteXML keeps what the scanner s read of packet, an XML packet of the
// file, that breaks the rules of XML, and the doctypes, document type
// declarations with an internal subset, passed over in it, under label,
// what the packet is. A packet read twice (the same label and text)
// counts the most of any reading. The packet is known by a hash of its
// text, which is taken only when there is something to keep: nothing is
// copied or held.
func (f *File) NoteXML(label, packet string, s *xmlscan.Scanner, doctypes int) {
	st := &s.Stats
	m := st.Malformed
	lenient := st.Repairs - m[xmlscan.RuleAmpersand] - m[xmlscan.RuleCharRef] - m[xmlscan.RuleEntity] - st.CharRefsReplaced
	lenient = max(lenient, 0)
	if m.Total() == 0 && lenient == 0 && doctypes == 0 {
		return
	}
	e := xmlEntry{key: label + "\x00" + strconv.FormatUint(fnv64a(packet), 16), label: label, malformed: m, lenient: lenient, doctypes: doctypes}
	if f.log != nil {
		f.log.xml = append(f.log.xml, e)
		return
	}
	f.noteXML(e)
}

// xmlEntry is what one reading of an XML packet broke of the rules of
// XML (NoteXML): key names the packet.
type xmlEntry struct {
	key, label string
	malformed  xmlscan.Malformed
	lenient    int
	doctypes   int
}

// noteXML keeps e in the file.
func (f *File) noteXML(e xmlEntry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.xmlNotes == nil {
		f.xmlNotes = map[string]*xmlNoted{}
	}
	n := f.xmlNotes[e.key]
	if n == nil {
		n = &xmlNoted{label: e.label}
		f.xmlNotes[e.key] = n
	}
	n.malformed.Most(&e.malformed)
	n.lenient = max(n.lenient, e.lenient)
	n.doctypes = max(n.doctypes, e.doctypes)
}

// XMLNotes returns what the XML packets read so far break of the rules of
// XML, by label, in the order of the labels.
func (f *File) XMLNotes() []XMLNotes {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.xmlNotes) == 0 {
		return nil
	}
	by := map[string]*XMLNotes{}
	for _, n := range f.xmlNotes {
		x := by[n.label]
		if x == nil {
			x = &XMLNotes{Label: n.label}
			by[n.label] = x
		}
		x.Malformed.Add(&n.malformed)
		x.Lenient += n.lenient
		x.Doctypes += n.doctypes
	}
	out := make([]XMLNotes, 0, len(by))
	for _, x := range by {
		out = append(out, *x)
	}
	slices.SortFunc(out, func(a, b XMLNotes) int { return strings.Compare(a.Label, b.Label) })
	return out
}

// fnv64a is the 64-bit FNV-1a hash of s, without copying s.
func fnv64a(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}
