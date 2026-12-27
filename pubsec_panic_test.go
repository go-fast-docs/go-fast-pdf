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

// tokenGone is a private key of the caller, such as one held by a token
// that was taken out, whose methods panic.
type tokenGone struct{}

type tokenPanic struct{ why string }

func (tokenGone) Public() crypto.PublicKey { panic(tokenPanic{"the token was taken out"}) }
func (tokenGone) Decrypt(io.Reader, []byte, crypto.DecrypterOpts) ([]byte, error) {
	panic(tokenPanic{"the token was taken out"})
}

// A panic while a file is opened is a defect of the library, and is
// made an error that says "internal error" and refuses the file as
// malformed input. The private keys given to open a file encrypted for
// a certificate are the caller's, and are called there: a panic of
// one was made "malformed input" of a file with nothing wrong in it.
// It reaches the caller as its key raised it.
func TestPanicOfACallersKeyIsTheCallers(t *testing.T) {
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: pdftest.TextPage("A page")})
	enc := b.Add("<< /Filter /Adobe.PubSec /SubFilter /adbe.pkcs7.s4 /V 2 /Length 128 /Recipients [<3000>] >>")
	b.Trailer += fmt.Sprintf(" /ID [<00> <00>] /Encrypt %d 0 R", enc)
	data := b.Bytes()
	opts := &gofastcore.Options{Keys: []crypto.Decrypter{tokenGone{}}}
	for name, open := range map[string]func() error{
		"Extract": func() error {
			_, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
			return err
		},
		"OpenBytes": func() error {
			f, err := gofastpdf.OpenBytes(data, opts)
			if err == nil {
				f.Close()
			}
			return err
		},
	} {
		func() {
			defer func() {
				if r := recover(); r != (tokenPanic{"the token was taken out"}) {
					t.Errorf("%s: recovered %#v; want the panic of the key as it was raised", name, r)
				}
			}()
			err := open()
			t.Errorf("%s: returned %v; want the panic of the caller's key, and not an error about the file", name, err)
		}()
	}
	// With no key the file is refused for its key, as before.
	if _, err := gofastpdf.OpenBytes(data, nil); err == nil {
		t.Error("with no key: opened")
	}
}
