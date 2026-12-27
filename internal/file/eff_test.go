// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"crypto"
	"crypto/rsa"
	"errors"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The crypt filter of embedded file streams (/EFF, ISO 32000-1, 7.6.1,
// Table 20): the filter of the streams of attached files that name none
// of their own, /StmF when the encryption dictionary has no /EFF. The
// streams of attached files are those read by DecodeAttached, which the
// document reads through the /EF of a file specification.

// effStream adds to the file of doc an embedded file stream, encrypted with kind, with
// the entries extra in its dictionary, and returns its object number.
func effStream(doc *encDoc, b *pdftest.Builder, kind cipherKind, extra, data string) int {
	n := b.Reserve()
	b.Set(n, pdftest.Stream("/Type /EmbeddedFile "+extra, doc.seal(kind, n, data)))
	return n
}

func TestEmbeddedFileCryptFilter(t *testing.T) {
	decodes := func(t *testing.T, f *File, num int, want string) {
		t.Helper()
		got, _, err := f.DecodeAttached(f.Object(int64(num)), nil, 0)
		if err != nil || string(got) != want {
			t.Errorf("object %d: %q, %v; want %q", num, got, err, want)
		}
	}
	t.Run("only the attached files are encrypted", func(t *testing.T) {
		doc := newEncDoc(stdCF, "Identity", "Identity", true)
		doc.dict += " /EFF /StdCF"
		var file, own, clear int
		f := doc.build(t, cipherNone, cipherNone, func(b *pdftest.Builder) {
			file = effStream(doc, b, cipherAESV2, "", "the attached file")
			own = effStream(doc, b, cipherNone, "/Filter /Crypt /DecodeParms << /Name /Identity >>", "names Identity itself")
			clear = b.Reserve()
			b.Set(clear, pdftest.Stream("/Type /Other", "another stream"))
		})
		decodes(t, f, file, "the attached file")
		decodes(t, f, own, "names Identity itself")
		if got, err := f.Decode(f.Object(int64(clear)), nil, 0); err != nil || string(got) != "another stream" {
			t.Errorf("a stream that is no attached file: %q, %v", got, err)
		}
		if got := content(t, f, 0); got != "the content stream" {
			t.Errorf("content %q", got)
		}
		if got, want := f.Decrypted(), "AES-128 for its attached files only; its other streams and its strings are not encrypted"; !strings.Contains(got, want) {
			t.Errorf("Decrypted() = %q; want it to say %q", got, want)
		}
		if strings.Contains(f.Decrypted(), "no cipher") {
			t.Errorf("Decrypted() = %q names no cipher for a file that has one", f.Decrypted())
		}
	})
	t.Run("the attached files are left in the clear", func(t *testing.T) {
		doc := newEncDoc(stdCF, "StdCF", "StdCF", true)
		doc.dict += " /EFF /Identity"
		var file, own int
		f := doc.build(t, cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			file = effStream(doc, b, cipherNone, "", "an attached file of 29 bytes..")
			own = effStream(doc, b, cipherAESV2, "/Filter /Crypt /DecodeParms << /Name /StdCF >>", "names the filter itself")
		})
		decodes(t, f, file, "an attached file of 29 bytes..")
		decodes(t, f, own, "names the filter itself")
		if got, want := f.Decrypted(), "AES-128; its attached files are not encrypted"; !strings.Contains(got, want) {
			t.Errorf("Decrypted() = %q; want it to say %q", got, want)
		}
	})
	t.Run("a filter of their own", func(t *testing.T) {
		cf := stdCF + " /Alt << /CFM /V2 /Length 16 >>"
		doc := newEncDoc(cf, "StdCF", "StdCF", true)
		doc.dict += " /EFF /Alt"
		var file int
		f := doc.build(t, cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			file = effStream(doc, b, cipherRC4, "", "with the other filter")
		})
		decodes(t, f, file, "with the other filter")
		if got, want := f.Decrypted(), "AES-128, and RC4 with a 128-bit key for its attached files"; !strings.Contains(got, want) {
			t.Errorf("Decrypted() = %q; want it to say %q", got, want)
		}
	})
	t.Run("no /EFF: as other streams", func(t *testing.T) {
		doc := newEncDoc(stdCF, "StdCF", "StdCF", true)
		var file int
		f := doc.build(t, cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			file = effStream(doc, b, cipherAESV2, "", "the attached file")
		})
		decodes(t, f, file, "the attached file")
		if got := f.Decrypted(); !strings.HasSuffix(got, "revision 4, AES-128; opened with the empty user password") {
			t.Errorf("Decrypted() = %q", got)
		}
	})
	t.Run("/EFF names a filter that is not there", func(t *testing.T) {
		doc := newEncDoc(stdCF, "StdCF", "StdCF", true)
		doc.dict += " /EFF /Nope"
		var file int
		f := doc.build(t, cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
			file = effStream(doc, b, cipherAESV2, "", "the attached file")
		})
		if got := content(t, f, 0); got != "the content stream" {
			t.Errorf("content %q", got)
		}
		if got, _, err := f.DecodeAttached(f.Object(int64(file)), nil, 0); !errors.Is(err, gofastcore.ErrUnsupported) || len(got) != 0 {
			t.Errorf("%q, error %v; want nothing and ErrUnsupported", got, err)
		}
	})
}

// noPassword makes the file of doc one that the empty password does not
// open: its /U is that of another password.
func noPassword(doc *encDoc) {
	i := strings.Index(doc.dict, "/U <") + len("/U <")
	doc.dict = doc.dict[:i] + "ffffffff" + doc.dict[i+8:]
}

// A file that encrypts only its attached files, and that no password
// opens, is read: all of it but those files is in the clear. Each of
// them is refused with the error that the file would have had.
func TestAttachedFilesOnlyAndNoPassword(t *testing.T) {
	doc := newEncDoc(stdCF, "Identity", "Identity", true)
	doc.dict += " /EFF /StdCF"
	noPassword(doc)
	var file, own, clear int
	data := doc.layout(cipherNone, cipherNone, func(b *pdftest.Builder) {
		file = effStream(doc, b, cipherAESV2, "", "the attached file")
		own = b.Reserve()
		b.Set(own, pdftest.Stream("/Filter /Crypt /DecodeParms << /Name /StdCF >>", doc.seal(cipherAESV2, own, "names the filter itself")))
		clear = effStream(doc, b, cipherNone, "/Filter /Crypt /DecodeParms << /Name /Identity >>", "names Identity itself")
	})
	for password, want := range map[string]error{"": gofastcore.ErrPasswordRequired, "guess": gofastcore.ErrWrongPassword} {
		f, err := OpenPassword(data, Limits{}, password)
		if err != nil {
			t.Fatalf("password %q: %v; the file is to be read", password, err)
		}
		if got := content(t, f, 0); got != "the content stream" {
			t.Errorf("password %q: content %q", password, got)
		}
		if got := string(f.Info().Get("Title").Data); got != "the title" {
			t.Errorf("password %q: title %q", password, got)
		}
		if !errors.Is(f.Locked(), want) {
			t.Errorf("password %q: Locked() = %v; want %v", password, f.Locked(), want)
		}
		if f.Decrypted() != "" || !f.HasEncryption() {
			t.Errorf("password %q: Decrypted() = %q, HasEncryption() = %v; nothing was decrypted of a file that is encrypted", password, f.Decrypted(), f.HasEncryption())
		}
		for _, num := range []int{file, own} {
			stm := f.Object(int64(num))
			if got, _, err := f.DecodeAttached(stm, nil, 0); !errors.Is(err, want) || len(got) != 0 {
				t.Errorf("password %q, object %d: %q, %v; want nothing and %v", password, num, got, err, want)
			}
			if !errors.Is(f.UnopenedAttached(stm), want) {
				t.Errorf("password %q, object %d: Unopened() = %v", password, num, f.UnopenedAttached(stm))
			}
		}
		stm := f.Object(int64(clear))
		if got, _, err := f.DecodeAttached(stm, nil, 0); err != nil || string(got) != "names Identity itself" || f.UnopenedAttached(stm) != nil {
			t.Errorf("password %q: a stream left in the clear: %q, %v, Unopened() = %v", password, got, err, f.UnopenedAttached(stm))
		}
	}

	// A file whose streams or strings are encrypted is refused, as ever.
	for _, c := range [][2]string{{"StdCF", "Identity"}, {"Identity", "StdCF"}} {
		doc := newEncDoc(stdCF, c[0], c[1], true)
		doc.dict += " /EFF /Identity"
		noPassword(doc)
		if _, err := Open(doc.layout(cipherNone, cipherNone, nil), Limits{}); !errors.Is(err, gofastcore.ErrPasswordRequired) {
			t.Errorf("/StmF /%s /StrF /%s: %v; want ErrPasswordRequired", c[0], c[1], err)
		}
	}
}

// The same for a file encrypted for a certificate: /EFF names the crypt
// filter that holds the envelopes when /StmF and /StrF are Identity.
func TestPublicKeyAttachedFilesOnly(t *testing.T) {
	keys := rsaKeys(t)
	mine, theirs := keys[0], keys[1]
	doc := pubsecDoc(t, pubsecSpec{sub: "s5", v: 4, cfm: "AESV2", encryptMetadata: true, recipients: []*rsa.PublicKey{&mine.PublicKey}})
	doc.dict = strings.Replace(doc.dict, "/StmF /DefaultCryptFilter /StrF /DefaultCryptFilter", "/StmF /Identity /StrF /Identity /EFF /DefaultCryptFilter", 1)
	// The attached file, one that does not say /Type /EmbeddedFile, which
	// is optional, and a stream that says so and is reached in another
	// way: it is not encrypted, as the streams of the file are not.
	var file, untyped, plain int
	data := doc.layout(cipherNone, cipherNone, func(b *pdftest.Builder) {
		file = effStream(doc, b, cipherAESV2, "", "the attached file")
		untyped = b.Reserve()
		b.Set(untyped, pdftest.Stream("", doc.seal(cipherAESV2, untyped, "the attached file")))
		plain = effStream(doc, b, cipherNone, "", "a stream that is no attached file")
	})

	f, err := OpenKeys(data, Limits{}, "", []crypto.Decrypter{mine})
	if err != nil {
		t.Fatalf("with the key: %v", err)
	}
	for _, num := range []int{file, untyped} {
		if got, _, err := f.DecodeAttached(f.Object(int64(num)), nil, 0); err != nil || string(got) != "the attached file" {
			t.Errorf("with the key, object %d: %q, %v", num, got, err)
		}
	}
	if got, err := f.Decode(f.Object(int64(plain)), nil, 0); err != nil || string(got) != "a stream that is no attached file" {
		t.Errorf("with the key, a stream reached in another way: %q, %v", got, err)
	}
	if got, want := f.Decrypted(), "AES-128 for its attached files only"; !strings.Contains(got, want) {
		t.Errorf("Decrypted() = %q; want it to say %q", got, want)
	}

	for _, keys := range [][]crypto.Decrypter{nil, {theirs}} {
		f, err := OpenKeys(data, Limits{}, "", keys)
		if err != nil {
			t.Fatalf("%d keys: %v; the file is to be read", len(keys), err)
		}
		if got := content(t, f, 0); got != "the content stream" {
			t.Errorf("%d keys: content %q", len(keys), got)
		}
		if got, _, err := f.DecodeAttached(f.Object(int64(untyped)), nil, 0); !errors.Is(err, gofastcore.ErrKeyRequired) || len(got) != 0 {
			t.Errorf("%d keys, with no /Type: %q, %v; want nothing and ErrKeyRequired", len(keys), got, err)
		}
		if got, err := f.Decode(f.Object(int64(plain)), nil, 0); err != nil || string(got) != "a stream that is no attached file" {
			t.Errorf("%d keys, a stream reached in another way: %q, %v", len(keys), got, err)
		}
		stm := f.Object(int64(file))
		if got, _, err := f.DecodeAttached(stm, nil, 0); !errors.Is(err, gofastcore.ErrKeyRequired) || len(got) != 0 {
			t.Errorf("%d keys: %q, %v; want nothing and ErrKeyRequired", len(keys), got, err)
		}
		if !errors.Is(f.Locked(), gofastcore.ErrKeyRequired) || !errors.Is(f.UnopenedAttached(stm), gofastcore.ErrKeyRequired) || f.Decrypted() != "" {
			t.Errorf("%d keys: Locked() = %v, Unopened() = %v, Decrypted() = %q", len(keys), f.Locked(), f.UnopenedAttached(stm), f.Decrypted())
		}
	}

	// Attached files for other recipients than the rest of the file:
	// the rest is read, and they are not decrypted with its key.
	other := pubsecDoc(t, pubsecSpec{sub: "s5", v: 4, cfm: "AESV2", encryptMetadata: true, recipients: []*rsa.PublicKey{&theirs.PublicKey}})
	theirFilter := other.dict[strings.Index(other.dict, "/DefaultCryptFilter <<")+len("/DefaultCryptFilter "):]
	theirFilter = theirFilter[:strings.Index(theirFilter, ">> >>")+2]
	doc = pubsecDoc(t, pubsecSpec{sub: "s5", v: 4, cfm: "AESV2", encryptMetadata: true, recipients: []*rsa.PublicKey{&mine.PublicKey}})
	doc.dict = strings.Replace(doc.dict, "/CF << ", "/CF << /Theirs "+theirFilter+" ", 1) + " /EFF /Theirs"
	doc.keys = []crypto.Decrypter{mine}
	f = doc.build(t, cipherAESV2, cipherAESV2, func(b *pdftest.Builder) {
		file = effStream(other, b, cipherAESV2, "", "the attached file")
	})
	if got := content(t, f, 0); got != "the content stream" {
		t.Errorf("other recipients: content %q", got)
	}
	if got, _, err := f.DecodeAttached(f.Object(int64(file)), nil, 0); !errors.Is(err, gofastcore.ErrUnsupported) || len(got) != 0 {
		t.Errorf("other recipients: %q, %v; want nothing and ErrUnsupported", got, err)
	}
}

// Whether a stream is that of an attached file is decided by how it is
// reached (DecodeAttached, through /EF) and not by its /Type, which is
// optional and is the stream's own word. Deciding by /Type handed the
// ciphertext of an attached file without it on as the file, and would
// read without decryption a content stream that says /Type
// /EmbeddedFile in a file whose /EFF is Identity.
func TestAttachedIsHowTheStreamIsReached(t *testing.T) {
	// Only the attached files are encrypted, and the other way round.
	for _, c := range []struct {
		name          string
		stmF, eff     string
		stm, attached cipherKind
	}{
		{"only the attached files are encrypted", "Identity", "StdCF", cipherNone, cipherAESV2},
		{"the attached files are left in the clear", "StdCF", "Identity", cipherAESV2, cipherNone},
	} {
		for _, typed := range []bool{true, false} {
			doc := newEncDoc(stdCF, c.stmF, c.stmF, true)
			doc.dict += " /EFF /" + c.eff
			kind := ""
			if typed {
				kind = "/Type /EmbeddedFile"
			}
			var file, other int
			f := doc.build(t, c.stm, c.stm, func(b *pdftest.Builder) {
				// An attached file, and a stream that is none, each with
				// the /Type or without it.
				file = b.Reserve()
				b.Set(file, pdftest.Stream(kind, doc.seal(c.attached, file, "the attached file, of some length")))
				other = b.Reserve()
				b.Set(other, pdftest.Stream(kind, doc.seal(c.stm, other, "a stream that is no attached file")))
			})
			if got, _, err := f.DecodeAttached(f.Object(int64(file)), nil, 0); err != nil || string(got) != "the attached file, of some length" {
				t.Errorf("%s, /Type %v: the attached file: %q, %v", c.name, typed, got, err)
			}
			if got, err := f.Decode(f.Object(int64(other)), nil, 0); err != nil || string(got) != "a stream that is no attached file" {
				t.Errorf("%s, /Type %v: a stream reached in another way: %q, %v", c.name, typed, got, err)
			}

			// With no password: the attached file is not opened, whatever
			// its /Type, and the other stream is read where streams are
			// not encrypted.
			if c.stm != cipherNone {
				continue
			}
			doc = newEncDoc(stdCF, c.stmF, c.stmF, true)
			doc.dict += " /EFF /" + c.eff
			noPassword(doc)
			f, err := Open(doc.layout(c.stm, c.stm, func(b *pdftest.Builder) {
				file = b.Reserve()
				b.Set(file, pdftest.Stream(kind, doc.seal(c.attached, file, "the attached file, of some length")))
				other = b.Reserve()
				b.Set(other, pdftest.Stream(kind, "a stream that is no attached file"))
			}), Limits{})
			if err != nil {
				t.Fatalf("%s, /Type %v, no password: %v", c.name, typed, err)
			}
			stm := f.Object(int64(file))
			if got, _, err := f.DecodeAttached(stm, nil, 0); !errors.Is(err, gofastcore.ErrPasswordRequired) || len(got) != 0 {
				t.Errorf("%s, /Type %v, no password: the attached file: %q, %v; want nothing and ErrPasswordRequired", c.name, typed, got, err)
			}
			if !errors.Is(f.UnopenedAttached(stm), gofastcore.ErrPasswordRequired) {
				t.Errorf("%s, /Type %v, no password: UnopenedAttached() = %v", c.name, typed, f.UnopenedAttached(stm))
			}
			if got, err := f.Decode(f.Object(int64(other)), nil, 0); err != nil || string(got) != "a stream that is no attached file" {
				t.Errorf("%s, /Type %v, no password: a stream reached in another way: %q, %v", c.name, typed, got, err)
			}
		}
	}
}
