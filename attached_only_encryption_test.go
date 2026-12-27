// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// A file can encrypt its attached files and nothing else: /StmF and
// /StrF are Identity, and /EFF names the crypt filter of the embedded
// file streams that name none themselves (ISO 32000-1, 7.6.1, Table 20;
// 7.6.3.1 says such a file has one password for user and owner). /EFF
// was not read. Such a file was refused for its password though all of
// it but the attached files is in the clear; with the key, an attached
// file was handed on still encrypted; and one that /EFF leaves in the
// clear, in a file that encrypts its streams, was decrypted, and failed.

var effPadding = []byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41, 0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80, 0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

// effFile is a file of version 4, revision 4, AES-128, with one page
// and one attached file, note.txt. user is its user password; stmF,
// strF and eff are the names of its encryption dictionary (eff "" for
// no /EFF); the attached file is written encrypted if sealed, with the
// entries own in its dictionary.
func effFile(user, stmF, strF, eff string, sealed bool, own string) []byte {
	return effFileOf(user, stmF, strF, eff, sealed, "/Type /EmbeddedFile "+own, "")
}

// effFileOf is effFile with the whole dictionary of the attached file's
// stream but its /Length, and that of the content stream: own, which
// has the /Type of an embedded file stream or leaves it out, as the
// format allows (ISO 32000-1, Table 45), and contentDict.
func effFileOf(user, stmF, strF, eff string, sealed bool, own, contentDict string) []byte {
	return effFileMeta(user, stmF, strF, eff, sealed, own, contentDict, false)
}

// effFileMeta is effFileOf, with /EncryptMetadata false in its
// encryption dictionary if clearMetadata, and a metadata stream that
// its catalog names, written in the clear then.
func effFileMeta(user, stmF, strF, eff string, sealed bool, own, contentDict string, clearMetadata bool) []byte {
	pad := func(pw string) []byte { return append([]byte(pw), effPadding...)[:32] }
	rc4Rounds := func(key, data []byte) []byte {
		out := append([]byte(nil), data...)
		for i := range 20 {
			round := make([]byte, len(key))
			for k := range key {
				round[k] = key[k] ^ byte(i)
			}
			c, _ := rc4.NewCipher(round)
			c.XORKeyStream(out, out)
		}
		return out
	}
	id := []byte("0123456789abcdef")
	p := uint32(0xFFFFF8C4)
	// /O (Algorithm 3), the file key (Algorithm 2) and /U (Algorithm 5).
	sum := md5.Sum(pad("the owner"))
	ownerKey := sum[:]
	for range 50 {
		sum = md5.Sum(ownerKey)
		ownerKey = sum[:]
	}
	o := rc4Rounds(ownerKey, pad(user))
	h := md5.New()
	h.Write(pad(user))
	h.Write(o)
	h.Write([]byte{byte(p), byte(p >> 8), byte(p >> 16), byte(p >> 24)})
	h.Write(id)
	if clearMetadata {
		h.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF}) // Algorithm 2, step f
	}
	key := h.Sum(nil)
	for range 50 {
		sum = md5.Sum(key[:16])
		key = sum[:]
	}
	h = md5.New()
	h.Write(effPadding)
	h.Write(id)
	u := append(rc4Rounds(key, h.Sum(nil)), make([]byte, 16)...)
	seal := func(obj int, data string) string {
		h := md5.New()
		h.Write(key)
		h.Write([]byte{byte(obj), byte(obj >> 8), byte(obj >> 16), 0, 0})
		h.Write([]byte("sAlT"))
		block, _ := aes.NewCipher(h.Sum(nil)[:16])
		n := 16 - len(data)%16
		plain := append([]byte(data), bytes.Repeat([]byte{byte(n)}, n)...)
		iv := []byte("an iv, 16 bytes.")
		out := make([]byte, len(plain))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, plain)
		return string(iv) + string(out)
	}

	b := pdftest.New()
	catalog, pages, font, content, page, spec, file, enc := b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve()
	b.Root = catalog
	metadata := ""
	if clearMetadata {
		meta := b.Reserve()
		b.Set(meta, pdftest.Stream("/Type /Metadata /Subtype /XML", effPacket))
		metadata = fmt.Sprintf(" /Metadata %d 0 R", meta)
	}
	b.Set(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /Names << /EmbeddedFiles << /Names [<6e6f7465> %d 0 R] >> >>%s >>", pages, spec, metadata))
	b.Set(pages, fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R] /Count 1 >>", page))
	b.Set(font, pdftest.FontHelvetica)
	text := "BT /F1 12 Tf 72 720 Td (The body of the file) Tj ET"
	if stmF != "Identity" {
		text = seal(content, text)
	}
	b.Set(content, pdftest.Stream(contentDict, text))
	b.Set(page, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", pages, font, content))
	b.Set(spec, fmt.Sprintf("<< /Type /Filespec /F <6e6f74652e747874> /EF << /F %d 0 R >> >>", file))
	attached := effAttached
	if sealed {
		attached = seal(file, attached)
	}
	b.Set(file, pdftest.Stream(own+" /Subtype /text#2Fplain", attached))
	if eff != "" {
		eff = " /EFF /" + eff
	}
	if clearMetadata {
		eff += " /EncryptMetadata false"
	}
	b.Set(enc, fmt.Sprintf("<< /Filter /Standard /V 4 /R 4 /Length 128 /P -1852 /O <%x> /U <%x> /CF << /StdCF << /Type /CryptFilter /CFM /AESV2 /Length 16 /AuthEvent /DocOpen >> >> /StmF /%s /StrF /%s%s >>",
		o, u, stmF, strF, eff))
	b.Trailer = fmt.Sprintf("/ID [<%x> <%x>] /Encrypt %d 0 R", id, id, enc)
	return b.Bytes()
}

const effAttached = "The attached file, in its own words.\n"

// effPacket is the metadata packet of effFileMeta.
const effPacket = `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title><rdf:Alt><rdf:li xml:lang="x-default">A title left in the clear</rdf:li></rdf:Alt></dc:title></rdf:Description></rdf:RDF></x:xmpmeta>`

// effRead reads data, and returns the document, the bytes handed to the
// extractor of its attached files, and the error.
func effRead(data []byte, password string) (*gofastcore.Document, [][]byte, error) {
	var got [][]byte
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		buf := make([]byte, size)
		if _, err := r.ReadAt(buf, 0); err != nil && err != io.EOF {
			return nil, err
		}
		got = append(got, buf)
		return gofastcore.New("text"), nil
	}
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Child: child, Password: password})
	return doc, got, err
}

func effWarning(doc *gofastcore.Document, code string) string {
	for _, w := range doc.Warnings {
		if w.Code == code {
			return w.Message
		}
	}
	return ""
}

func TestAttachedFilesOnlyEncrypted(t *testing.T) {
	body := func(t *testing.T, doc *gofastcore.Document) {
		t.Helper()
		if len(doc.Parts) != 1 || !strings.Contains(pageText(&doc.Parts[0]), "The body of the file") {
			t.Errorf("the body of the file is not read: %d parts", len(doc.Parts))
		}
		if !doc.Metadata.Encrypted {
			t.Error("Metadata.Encrypted is not set for a file with encrypted attached files")
		}
	}
	// Whatever is handed on is the file as it was attached: never its
	// ciphertext.
	plain := func(t *testing.T, got [][]byte) {
		t.Helper()
		if len(got) != 1 || string(got[0]) != effAttached {
			t.Errorf("the attached file was handed on as %q; want it once, as it was attached", got)
		}
	}

	t.Run("no password and a wrong one", func(t *testing.T) {
		data := effFile("the user", "Identity", "Identity", "StdCF", true, "")
		for password, want := range map[string]string{"": "password required", "a guess": "wrong password"} {
			doc, got, err := effRead(data, password)
			if err != nil {
				t.Fatalf("password %q: %v; the body is in the clear and is to be read", password, err)
			}
			body(t, doc)
			if len(got) != 0 {
				t.Errorf("password %q: an attached file that was not decrypted was handed on: %q", password, got)
			}
			if len(doc.Children) != 1 {
				t.Fatalf("password %q: %d children; want the attached file listed", password, len(doc.Children))
			}
			c := doc.Children[0]
			if c.Source.Name != "note.txt" || len(c.Parts) != 0 || len(c.Warnings) != 1 ||
				c.Warnings[0].Code != gofastcore.WarnChildEncrypted || c.Warnings[0].Severity != gofastcore.SeverityError ||
				!strings.Contains(c.Warnings[0].Message, want) {
				t.Errorf("password %q: child %q, %d parts, warnings %v; want note.txt, no part and child.encrypted (error) that says %q",
					password, c.Source.Name, len(c.Parts), c.Warnings, want)
			}
			// The document says so itself, for a reader that looks at no
			// attached file.
			said := effWarning(doc, gofastcore.WarnInputUnreadContent)
			if !strings.Contains(said, "the file is encrypted and was not opened") || !strings.Contains(said, want) ||
				!strings.Contains(said, "its attached files are encrypted and were not opened (1 attached files)") {
				t.Errorf("password %q: input.unread_content %q; want it to say that the file was not opened, why, and for how many attached files", password, said)
			}
			// Nothing was decrypted, and the document does not say that
			// something was.
			if msg := effWarning(doc, gofastcore.WarnInputDecrypted); msg != "" {
				t.Errorf("password %q: input.decrypted %q for a file of which nothing was decrypted", password, msg)
			}
		}
		// A file that is opened and not made a document of says it too,
		// before its attached files are gone through: with no count.
		opened, err := gofastpdf.OpenBytes(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		said := ""
		for _, w := range opened.Warnings() {
			if w.Code == gofastcore.WarnInputUnreadContent {
				said = w.Message
			}
		}
		opened.Close()
		if !strings.HasSuffix(said, "its attached files are encrypted and were not opened") {
			t.Errorf("File.Warnings: input.unread_content %q", said)
		}
		// Without an extractor for the attached files it is said too.
		doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil || len(doc.Children) != 1 || doc.Children[0].Warnings[0].Code != gofastcore.WarnChildEncrypted {
			t.Errorf("with no child extractor: %v, %v", err, doc)
		}
	})
	t.Run("the password", func(t *testing.T) {
		data := effFile("the user", "Identity", "Identity", "StdCF", true, "")
		for _, password := range []string{"the user", "the owner"} {
			if d, _, err := effRead(data, password); err == nil && effWarning(d, gofastcore.WarnInputUnreadContent) != "" {
				t.Errorf("password %q: %q for a file that was opened", password, effWarning(d, gofastcore.WarnInputUnreadContent))
			}
			doc, got, err := effRead(data, password)
			if err != nil {
				t.Fatal(err)
			}
			body(t, doc)
			plain(t, got)
			msg := effWarning(doc, gofastcore.WarnInputDecrypted)
			if !strings.Contains(msg, "AES-128 for its attached files only") || strings.Contains(msg, "no cipher") {
				t.Errorf("input.decrypted %q; want the cipher of the attached files named", msg)
			}
		}
	})
	t.Run("the empty user password", func(t *testing.T) {
		doc, got, err := effRead(effFile("", "Identity", "Identity", "StdCF", true, ""), "")
		if err != nil {
			t.Fatal(err)
		}
		body(t, doc)
		plain(t, got)
	})
	t.Run("attached files left in the clear", func(t *testing.T) {
		doc, got, err := effRead(effFile("", "StdCF", "Identity", "Identity", false, ""), "")
		if err != nil {
			t.Fatal(err)
		}
		body(t, doc)
		plain(t, got)
		if msg := effWarning(doc, gofastcore.WarnInputDecrypted); !strings.Contains(msg, "its attached files are not encrypted") {
			t.Errorf("input.decrypted %q", msg)
		}
	})
	t.Run("no /EFF, and a crypt filter of the file's own", func(t *testing.T) {
		for _, data := range [][]byte{
			effFile("", "StdCF", "Identity", "", true, ""),
			effFile("", "Identity", "Identity", "StdCF", true, "/Filter /Crypt /DecodeParms << /Name /StdCF >>"),
			effFile("", "StdCF", "Identity", "StdCF", false, "/Filter /Crypt /DecodeParms << /Name /Identity >>"),
		} {
			doc, got, err := effRead(data, "")
			if err != nil {
				t.Fatal(err)
			}
			body(t, doc)
			plain(t, got)
		}
	})
	t.Run("a file whose streams are encrypted is refused", func(t *testing.T) {
		_, _, err := effRead(effFile("the user", "StdCF", "Identity", "Identity", false, ""), "")
		if !errors.Is(err, gofastcore.ErrPasswordRequired) {
			t.Errorf("%v; want ErrPasswordRequired", err)
		}
	})
}

// Which stream is an attached file's is decided by how it is reached,
// through the /EF of a file specification, and not by the /Type of the
// stream, which is optional and the stream's own word. Decided by
// /Type, an attached file without it was handed on as its ciphertext,
// with no warning when no password was given, and with input.decrypted
// saying that the attached files are decrypted when one was; and a
// content stream that says /Type /EmbeddedFile, in a file that leaves
// its attached files in the clear, would be read without decryption.
func TestAttachedFileIsWhatEFNames(t *testing.T) {
	// /Type /XRef: what a cross-reference stream says, which is not
	// encrypted. It is one by the cross-reference data being read from
	// it, and not by saying so.
	for _, own := range []string{"/Type /EmbeddedFile", "", "/Type /Other", "/Type /XRef"} {
		// Only the attached files are encrypted.
		data := effFileOf("the user", "Identity", "Identity", "StdCF", true, own, "")
		for _, password := range []string{"", "a guess"} {
			doc, got, err := effRead(data, password)
			if err != nil {
				t.Fatalf("%q, password %q: %v", own, password, err)
			}
			if len(got) != 0 {
				t.Errorf("%q, password %q: handed on %q of an attached file that was not decrypted", own, password, got)
			}
			if len(doc.Children) != 1 || len(doc.Children[0].Warnings) != 1 || doc.Children[0].Warnings[0].Code != gofastcore.WarnChildEncrypted {
				t.Errorf("%q, password %q: the attached file is not listed with child.encrypted: %+v", own, password, doc.Children)
			}
		}
		doc, got, err := effRead(data, "the user")
		if err != nil || len(got) != 1 || string(got[0]) != effAttached {
			t.Errorf("%q, the password: %v, handed on %q; want the file as it was attached", own, err, got)
		}
		if err == nil && !strings.Contains(pageText(&doc.Parts[0]), "The body of the file") {
			t.Errorf("%q, the password: the body is not read", own)
		}

		// The attached files are left in the clear, and all else is
		// encrypted: the content stream too, whatever it says it is.
		for _, contentDict := range []string{"", "/Type /EmbeddedFile", "/Type /XRef"} {
			data := effFileOf("the user", "StdCF", "StdCF", "Identity", false, own, contentDict)
			if _, _, err := effRead(data, ""); !errors.Is(err, gofastcore.ErrPasswordRequired) {
				t.Errorf("%q, content stream %q, no password: %v; want ErrPasswordRequired", own, contentDict, err)
			}
			doc, got, err := effRead(data, "the user")
			if err != nil {
				t.Fatalf("%q, content stream %q: %v", own, contentDict, err)
			}
			if !strings.Contains(pageText(&doc.Parts[0]), "The body of the file") {
				t.Errorf("%q, content stream %q: the content stream is not decrypted: %q", own, contentDict, pageText(&doc.Parts[0]))
			}
			if len(got) != 1 || string(got[0]) != effAttached {
				t.Errorf("%q, content stream %q: handed on %q; want the file as it was attached", own, contentDict, got)
			}
		}
	}
}

// A file that encrypts only its attached files can still encrypt a
// stream that names a crypt filter of its own (ISO 32000-1, 7.6.5): a
// content stream, here. With no password that stream is not read. The
// document said all the same that the pages of the file "are not
// encrypted and were read". It says what the encryption dictionary
// says, with the exception, and the page says that its content was not
// read.
func TestLockedFileWithAStreamEncryptedByItself(t *testing.T) {
	data := effFileOf("secret", "Identity", "Identity", "StdCF", true, "/Type /EmbeddedFile", "/Filter /Crypt /DecodeParms << /Name /StdCF >>")
	doc, _, err := effRead(data, "")
	if err != nil {
		t.Fatal(err)
	}
	said := effWarning(doc, gofastcore.WarnInputUnreadContent)
	if strings.Contains(said, "are not encrypted and were read") || strings.Contains(said, "its pages") {
		t.Errorf("the document says %q of a file whose page was not read", said)
	}
	if !strings.Contains(said, "but for a stream that names a crypt filter of its own") || !strings.Contains(said, "such a stream was not") ||
		!strings.Contains(said, "its attached files are encrypted and were not opened (1 attached files)") {
		t.Errorf("the document says %q; want the exception of a stream with a crypt filter of its own", said)
	}
	if len(doc.Parts) != 1 {
		t.Fatalf("%d parts", len(doc.Parts))
	}
	text, why := "", ""
	for _, b := range doc.Parts[0].Blocks {
		text += b.Text
	}
	for _, w := range doc.Parts[0].Warnings {
		why += w.Message + "\n"
	}
	if text != "" || !strings.Contains(why, "the stream is encrypted and the file was not opened") {
		t.Errorf("the page has %q and says %q; want no text, and that its stream is encrypted and was not opened", text, why)
	}
	// With the password the page is read. (The stream is written in
	// the clear here, so what is decrypted of it is not its text: the
	// test is of what is said without the password.)
	if _, _, err := effRead(data, "secret"); err != nil {
		t.Errorf("with the password: %v", err)
	}
}

// /EncryptMetadata false leaves the metadata stream of the document in
// the clear: the stream that the catalog's /Metadata names (ISO
// 32000-1, 7.6.1). Which stream that is was decided by the stream's own
// /Type /Metadata, before how it was reached was looked at: an attached
// file that says so, in a file that encrypts its attached files, was
// handed on as its ciphertext, with the password and without it, with
// no child.encrypted, and the document counted no attached file as not
// opened. An attached file is what /EF names, whatever it says it is;
// and the packet of the catalog is still read as written.
func TestAttachedFileThatSaysItIsMetadata(t *testing.T) {
	for _, stmF := range []string{"Identity", "StdCF"} {
		for _, own := range []string{"/Type /Metadata", "/Type /Metadata /Subtype /XML"} {
			data := effFileMeta("the user", stmF, stmF, "StdCF", true, own, "", true)
			doc, got, err := effRead(data, "the user")
			if err != nil {
				t.Fatalf("StmF %s, %q: %v", stmF, own, err)
			}
			if len(got) != 1 || string(got[0]) != effAttached {
				t.Errorf("StmF %s, %q, the password: handed on %q; want the file as it was attached", stmF, own, got)
			}
			if !strings.Contains(pageText(&doc.Parts[0]), "The body of the file") {
				t.Errorf("StmF %s, %q: the body is not read", stmF, own)
			}
			// The metadata of the catalog is in the clear, and read.
			if doc.Metadata.Title != "A title left in the clear" {
				t.Errorf("StmF %s, %q: the title is %q; want that of the packet, which is not encrypted", stmF, own, doc.Metadata.Title)
			}
			if stmF != "Identity" {
				continue // not opened without its password
			}
			doc, got, err = effRead(data, "")
			if err != nil {
				t.Fatalf("StmF %s, %q, no password: %v", stmF, own, err)
			}
			if len(got) != 0 {
				t.Errorf("StmF %s, %q, no password: handed on %d bytes of an attached file that was not decrypted", stmF, own, len(got[0]))
			}
			if len(doc.Children) != 1 || len(doc.Children[0].Warnings) != 1 || doc.Children[0].Warnings[0].Code != gofastcore.WarnChildEncrypted {
				t.Errorf("StmF %s, %q, no password: the attached file is not listed with child.encrypted: %+v", stmF, own, doc.Children)
			}
			if said := effWarning(doc, gofastcore.WarnInputUnreadContent); !strings.Contains(said, "(1 attached files)") {
				t.Errorf("StmF %s, %q, no password: the document says %q; want 1 attached file not opened", stmF, own, said)
			}
			if doc.Metadata.Title != "A title left in the clear" {
				t.Errorf("StmF %s, %q, no password: the title is %q", stmF, own, doc.Metadata.Title)
			}
		}
	}
}
