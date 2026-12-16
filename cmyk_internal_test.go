package gofastpdf

import (
	"math"
	"testing"
)

// patch is a patch of FOGRA47L: the inks in percent, and what was
// measured of them, as Fogra publishes it.
type patch struct {
	inks [4]float64
	lab  [3]float64
}

// fogra47L are 27 of the 1,617 patches of FOGRA47L. Source: Fogra,
// www.fogra.org (NOTICE). First the solids, in the order of solidInks,
// and solid black.
var fogra47L = []patch{
	{[4]float64{0, 0, 0, 0}, [3]float64{95, 0, -2}},
	{[4]float64{100, 0, 0, 0}, [3]float64{60, -26, -44}},
	{[4]float64{0, 100, 0, 0}, [3]float64{56, 61, -1}},
	{[4]float64{100, 100, 0, 0}, [3]float64{38, 8, -31}},
	{[4]float64{0, 0, 100, 0}, [3]float64{89, -4, 78}},
	{[4]float64{100, 0, 100, 0}, [3]float64{54, -44, 14}},
	{[4]float64{0, 100, 100, 0}, [3]float64{54, 55, 26}},
	{[4]float64{100, 100, 100, 0}, [3]float64{33, 0, 0}},
	{[4]float64{0, 0, 0, 100}, [3]float64{31, 1, 1}},
	{[4]float64{0, 0, 0, 20}, [3]float64{81.18, 0.22, -1.35}},
	{[4]float64{0, 0, 0, 50}, [3]float64{60.87, 0.53, -0.4}},
	{[4]float64{0, 0, 0, 80}, [3]float64{41.67, 0.83, 0.5}},
	{[4]float64{40, 0, 0, 0}, [3]float64{79.63, -12.87, -21.15}},
	{[4]float64{0, 40, 0, 0}, [3]float64{76.49, 25.87, -5.92}},
	{[4]float64{0, 0, 40, 0}, [3]float64{92.43, -3.82, 33.47}},
	{[4]float64{70, 0, 0, 0}, [3]float64{68.75, -20.59, -33.8}},
	{[4]float64{0, 70, 0, 0}, [3]float64{64.35, 44.43, -5.63}},
	{[4]float64{0, 0, 70, 0}, [3]float64{90.35, -4.25, 58.62}},
	{[4]float64{40, 40, 40, 0}, [3]float64{62.37, 3.8, 2.9}},
	{[4]float64{70, 70, 0, 0}, [3]float64{49.03, 10.41, -28.61}},
	{[4]float64{0, 70, 70, 0}, [3]float64{61.44, 41.14, 27.78}},
	{[4]float64{70, 0, 70, 0}, [3]float64{63.46, -32.94, 15.96}},
	{[4]float64{40, 40, 40, 20}, [3]float64{55.18, 2.84, 2.68}},
	{[4]float64{100, 40, 0, 0}, [3]float64{50.64, -10.8, -39.74}},
	{[4]float64{100, 0, 0, 40}, [3]float64{46.86, -16.83, -26.53}},
	{[4]float64{0, 100, 100, 40}, [3]float64{41.95, 29.02, 13.22}},
	{[4]float64{100, 40, 0, 60}, [3]float64{36.35, -3.52, -16.82}},
}

// screen makes the measured colour of a patch that of a screen: the
// paper white and the solid black black, in sRGB (its white point D65, by
// the Bradford matrix).
func (p patch) screen() [3]float64 {
	xyz := func(lab [3]float64) [3]float64 { // of D50, its white 1, 1, 1
		y := (lab[0] + 16) / 116
		v := [3]float64{y + lab[1]/500, y, y - lab[2]/200}
		for i, t := range v {
			if v[i] = t * t * t; t <= 6.0/29 {
				v[i] = 3 * 36 / 841.0 * (t - 4.0/29)
			}
		}
		return v
	}
	v, paper, black := xyz(p.lab), xyz(fogra47L[0].lab), xyz(fogra47L[8].lab)
	dark := black[1] / paper[1]
	for i, white := range [3]float64{0.9642, 1, 0.8249} {
		v[i] = (v[i]/paper[i] - dark) / (1 - dark) * white
	}
	var out [3]float64
	for i, row := range [3][3]float64{
		{3.1338561, -1.6168667, -0.4906146},
		{-0.9787684, 1.9161415, 0.0334540},
		{0.0719453, -0.2289914, 1.4052427},
	} {
		l := min(max(row[0]*v[0]+row[1]*v[1]+row[2]*v[2], 0), 1)
		if l <= 0.0031308 {
			l *= 12.92
		} else {
			l = 1.055*math.Pow(l, 1/2.4) - 0.055
		}
		out[i] = 255 * l
	}
	return out
}

// TestSolidInks: the solids are the measured ones, and the colours
// between them near the measured ones.
func TestSolidInks(t *testing.T) {
	for i, want := range solidInks {
		got := fogra47L[i].screen()
		for j := range got {
			if math.Abs(got[j]-want[j]) > 0.5001 {
				t.Errorf("solid %03b: %.1f measured, %v in the table", i, got, want)
				break
			}
		}
	}
	sum, n := 0.0, 0
	for _, p := range fogra47L {
		var in [4]uint8
		for i, v := range p.inks {
			in[i] = uint8(math.Round(v * 2.55))
		}
		r, g, b := inkColours().rgb(in[0], in[1], in[2], in[3])
		want := p.screen()
		for j, v := range [3]uint8{r, g, b} {
			d := math.Abs(float64(v) - want[j])
			// The red of cyan tints is the farthest: a solid cyan has less
			// than sRGB can show, and counts as none.
			if sum, n = sum+d, n+1; d > 24 && (j != 0 || p.inks[0] == 0 || d > 60) {
				t.Errorf("%v: %d %d %d, measured %.0f", p.inks, r, g, b, want)
			}
		}
	}
	if mean := sum / float64(n); mean > 5 {
		t.Errorf("%.1f from the measured colours in the mean", mean)
	}
}

// TestInks: white and black are exact, black alone has no tinge at any
// tint, more ink is never lighter in all, and the whole numbers are the
// formula, rounded.
func TestInks(t *testing.T) {
	inks := inkColours()
	if r, g, b := inks.rgb(0, 0, 0, 0); r != 255 || g != 255 || b != 255 {
		t.Errorf("the paper is %d %d %d", r, g, b)
	}
	last := 256
	for k := range 256 {
		r, g, b := inks.rgb(0, 0, 0, uint8(k))
		if r != g || g != b || int(r) > last {
			t.Errorf("black %d is %d %d %d, after %d", k, r, g, b, last)
		}
		last = int(r)
	}
	for _, v := range []uint8{0, 60, 128, 255} {
		if r, g, b := inks.rgb(v, 255-v, v, 255); r != 0 || g != 0 || b != 0 {
			t.Errorf("solid black with colours is %d %d %d", r, g, b)
		}
	}
	formula := func(v [4]uint8) (out [3]float64) {
		var a [4]float64
		for i := range a {
			x := float64(v[i]) / 255
			a[i] = x - inkTones[i]*x*(1-x)
		}
		for i, solid := range solidInks {
			w := 1 - a[3]
			for ink := range 3 {
				if i>>ink&1 == 1 {
					w *= a[ink]
				} else {
					w *= 1 - a[ink]
				}
			}
			for j := range out {
				out[j] += w * solid[j]
			}
		}
		return out
	}
	for i := range 1 << 16 {
		v := [4]uint8{uint8(i * 17), uint8(i >> 4 * 13), uint8(i >> 8 * 29), uint8(i * 31 >> 3)}
		r, g, b := inks.rgb(v[0], v[1], v[2], v[3])
		want := formula(v)
		for j, got := range [3]uint8{r, g, b} {
			if math.Abs(float64(got)-want[j]) > 0.8 {
				t.Fatalf("%v: %d %d %d, the formula gives %.2f", v, r, g, b, want)
			}
		}
	}
}

func BenchmarkInks(b *testing.B) {
	inks := inkColours()
	var sum uint8
	for i := range b.N {
		r, g, bl := inks.rgb(uint8(i), uint8(i>>3), uint8(i>>5), uint8(i>>7))
		sum += r ^ g ^ bl
	}
	if sum == 1 && b.N == 0 {
		b.Fatal()
	}
}
