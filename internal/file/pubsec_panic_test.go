// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"crypto"
	"crypto/rsa"
	"io"
	"testing"
)

// panickingKey is a private key of the caller that panics: in Public,
// or, with the public key of an envelope, in Decrypt.
type panickingKey struct {
	pub   *rsa.PublicKey
	value any
}

func (k panickingKey) Public() crypto.PublicKey {
	if k.pub == nil {
		panic(k.value)
	}
	return k.pub
}

func (k panickingKey) Decrypt(io.Reader, []byte, crypto.DecrypterOpts) ([]byte, error) {
	panic(k.value)
}

// A panic in a private key of the caller is marked as the caller's, with
// its value, so that the opening of a file does not make "malformed
// input" of it (CallerPanic).
func TestPanicOfACallersKeyIsMarked(t *testing.T) {
	mine := rsaKeys(t)[0]
	doc := pubsecDoc(t, pubsecSpec{sub: "s5", v: 4, cfm: "AESV2", encryptMetadata: true, recipients: []*rsa.PublicKey{&mine.PublicKey}})
	data := doc.layout(cipherAESV2, cipherAESV2, nil)
	type mark struct{ of string }
	for _, key := range []panickingKey{{value: mark{"Public"}}, {pub: &mine.PublicKey, value: mark{"Decrypt"}}} {
		func() {
			defer func() {
				r := recover()
				if c, ok := r.(CallerPanic); !ok || c.Value != key.value {
					t.Errorf("%v: recovered %#v; want the panic of the key, marked as the caller's", key.value, r)
				}
			}()
			f, err := OpenKeys(data, Limits{}, "", []crypto.Decrypter{key})
			t.Errorf("%v: opened %v, %v; want the panic of the key", key.value, f != nil, err)
		}()
	}
}
