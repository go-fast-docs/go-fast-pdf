// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// An interpreter that waits in the pool keeps nothing of the document it
// read: once the document is let go, one collection frees its bytes.
// Before, its resource dictionaries, fonts, operands and runs pointed
// into the file, and kept all of it until the pool let the interpreter
// go, two collections later; found by TestMemoryOfTheIterator, which
// counted a document's 5 MB too many now and then.
func TestPoolKeepsNothingOfTheDocument(t *testing.T) {
	src := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{
		Content: "q 1 0 0 1 10 10 cm BT /F1 12 Tf 72 700 Td [(one) -200 (two)] TJ ET BI /W 1 /H 1 /CS /G /BPC 8 ID \x80 EI Q",
	}).Bytes()
	freed := make(chan bool, 1)
	read := func() {
		// The bytes of the file, in an allocation of their own whose end
		// can be seen.
		data := make([]byte, len(src))
		copy(data, src)
		runtime.SetFinalizer(&data[0], func(*byte) { freed <- true })
		f, err := file.Open(data, file.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		for range 4 { // the same interpreter, most likely, each time
			if res := Page(f, &f.Pages()[0], Options{Runs: true, Words: true}); len(res.Runs) == 0 {
				t.Fatal("no text")
			}
		}
	}
	// The collection after the reading is the only one: another, while the
	// document is read, would empty the pool and hide what it keeps.
	collectorOff(func() {
		read()
		runtime.GC()
		select {
		case <-freed:
		case <-time.After(2 * time.Second):
			t.Fatal("the document's bytes are kept after one collection")
		}
	})
}

// Options.Annot is given each annotation of the page once, in the order
// of its list, with what Result.Shown says of it: those that draw
// nothing, are not dictionaries or are popups included.
func TestAnnotGivenEachOnce(t *testing.T) {
	b := pdftest.New()
	form := b.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 100 20] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >>", "BT /F1 10 Tf 2 5 Td (shown) Tj ET"))
	shown := b.Add(fmt.Sprintf("<< /Type /Annot /Subtype /Widget /Rect [10 10 110 30] /AP << /N %d 0 R >> >>", form))
	plain := b.Add("<< /Type /Annot /Subtype /Text /Rect [0 0 10 10] /Contents (a note) >>")
	popup := b.Add("<< /Type /Annot /Subtype /Popup /Rect [0 0 10 10] >>")
	data := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content: "BT /F1 12 Tf 72 700 Td (page) Tj ET",
		Extra:   fmt.Sprintf("/Annots [%d 0 R 7 %d 0 R %d 0 R]", shown, plain, popup),
	}).Bytes()
	f, err := file.Open(data, file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	res := Page(f, &f.Pages()[0], Options{Annot: func(i int, _ int64, a syntax.Value, s bool) {
		got = append(got, fmt.Sprintf("%d %v %s %v", i, a.IsDict(), f.Resolve(a.Get("Subtype")).NameString(), s))
	}})
	want := []string{"0 true Widget true", "1 false  false", "2 true Text false", "3 true Popup false"}
	if fmt.Sprint(got) != fmt.Sprint(want) || len(res.Shown) != 4 || !res.Shown[0] {
		t.Errorf("%q, shown %v\nwant %q", got, res.Shown, want)
	}
}

// The buffers that content streams are decoded into are kept for the
// next page and the next document, with what was decoded into them. The
// content of a stream is given to the scanner in a slice with no room
// past its end, so that no index can reach what the buffer held before;
// the buffer itself keeps its room.
func TestContentIsReadWithNoRoomPastIt(t *testing.T) {
	const content = "BT /F1 12 Tf 72 700 Td (short) Tj ET"
	src := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: content}).Bytes()
	f, err := file.Open(src, file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	stm := f.Resolve(f.Pages()[0].Dict(f).Get("Contents"))
	if stm.Kind != syntax.Stream {
		t.Fatalf("the content is a %s", stm.Kind)
	}
	held := []byte(strings.Repeat("the content of another document ", 64))
	in := &interp{f: f, res: &Result{}, opts: Options{MaxDecodedBytes: 1 << 20}}
	for _, bufs := range []*[][]byte{&in.pageBufs, &in.formBufs} {
		*bufs = [][]byte{append([]byte{}, held...)}
		data := in.decodeContent(bufs, 0, stm)
		if string(data) != content {
			t.Fatalf("decoded %q", data)
		}
		if cap(data) != len(data) {
			t.Errorf("the content has room for %d bytes past its %d: %q", cap(data)-len(data), len(data), data[len(data):cap(data)])
		}
		if kept := (*bufs)[0]; cap(kept) < len(held) || string(kept) != content {
			t.Errorf("the buffer kept for the next stream has room for %d bytes, want the %d it had", cap(kept), len(held))
		}
	}
}
