// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// -images files, -spans and -emphasis, as every go-fast command has them.
func TestPicturesAndFormatting(t *testing.T) {
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	b.Add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "BT /F1 12 Tf 72 720 Td (A ) Tj /F2 12 Tf (word) Tj /F1 12 Tf ( and a link) Tj ET q 60 0 0 60 72 500 cm /Im Do Q",
		Resources: "/Font << /F1 5 0 R /F2 2 0 R >> /XObject << /Im 1 0 R >>",
		Extra:     "/Annots [<< /Type /Annot /Subtype /Link /Rect [142 715 162 735] /A << /S /URI /URI (https://example.org) >> >>]",
	})
	path := write(t, "a.pdf", b.Bytes())
	dir := filepath.Dir(path)

	// What -images data gives is what the file has to have.
	stdout, stderr, status := command(t, "-images", "data", path)
	if status != 0 {
		t.Fatal(stderr)
	}
	var picture []byte
	for _, block := range document(t, stdout).Parts[0].Blocks {
		if block.Image != nil {
			picture = block.Image.Data
		}
	}
	if !bytes.HasPrefix(picture, []byte("\x89PNG")) {
		t.Fatalf("no picture: %.20q", picture)
	}
	file := fmt.Sprintf("%x", sha256.Sum256(picture))[:32] + ".png"

	const text = "A **word** and a [link](<https://example.org>)\n\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, text + "<!-- image -->\n"},
		{[]string{"-emphasis=false"}, "A word and a [link](<https://example.org>)\n\n<!-- image -->\n"},
		{[]string{"-spans=false"}, "A word and a link\n\n<!-- image -->\n"},
		{[]string{"-images-dir", filepath.Join(dir, "p")}, "/p/" + file + ")\n"},
	} {
		stdout, stderr, status := command(t, append(c.args, "-format", "markdown", path)...)
		if status != 0 || !strings.HasSuffix(strings.TrimSpace(stdout), strings.TrimSpace(c.want)) {
			t.Errorf("%q: status %d, %q, %s", c.args, status, stdout, stderr)
		}
	}
	if _, stderr, status := command(t, "-format", "markdown", "-images", "files", "-o", filepath.Join(dir, "a report.md"), path); status != 0 {
		t.Fatal(stderr)
	}
	md, err := os.ReadFile(filepath.Join(dir, "a report.md"))
	if err != nil || strings.TrimSpace(string(md)) != text+"![](a%20report.images/"+file+")" {
		t.Errorf("%q, %v", md, err)
	}
	for _, d := range []string{"p", "a report.images"} {
		if b, err := os.ReadFile(filepath.Join(dir, d, file)); err != nil || !bytes.Equal(b, picture) {
			t.Errorf("%s: %d bytes, %v", d, len(b), err)
		}
	}
	if stdout, stderr, status := command(t, "-images-dir", filepath.Join(dir, "p"), path); status != 0 || !strings.Contains(stdout, file+`"`) || strings.Contains(stdout, `"data"`) {
		t.Errorf("JSON: status %d, %s%s", status, stdout, stderr)
	}
	// A command line that is wrong makes no folder.
	if _, _, status := command(t, "-images-dir", filepath.Join(dir, "none"), "-pages", "x", path); status != 2 {
		t.Errorf("status %d", status)
	}
	if _, err := os.Stat(filepath.Join(dir, "none")); err == nil {
		t.Error("a folder was made")
	}
	// A picture that cannot be saved fails its document, which is not written.
	if err := os.Symlink(filepath.Join(dir, "gone", "away"), filepath.Join(dir, "lost")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if stdout, stderr, status := command(t, "-format", "markdown", "-images-dir", filepath.Join(dir, "lost"), path); status != 1 || stdout != "" || !strings.Contains(stderr, "a picture cannot be saved") {
		t.Errorf("status %d, %q, %s", status, stdout, stderr)
	}
}
