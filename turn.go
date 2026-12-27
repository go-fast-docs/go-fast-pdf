// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"context"
	"image"
	"sync/atomic"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
)

// turnOf returns the position nearest to how a picture is drawn: axes
// are the directions of its rows and of its columns (extract.Image.Axes)
// and m takes them to the page as displayed, where y runs down.
func turnOf(axes [4]float64, m [6]float64) corepicture.Turn {
	return corepicture.Of(m[0]*axes[0]+m[2]*axes[1], m[1]*axes[0]+m[3]*axes[1], m[0]*axes[2]+m[2]*axes[3], m[1]*axes[2]+m[3]*axes[3])
}

// stopContext is a context that ends once stop holds true.
type stopContext struct {
	context.Context
	stop *atomic.Bool
}

func (c stopContext) Err() error {
	if stopped(c.stop) {
		return errStopped
	}
	return nil
}

// sharing returns how many pixels along a row share their chrominance.
func sharing(m *image.YCbCr) int {
	switch m.SubsampleRatio {
	case image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420:
		return 2
	case image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410:
		return 4
	}
	return 1
}
