// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package font

import (
	"bytes"
	"fmt"
	"testing"
)

// The tokens of a Type 1 program are made in one pass. A program of the
// most that is read of one (type1Limit), every field of which is split
// at a slash, has two tokens for each field, in their order; split by
// moving the tokens that follow for each one, it took 9 s here.
func TestType1TokensOfAProgramOfSplitFields(t *testing.T) {
	const fields = type1Limit / 4
	tokens := type1Tokens(bytes.Repeat([]byte("1/a "), fields))
	if len(tokens) != 2*fields {
		t.Fatalf("%d tokens, want %d", len(tokens), 2*fields)
	}
	for i, tok := range tokens {
		if want := [2]string{"1", "/a"}[i%2]; string(tok) != want {
			t.Fatalf("token %d is %q, want %q", i, tok, want)
		}
	}
	// One field of many slashes, and what is not split.
	if got := len(type1Tokens(bytes.Repeat([]byte("/a"), fields))); got != fields {
		t.Errorf("one field of %d names: %d tokens", fields, got)
	}
	var got []string
	for _, tok := range type1Tokens([]byte(" / a /b/ c//d\n/")) {
		got = append(got, string(tok))
	}
	if want := "[/ a /b / c / /d /]"; fmt.Sprint(got) != want {
		t.Errorf("tokens %v, want %s", got, want)
	}
}
