// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

var errDisk = errors.New("the disk failed")

// failsAt reads r up to a place, and then calls fail and gives its error.
type failsAt struct {
	r    io.ReaderAt
	at   int64
	fail func() error
}

func (f failsAt) ReadAt(p []byte, off int64) (int, error) {
	if off+int64(len(p)) <= f.at {
		return f.r.ReadAt(p, off)
	}
	n, _ := f.r.ReadAt(p[:max(f.at-off, 0)], off)
	return n, f.fail()
}

// An input that cannot be read is no document: errors.Is finds both
// ErrMalformed and the reader's own error. Where the read fails because
// the context is done, the error is the context's.
func TestReadError(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", "english.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	size := int64(len(data))
	for _, at := range []int64{0, 100, size - 1} {
		doc, err := gofastpdf.Extract(t.Context(), failsAt{bytes.NewReader(data), at, func() error { return errDisk }}, size, nil)
		if doc != nil || !errors.Is(err, gofastcore.ErrMalformed) || !errors.Is(err, errDisk) {
			t.Errorf("a read that fails at %d: document %v, error %v", at, doc != nil, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		doc, err = gofastpdf.Extract(ctx, failsAt{bytes.NewReader(data), at, func() error { cancel(); return errDisk }}, size, nil)
		if doc != nil || !errors.Is(err, context.Canceled) || errors.Is(err, gofastcore.ErrMalformed) {
			t.Errorf("a context done at %d: document %v, error %v", at, doc != nil, err)
		}
	}
}
