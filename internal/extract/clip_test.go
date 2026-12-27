// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// clipOf reads a page that draws one image, with the streams given, and
// returns the image.
func clipOf(t *testing.T, streams ...string) Image {
	t.Helper()
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 50 20] /Matrix [1 0 0 1 10 10] /Resources << /XObject << /Im 1 0 R >> >>", "0 0 m 5 0 l 0 0 40 40 re W n /Im Do"))
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Form /BBox [0 0 50 20] /Matrix [1 1 -1 1 0 0] /Resources << /XObject << /Im 1 0 R >> >>", "/Im Do"))
	b.Add(pdftest.Stream("/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 20 20] /XStep 20 /YStep 20 /Resources << /XObject << /Im 1 0 R >> >>", "0 0 3 3 re W n /Im Do"))
	b.Add(pdftest.Stream("/Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 20 20] /XStep 20 /YStep 20 /Resources << /XObject << /Im 1 0 R >> >>", "/Im Do"))
	var contents []string
	for _, s := range streams {
		contents = append(contents, fmt.Sprintf("%d 0 R", b.Add(pdftest.Stream("", s))))
	}
	doc := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Resources: "/XObject << /Im 1 0 R /Form 2 0 R /Turned 3 0 R >> /Pattern << /P 4 0 R /Same 5 0 R >>"})
	doc.Set(doc.Root+3, "["+strings.Join(contents, " ")+"]") // in place of its content stream
	images := extractAll(t, open(t, doc.Bytes(), file.Limits{}), Options{Images: true})[0].Images
	if len(images) != 1 {
		t.Fatalf("%q: %d images", streams, len(images))
	}
	return images[0]
}

// TestImageClip: the box of the clip in force where an image is drawn,
// and whether it is all of the box.
func TestImageClip(t *testing.T) {
	box := func(x0, y0, x1, y1 float64) [4]float64 { return [4]float64{x0, y0, x1, y1} }
	for _, c := range []struct {
		name, content string // "|" ends a content stream
		want          [4]float64
		none, shape   bool
	}{
		{"nothing clips", "0 0 10 10 re n /Im Do", box(0, 0, 0, 0), true, false},
		{"a path that is painted does not clip", "0 0 10 10 re f /Im Do", box(0, 0, 0, 0), true, false},
		{"a rectangle", "10 20 30 40 re W n /Im Do", box(10, 20, 40, 60), false, false},
		{"a rectangle given backwards", "40 60 -30 -40 re W n /Im Do", box(10, 20, 40, 60), false, false},
		{"the even-odd rule", "10 20 30 40 re W* n /Im Do", box(10, 20, 40, 60), false, false},
		{"a path that is painted and clips", "10 20 30 40 re W f /Im Do", box(10, 20, 40, 60), false, false},
		{"under a matrix", "2 0 0 2 5 5 cm 10 20 30 40 re W n /Im Do", box(25, 45, 85, 125), false, false},
		{"turned by a right angle", "0 1 -1 0 100 0 cm 10 20 30 40 re W n /Im Do", box(40, 10, 80, 40), false, false},
		{"turned by another angle", "1 1 -1 1 0 0 cm 0 0 10 10 re W n /Im Do", box(-10, 0, 10, 20), false, true},
		{"one clip in another", "0 0 30 30 re W n 10 20 30 40 re W n /Im Do", box(10, 20, 30, 30), false, false},
		{"a clip that has ended", "0 0 50 50 re W n q 10 20 30 40 re W n Q /Im Do", box(0, 0, 50, 50), false, false},
		{"four lines", "10 20 m 40 20 l 40 60 l 10 60 l W n /Im Do", box(10, 20, 40, 60), false, false},
		{"four lines, closed", "10 20 m 40 20 l 40 60 l 10 60 l 10 20 l h W n /Im Do", box(10, 20, 40, 60), false, false},
		{"four lines, rounded", "10 20 m 40 20.004 l 40.01 60 l 10 60 l h W n /Im Do", box(10, 20, 40.01, 60), false, false},
		{"four lines, a corner half a point off", "10 20 m 40 20 l 39.5 59.5 l 40 60 l 10 60 l h W n /Im Do", box(10, 20, 40, 60), false, true},
		{"a triangle", "10 20 m 40 20 l 40 60 l h W n /Im Do", box(10, 20, 40, 60), false, true},
		{"the corners in another order", "10 20 m 40 60 l 40 20 l 10 60 l h W n /Im Do", box(10, 20, 40, 60), false, true},
		{"an angle", "0 0 m 40 0 l 40 10 l 10 10 l 10 40 l 0 40 l h W n /Im Do", box(0, 0, 40, 40), false, true},
		{"rounded corners", "5 0 m 35 0 l 40 0 40 0 40 5 c 40 40 l 0 40 l 0 0 l h W n /Im Do", box(0, 0, 40, 40), false, true},
		{"curves of two points", "0 0 m 40 0 40 40 v 0 40 0 0 y W n /Im Do", box(0, 0, 40, 40), false, true},
		{"two rectangles", "0 0 10 10 re 20 20 10 10 re W n /Im Do", box(0, 0, 30, 30), false, true},
		{"one rectangle twice, which by the even-odd rule lets nothing show", "0 0 10 10 re 0 0 10 10 re W* n /Im Do", box(0, 0, 10, 10), false, true},
		{"two sides, there and back", "0 0 m 40 0 l 40 40 l 40 0 l h W n /Im Do", box(0, 0, 40, 40), false, true},
		{"a rectangle and then a line", "0 0 10 10 re 20 20 l W n /Im Do", box(0, 0, 20, 20), false, true},
		{"a rectangle and a triangle between its corners, which is cut out", "0 0 10 10 re 10 10 l 0 10 l W* n /Im Do", box(0, 0, 10, 10), false, true},
		{"four lines, closed, and a triangle between the corners", "0 0 m 10 0 l 10 10 l 0 10 l h 10 10 l 0 10 l W* n /Im Do", box(0, 0, 10, 10), false, true},
		{"a rectangle in a shape", "0 0 m 40 0 l 0 40 l h W n 5 5 5 5 re W n /Im Do", box(5, 5, 10, 10), false, true},
		{"many points", "0 0 m " + strings.Repeat("40 0 l 40 40 l 0 40 l 0 0 l ", 3) + "W n /Im Do", box(0, 0, 40, 40), false, true},
		{"a point moved to and left", "90 90 m 10 20 30 40 re W n /Im Do", box(10, 20, 40, 60), false, false},
		{"one point", "90 90 m W n /Im Do", box(90, 90, 90, 90), false, false},
		{"no path", "W n /Im Do", box(0, 0, 0, 0), true, false},
		{"a line from nowhere", "5 5 l 9 9 l W n /Im Do", box(0, 0, 0, 0), true, false},
		{"a path in two streams", "10 20 m 40 20 l | 40 60 l 10 60 l h W n /Im Do", box(10, 20, 40, 60), false, false},
		{"a path in three streams", "10 20 m 40 20 | l 40 60 l 10 60 | l h W n /Im Do", box(10, 20, 40, 60), false, false},
		{"a rectangle in two streams", "10 20 30 | 40 re W n /Im Do", box(10, 20, 40, 60), false, false},
		{"the clip said in the next stream", "10 20 30 40 re | W n /Im Do", box(10, 20, 40, 60), false, false},
		{"an image in the stream after the clip", "10 20 30 40 re W n | 0 0 5 5 re f | /Im Do", box(10, 20, 40, 60), false, false},
		{"a matrix set after the clip", "10 20 30 40 re W n 2 0 0 2 5 5 cm /Im Do", box(10, 20, 40, 60), false, false},
		{"a clip in one that has not ended", "0 0 50 50 re W n q 10 20 30 40 re W n q 0 0 1 1 re W n Q /Im Do Q 0 0 2 2 re W n", box(10, 20, 40, 50), false, false},
		{"clips set where others have ended", "0 0 50 50 re W n q 0 0 1 1 re W n Q q 10 20 30 40 re W n /Im Do Q", box(10, 20, 40, 50), false, false},
		{"a clip kept through a form", "10 20 30 40 re W n q /Form Do Q", box(10, 20, 40, 30), false, true},
		{"more clips than are held back", strings.Repeat("0 0 90 90 re W n ", 300) + "10 20 30 40 re W n q 0 0 20 90 re W n /Im Do Q", box(10, 20, 20, 60), false, false},
		{"the box of a form", "                    0 0 m /Form Do", box(10, 10, 50, 30), false, true}, // its path has a line of its own
		{"the box of a turned form", "/Turned Do", box(-20, 0, 50, 70), false, true},
		{"a pattern, with the clip of what it fills", "0 0 60 60 re W n /Pattern cs /P scn 10 10 100 20 re f", box(0, 0, 60, 60), false, false},
		{"a pattern that fills a larger area later", "/Pattern cs /P scn q 0 0 60 60 re W n 10 10 10 10 re f Q 10 10 100 20 re f", box(0, 0, 0, 0), true, false},
		{"two patterns of one image, the second with the larger area", "/Pattern cs /P scn 10 10 10 10 re f 0 0 60 60 re W n /Same scn 10 10 100 20 re f", box(0, 0, 60, 60), false, false},
		{"two patterns of one image, the second with the smaller area", "/Pattern cs /P scn 10 10 100 20 re f 0 0 60 60 re W n /Same scn 10 10 10 10 re f", box(0, 0, 0, 0), true, false},
	} {
		img := clipOf(t, strings.Split(c.content, "|")...)
		// It is the same when each path is read as it clips.
		held := maxHeldClips
		maxHeldClips = 0
		if at := clipOf(t, strings.Split(c.content, "|")...); at.Clip != img.Clip || at.Clipped != img.Clipped || at.ClipShape != img.ClipShape {
			t.Errorf("%s: clip %v, %v, %v; read at once %v, %v, %v", c.name, img.Clip, img.Clipped, img.ClipShape, at.Clip, at.Clipped, at.ClipShape)
		}
		maxHeldClips = held
		near := true
		for i := range c.want {
			near = near && math.Abs(img.Clip[i]-c.want[i]) < 1e-9
		}
		if !near || img.Clipped == c.none || img.ClipShape != c.shape {
			t.Errorf("%s: %v, clipped %v, a shape %v; want %v, %v, %v", c.name, img.Clip, img.Clipped, img.ClipShape, c.want, !c.none, c.shape)
		}
	}
}

// TestImageClipPages: a path that a page leaves unfinished is none of the
// next page that the same worker reads, or the output would depend on how
// the pages are shared out.
func TestImageClipPages(t *testing.T) {
	const picture = "10 20 30 40 re W n q 1 0 0 1 0 0 cm /Im Do Q"
	for _, left := range []string{"0 0 m 5 5 l", "0 0 300 300 re", "0 0 m 5 5 l W"} {
		b := pdftest.New()
		b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
		const resources = "/XObject << /Im 1 0 R >>"
		f := open(t, pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: left, Resources: resources},
			pdftest.PageSpec{Content: "/Im Do", Resources: resources}, pdftest.PageSpec{Content: picture, Resources: resources}).Bytes(), file.Limits{})
		pages := f.Pages()
		for page, want := range map[int]clipBox{1: {}, 2: {box: [4]float64{10, 20, 40, 60}, set: true}} {
			var w Worker
			for _, i := range []int{0, page} {
				res := Page(f, &pages[i], Options{Images: true, Worker: &w})
				if res.Err != nil {
					t.Fatal(res.Err)
				}
				if i == 0 {
					continue
				}
				if len(res.Images) != 1 {
					t.Fatalf("%d images", len(res.Images))
				}
				if img := res.Images[0]; img.Clip != want.box || img.Clipped != want.set || img.ClipShape != want.shape {
					t.Errorf("page %d after a page that ends with %q: %v, clipped %v, a shape %v; want %+v", page+1, left, img.Clip, img.Clipped, img.ClipShape, want)
				}
			}
		}
	}
}

// BenchmarkClips reads a page of clips, as a drawing has them.
func BenchmarkClips(b *testing.B) {
	for _, c := range []struct{ name, one string }{
		{"rectangles", "q 10 20 30 40 re W n 1 2 m 3 4 l S Q\n"},
		{"paths", "q 1 2 m 3 4 l 5 6 l 7 8 l 9 10 l h W n 1 2 m 3 4 l S Q\n"},
		{"none", "q 10 20 30 40 re n 1 2 m 3 4 l S Q\n"},
	} {
		b.Run(c.name, func(b *testing.B) {
			data := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: strings.Repeat(c.one, 20000)}).Bytes()
			f := open(b, data, file.Limits{})
			pages := f.Pages()
			b.ResetTimer()
			for range b.N {
				Page(f, &pages[0], Options{})
			}
		})
	}
}

// TestImageClipAppearance: the clips a page leaves in force do not reach the
// images of its annotations, nor those of one annotation the next.
func TestImageClipAppearance(t *testing.T) {
	b := pdftest.New()
	b.Add(pdftest.Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x80"))
	form := "/Type /XObject /Subtype /Form /BBox [0 0 50 50] /Resources << /XObject << /Im 1 0 R >> >>"
	b.Add(pdftest.Stream(form, "q 5 5 10 10 re W n q 0 0 8 8 re W n Q /Im Do Q 0 0 1 1 re W n"))
	b.Add(pdftest.Stream(form, "/Im Do"))
	doc := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{
		Content:   "0 0 2 2 re W n q 0 0 1 1 re W n q",
		Resources: "/XObject << /Im 1 0 R >>",
		Extra: "/Annots [<< /Type /Annot /Subtype /Stamp /Rect [0 0 50 50] /AP << /N 2 0 R >> >> " +
			"<< /Type /Annot /Subtype /Stamp /Rect [0 0 50 50] /AP << /N 3 0 R >> >>]",
	})
	images := extractAll(t, open(t, doc.Bytes(), file.Limits{}), Options{Images: true})[0].Images
	want := [][4]float64{{5, 5, 15, 15}, {0, 0, 50, 50}}
	if len(images) != len(want) {
		t.Fatalf("%d images, want %d", len(images), len(want))
	}
	for i, w := range want {
		if images[i].Clip != w || !images[i].Clipped {
			t.Errorf("image %d: clip %v (%v), want %v", i, images[i].Clip, images[i].Clipped, w)
		}
	}
}
