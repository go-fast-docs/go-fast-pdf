// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// extractAll reads data with the default options, every image as a
// block, and checks the result against the contract of the document
// model.
func extractAll(data []byte) (*gofastcore.Document, error) {
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: 1})
	if err != nil {
		return nil, err
	}
	return doc, doc.Validate()
}

// macros are the texts of the scripts of doc's stored part.
func macros(doc *gofastcore.Document) (out []string) {
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredMacro {
				out = append(out, b.Text)
			}
		}
	}
	return out
}

// limitMessages are the messages of the document's limit.exceeded
// warnings.
func limitMessages(doc *gofastcore.Document) (out []string) {
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnLimitExceeded {
			out = append(out, w.Message)
		}
	}
	return out
}

// An action whose list of next actions names the same object more than
// once is looked at once: each such object doubled the walk at each of
// the 32 levels a chain may have, and a file of under a kilobyte did
// not end (PDF-R4).
func TestActionChainsAreWalkedOnce(t *testing.T) {
	cases := []struct {
		name  string
		build func(b *pdftest.Builder) (catalog, page string)
	}{
		{"names-itself-twice", func(b *pdftest.Builder) (string, string) {
			a := b.Reserve()
			b.Set(a, fmt.Sprintf("<< /S /JavaScript /JS (app.alert\\(1\\)) /Next [%d 0 R %d 0 R] >>", a, a))
			return fmt.Sprintf("/OpenAction %d 0 R", a), ""
		}},
		{"two-name-each-other", func(b *pdftest.Builder) (string, string) {
			a, c := b.Reserve(), b.Reserve()
			b.Set(a, fmt.Sprintf("<< /S /JavaScript /JS (app.alert\\(1\\)) /Next [%d 0 R %d 0 R] >>", c, c))
			b.Set(c, fmt.Sprintf("<< /S /GoToR /F (other.pdf) /D [0 /Fit] /Next [%d 0 R %d 0 R] >>", a, a))
			annot := b.Add(fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [0 0 10 10] /A %d 0 R >>", a))
			return "", fmt.Sprintf("/Annots [%d 0 R]", annot)
		}},
		{"list-of-its-own", func(b *pdftest.Builder) (string, string) {
			// The list is an object; the actions written in it name it.
			list := b.Reserve()
			b.Set(list, fmt.Sprintf("[<< /S /JavaScript /JS (app.alert\\(1\\)) /Next %d 0 R >> << /S /URI /URI (http://example.com/) /Next %d 0 R >>]", list, list))
			return fmt.Sprintf("/AA << /WC << /S /URI /URI (http://example.com/) /Next %d 0 R >> >>", list), ""
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := pdftest.New()
			catalog, page := c.build(b)
			pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: pdftest.TextPage("Hello."), Extra: page})
			if catalog != "" {
				b.Set(b.Root, strings.Replace(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", b.Root+1), " >>", " "+catalog+" >>", 1))
			}
			data := b.Bytes()
			err := pdftest.Isolated(t, "actions/"+c.name, 30*time.Second, func() error {
				pdftest.GuardMemory(512 << 20)
				var doc *gofastcore.Document
				var err error
				var d time.Duration
				measured(func() {
					start := time.Now()
					doc, err = extractAll(data)
					d = time.Since(start)
				})
				if err != nil {
					return err
				}
				if d > 5*time.Second {
					return fmt.Errorf("reading took %v", d)
				}
				if got := macros(doc); len(got) != 1 || got[0] != "app.alert(1)" {
					return fmt.Errorf("stored scripts %q, want the one script once", got)
				}
				if got := limitMessages(doc); len(got) != 0 {
					return fmt.Errorf("limit.exceeded %q, want none: nothing was cut", got)
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
}

// The bounds on a chain of actions say what they leave out: a chain of
// 40 actions is cut at its 33rd level, and a list of 40 next actions
// after its 32nd, with limit.exceeded and a count; they were cut
// without a word.
func TestActionChainCutIsReported(t *testing.T) {
	for _, c := range []struct {
		name, want string
		build      func(b *pdftest.Builder) int
	}{
		{"deep", "(1 actions)", func(b *pdftest.Builder) int {
			first := b.Reserve()
			prev := first
			for i := range 40 {
				next := b.Reserve()
				if i == 39 {
					b.Set(prev, "<< /S /JavaScript /JS (last\\(\\)) >>")
					break
				}
				b.Set(prev, fmt.Sprintf("<< /S /URI /URI (http://example.com/%d) /Next %d 0 R >>", i, next))
				prev = next
			}
			return first
		}},
		{"wide", "(8 actions)", func(b *pdftest.Builder) int {
			var list []string
			for i := range 40 {
				list = append(list, fmt.Sprintf("%d 0 R", b.Add(fmt.Sprintf("<< /S /URI /URI (http://example.com/%d) >>", i))))
			}
			return b.Add("<< /S /URI /URI (http://example.com/) /Next [" + strings.Join(list, " ") + "] >>")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := pdftest.New()
			first := c.build(b)
			pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: pdftest.TextPage("Hello.")})
			b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /OpenAction %d 0 R >>", b.Root+1, first))
			doc, err := extractAll(b.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got := limitMessages(doc)
			if len(got) != 1 || !strings.Contains(got[0], "past 32 levels of a chain of actions") || !strings.Contains(got[0], c.want) {
				t.Errorf("limit.exceeded %q, want one on chained actions with %s", got, c.want)
			}
		})
	}
}

// A list of kids that many fields name is read once, and each field is
// put on the walk once: every new field put the whole list on the
// stack again, and 50,000 fields naming one list took more than 2 GiB
// (PDF-R5). Nor is the list read again to tell whether a field has
// kids: past the cache of parsed objects, 100,000 fields parsed it
// again each. Both walks of the form are held: the one for its actions
// and the one for the values of fields that no page shows.
func TestSharedFieldKidsAreWalkedOnce(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("the time and the memory of one large form")
	}
	for _, fields := range []int{50_000, 100_000} {
		t.Run(fmt.Sprint(fields), func(t *testing.T) {
			b := pdftest.New()
			first := b.Reserve()
			kids := b.Reserve()
			var list strings.Builder
			list.WriteString("[")
			for i := range fields {
				n := first
				if i > 0 {
					n = b.Reserve()
				}
				b.Set(n, fmt.Sprintf("<< /T (f%d) /Kids %d 0 R >>", i, kids))
				fmt.Fprintf(&list, "%d 0 R ", n)
			}
			list.WriteString("]")
			b.Set(kids, list.String())
			pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: pdftest.TextPage("Hello.")})
			b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /AcroForm << /Fields [%d 0 R] >> >>", b.Root+1, first))
			data := b.Bytes()
			// The form has more fields than are looked at (65,536) when
			// it has 100,000, and says so.
			var want []string
			if fields > 1<<16 {
				want = []string{"the form has more than 65536 fields; the rest were not read"}
			}
			err := pdftest.Isolated(t, fmt.Sprint("fields/shared-kids/", fields), 60*time.Second, func() error {
				pdftest.GuardMemory(512 << 20)
				var doc *gofastcore.Document
				var err error
				var d time.Duration
				measured(func() {
					start := time.Now()
					doc, err = extractAll(data)
					d = time.Since(start)
				})
				if err != nil {
					return err
				}
				if d > 10*time.Second {
					return fmt.Errorf("reading took %v", d)
				}
				if got := limitMessages(doc); fmt.Sprint(got) != fmt.Sprint(want) {
					return fmt.Errorf("limit.exceeded %q, want %q", got, want)
				}
				if got := doc.Parts[0].Text(); !strings.Contains(got, "Hello.") {
					return fmt.Errorf("page text %q", got)
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
}
