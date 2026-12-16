package gofastpdf

import (
	"math"
	"sync"
)

// Colours of the four printing inks (DeviceCMYK, and ICC profiles of four
// components, which are not read) are made RGB by one formula, for
// samples, the tables of indexed colours, the alternates of Separation
// and DeviceN, and JPEG.
//
// An ink on paper is not the opposite of a colour of a screen: solid cyan
// is (0, 160, 229), not (0, 255, 255), and cyan on yellow a darker green
// than (0, 255, 0). So the colours of the eight ways to print cyan,
// magenta and yellow solid or not at all are taken as they were measured,
// and a tint is between them, each as far as its inks cover the paper
// (the Neugebauer equations). Black takes the same part from red, green
// and blue: black alone is a gray without a tinge, solid black is
// (0, 0, 0), and the bare paper is (255, 255, 255).
//
// The measurements are those of FOGRA47L, the characterisation data of
// offset printing on uncoated white paper after ISO 12647-2, whose source
// is Fogra, www.fogra.org (NOTICE). solidInks are its solids, made from
// CIE L*a*b* into sRGB with the paper as white and the solid black as
// black, and what is out of sRGB brought to its edge. inkTones is fitted
// to all its 1,617 patches. Of the conditions that Fogra publishes it is
// the one nearest to what PDF viewers show of the pictures of real files,
// which themselves take no account of the paper.

// solidInks are the colours of the solid inks on each other: bit 0 of the
// index is cyan, bit 1 magenta, bit 2 yellow.
var solidInks = [8][3]float64{
	{255, 255, 255},
	{0, 160, 229},
	{237, 32, 131},
	{36, 52, 132},
	{255, 236, 0},
	{0, 145, 79},
	{229, 37, 52},
	{29, 27, 21},
}

// inkTones says how the colours between the solids of each ink lie: a
// tint t counts for t - tone*t*(1-t) of the solid.
var inkTones = [4]float64{0.12, 0.12, 0.08, 0.24}

// inkTable is the formula in whole numbers. Parts of a solid are of
// inkUnit.
type inkTable struct {
	// edges are the colours without black at each cyan, times 16, at the
	// four ways to print the other two: bit 0 is magenta, bit 1 yellow.
	edges   [256][4][3]uint32
	m, y, k [256]uint32 // k is what black leaves
}

const inkUnit = 1 << 12

var inkColours = sync.OnceValue(func() *inkTable {
	t := new(inkTable)
	for v := range 256 {
		part := func(ink int) float64 {
			x := float64(v) / 255
			return x - inkTones[ink]*x*(1-x)
		}
		t.m[v] = uint32(math.Round(inkUnit * part(1)))
		t.y[v] = uint32(math.Round(inkUnit * part(2)))
		t.k[v] = inkUnit - uint32(math.Round(inkUnit*part(3)))
		c := part(0)
		for i := range t.edges[v] {
			for j := range 3 {
				t.edges[v][i][j] = uint32(math.Round(16 * (solidInks[2*i][j]*(1-c) + solidInks[2*i+1][j]*c)))
			}
		}
	}
	return t
})

// rgb returns the colour of four inks, 255 of one being solid.
func (t *inkTable) rgb(c, m, y, k uint8) (r, g, b uint8) {
	e := &t.edges[c]
	m1, y1, left := t.m[m], t.y[y], t.k[k]
	m0, y0 := inkUnit-m1, inkUnit-y1
	one := func(j int) uint8 {
		v := (e[0][j]*m0+e[1][j]*m1)>>8*y0 + (e[2][j]*m0+e[3][j]*m1)>>8*y1 // times 1<<20
		return uint8((v>>12*left + 1<<19) >> 20)
	}
	return one(0), one(1), one(2)
}
