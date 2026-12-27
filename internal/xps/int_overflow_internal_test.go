// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"bytes"
	"math"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// The offset of a TIFF file's first directory is 32 bits of the file,
// and 2 was added to it before it was compared with the length: on a
// system of 32 bits the sum of 0x7FFFFFFE and 2 is a negative number, the
// comparison passed, and the slice was out of range. This passes on a
// system of 64 bits with or without the fix; the tests of GOARCH=386 are
// where it failed.
func TestTIFFDirectoryNearTheGreatestInt(t *testing.T) {
	for _, data := range []string{"II*\x00\xFE\xFF\xFF\x7F", "II*\x00\xFF\xFF\xFF\x7F", "MM\x00*\x7F\xFF\xFF\xFE", "II*\x00\xFF\xFF\xFF\xFF"} {
		if w, h := tiffSize([]byte(data)); w != 0 || h != 0 {
			t.Errorf("%q: %d by %d", data, w, h)
		}
	}
}

// One byte more than the limit is read of an image, to tell that there
// is more, and the greatest integer has no successor: with it as the
// limit nothing was read, and the image had no data, with no error. The
// root package gives what is left of its limit, which is less once a
// page was read; this is for the method as it stands.
func TestImageDataWithTheGreatestLimit(t *testing.T) {
	picture := []byte("\x89PNG\r\n\x1a\nthe bytes of the part")
	pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 80, 16, "Text.", "")))
	pkg.Types["png"] = "image/png"
	pkg.Add("Resources/Images/Chart.PNG", picture)
	data := pkg.Bytes()
	d, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{int64(len(picture)), 1 << 40, math.MaxInt64} {
		got, read, err := d.ImageData("/Resources/Images/Chart.PNG", limit)
		if err != nil || read != int64(len(picture)) || !bytes.Equal(got, picture) {
			t.Errorf("limit %d: %d bytes of %d read, %v", limit, len(got), read, err)
		}
	}
}

// A number is bounded (maxCoord) however it is written: one of up to 15
// plain digits was returned as written, a million times the bound, and
// is what an int is made of where a number is one (BidiLevel).
func TestPlainDigitsAreBounded(t *testing.T) {
	for in, want := range map[string]float64{"999999999999999": maxCoord, "1000000001": maxCoord, "1000000000": maxCoord, "999999999": 999999999, "99999999999.5": maxCoord, "12.5": 12.5} {
		if got, ok := parseNumber([]byte(in)); !ok || got != want {
			t.Errorf("parseNumber(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
}
