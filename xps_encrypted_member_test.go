// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// zipEncrypted returns the zip archive data with the member name marked
// encrypted (bit 0 of its flags, in its local header and in the central
// directory), as a zip tool that encrypts a member marks it.
func zipEncrypted(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	out := bytes.Clone(data)
	marked := 0
	for _, h := range []struct {
		sig         string
		flags, nlen int
		head        int
	}{{"PK\x03\x04", 6, 26, 30}, {"PK\x01\x02", 8, 28, 46}} {
		for at := 0; ; {
			i := bytes.Index(out[at:], []byte(h.sig))
			if i < 0 {
				break
			}
			at += i
			if at+h.head <= len(out) {
				n := int(binary.LittleEndian.Uint16(out[at+h.nlen:]))
				if at+h.head+n <= len(out) && string(out[at+h.head:at+h.head+n]) == name {
					out[at+h.flags] |= 1
					marked++
				}
			}
			at += 4
		}
	}
	if marked != 2 {
		t.Fatalf("%q marked in %d headers of the archive", name, marked)
	}
	return out
}

// An XPS package with an encrypted zip member that the document is not
// read without is refused as unsupported, as go-fast-ooxml refuses an
// Office package with one: the archive is whole, and zip encryption is
// not read. It was ErrMalformed. A page that is such a member is a part
// that failed, and says the same.
func TestXPSEncryptedZipMember(t *testing.T) {
	pkg := xpstest.Document(xpstest.XPS,
		xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "One.", "")),
		xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "Two.", "")))
	data := pkg.Bytes()
	for _, name := range []string{"FixedDocSeq.fdseq", "Documents/1/FixedDoc.fdoc", "_rels/.rels", "[Content_Types].xml"} {
		enc := zipEncrypted(t, data, name)
		_, err := gofastpdf.Extract(context.Background(), bytes.NewReader(enc), int64(len(enc)), nil)
		if !errors.Is(err, gofastcore.ErrUnsupported) || errors.Is(err, gofastcore.ErrMalformed) || !strings.Contains(err.Error(), "encrypted") {
			t.Errorf("%s encrypted: %v", name, err)
		}
	}
	enc := zipEncrypted(t, data, "Documents/1/Pages/1.fpage")
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(enc), int64(len(enc)), nil)
	if err != nil || len(doc.Parts) != 2 {
		t.Fatalf("a page encrypted: %v", err)
	}
	failed := false
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnPartFailed {
			failed = true
			if !strings.Contains(w.Message, "unsupported input") || strings.Contains(w.Message, "malformed") || !strings.Contains(w.Message, "encrypted") {
				t.Errorf("the page that is encrypted: %s", w.Message)
			}
		}
	}
	if !failed || !strings.Contains(doc.Parts[1].Text(), "Two.") {
		t.Errorf("the page that is encrypted failed: %v; the other page reads %q", failed, doc.Parts[1].Text())
	}
}
