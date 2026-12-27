// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"reflect"
	"sync"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// TestResolveSmall: a reference to a big object resolves small to null and
// true; a reference to a small object, and a value that is no reference,
// are what Resolve gives, and false; an object in an object stream is the
// same.
func TestResolveSmall(t *testing.T) {
	fewBig(t)
	big := bigArray(0, bigLen)
	smallArr := "[0 1 2 3]"
	for _, packed := range []bool{false, true} {
		f, err := Open(bigFile(packed, big, smallArr), small)
		if err != nil {
			t.Fatal(err)
		}
		refBig := syntax.Value{Kind: syntax.Ref, N: 10}
		refSmall := syntax.Value{Kind: syntax.Ref, N: 11}
		if v, big := f.ResolveSmall(refBig); !big || !v.IsNull() {
			t.Errorf("packed %v: ResolveSmall(10) = %s, %v; want null, true", packed, brief(v), big)
		}
		if v, big := f.ResolveSmall(refSmall); big || !reflect.DeepEqual(v, f.Resolve(refSmall)) {
			t.Errorf("packed %v: ResolveSmall(11) = %s, %v; want %s, false", packed, brief(v), big, brief(f.Resolve(refSmall)))
		}
		// A small object is asked once whether it is big, however often it
		// is named.
		for range 100 {
			f.ResolveSmall(refSmall)
		}
		if got := f.objs[11].smallParses.Load(); got != 1 {
			t.Errorf("packed %v: the small object was probed %d times; want once", packed, got)
		}
		name := syntax.Value{Kind: syntax.Name, Data: []byte("DeviceGray")}
		if v, big := f.ResolveSmall(name); big || !reflect.DeepEqual(v, name) {
			t.Errorf("packed %v: ResolveSmall(name) = %s, %v; want the name, false", packed, brief(v), big)
		}
		// A reference to no object, and to object zero, are null and not big.
		for _, n := range []int64{0, 999999} {
			if v, big := f.ResolveSmall(syntax.Value{Kind: syntax.Ref, N: n}); big || !v.IsNull() {
				t.Errorf("packed %v: ResolveSmall(%d 0 R) = %s, %v; want null, false", packed, n, brief(v), big)
			}
		}
	}
}

// TestResolveSmallParsesBigOnce: a big object is probed once however often
// it is named, is never read whole (the big turn is not taken), and is
// never kept (lastBig and its slot stay empty).
func TestResolveSmallParsesBigOnce(t *testing.T) {
	fewBig(t)
	for _, packed := range []bool{false, true} {
		f, err := Open(bigFile(packed, bigArray(0, bigLen)), small)
		if err != nil {
			t.Fatal(err)
		}
		w := watch(f, 0)
		ref := syntax.Value{Kind: syntax.Ref, N: 10}
		for i := range 100 {
			if v, big := f.ResolveSmall(ref); !big || !v.IsNull() {
				t.Fatalf("packed %v, call %d: %s, %v; want null, true", packed, i, brief(v), big)
			}
		}
		if w.all != 0 {
			t.Errorf("packed %v: the big turn was taken %d times; want 0", packed, w.all)
		}
		if f.lastBig.Load() != nil {
			t.Errorf("packed %v: a big object is kept in lastBig", packed)
		}
		if got := f.objs[10].smallParses.Load(); got != 1 {
			t.Errorf("packed %v: the big object was probed %d times; want once", packed, got)
		}
		if got := f.objs[10].parses.Load(); got != 0 {
			t.Errorf("packed %v: the big object was parsed %d times through slot; want 0", packed, got)
		}
	}
}

// TestResolveSmallConcurrent: readers side by side get the same answer, and
// the big turn is never taken; once the object is known big, a later call
// probes nothing.
func TestResolveSmallConcurrent(t *testing.T) {
	fewBig(t)
	for _, packed := range []bool{false, true} {
		f, err := Open(bigFile(packed, bigArray(0, bigLen)), small)
		if err != nil {
			t.Fatal(err)
		}
		w := watch(f, bigReaders)
		ref := syntax.Value{Kind: syntax.Ref, N: 10}
		var wg sync.WaitGroup
		for r := range bigReaders {
			wg.Go(func() {
				w.together.Done()
				for i := range 20 {
					if v, big := f.ResolveSmall(ref); !big || !v.IsNull() {
						t.Errorf("packed %v, reader %d, call %d: %s, %v; want null, true", packed, r, i, brief(v), big)
					}
				}
			})
		}
		wg.Wait()
		if w.all != 0 {
			t.Errorf("packed %v: the big turn was taken %d times; want 0", packed, w.all)
		}
		if f.lastBig.Load() != nil {
			t.Errorf("packed %v: a big object is kept in lastBig", packed)
		}
		// The object is known big: one more call probes nothing.
		before := f.objs[10].smallParses.Load()
		if _, big := f.ResolveSmall(ref); !big {
			t.Fatalf("packed %v: a later call says the big object is not big", packed)
		}
		if after := f.objs[10].smallParses.Load(); after != before {
			t.Errorf("packed %v: a later call probed the big object again", packed)
		}
	}
}

// TestResolveSmallWarnsOnce: the bound's warning is given once for the
// file, counting the big objects named, however often each is named.
func TestResolveSmallWarnsOnce(t *testing.T) {
	fewBig(t)
	f, err := Open(bigFile(false, bigArray(0, bigLen), bigArray(1, bigLen)), small)
	if err != nil {
		t.Fatal(err)
	}
	refs := []syntax.Value{{Kind: syntax.Ref, N: 10}, {Kind: syntax.Ref, N: 11}}
	for range 5 {
		for _, ref := range refs {
			f.ResolveSmall(ref)
		}
	}
	want := boundBigUsed.Message(2, 0)
	said := 0
	for _, w := range f.Warnings() {
		if w.Code == gofastcore.WarnLimitExceeded && w.Message == want {
			said++
		}
	}
	if said != 1 {
		t.Errorf("the bound's warning was given %d times; want once (message %q, warnings %v)", said, want, f.Warnings())
	}
}
