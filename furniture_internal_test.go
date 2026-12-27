// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"testing"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestFurnitureWindowKeepsItsRoom pushes the pages of a long document
// through the window and checks that the pages waiting stay in the room
// the window has for them: taking pages off the front moves the slices
// to the end of the room, and the room must be used again from its start,
// not left for a new array at every page.
func TestFurnitureWindowKeepsItsRoom(t *testing.T) {
	var w furnitureWindow
	room := uintptr(unsafe.Pointer(&w.pendingRoom[0]))
	end := room + unsafe.Sizeof(w.pendingRoom)
	emitted := 0
	emit := func(*pageOut) bool { emitted++; return true }
	for n := 1; n <= 100; n++ {
		out := pageOut{part: gofastcore.Part{Kind: gofastcore.PartPage, Number: n, Width: 612, Height: 792}}
		if !w.push(&out, emit) {
			t.Fatalf("page %d refused", n)
		}
		at := uintptr(unsafe.Pointer(unsafe.SliceData(w.pending)))
		if at < room || at >= end {
			t.Fatalf("after page %d the pages waiting are outside the window's room", n)
		}
	}
	w.flush(emit)
	if emitted != 100 {
		t.Errorf("%d pages handed on, want 100", emitted)
	}
}
