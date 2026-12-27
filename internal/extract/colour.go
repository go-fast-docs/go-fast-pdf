// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"math"

	"github.com/go-fast-docs/go-fast-pdf/internal/content"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// The colour that fills, as far as it is needed: a stencil mask is painted
// with it, and a scanned page stored in layers has its letters as such
// masks, each in the colour of its ink (Image.Fill).
//
// It is read where it is written as gray, as red, green and blue, or as
// four inks: by g, rg and k, and by sc and scn in a colour space of the
// device or one that stands for one of them (ICCBased, CalGray, CalRGB),
// by the number of its components. A profile is not applied. In any other
// colour space, and for a pattern, the colour is not known, and says so.

// fillSpace is the operator cs.
func (in *interp) fillSpace(scan *content.Scanner, args []content.Operand) {
	g := &in.gs
	g.fill, g.fillOther, g.fillUnknown = [3]uint8{}, true, true
	a := last(args, 1)
	if a == nil || a[0].Kind != content.Name {
		return
	}
	name := in.decodeName(scan.Raw(a[0]))
	switch string(name) {
	case "DeviceGray", "DeviceRGB", "DeviceCMYK":
		// Its first colour is black, in all three.
		g.fillOther, g.fillUnknown = false, false
		return
	case "Pattern":
		return
	}
	// The one the resources give that name, looked up as every named
	// resource is: a page can name a hundred thousand.
	cs, _ := in.f.ResolveSmall(in.named(resSpace, in.spaceDict(), name))
	kind := cs
	if cs.Kind == syntax.Array && len(cs.List) > 0 {
		kind, _ = in.f.ResolveSmall(cs.List[0])
	}
	switch kind.NameString() {
	case "DeviceGray", "DeviceRGB", "DeviceCMYK", "ICCBased", "CalGray", "CalRGB":
		g.fillOther, g.fillUnknown = false, false
	}
}

// fillColour is one of the operators that set the colour of the fill; sc
// stands for scn too.
func (in *interp) fillColour(scan *content.Scanner, op string, args []content.Operand) {
	g := &in.gs
	n := 0
	switch op {
	case "g":
		n = 1
	case "rg":
		n = 3
	case "k":
		n = 4
	default:
		if n = len(args); g.fillOther || n != 1 && n != 3 && n != 4 {
			g.fillUnknown = true
			return
		}
	}
	a := last(args, n)
	if a == nil {
		g.fillUnknown = true
		return
	}
	var v [4]float64
	for i := range n {
		if !a[i].IsNumber() {
			g.fillUnknown = true
			return
		}
		v[i] = min(max(finite(scan.Float(a[i])), 0), 1)
	}
	if op != "sc" {
		g.fillOther = false // the operator names its colour space
	}
	to := func(x float64) uint8 { return uint8(math.Round(x * 255)) }
	switch n {
	case 1:
		g.fill = [3]uint8{to(v[0]), to(v[0]), to(v[0])}
	case 3:
		g.fill = [3]uint8{to(v[0]), to(v[1]), to(v[2])}
	case 4:
		g.fill = [3]uint8{to((1 - v[0]) * (1 - v[3])), to((1 - v[1]) * (1 - v[3])), to((1 - v[2]) * (1 - v[3]))}
	}
	g.fillUnknown = false
}
