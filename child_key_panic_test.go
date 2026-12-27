// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"crypto"
	"fmt"
	"io"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The keys of the caller (Options.Keys) reach the extractor of an
// attached file. A panic of one there, while the attached file is
// opened, is the caller's, as it is while the document itself is: it
// was made "internal error" of the attached file (child.failed). It
// reaches the caller as the key raised it. A panic of the library in
// an attached file is still child.failed.
func TestPanicOfACallersKeyInAnAttachedFile(t *testing.T) {
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: pdftest.TextPage("An attached page")})
	enc := b.Add("<< /Filter /Adobe.PubSec /SubFilter /adbe.pkcs7.s4 /V 2 /Length 128 /Recipients [<3000>] >>")
	b.Trailer += fmt.Sprintf(" /ID [<00> <00>] /Encrypt %d 0 R", enc)
	inner := b.Bytes()
	data := synthDoc{
		Objects: []string{
			pdftest.Stream(fmt.Sprintf("/Type /EmbeddedFile /Subtype /application#2Fpdf /Params << /Size %d >>", len(inner)), string(inner)),
			"<< /Type /Filespec /F (locked.pdf) /EF << /F 1 0 R >> >>",
		},
		Catalog: "/Names << /EmbeddedFiles << /Names [(locked.pdf) 2 0 R] >> >>",
		Pages:   []synthPage{{Content: visibleLines}},
	}.bytes()
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		return gofastpdf.Extract(ctx, r, size, opts)
	}
	func() {
		defer func() {
			if r := recover(); r != (tokenPanic{"the token was taken out"}) {
				t.Errorf("recovered %#v; want the panic of the key as it was raised", r)
			}
		}()
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Child: child, Keys: []crypto.Decrypter{tokenGone{}}})
		t.Errorf("returned %v, %v; want the panic of the caller's key", doc, err)
	}()
}

// A nil among the keys of the caller is nil to the extractor of an
// attached file too, which may pass over it: it was given a key that
// is not nil and panics when it is asked.
func TestNilKeyStaysNilForAnAttachedFile(t *testing.T) {
	data := synthDoc{
		Objects: []string{
			pdftest.Stream("/Type /EmbeddedFile", "data"),
			"<< /Type /Filespec /F (a.bin) /EF << /F 1 0 R >> >>",
		},
		Catalog: "/Names << /EmbeddedFiles << /Names [(a.bin) 2 0 R] >> >>",
		Pages:   []synthPage{{Content: visibleLines}},
	}.bytes()
	asked := 0
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		if asked++; len(opts.Keys) != 2 || opts.Keys[0] != nil || opts.Keys[1] == nil {
			t.Errorf("the attached file is given the keys %v; want nil and a key", opts.Keys)
		}
		return gofastcore.New("x"), nil
	}
	_, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Child: child, Keys: []crypto.Decrypter{nil, tokenGone{}}})
	if err != nil || asked != 1 {
		t.Errorf("%d attached files extracted, error %v", asked, err)
	}
}
