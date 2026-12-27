// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// BenchmarkResolve opens a 1,000-page document and resolves every object
// once, for a classic file and for one that keeps its objects in an
// object stream (defect P3).
func BenchmarkResolve(b *testing.B) {
	pages := make([]pdftest.PageSpec, 1000)
	for i := range pages {
		pages[i].Content = pdftest.TextPage("page")
	}
	for _, objstm := range []bool{false, true} {
		data := pdftest.Doc(pdftest.DocOptions{Configure: func(bd *pdftest.Builder) { bd.ObjStm = objstm }}, pages...).Bytes()
		name := "classic"
		if objstm {
			name = "objstm"
		}
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			defer pdftest.BenchInstructions(b)()
			for b.Loop() {
				f, err := Open(data, Limits{})
				if err != nil {
					b.Fatal(err)
				}
				for n := int64(1); n <= 2003; n++ {
					f.Object(n)
				}
			}
		})
	}
}
