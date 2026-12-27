// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

// TestOwnedBytes: bytes handed over with gofastcore.OwnedBytes are read
// in place, not copied, and give the document any other reader gives.
func TestOwnedBytes(t *testing.T) {
	data := synthDoc{
		Catalog: "/Pad (" + strings.Repeat("x", 1<<20) + ")",
		Pages:   []synthPage{{Content: visibleLines}},
	}.bytes()
	opts := &gofastcore.Options{Workers: 1}
	docJSON := func(t *testing.T, d *gofastcore.Document) string {
		b, err := d.AppendJSON(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	extract := func(r func() any) (*gofastcore.Document, uint64) {
		t.Helper()
		in := r().(interface {
			ReadAt([]byte, int64) (int, error)
		})
		var a, b runtime.MemStats
		var doc *gofastcore.Document
		var err error
		measured(func() {
			runtime.ReadMemStats(&a)
			doc, err = gofastpdf.Extract(context.Background(), in, int64(len(data)), opts)
			runtime.ReadMemStats(&b)
		})
		if err != nil {
			t.Fatal(err)
		}
		return doc, b.TotalAlloc - a.TotalAlloc
	}
	copied, withCopy := extract(func() any { return bytes.NewReader(data) })
	owned, inPlace := extract(func() any { return gofastcore.OwnedBytes(data) })
	if a, b := docJSON(t, copied), docJSON(t, owned); a != b {
		t.Fatalf("owned bytes give another document:\n%s\n%s", a, b)
	}
	// A copy allocates the whole input at least: in place, what is
	// allocated besides (the document, buffers, the runtime's own) is a
	// small part of it. The two reads' other allocations differ by a few
	// kilobytes from run to run, so they are not compared byte for byte.
	if inPlace >= uint64(len(data))/2 || withCopy < uint64(len(data)) {
		t.Errorf("owned bytes copied: %d bytes allocated, %d with a reader that copies, the input is %d", inPlace, withCopy, len(data))
	}
}
