// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
)

// TestParagraphBoundaries holds the paragraphs that the layout makes against
// those that tagged files declare, which it is not shown.
// GOFASTPDF_PARAGRAPHS names a list of files, and GOFASTPDF_PARAGRAPHS_OUT
// the file the counts go to: a line for each file, by its number in the list,
// so that files no one is to look at can be scored.
func TestParagraphBoundaries(t *testing.T) {
	list := os.Getenv("GOFASTPDF_PARAGRAPHS")
	if list == "" {
		t.Skip("GOFASTPDF_PARAGRAPHS is not set")
	}
	names, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(os.Getenv("GOFASTPDF_PARAGRAPHS_OUT"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	w := bufio.NewWriter(out)
	defer w.Flush()
	defer func() { layout.Judge = nil }()
	// The ends of paragraphs that both have, that the layout alone has and
	// that the file alone has, and the lines that both join; Wide are those
	// of lines further apart than is usual on their page.
	type counts struct{ TP, FP, FN, TN int }
	for i, name := range strings.Split(strings.TrimSpace(string(names)), "\n") {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("file %d cannot be read", i)
		}
		if len(data) > 64<<20 {
			continue
		}
		var got struct{ All, Wide counts }
		var mu sync.Mutex // pages are read side by side
		layout.Judge = func(j layout.Judged) {
			mu.Lock()
			defer mu.Unlock()
			count := func(c *counts) {
				switch {
				case !j.Declared && !j.Joined:
					c.TP++
				case j.Declared && !j.Joined:
					c.FP++
				case !j.Declared:
					c.FN++
				default:
					c.TN++
				}
			}
			count(&got.All)
			if j.Gap > j.Leading+0.25 {
				count(&got.Wide)
			}
		}
		(&Extractor{}).Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if got.All != (counts{}) {
			line, _ := json.Marshal(got)
			w.WriteString(strconv.Itoa(i) + " " + string(line) + "\n")
		}
	}
}
