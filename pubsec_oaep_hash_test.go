// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// hashingKey is a private key held elsewhere, as a token or a service
// holds one, that works out the hash of RSA-OAEP itself before it
// decrypts.
type hashingKey struct{ k *rsa.PrivateKey }

func (h hashingKey) Public() crypto.PublicKey { return &h.k.PublicKey }
func (h hashingKey) Decrypt(r io.Reader, msg []byte, opts crypto.DecrypterOpts) ([]byte, error) {
	if o, ok := opts.(*rsa.OAEPOptions); ok {
		o.Hash.New() // panics for a hash that names no algorithm
	}
	return h.k.Decrypt(r, msg, opts)
}

func mustDER(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// oaepEnvelope is the envelope of one recipient, for a key of size
// bytes, encrypted with RSAES-OAEP whose parameters give the hash as an
// empty AlgorithmIdentifier.
func oaepEnvelope(size int) []byte {
	hash := asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: []byte{0x30, 0x00}}
	params := mustDER(asn1.Marshal(struct{ H asn1.RawValue }{hash}))
	keyAlg := mustDER(asn1.Marshal(struct {
		A asn1.ObjectIdentifier
		P asn1.RawValue
	}{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 7}, asn1.RawValue{FullBytes: params}}))
	issuer := mustDER(asn1.Marshal(struct{ X string }{"x"}))
	type rid struct {
		I asn1.RawValue
		S *big.Int
	}
	ri := mustDER(asn1.Marshal(struct {
		V   int
		Rid rid
		Alg asn1.RawValue
		Key []byte
	}{0, rid{asn1.RawValue{FullBytes: issuer}, big.NewInt(1)}, asn1.RawValue{FullBytes: keyAlg}, make([]byte, size)}))
	set := mustDER(asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: ri}))
	eci := mustDER(asn1.Marshal(struct {
		T asn1.ObjectIdentifier
		A struct{ A asn1.ObjectIdentifier }
	}{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}, struct{ A asn1.ObjectIdentifier }{asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 2}}}))
	env := mustDER(asn1.Marshal(struct {
		V   int
		Set asn1.RawValue
		ECI asn1.RawValue
	}{0, asn1.RawValue{FullBytes: set}, asn1.RawValue{FullBytes: eci}}))
	return mustDER(asn1.Marshal(struct {
		T asn1.ObjectIdentifier
		C asn1.RawValue
	}{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 3}, asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: env}}))
}

// An envelope whose RSA-OAEP parameters give the hash as an empty
// AlgorithmIdentifier was read as hash 0 and handed to the caller's key:
// a key that works out the hash panicked there, and the panic, which
// the file made, reached the caller as one of its key. It is malformed
// input, said before any key is asked.
func TestOAEPWithNoHashIsMalformed(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: pdftest.TextPage("A page")})
	enc := b.Add(fmt.Sprintf("<< /Filter /Adobe.PubSec /SubFilter /adbe.pkcs7.s4 /V 2 /Length 128 /Recipients [<%s>] >>", hex.EncodeToString(oaepEnvelope(key.PublicKey.Size()))))
	b.Trailer += fmt.Sprintf(" /ID [<00> <00>] /Encrypt %d 0 R", enc)
	data := b.Bytes()
	for name, k := range map[string]crypto.Decrypter{"a key of this process": key, "a key held elsewhere": hashingKey{key}} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: the panic %v reached the caller", name, r)
				}
			}()
			f, err := gofastpdf.OpenBytes(data, &gofastcore.Options{Keys: []crypto.Decrypter{k}})
			if f != nil || !errors.Is(err, gofastcore.ErrMalformed) {
				t.Errorf("%s: opened %v, error %v; want malformed input", name, f != nil, err)
			}
		}()
	}
}
