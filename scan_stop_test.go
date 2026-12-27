// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

// askedContext counts how often it is asked whether it is done, and is
// done from the call numbered doneAt on (never, for 0).
type askedContext struct {
	context.Context
	asked  atomic.Int64
	doneAt int64
}

func (c *askedContext) Err() error {
	if n := c.asked.Add(1); c.doneAt > 0 && n >= c.doneAt {
		return context.Canceled
	}
	return nil
}

// Done is not nil: the context can be done.
func (c *askedContext) Done() <-chan struct{} { return make(chan struct{}) }

// A file whose cross-reference data is unusable is scanned for its
// objects before anything of it is read, and that was done without the
// context of Extract: a deadline could not end it. The scan asks the
// context as it goes now.
func TestExtractStopsTheScan(t *testing.T) {
	// A page, no cross-reference data, and 20,000 objects that the scan
	// looks at: each says /XRef and opens a string that is never closed.
	var b strings.Builder
	b.WriteString("%PDF-1.7\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n")
	const objects = 20000
	for i := range objects {
		fmt.Fprintf(&b, "%d 0 obj (/XRef\n", 10+i)
	}
	data := []byte(b.String())

	ctx := &askedContext{Context: context.Background()}
	doc, err := gofastpdf.Extract(ctx, bytes.NewReader(data), int64(len(data)), nil)
	if err != nil || len(doc.Parts) != 1 {
		t.Fatalf("not stopped: %v", err)
	}
	if got := ctx.asked.Load(); got < objects/64 {
		t.Errorf("the context was asked %d times while a file of %d objects was scanned and read; want once for every 64 objects of a pass at least, %d", got, objects, objects/64)
	}

	// Done at the third time of asking: Extract asks once before it
	// opens the file, and the scan is the next to ask.
	ctx = &askedContext{Context: context.Background(), doneAt: 3}
	if _, err := gofastpdf.Extract(ctx, bytes.NewReader(data), int64(len(data)), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("done while the file is scanned: %v, want context.Canceled", err)
	}
	if got := ctx.asked.Load(); got != 3 {
		t.Errorf("the context was asked %d times; want 3, the last of them the one that ended the scan", got)
	}
}
