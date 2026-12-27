// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"encoding/ascii85"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// A group of ASCII85 data stands for 32 bits, and five characters can
// say more. Such a group was taken modulo 2^32 and the stream decoded
// with nothing said: four bytes that the file does not hold, in the
// middle of a page. It is a fault of the data, as a byte that is no
// part of it is: the page has what was decoded before it, and says
// that its content stream is damaged (pdf.content_stream_damaged).
func TestASCII85GroupPast32Bits(t *testing.T) {
	first, rest := pdftest.TextPage("the lines before the group"), pdftest.TextPage("the lines after it")
	for len(first)%4 != 0 {
		first += " " // whole groups before the one that is wrong
	}
	encode := func(s string) string {
		var out bytes.Buffer
		w := ascii85.NewEncoder(&out)
		w.Write([]byte(s))
		w.Close()
		return out.String()
	}
	read := func(group string) (string, []gofastcore.Warning) {
		b := textDoc("", nil)
		b.Set(4, pdftest.Stream("/Filter /ASCII85Decode", encode(first)+group+encode(rest)+"~>"))
		data := b.Bytes()
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(doc.Text()), " "), append(doc.Warnings, doc.Parts[0].Warnings...)
	}
	damaged := func(ws []gofastcore.Warning) bool {
		for _, w := range ws {
			if w.Code == "pdf.content_stream_damaged" && w.Severity == gofastcore.SeverityWarning {
				return true
			}
		}
		return false
	}
	// The greatest group that there is, four bytes of 255 between two
	// operators, where they are read past: nothing is wrong with the
	// stream.
	if text, ws := read("s8W-!"); !strings.Contains(text, "the lines before the group") || !strings.Contains(text, "the lines after it") || damaged(ws) {
		t.Errorf("the greatest group: %q, damaged %v; want both texts and nothing said of the stream", text, damaged(ws))
	}
	for _, group := range []string{`s8W-"`, "uuuuu"} {
		text, ws := read(group)
		if !strings.Contains(text, "the lines before the group") || strings.Contains(text, "the lines after it") {
			t.Errorf("group %q: the page has %q; want what was decoded before the group, and no more", group, text)
		}
		if !damaged(ws) {
			t.Errorf("group %q: nothing says that the stream is damaged: %v", group, ws)
		}
	}
}
