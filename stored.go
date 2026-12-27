// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/charset"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// What a file holds and shows nowhere.
//
// A PDF can carry scripts, a packet of metadata in XML, entries of its
// own making in the document information, fields of a form that no page
// shows, and data after its end. Nobody who opens the file sees any of
// it, and a program that reads the extracted document reads it all the
// same. The shared model's rule is that such data is read as data, never
// run or followed, bounded, and marked with what it is in
// Attrs["stored"], with no display reason: where it is says that. What
// belongs to a page stands on its page; what belongs to the file is in
// one part of kind stored, after the pages.

const (
	// maxStoredBytes bounds the text of the stored part, as the text of
	// a page is bounded.
	maxStoredBytes = 16 << 20
	// maxScripts is the number of scripts kept for one page, and for
	// the document.
	maxScripts = 4096
	// maxVariables is the number of entries of the document information
	// and of properties of the metadata packet that are looked at.
	maxVariables = 1024
)

// script is a script that an action of the file would run, at its place
// (at), or with launch the action, a Launch action, whose instruction is
// read as text (launchText). controls is the number of control characters
// removed from its name.
type script struct {
	name     string
	controls int64
	js       syntax.Value
	at       place
	launch   bool
}

// reader reads strings of the file for blocks that do not come from the
// content of a page, as long as there is room for them. rm counts the
// control characters removed from what it reads for the output.
// damaged is set when the last stream it read could not be decoded
// whole: what came before the damage is what it gave.
type reader struct {
	f       *file.File
	room    int
	rm      *removed
	damaged bool
	// metadata is set for the reader of the metadata packet of the
	// catalog: its stream is the one that a file can leave in the clear
	// (file.DecodeMetadata).
	metadata bool
}

// text reads a text string, trimmed, and counts the control characters
// removed from it. ok is false when there is no room for it: a string
// is not longer decoded than three times its bytes.
func (r *reader) text(v syntax.Value) (s string, ok bool) {
	s, n, ok := r.textCounted(v)
	r.rm.add(int(n))
	return s, ok
}

// textCounted is text for a string that may not be kept: it returns the
// number of control characters removed, and does not count them.
func (r *reader) textCounted(v syntax.Value) (s string, controls int64, ok bool) {
	v = r.f.Resolve(v)
	if v.Kind != syntax.String || len(v.Data) == 0 {
		return "", 0, true
	}
	if 3*len(v.Data) > r.room {
		return "", 0, false
	}
	s, controls = cleanCounted(charset.Text(v.Data))
	s = strings.TrimSpace(s)
	r.room -= len(s)
	return s, controls, true
}

// source reads the text of a script, which the file has as a string or
// as a stream, and is a text string of the file in either. It is not
// trimmed. controls is the number of control characters removed, not
// counted: a script is kept once.
func (r *reader) source(v syntax.Value) (s string, controls int64, ok bool) {
	data, ok := r.bytes(v)
	if !ok || len(data) == 0 {
		return "", 0, ok
	}
	s, controls = cleanCounted(charset.Text(data))
	r.room -= len(s)
	return s, controls, true
}

// packet reads a metadata packet. It is XML, in UTF-8 unless it starts
// with the mark of UTF-16, and not a text string of the file.
func (r *reader) packet(v syntax.Value) (s string, ok bool) {
	data, ok := r.bytes(v)
	if !ok || len(data) == 0 {
		return "", ok
	}
	switch {
	case len(data) >= 2 && (data[0] == 0xFE && data[1] == 0xFF || data[0] == 0xFF && data[1] == 0xFE):
		s = charset.TextString(data) // UTF-16, which TextString reads by its mark
	case utf8.Valid(data):
		// The usual case, checked eight bytes at a time; ToValidUTF8
		// would look at every character.
		s = strings.TrimPrefix(string(data), "\uFEFF")
	default:
		s = strings.ToValidUTF8(strings.TrimPrefix(string(data), "\uFEFF"), "\uFFFD")
	}
	r.room -= len(s)
	return s, true
}

// packetDamaged says, where the stream of the packet of XML that r read
// last could not be decoded to its end, that what was decoded is what is
// read. label names the packet (xmlNote). Two readings of one stream say
// it once (file.Warn).
func (r *reader) packetDamaged(label string) {
	if r.damaged {
		r.f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			label+" could not be decoded to its end: its stream is damaged; what was decoded is read")
	}
}

// bytes reads the bytes of a string or a stream, if there is room for
// three times as many.
func (r *reader) bytes(v syntax.Value) (data []byte, ok bool) {
	v = r.f.Resolve(v)
	r.damaged = false
	switch v.Kind {
	case syntax.String:
		data = v.Data
	case syntax.Stream:
		if r.room <= 0 {
			return nil, false
		}
		decode := r.f.Decode
		if r.metadata {
			decode = r.f.DecodeMetadata
		}
		decoded, err := decode(v, []byte{}, int64(min(r.room, int(min(r.f.Limits().MaxStreamBytes, 1<<30)))))
		if err == file.ErrTruncated {
			return nil, false
		}
		data = decoded // what could be decoded, if the stream is damaged
		r.damaged = err != nil
	default:
		return nil, true
	}
	if 3*len(data) > r.room {
		return nil, false
	}
	return data, true
}

// scriptBlocks makes a block of every script: its text as it stands in
// the file, as code. A script that many actions share, or that is
// written out again for each of a thousand fields, is given once. So is
// the instruction of a Launch action (launchText). The scripts whose
// stream could not be decoded whole, and the Launch actions that name
// what they start by other than text, are in unread with their places:
// what could be decoded of such a script is given all the same.
func scriptBlocks(r *reader, scripts []script, seen map[string]bool) (blocks []gofastcore.Block, unread []notRead, cut bool) {
	for _, s := range scripts {
		var src string
		var controls int64
		ok, whole := true, true
		if s.launch {
			src, controls, whole, ok = launchText(r, s.js)
		} else {
			src, controls, ok = r.source(s.js)
			whole = !r.damaged
		}
		if !ok {
			return blocks, unread, true
		}
		if !whole {
			unread = append(unread, notRead{s.at, s.launch})
		}
		if strings.TrimSpace(src) == "" || seen[src] {
			continue
		}
		seen[src] = true
		r.rm.add(int(controls))
		b := gofastcore.Block{Kind: gofastcore.KindCode, Text: src, Origin: gofastcore.OriginNative}
		b.Attrs = map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro}
		if !s.launch {
			b.Language = "javascript"
		}
		if s.name != "" {
			b.Attrs[gofastcore.AttrName] = clipName(r.f, s.name)
			r.rm.add(int(s.controls))
		}
		blocks = append(blocks, b)
	}
	return blocks, unread, false
}

// notRead is a script, or with launch a Launch action, that is not read
// whole, at its place.
type notRead struct {
	at     place
	launch bool
}

// launchText reads the instruction of a Launch action (ISO 32000-1,
// 12.6.4.5): the file it opens or starts (F, a string or a file
// specification), and the parameters for Windows (Win: the file F, the
// directory D, the operation O and the parameters P) and the other
// systems (Mac, Unix), one to a line, each as "Launch" and its keys: its
// value. whole is false when one of them is not text, which is left out.
// ok is false when there is no room for it.
func launchText(r *reader, act syntax.Value) (s string, controls int64, whole, ok bool) {
	f := r.f
	act = f.Resolve(act)
	var sb strings.Builder
	whole = true
	line := func(key string, v syntax.Value) bool {
		v = f.Resolve(v)
		if v.Kind != syntax.String {
			whole = false
			return true
		}
		if 3*len(v.Data) > r.room {
			return false
		}
		t, n := cleanCounted(charset.Text(v.Data))
		r.room -= len(t)
		controls += n
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString("Launch " + key + ": " + t)
		return true
	}
	// A file specification names the file by its string entries.
	spec := func(key string, v syntax.Value) bool {
		d := f.Resolve(v)
		if !d.IsDict() {
			return line(key, v)
		}
		named := false
		for _, k := range []string{"F", "UF", "DOS", "Mac", "Unix"} {
			if e := d.Get(k); !e.IsNull() {
				named = true
				if !line(key+" "+k, e) {
					return false
				}
			}
		}
		whole = whole && named
		return true
	}
	if v := act.Get("F"); !v.IsNull() && !spec("F", v) {
		return "", 0, false, false
	}
	if v := act.Get("Win"); !v.IsNull() {
		win := f.Resolve(v)
		if !win.IsDict() {
			whole = false
		} else {
			if v := win.Get("F"); !v.IsNull() && !spec("Win F", v) {
				return "", 0, false, false
			}
			for _, k := range []string{"D", "O", "P"} {
				if v := win.Get(k); !v.IsNull() && !line("Win "+k, v) {
					return "", 0, false, false
				}
			}
		}
	}
	for _, k := range []string{"Mac", "Unix"} {
		if v := act.Get(k); !v.IsNull() && !line(k, v) {
			return "", 0, false, false
		}
	}
	return sb.String(), controls, whole, true
}

// The entries of the document information that the format defines.
// Any other is of the file's own making.
var standardInfo = map[string]bool{
	"Title": true, "Author": true, "Subject": true, "Keywords": true, "Creator": true,
	"Producer": true, "CreationDate": true, "ModDate": true, "Trapped": true,
}

// stored reads what the file holds for itself and shows on no page.
// scripts are those of the actions of the catalog and of the form, and
// pk the metadata packet, read already for the document information.
//
// The control characters removed from what it reads are counted in rm.
//
// The scripts and Launch actions not read whole are put in unread.
func stored(f *file.File, catalog syntax.Value, md *gofastcore.Metadata, scripts []script, pk packet, rm *removed, unread *[]notRead) (blocks []gofastcore.Block, cut bool) {
	var code []gofastcore.Block
	r := &reader{f: f, room: maxStoredBytes, rm: rm}
	// The entries of the document information that are the file's own,
	// by name: a property of the packet with the name and the value of
	// one is that entry again (programs write each in both), and is
	// given once.
	own := map[string]string{}
	// controls is the number of control characters removed from value.
	variable := func(kind, name, value string, controls int64) {
		// The name is the file's too: a property of the packet can be
		// called anything, a control character included.
		name = clipName(f, strings.TrimSpace(cleanText(name, rm)))
		rm.add(int(controls))
		text := charset.Letters(strings.TrimSpace(name + ": " + value))
		attrs := map[string]string{gofastcore.AttrStored: kind}
		if kind == gofastcore.StoredCustomProperty {
			attrs[gofastcore.AttrName] = name // core: a custom property names itself
		}
		blocks = append(blocks, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Origin: gofastcore.OriginNative, Attrs: attrs})
	}

	// --- scripts: those the document names, then those of its actions ---
	var named []script
	n := int64(0) // as the document's facts count them (describe)
	walkTree(f, f.Resolve(catalog.Get("Names")).Get("JavaScript"), "Names", func(key, val syntax.Value) bool {
		if len(named) >= maxScripts {
			cutDoc(f, boundScripts, 1, 0) // and on, to count them
			return true
		}
		if act := f.Resolve(val); act.IsDict() {
			var rm removed
			name := text(f, key, &rm)
			p := place{host: hostNames, at: n}
			if obj := file.RefNumber(val); obj != 0 {
				p = place{obj: obj}
			}
			named = append(named, script{name: name, controls: rm.count(), js: act.Get("JS"), at: p})
		}
		n++
		return true
	})
	code, *unread, cut = scriptBlocks(r, append(named, scripts...), map[string]bool{})
	blocks = append(blocks, code...)
	if cut {
		return blocks, true
	}

	// --- entries of the document information that are the file's own ---
	if info := f.Info(); info.IsDict() {
		cutDoc(f, boundInfo, int64(info.Entries()-maxVariables), 0)
		for i := 0; i < info.Entries() && i < maxVariables; i++ {
			key, val := info.Entry(i)
			if standardInfo[string(key)] {
				continue
			}
			value, controls, ok := r.textCounted(val)
			if !ok {
				return blocks, true
			}
			name, n := cleanCounted(strings.ToValidUTF8(string(key), "\uFFFD"))
			if name = strings.TrimSpace(name); value != "" && name != "" {
				variable(gofastcore.StoredCustomProperty, name, value, controls+n)
				own[name] = value
			}
		}
	}

	// --- the metadata packet: every value of it, but those the
	// metadata holds and those an entry above gives (given) ---
	// A packet too large to be read is left out, which the document says
	// (readPacket), and what follows it is read.
	if pk.read && pk.whole {
		// The packet takes its room here, after the scripts and the
		// information, as if it were read here.
		if 3*pk.size > r.room {
			return blocks, true
		}
		r.room -= pk.size
		// A value that the metadata holds, in the field its property
		// fills, is given there (given).
		g := given{md: md, own: own}
		for i := range pk.props {
			p := &pk.props[i]
			var values []string
			var controls int64
			// The same text twice among the items of a property is given
			// once (an rdf:Alt that says one thing in two languages); a
			// field of a structure is kept each time it is written: two
			// saves of a history are two saves, and a thumbnail as wide as
			// it is high has a width and a height.
			has := map[string]bool{}
			for k, v := range p.values {
				field := p.fields != nil && p.fields[k]
				v, n := cleanCounted(v)
				if v = strings.TrimSpace(v); v != "" && (field || !has[v]) && !g.has(p, v) {
					values = append(values, v)
					controls += n
					if !field {
						has[v] = true
					}
				}
			}
			if len(values) > 0 {
				variable(gofastcore.StoredCustomXML, p.name, strings.Join(values, "; "), controls)
			}
		}
	}

	// --- fields of the form that no page shows, in the order of the
	// form; a field's name is the names from the top, as the walk down
	// finds them, whether or not the field points back at its parent ---
	type node struct {
		ref  syntax.Value
		name string
	}
	var walk fieldWalk
	// The names of all the fields, as the data of an XFA form names
	// them, to tell which of its values the form has already.
	fieldNames := map[string]bool{}
	var stack []node
	// push puts the fields of a list of kids on the stack in reverse, so
	// that they come off it in the list's order.
	push := func(list syntax.Value, name string) bool {
		from := len(stack)
		has := walk.kids(f, list, func(v syntax.Value) { stack = append(stack, node{v, name}) })
		slices.Reverse(stack[from:])
		return has
	}
	push(f.Resolve(catalog.Get("AcroForm")).Get("Fields"), "")
	for n := 0; len(stack) > 0 && n < maxFields; n++ {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		field := f.Resolve(at.ref)
		if !field.IsDict() {
			continue
		}
		name := at.name
		if t := f.Resolve(field.Get("T")); t.Kind == syntax.String {
			if own := strings.TrimSpace(cleanString(charset.Text(t.Data))); own != "" {
				name = strings.TrimPrefix(name+"."+own, ".")
			}
		}
		if push(field.Get("Kids"), name) {
			continue
		}
		fieldNames[xfaName(name)] = true
		if f.Resolve(field.Get("Subtype")).IsName("Widget") || field.Has("Rect") {
			continue // it has a place on a page, and is read there
		}
		value, ok := fieldValue(f, field, r.text)
		if !ok {
			return blocks, true
		}
		choices, ok := fieldChoices(f, field, r.text)
		if !ok {
			return blocks, true
		}
		for _, x := range []extra{value, choices} {
			if x.block.Text == "" {
				continue
			}
			b := x.block
			b.Origin = gofastcore.OriginNative
			b.Attrs[gofastcore.AttrStored] = gofastcore.StoredFormField
			if !field.Has("Parent") {
				b.Attrs[gofastcore.AttrField] = clipName(f, name)
			}
			blocks = append(blocks, b)
			rm.add(int(x.controls))
		}
	}
	if len(stack) > 0 {
		cutOnce(f, boundFields, "the form", 1, 0)
	}

	// --- the data of an XFA form ---
	data, cut := xfaData(r, f.Resolve(catalog.Get("AcroForm")).Get("XFA"), fieldNames)
	blocks = append(blocks, data...)
	if cut {
		return blocks, true
	}

	// --- what follows the end of the file ---
	if text, _, ok := afterEnd(f.AfterEnd()); text != "" {
		if 3*len(text) > r.room || !ok {
			return blocks, true
		}
		r.room -= len(text)
		blocks = append(blocks, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Origin: gofastcore.OriginNative,
			Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredAfterEnd}})
	}
	return blocks, false
}

// afterEnd reads the bytes that follow the last %%EOF of a file. Spaces,
// line ends and zero bytes are what a file is padded with, and are no
// data. Of anything else, n is how many bytes follow the end, and text
// is what they say when they are text: UTF-8, or else Latin-1 with no
// control character but tabs and line ends. Bytes of another kind (an
// appended file, a signature) are not text: text is empty, and only
// their number is told. ok is false when the text is longer than the
// stored part may hold.
func afterEnd(tail []byte) (text string, n int, ok bool) {
	data := bytes.Trim(tail, " \t\r\n\f\x00")
	if len(data) == 0 {
		return "", 0, true
	}
	n = len(tail)
	if len(data) > maxStoredBytes {
		return "", n, false
	}
	control := func(r rune) bool { return r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r >= 0x7F && r < 0xA0 }
	switch {
	case utf8.Valid(data) && !bytes.ContainsFunc(data, control):
		text = string(data)
	case latin1Text(data):
		runes := make([]rune, len(data))
		for i, c := range data {
			runes[i] = rune(c)
		}
		text = string(runes)
	default:
		return "", n, true
	}
	return strings.TrimSpace(cleanString(text)), n, true
}

// latin1Text reports whether bytes read as Latin-1 are text: no control
// character but tabs and line ends.
func latin1Text(data []byte) bool {
	for _, c := range data {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' || c >= 0x7F && c < 0xA0 {
			return false
		}
	}
	return true
}

// xfaName is the name of a field of the form as the data of an XFA form
// would name it: without the index that XFA puts after each part of the
// name ("form1[0]"), and without the parts that stand for subforms
// without a name ("#subform[0]"), which have no place in the data.
func xfaName(name string) string {
	parts := strings.Split(name, ".")
	out := parts[:0]
	for _, p := range parts {
		if i := strings.IndexByte(p, '['); i > 0 && strings.HasSuffix(p, "]") {
			p = p[:i]
		}
		if p != "" && !strings.HasPrefix(p, "#") {
			out = append(out, p)
		}
	}
	return strings.Join(out, ".")
}

// xfaData reads the values of an XFA form: the data packet of the form
// (xfa:datasets), which holds what was filled in. A viewer other than
// Adobe's shows none of it. A value whose field the form also has as an
// ordinary field, as a static XFA form does, is left out: it is read
// there. Each value is a block named by the path of its element.
//
// The data is read as XML and nothing more. The template, which says
// how the form looks and what its fields are called on the screen, is
// not read.
func xfaData(r *reader, v syntax.Value, named map[string]bool) (blocks []gofastcore.Block, cut bool) {
	v = r.f.Resolve(v)
	var packet syntax.Value
	switch v.Kind {
	case syntax.Stream:
		packet = v // one XDP document with every packet
	case syntax.Array:
		el := v.Elems()
		for i := 0; i+1 < len(el); i += 2 {
			if name := r.f.Resolve(el[i]); name.Kind == syntax.String && string(name.Data) == "datasets" {
				packet = r.f.Resolve(el[i+1])
				break
			}
		}
	}
	if packet.Kind != syntax.Stream {
		return nil, false
	}
	src, ok := r.packet(packet)
	if !ok {
		return nil, true
	}
	r.packetDamaged(xfaLabel)
	return xfaValues(src, named, cutter(r.f), xmlNote{r.f, xfaLabel}, r.rm)
}

// xfaValues reads the values of the data packet of an XFA form, which is
// in src, alone or in a whole XDP document.
//
// what a bound of the reading leaves out is counted by cutf, and the
// control characters removed from what is kept by rm.
func xfaValues(src string, named map[string]bool, cutf cutFunc, note xmlNote, rm *removed) (blocks []gofastcore.Block, cut bool) {
	x := &xmlScan{s: src, cut: cutf, note: note}
	defer x.close()
	// Find xfa:data inside xfa:datasets.
	for inDatasets := false; ; {
		t := x.next()
		if t.kind == tokEnd {
			return nil, false
		}
		if t.kind == tokOpen && !t.closed {
			if local(t.name) == "datasets" {
				inDatasets = true
			} else if inDatasets && local(t.name) == "data" {
				break
			}
		}
	}

	// The elements under xfa:data. The text of an element is its value:
	// the pieces of text in it as they are, joined with nothing, and
	// trimmed at its ends. An element with elements in it is a group,
	// whose fields are those elements; text of its own beside them (mixed
	// content) is a value of its own, given where it stands, before the
	// element that follows it. A field whose value is a list has an
	// element "value" for each item, one to a line; one whose value is
	// rich text has XHTML in it (body), read as XHTML is: white space is
	// one space, and its paragraphs and line breaks end lines.
	type frame struct {
		name     string
		text     []byte   // the text of its own not yet given
		pieces   int      // of text with more than white space, in all
		controls int64    // removed from items
		items    []string // what was given of it, in order
		rich     bool     // it has XHTML in it
		values   bool     // it has "value" elements
	}
	var stack []frame
	rich := 0 // depth inside XHTML
	path := func() string {
		names := make([]string, len(stack))
		for i := range stack {
			names[i] = stack[i].name
		}
		return strings.Join(names, ".")
	}
	// own is the text of its own that fr has not given, as a value, and
	// the number of control characters removed from it.
	own := func(fr *frame) (string, int64) {
		s, n := cleanCounted(string(fr.text))
		fr.text = fr.text[:0]
		if !fr.rich {
			return strings.TrimSpace(s), n
		}
		var lines []string
		for line := range strings.SplitSeq(s, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, line)
			}
		}
		return strings.Join(lines, "\n"), n
	}
	// give makes a block of the value text of the field at path.
	give := func(field, text string, controls int64) {
		if text = charset.Letters(text); text == "" || named[field] {
			return
		}
		blocks = append(blocks, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Origin: gofastcore.OriginNative,
			Attrs: map[string]string{
				gofastcore.AttrStored: gofastcore.StoredFormField, gofastcore.AttrField: x.name(cleanText(field, rm))}})
		rm.add(int(controls))
	}
	// child is called when an element opens inside the top frame: the
	// text the frame has before it is given now, as an item of the list
	// when the element is an item, and otherwise as a value of its own.
	child := func(name string) {
		top := &stack[len(stack)-1]
		s, n := own(top)
		switch {
		case s == "":
		case name == "value":
			top.items = append(top.items, s)
			top.controls += n
		default:
			give(path(), s, n)
		}
		if name == "value" {
			top.values = true
		}
	}
	for len(blocks) < maxFields {
		t := x.next()
		switch t.kind {
		case tokEnd:
			return blocks, false
		case tokText:
			if len(stack) == 0 {
				continue
			}
			top := &stack[len(stack)-1]
			text := t.text
			if rich > 0 {
				text = collapseSpace(text)
			}
			if strings.TrimSpace(text) != "" {
				if top.pieces >= maxXFAPieces {
					cutf(boundXFAPieces, "", 1, 0)
					continue
				}
				top.pieces++
			}
			top.text = append(top.text, text...)
		case tokOpen:
			name := local(t.name)
			switch {
			case rich > 0:
				if xhtmlBreak(name) && len(stack) > 0 {
					stack[len(stack)-1].text = append(stack[len(stack)-1].text, '\n')
				}
				if !t.closed {
					rich++
				}
			case name == "body" && xhtml(t.attrs):
				if len(stack) > 0 {
					stack[len(stack)-1].rich = true
				}
				if !t.closed {
					rich = 1
				}
			case t.closed:
				if len(stack) > 0 {
					child(name)
				}
			default:
				if len(stack) > 0 {
					child(name)
				}
				if len(stack) >= maxXFADepth {
					// Nested beyond what a form has.
					cutf(boundXFADepth, "", 1, 0)
					return blocks, false
				}
				stack = append(stack, frame{name: name})
			}
		case tokClose:
			if rich > 0 {
				rich--
				if rich > 0 && xhtmlBreak(local(t.name)) && len(stack) > 0 {
					stack[len(stack)-1].text = append(stack[len(stack)-1].text, '\n')
				}
				continue
			}
			if len(stack) == 0 {
				return blocks, false // the end of xfa:data
			}
			top := &stack[len(stack)-1]
			s, n := own(top)
			if s != "" {
				top.items = append(top.items, s)
				top.controls += n
			}
			field := path()
			name, values, items, controls := top.name, top.values, top.items, top.controls
			stack = stack[:len(stack)-1]
			if name == "value" && len(stack) > 0 {
				// An item of a list: the value of the field above it.
				parent := &stack[len(stack)-1]
				parent.items = append(parent.items, strings.Join(items, " "))
				parent.controls += controls
				continue
			}
			sep := " "
			if values {
				sep = "\n"
			}
			give(field, strings.Join(items, sep), controls)
		}
	}
	return blocks, true
}

// xhtmlBreak reports whether an element of XHTML, as rich text in XFA
// has it, ends a line where it opens and where it closes.
func xhtmlBreak(name string) bool {
	switch name {
	case "p", "br", "div", "li", "ol", "ul":
		return true
	}
	return false
}

// collapseSpace makes each run of white space of a text one space, as
// XHTML reads it.
func collapseSpace(s string) string {
	if !strings.ContainsAny(s, " \t\r\n\f") {
		return s
	}
	var sb strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '\f' {
			if !space {
				sb.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		sb.WriteRune(r)
	}
	return sb.String()
}

// xhtml reports whether attributes name the namespace of XHTML.
func xhtml(attrs []xmlAttr) bool {
	for _, a := range attrs {
		if (a.name == "xmlns" || prefix(a.name) == "xmlns") && strings.Contains(a.value, "xhtml") {
			return true
		}
	}
	return false
}

// given tells which values of the metadata packet are given already,
// for a value is given once: a value that the metadata holds in the
// field that its property fills (fromPacket), and a value of a property
// that has the name and the value of an entry of the document
// information that is the file's own (own), which programs write in
// both. Every other value of the packet is kept, whatever it is: words,
// a number, a date, an identifier, a yes or a no.
type given struct {
	md  *gofastcore.Metadata
	own map[string]string
	// The fields of the metadata of one string, as the values of the
	// packet are compared with them, and the authors and the keywords
	// with the items of each; made when first asked for.
	fields            *[5]string
	authors, keywords map[string]bool
}

// has reports whether the value v of the property p is given already.
func (g *given) has(p *property, v string) bool {
	md := g.md
	field := func(i int) bool {
		if g.fields == nil {
			g.fields = &[5]string{}
			for i, s := range []string{md.Title, md.Subject, md.Language, md.Application, md.Extra["producer"]} {
				g.fields[i] = metaText(s)
			}
		}
		return metaText(v) == g.fields[i]
	}
	switch p.ns + local(p.name) {
	case nsDC + "title":
		return field(0)
	case nsDC + "description":
		return field(1)
	case nsDC + "language":
		return field(2)
	case nsXMP + "CreatorTool":
		return field(3)
	case nsPDF + "Producer":
		return field(4)
	case nsDC + "creator":
		if g.authors == nil {
			g.authors = listItems(md.Authors)
		}
		return inList(metaText(v), g.authors)
	case nsDC + "subject", nsPDF + "Keywords":
		if g.keywords == nil {
			g.keywords = listItems(md.Keywords)
		}
		return inList(metaText(v), g.keywords)
	case nsXMP + "CreateDate":
		return sameTime(v, md.Created) || v == md.Extra[extraXMPCreated]
	case nsXMP + "ModifyDate":
		return sameTime(v, md.Modified) || v == md.Extra[extraXMPModified]
	case nsPDF + "Trapped":
		t, ok := md.Extra[extraTrapped]
		return ok && v == t
	}
	value, ok := g.own[local(p.name)]
	return ok && value == v
}

// listItems is the set of the entries of a list of the metadata, the
// authors or the keywords, and of the items of each, by commas or
// semicolons: the document information has them as one string.
func listItems(entries []string) map[string]bool {
	set := make(map[string]bool, len(entries))
	for _, e := range entries {
		e = metaText(e)
		set[e] = true
		for item := range strings.FieldsFuncSeq(e, listSep) {
			if item = strings.TrimSpace(item); item != "" {
				set[item] = true
			}
		}
	}
	return set
}

// inList reports whether a value is in a set of listItems: itself, or,
// as a list by commas or semicolons (the keywords of a packet as one
// string, beside the list of them), every item of it.
func inList(v string, set map[string]bool) bool {
	if set[v] {
		return true
	}
	if !strings.ContainsAny(v, ",;") {
		return false
	}
	items := 0
	for item := range strings.FieldsFuncSeq(v, listSep) {
		if item = strings.TrimSpace(item); item != "" {
			if !set[item] {
				return false
			}
			items++
		}
	}
	return items > 0
}

// metaText is a string as a value of the packet is compared with the
// metadata: trimmed, with ligatures written as their letters.
func metaText(s string) string { return charset.Letters(strings.TrimSpace(s)) }

// listSep tells the items of a list apart, for inList.
func listSep(r rune) bool { return r == ',' || r == ';' }

// sameTime reports whether a date of the packet is the time t of the
// metadata, in the same zone.
func sameTime(v string, t time.Time) bool {
	at := xmpDate(v)
	if at.IsZero() || !at.Equal(t) {
		return false
	}
	_, a := at.Zone()
	_, b := t.Zone()
	return a == b
}

// property is one property of the metadata packet with its values.
type property struct {
	name   string
	values []string
	// fields tells, for each value, whether it is a field of a
	// structure: the value of an attribute, or the text of an element
	// that is not of the syntax of RDF (stEvt:action in an item of
	// xmpMM:History). It is nil when no value is: the values are then
	// the text of the property and of the items of its list.
	fields []bool
	// ns is the namespace of the name, by the declaration of its prefix
	// in the packet: "" when there is none.
	ns string
}

// nsGImg is the namespace of the fields of a thumbnail of the packet
// (xmpGImg): its image is a picture, in base64, and not read.
const nsGImg = "http://ns.adobe.com/xap/1.0/g/img/"

// valueAttr tells an attribute of the packet that is a value: not one
// of the syntax of RDF or of XML (rdf:about, rdf:parseType, xml:lang)
// and not a declaration of a namespace. rdf:resource is one: the
// address that is the value of its element (resourceAttr).
func valueAttr(name string) bool {
	switch prefix(name) {
	case "rdf":
		return resourceAttr(name)
	case "xml", "xmlns":
		return false
	}
	return name != "xmlns"
}

// resourceAttr tells rdf:resource, which gives the value of its element
// as an address: <cc:license rdf:resource="https://..."/>.
func resourceAttr(name string) bool { return name == "rdf:resource" }

// packetProperties reads the properties of a metadata packet (XMP): the
// attributes and the elements of each rdf:Description, with the text
// that is in them, under the names the packet writes. A packet is XML of
// a simple and regular kind, and it is read here as such and no more:
// tags, attributes, text, comments, CDATA and the five entities of XML,
// by the scanner of go-fast-core (xmlScan). No schema, no entity of the
// packet's own making, nothing fetched. A packet that is not well formed
// is read on through the fault, as far as its properties can be told.
//
// what a bound of the reading leaves out is counted by cutf.
func packetProperties(src string, cutf cutFunc, note xmlNote) (out []property) {
	x := &xmlScan{s: src, cut: cutf, note: note}
	defer x.close()
	total := 0 // values of all the properties
	inDescription := false
	// The namespaces of the prefixes, as the elements declare them. A
	// packet declares each prefix once, or the same way each time: one
	// map for the packet does.
	spaces := make([][2]string, 0, 8) // prefix and namespace; a packet has a few
	declare := func(attrs []xmlAttr) {
		for _, a := range attrs {
			if prefix(a.name) == "xmlns" && len(spaces) < maxVariables {
				spaces = append(spaces, [2]string{local(a.name), a.value})
			}
		}
	}
	space := func(name string) string {
		p := prefix(name)
		for i := len(spaces) - 1; i >= 0 && p != ""; i-- {
			if spaces[i][0] == p {
				return spaces[i][1] // the last declaration of the prefix
			}
		}
		return ""
	}
	// picture tells the image of a thumbnail (xmpGImg:image), by its
	// namespace, or by the prefixes the packets write where that is not
	// declared.
	picture := func(name string) bool {
		if local(name) != "image" {
			return false
		}
		ns := space(name)
		return ns == nsGImg || ns == "" && (prefix(name) == "xmpGImg" || prefix(name) == "xapGImg")
	}
	for {
		t := x.next()
		switch t.kind {
		case tokEnd:
			return out
		case tokOpen:
			declare(t.attrs)
			if local(t.name) == "Description" {
				inDescription = !t.closed
				for _, a := range t.attrs {
					if !valueAttr(a.name) || resourceAttr(a.name) || picture(a.name) {
						continue
					}
					if v := strings.TrimSpace(a.value); v != "" {
						out = append(out, property{name: a.name, values: []string{v}, ns: space(a.name)})
					}
				}
				continue
			}
			if !inDescription {
				continue
			}
			// A property: the text in it, however it is nested, a value
			// for each element that has text (an item of a list), text
			// and CDATA side by side being one; and the values of the
			// attributes of it and of the elements in it (a structure
			// written in attributes: stRef:documentID="...").
			p := property{name: t.name, ns: space(t.name)}
			add := func(v string, field bool) {
				if v = strings.TrimSpace(v); v == "" {
					return
				}
				switch {
				case total >= maxXMPTotal:
					cutf(boundXMPTotal, "", 1, 0)
				case len(p.values) >= maxXMPValues:
					cutf(boundXMPValues, "", 1, 0)
				default:
					if field && p.fields == nil {
						p.fields = make([]bool, len(p.values), len(p.values)+1)
					}
					if p.fields != nil {
						p.fields = append(p.fields, field)
					}
					p.values = append(p.values, v)
					total++
				}
			}
			// The attributes of an element: each is a field of a
			// structure, but rdf:resource, which is the value of the
			// element as its text would be; field tells whether that
			// is one.
			attrs := func(as []xmlAttr, field bool) {
				for _, a := range as {
					if valueAttr(a.name) && !picture(a.name) {
						add(a.value, field || !resourceAttr(a.name))
					}
				}
			}
			attrs(t.attrs, false)
			// The text of the element, which is joined only when there
			// is more than one piece of it.
			var value string
			var more strings.Builder
			pieces := 0
			// How many of the elements the reading is in, inside the
			// property, are not of the syntax of RDF: the text in one
			// is a field of a structure, as the text of the property
			// itself, of its list (rdf:Seq) and of an item of that
			// (rdf:li) is not.
			named := 0
			flush := func() {
				if pieces > 1 {
					value = more.String()
					more.Reset()
				}
				add(value, named > 0)
				value, pieces = "", 0
			}
			// The level of the image of a thumbnail the reading is in,
			// whose text is not read; 0 outside one.
			hidden := 0
			if picture(t.name) {
				hidden = 1
			}
			for level := 1; level > 0 && !t.closed; {
				in := x.next()
				switch in.kind {
				case tokEnd:
					return out
				case tokOpen:
					declare(in.attrs)
					flush()
					attrs(in.attrs, named > 0 || prefix(in.name) != "rdf")
					if !in.closed {
						level++
						if prefix(in.name) != "rdf" {
							named++
						}
						if hidden == 0 && picture(in.name) {
							hidden = level
						}
					}
				case tokClose:
					flush()
					if level == hidden {
						hidden = 0
					}
					if level > 1 && prefix(in.name) != "rdf" && named > 0 {
						named--
					}
					level--
				case tokText:
					switch {
					case hidden != 0:
						continue
					case pieces == 0:
						value = in.text
					case more.Len() < maxStoredBytes:
						if pieces == 1 {
							more.WriteString(value)
						}
						more.WriteString(in.text)
					}
					pieces++
				}
			}
			if len(p.values) > 0 {
				// Past the bound they are counted, to the end of the
				// packet, whose room bounds them.
				if len(out) >= maxVariables {
					cutf(boundXMPProps, "", 1, 0)
				} else {
					out = append(out, p)
				}
			}
		case tokClose:
			switch local(t.name) {
			case "Description":
				inDescription = false
			case "RDF":
				// The metadata ends here. What follows is the blank space
				// a packet keeps to be edited in place, kilobytes of it,
				// which would take longer to look at than the rest.
				return out
			}
		}
	}
}

func local(name string) string {
	if _, after, ok := strings.Cut(name, ":"); ok {
		return after
	}
	return name
}

func prefix(name string) string {
	if before, _, ok := strings.Cut(name, ":"); ok {
		return before
	}
	return ""
}

// The kinds of what xmlScan finds.
const (
	tokEnd   = iota // the end of the text, or a fault
	tokOpen         // a start tag, closed if it ends in />
	tokClose        // an end tag
	tokText         // text, with its entities read
)

type xmlAttr struct{ name, value string }

type xmlToken struct {
	kind   int
	name   string
	closed bool
	attrs  []xmlAttr
	text   string
}

// xmlScan reads the tags and the text of XML, one at a time: the
// metadata packet and the data of an XFA form. The reading is that of
// go-fast-core's scanner (xmlscan), which every go-fast library reads
// XML with; what is here turns its tokens into those the two readers
// are written for: names as the file writes them, with their prefixes,
// a start tag that says whether it is also the end of its element, and
// text in one piece.
//
// The scanner reads on through markup that is not well formed, as a
// lenient reader does (xmlscan.Options.Recover): a packet is XML of a
// simple and regular kind that programs write by hand, and its
// properties are read as far as they can be told. Comments, processing
// instructions and a document type declaration are passed over (xmlScan.read).
type xmlScan struct {
	s string
	// cut counts what a bound of the reading leaves out.
	cut cutFunc
	// opts are the scanner's options; nil is xmlScanOptions.
	opts *xmlscan.Options

	// note, if set, keeps what the scanner read that breaks the rules of
	// XML when the reading ends.
	note xmlNote

	sc      *xmlscan.Scanner
	data    []byte
	started bool
	// skipEnd is set after a start tag that is also the end of its
	// element: the scanner gives an end for it, which is not handed on.
	skipEnd  bool
	attrsCut int
	text     []byte
	// held is the token the scanner is at when it was read ahead of a
	// text, 0 for none.
	held xmlscan.Kind
	// doctypes counts the document type declarations with an internal
	// subset passed over (xmlScan.read).
	doctypes int
}

// xmlScanOptions are the options the packets are read with. The text is
// UTF-8 already, whatever a declaration in it says: it was decoded when
// the stream was read.
//
// With Markup, the scanner hands comments, processing instructions and
// the document type declaration over as tokens, which xmlScan.read
// passes over. Without it, the scanner passes over the first two itself,
// the same way (what it counts of them and the text around them are the
// same), but stops at a document type declaration with an internal
// subset, one out of place or a second one (xmlscan.ErrDTD), and what
// follows it is not read. Passed over as a token, such a declaration is
// not acted on: the scanner checks how its markup declarations are
// written (RuleDoctypeSyntax) and declares nothing by them, expands no
// entity but the five of XML (Resolve is nil) and fetches nothing. A
// reference to an entity it declares is kept as written and counted as
// one to an entity not declared. A declaration larger than MaxTokenBytes
// would be cut (Stats.DoctypesCut), but a packet is read whole only
// below a third of the stored part's 16 MiB (packetMost), which is less.
var xmlScanOptions = xmlscan.Options{Decoded: true, Recover: true, Spans: true, Markup: true, MaxAttrs: maxXMLAttrs}

// options are the options the scanner reads with.
func (x *xmlScan) options() *xmlscan.Options {
	if x.opts != nil {
		return x.opts
	}
	return &xmlScanOptions
}

// name holds a name to maxNameBytes, and counts a cut.
func (x *xmlScan) name(s string) string {
	c, cutBytes := clipped(s)
	if cutBytes > 0 {
		x.cut(boundName, nameID(c, s), 1, cutBytes)
	}
	return c
}

func (x *xmlScan) next() xmlToken {
	if !x.started {
		x.started = true
		x.data = []byte(x.s)
		x.sc = xmlScanners.Get().(*xmlscan.Scanner)
		x.sc.ResetBytes(x.data, x.options())
	}
	sc := x.sc
	if sc == nil {
		return xmlToken{kind: tokEnd} // closed
	}
	for {
		// The token read ahead of a text, or the next one.
		k := x.held
		if x.held = 0; k == 0 {
			k = x.read()
		}
		switch k {
		case xmlscan.EOF:
			x.close()
			return xmlToken{kind: tokEnd}
		case xmlscan.Start:
			// The names and the values are taken from the text as it
			// was given, where they stand in it as the scanner hands
			// them out: nothing is copied for them then.
			start, end := sc.Span()
			at, to := x.within(start, end)
			var t xmlToken
			t.kind = tokOpen
			t.name, at = x.str(sc.Name(), at, to)
			// A start tag that ends in "/>" is the whole element.
			if to >= 2 && x.data[to-2] == '/' {
				t.closed, x.skipEnd = true, true
			}
			if n := sc.NumAttr(); n > 0 {
				t.attrs = make([]xmlAttr, n)
				for i := range t.attrs {
					_, _, v := sc.AttrAt(i)
					a := &t.attrs[i]
					a.name, at = x.str(sc.AttrNameAt(i), at, to)
					a.value, at = x.str(v, at, to)
				}
			}
			// The attributes past the bound, which the scanner counts.
			if cut := sc.Stats.AttrsCut; cut > x.attrsCut {
				x.cut(boundXMLAttrs, "", int64(cut-x.attrsCut), 0)
				x.attrsCut = cut
			}
			return t
		case xmlscan.End:
			if x.skipEnd {
				x.skipEnd = false
				continue
			}
			start, end := sc.Span()
			at, to := x.within(start, end)
			name, _ := x.str(sc.Name(), at, to)
			return xmlToken{kind: tokClose, name: name}
		case xmlscan.Text:
			// The scanner hands long text over in pieces: they are one
			// text here. A CDATA section is a text of its own, as it is
			// written apart.
			start, end := sc.Span()
			at, to := x.within(start, end)
			first, _ := x.str(sc.Text(), at, to)
			pieces := 1
			for section := x.section(); !section; {
				if x.held = x.read(); x.held != xmlscan.Text || x.section() {
					break
				}
				x.held = 0
				if pieces == 1 {
					x.text = append(x.text[:0], first...)
				}
				x.text = append(x.text, sc.Text()...)
				pieces++
			}
			if pieces > 1 {
				first = string(x.text)
			}
			if strings.TrimSpace(first) == "" {
				continue
			}
			return xmlToken{kind: tokText, text: first}
		}
	}
}

// read returns the scanner's next token that is not a comment, a
// processing instruction or a document type declaration: those are
// passed over, the text on both sides of one is one text (next), as
// when the scanner passes over them itself (xmlScanOptions). A document
// type declaration with an internal subset is counted.
func (x *xmlScan) read() xmlscan.Kind {
	for {
		switch k := x.sc.Next(); k {
		case xmlscan.Comment, xmlscan.PI:
		case xmlscan.Doctype:
			if xmlscan.InternalSubset(x.sc.Text()) {
				x.doctypes++
			}
		default:
			return k
		}
	}
}

// The labels of the XML packets read, as the document's input.repaired
// names them (xmlNote).
const (
	xmpLabel = "the XMP metadata"
	xfaLabel = "the XFA form"
)

// xmlNote says where an xmlScan keeps what its scanner read that breaks
// the rules of XML: in f, under label, what the packet is (file.NoteXML),
// a packet read twice counted once. The zero xmlNote keeps nothing.
type xmlNote struct {
	f     *file.File
	label string
}

// xmlScanners keeps scanners between packets: one holds the tables it
// grew, which a new one would make again for every packet.
var xmlScanners = sync.Pool{New: func() any { return new(xmlscan.Scanner) }}

// close ends the reading and gives the scanner back. What was handed
// out stays valid: it is of the text as it was given, or a copy.
func (x *xmlScan) close() {
	if x.sc != nil {
		// What the scanner's other bounds cut, worded by it: the
		// attributes past the bound are counted as they are met.
		for _, c := range xmlScanCuts {
			if n := c.n(&x.sc.Stats); n > 0 {
				x.cut(c.b, "", int64(n), 0)
			}
		}
		if x.note.f != nil {
			x.note.f.NoteXML(x.note.label, x.s, x.sc, x.doctypes)
			// Where the scanner stopped before the end of the text, what
			// follows is not read. Two readings of one packet stop at
			// the same place, and say it once (file.Warn).
			if err := x.sc.Err(); err != nil {
				x.note.f.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
					fmt.Sprintf("%s could not be read to its end: at byte %d of its decoded text, %s; what was read before it is used",
						x.note.label, x.sc.Offset(), scanStopped(err)))
			}
		}
		x.sc.Release()
		xmlScanners.Put(x.sc)
		x.sc = nil
	}
}

// scanStopped says why the scanner stopped, with err, before the end of
// a packet. The packets are read with Recover, through markup that is
// not well formed, and with Markup, past any document type declaration;
// a construct longer than the token limit is cut there, counted in the
// scanner's Stats (xmlScanCuts), and read past. What stops it is what it
// does not read.
func scanStopped(err error) string {
	if errors.Is(err, xmlscan.ErrDepth) {
		return "elements are nested too deeply"
	}
	return "the markup is damaged"
}

// within returns the part of the text that a token the scanner says is
// at start to end can be in: none of it when the scanner says nothing
// usable.
func (x *xmlScan) within(start, end int64) (from, to int) {
	if start < 0 || end < start || end > int64(len(x.data)) {
		return 0, 0
	}
	return int(start), int(end)
}

// str returns b, which the scanner handed out, as a string: the stretch
// of the text as it was given where b stands in it between from and to,
// and where that stretch ends; or a copy of b, and from, when b is not
// there as it is (a value with a reference in it, a name that was
// mended).
func (x *xmlScan) str(b []byte, from, to int) (string, int) {
	if len(b) == 0 {
		return "", from
	}
	if from < to {
		if i := bytes.Index(x.data[from:to], b); i >= 0 {
			return x.s[from+i : from+i+len(b)], from + i + len(b)
		}
	}
	return string(b), from
}

// section reports whether the text the scanner is at is a CDATA section.
func (x *xmlScan) section() bool {
	start, _ := x.sc.Span()
	return start >= 0 && int(start)+9 <= len(x.data) && string(x.data[start:start+9]) == "<![CDATA["
}
