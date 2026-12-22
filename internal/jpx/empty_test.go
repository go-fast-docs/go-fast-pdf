package jpx

import (
	"bytes"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

// The short ways for rows of nothing but 0 give what the filter gives.
func TestEmptyRows(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	row := func(n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = float32(r.NormFloat64() * 300)
		}
		return out
	}
	same := func(what string, n int, a, b []float32) {
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("%s of %d: %v at %d, want %v", what, n, b[i], i, a[i])
			}
		}
	}
	for n := 9; n < 60; n++ {
		for _, odd := range []bool{false, true} {
			lows := (n + 1 - btoi(odd)) / 2
			low, want, got := row(lows), make([]float32, n), row(n)
			join97(want, low, make([]float32, n-lows), odd)
			low97(got, low, odd)
			same("a row", n, want, got)
		}
		var a, b [6][]float32
		for i := range a {
			a[i] = row(n)
			if i == 0 || i == 2 {
				clear(a[i])
			}
			b[i] = append([]float32(nil), a[i]...)
		}
		all97(&a)
		between97(&b)
		for i := range a {
			same("rows", n, a[i], b[i])
		}
	}
}

// What is decoded is the same whether bands with nothing in them are gone
// through or not: of pictures that have detail in all of them, in few
// places and in none.
func TestEmptyBands(t *testing.T) {
	files := map[string][]byte{}
	for name, p := range cases() {
		files[name] = p.encode()
	}
	for _, irreversible := range []bool{false, true} {
		for _, n := range []int{1, 3, 4} {
			for _, spots := range []int{0, 1, 5} {
				p := simple(150, 131, n, 8)
				p.irreversible, p.transform, p.xcb, p.ycb = irreversible, n >= 3, 3, 3
				p.x0, p.y0 = spots%2, n%2
				p.fill()
				for c := range p.samples {
					s := p.samples[c]
					for i := range s {
						s[i] = 90 + 20*c
					}
					for k := range spots {
						s[(k*7919+c*31+40)%len(s)] = 200
					}
				}
				files[string(rune('0'+n))+string(rune('0'+spots))+map[bool]string{true: "irreversible"}[irreversible]] = p.encode()
			}
		}
	}
	names, err := filepath.Glob(filepath.Join("testdata", "*.j*"))
	if err != nil || len(names) == 0 {
		t.Fatal(names, err)
	}
	for _, name := range names {
		if files[name], err = os.ReadFile(name); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { everyBand = false }()
	decoded := 0
	for name, data := range files {
		for _, asBytes := range []bool{false, true} {
			o := Options{Limit: plain, Bytes: asBytes}
			everyBand = true
			want, wantErr := Decode(data, o)
			everyBand = false
			got, gotErr := Decode(data, o)
			if (want == nil) != (got == nil) || (wantErr == nil) != (gotErr == nil) {
				t.Fatalf("%s: %v, want %v", name, gotErr, wantErr)
			}
			if want == nil {
				continue
			}
			decoded++
			if !bytes.Equal(got.Samples, want.Samples) || !bytes.Equal(got.Opacity, want.Opacity) {
				t.Errorf("%s: other samples", name)
			}
		}
	}
	if decoded < len(files) {
		t.Errorf("%d pictures decoded of %d files", decoded, len(files))
	}
}
