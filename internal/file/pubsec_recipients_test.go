// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"encoding/asn1"
	"errors"
	"math/big"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// A recipient of an envelope whose RSA-OAEP parameters are malformed,
// or name a hash that is not supported, does not stop the others of the
// envelope from being tried: one such recipient locked every other out.
// When none opens the envelope, that is still the error.
func TestRecipientThatCannotBeTriedDoesNotStopTheOthers(t *testing.T) {
	key := rsaKeys(t)[0]
	seed := bytes.Repeat([]byte{7}, 24)
	noHash := []byte{0x30, 0x00}
	sha224 := mustMarshal(t, algorithmIdentifier{Algorithm: asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 4}})
	// with puts recipients with these hashes before the sound one, or in
	// the place of it.
	with := func(sound bool, hashes ...[]byte) []byte {
		var info contentInfo
		var env envelopedData
		if _, err := asn1.Unmarshal(makeEnvelope(t, &key.PublicKey, seed, envelopeSpec{oaep: true}), &info); err != nil {
			t.Fatal(err)
		}
		if _, err := asn1.Unmarshal(info.Content.Bytes, &env); err != nil {
			t.Fatal(err)
		}
		var list []keyTransRecipient
		for _, hash := range hashes {
			params := mustMarshal(t, struct{ Hash asn1.RawValue }{explicit(0, hash)})
			list = append(list, keyTransRecipient{
				Rid:       issuerAndSerial{Issuer: env.Recipients[0].Rid.Issuer, Serial: big.NewInt(8)},
				Algorithm: algorithmIdentifier{Algorithm: oidRSAOAEP, Parameters: asn1.RawValue{FullBytes: params}},
				Key:       make([]byte, key.Size()),
			})
		}
		if sound {
			list = append(list, env.Recipients[0])
		}
		// Written in this order: a SET is sorted when it is marshaled.
		var infos []byte
		for _, ri := range list {
			infos = append(infos, mustMarshal(t, ri)...)
		}
		return mustMarshal(t, contentInfo{ContentType: oidEnvelopedData, Content: explicit(0, mustMarshal(t, struct {
			Version    int
			Recipients asn1.RawValue
			Content    encryptedContentInfo
		}{0, asn1.RawValue{Tag: asn1.TagSet, IsCompound: true, Bytes: infos}, env.Content}))})
	}
	for _, c := range []struct {
		name  string
		sound bool
		first [][]byte
		want  error
	}{
		{"the sound one alone", true, nil, nil},
		{"after one with no hash", true, [][]byte{noHash}, nil},
		{"after one with SHA-224", true, [][]byte{sha224}, nil},
		{"after both", true, [][]byte{sha224, noHash}, nil},
		{"no hash", false, [][]byte{noHash}, gofastcore.ErrMalformed},
		{"SHA-224", false, [][]byte{sha224}, gofastcore.ErrUnsupported},
		{"no hash, SHA-224", false, [][]byte{noHash, sha224}, gofastcore.ErrMalformed},
		{"SHA-224, no hash", false, [][]byte{sha224, noHash}, gofastcore.ErrMalformed},
	} {
		got, err := openEnvelope(with(c.sound, c.first...), key)
		if !errors.Is(err, c.want) || c.sound && !bytes.Equal(got, seed) {
			t.Errorf("%s: %x, %v; want the seed and the error %v", c.name, got, err, c.want)
		}
	}
}
