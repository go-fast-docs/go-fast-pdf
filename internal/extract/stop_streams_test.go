// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// Options.Stop was looked at between the operators of a content stream,
// every 1,024 of them, and not between the content streams of a page,
// of which a page can have any number: a page of many short streams,
// each to be found and decoded, was read to its end after the reading
// had been given up. It is looked at before each stream now.
func TestStopBetweenContentStreams(t *testing.T) {
	const streams = 200
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{})
	var refs []string
	for i := range streams {
		n := b.AddStream("", []byte(fmt.Sprintf("BT /F1 12 Tf 72 %d Td (line %d) Tj ET", 700-3*i, i)))
		refs = append(refs, fmt.Sprintf("%d 0 R", n))
	}
	// Object 5 is the page (pdftest.Doc).
	b.Set(5, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents ["+strings.Join(refs, " ")+"] >>")
	f, err := file.Open(b.Bytes(), file.Limits{})
	if err != nil {
		t.Fatal(err)
	}

	res := Page(f, &f.Pages()[0], Options{Runs: true})
	if res.Err != nil || len(res.Runs) != streams || res.Decoded == 0 {
		t.Fatalf("not stopped: %v, %d runs, %d bytes decoded; want the %d lines", res.Err, len(res.Runs), res.Decoded, streams)
	}

	var stop atomic.Bool
	stop.Store(true)
	res = Page(f, &f.Pages()[0], Options{Stop: &stop})
	if res.Err != ErrStopped {
		t.Errorf("stopped before the first stream: error %v, want ErrStopped", res.Err)
	}
	if res.Decoded != 0 {
		t.Errorf("stopped before the first stream: %d bytes of content were decoded", res.Decoded)
	}
}
