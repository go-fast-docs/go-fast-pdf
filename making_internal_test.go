// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// manyPictures is a document of pages with pictures of each kind, some of
// them on several pages.
func manyPictures(pages int) []byte {
	const size = "/Type /XObject /Subtype /Image /BitsPerComponent 8 "
	b := pdftest.New()
	soft := b.AddStream(size+"/Width 40 /Height 30 /ColorSpace /DeviceGray", bytes.Repeat([]byte("\x00\x80\xFF\x40"), 300))
	finer := b.AddStream(size+"/Width 200 /Height 90 /ColorSpace /DeviceGray", bytes.Repeat([]byte("\x00\x80\xFF\x40\x00"), 3600))
	all := ""
	names := 0
	add := func(n int) string {
		names++
		all += fmt.Sprintf("/I%d %d 0 R ", names, n)
		return fmt.Sprintf("/I%d", names)
	}
	var specs []pdftest.PageSpec
	shared := add(b.AddStream(size+"/Width 160 /Height 120 /ColorSpace /DeviceCMYK /Filter /DCTDecode",
		flatJPEG(pdftest.JPEG{Width: 160, Height: 120, Components: 4})))
	for p := range pages {
		w, h := 40+16*(p%7), 30+8*(p%5)
		dims := fmt.Sprintf("/Width %d /Height %d ", w, h)
		cmyk := flatJPEG(pdftest.JPEG{Width: w, Height: h, Components: 4, Adobe: new(byte(2 * (p % 2)))})
		rgb := flatJPEG(pdftest.JPEG{Width: w, Height: h, Components: 3, Progressive: p%3 == 0, Scans: p % 4})
		list := []string{
			shared,
			add(b.AddStream(size+dims+"/ColorSpace /DeviceCMYK /Filter /DCTDecode", cmyk)),
			add(b.AddStream(size+dims+fmt.Sprintf("/ColorSpace /DeviceRGB /Filter /DCTDecode /SMask %d 0 R", soft), rgb)),
			add(b.AddStream(size+dims+"/ColorSpace /DeviceRGB /Filter /DCTDecode", rgb)),
			add(b.AddStream(size+dims+"/ColorSpace [/Separation /S /DeviceRGB << /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [1 0 0] /N 1 >>] /Filter /DCTDecode",
				flatJPEG(pdftest.JPEG{Width: w, Height: h, Components: 1}))),
			add(b.AddFlate(size+dims+"/ColorSpace /DeviceRGB /Filter /FlateDecode", bytes.Repeat([]byte{byte(p), 90, 200}, w*h))),
			add(b.AddFlate(size+dims+"/ColorSpace [/Separation /S /DeviceGray << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >>] /Filter /FlateDecode", bytes.Repeat([]byte{byte(p), 90}, w*h/2))),
		}
		if p%6 == 4 {
			list = append(list,
				add(b.AddStream(size+dims+fmt.Sprintf("/ColorSpace /DeviceRGB /Filter /DCTDecode /SMask %d 0 R", finer), rgb)),
				add(b.AddStream(size+fmt.Sprintf("/Width 2 /Height 2 /ColorSpace /DeviceGray /SMask %d 0 R", finer), []byte("\x20\x20\x20\x20"))),
				add(b.AddStream(size+fmt.Sprintf("/Width 2 /Height 2 /ColorSpace /DeviceGray /SMask %d 0 R", finer), []byte("\x20\x20\x20\x21"))))
		}
		if p%4 == 1 { // damaged, so it is given as it is
			list = append(list, add(b.AddStream(size+dims+"/ColorSpace /DeviceCMYK /Filter /DCTDecode", cmyk[:len(cmyk)-20])))
		}
		if p%5 == 2 {
			list = append(list, add(b.AddStream(size+dims+"/ColorSpace /DeviceCMYK /Filter /JPXDecode", []byte("JPEG 2000"))))
		}
		content := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Page %d of the pictures.) Tj ET\n", p+1)
		for i, name := range list {
			m := "90 0 0 60"
			if (i+p)%3 == 1 {
				m = "0 -90 60 0"
			}
			content += fmt.Sprintf("q %s %d %d cm %s Do Q\n", m, 80+100*(i%4), 200+120*(i/4), name)
		}
		specs = append(specs, pdftest.PageSpec{Content: content})
	}
	for i := range specs {
		specs[i].Resources = "/XObject << " + all + ">>"
	}
	return pdftest.Doc(pdftest.DocOptions{Base: b}, specs...).Bytes()
}

// TestPicturesSameForAnyWorkers: what a document holds does not depend on
// how many pictures are made at a time, wherever a limit cuts it, read
// whole or a part at a time.
func TestPicturesSameForAnyWorkers(t *testing.T) {
	data := manyPictures(24)
	read := func(workers int, limit int64) (doc, parts string) {
		opts := &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}}
		d, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
		js, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		f, err := OpenBytes(data, opts)
		if err != nil {
			t.Fatal(err)
		}
		var each []gofastcore.Part
		var last string
		for p, err := range f.Parts(context.Background()) {
			if err != nil {
				last = err.Error()
				break
			}
			each = append(each, p)
		}
		ps, err := json.Marshal(each)
		if err != nil {
			t.Fatal(err)
		}
		if whole, _ := json.Marshal(d.Parts); string(whole) != string(ps) {
			t.Errorf("%d workers, limit %d: a part at a time they are other parts", workers, limit)
		}
		return string(js), string(ps) + last
	}
	cut := map[string]bool{}
	limits, again := []int64{0, 2_000, 60_000, 200_000, 500_000, 700_000, 900_000, 1_100_000, 1_300_000, 1_600_000, 2_000_000, 2_600_000, 3_500_000}, 2
	if pdftest.RaceEnabled {
		limits, again = []int64{0, 2_000, 200_000, 900_000, 2_000_000}, 1
	}
	for _, limit := range limits {
		doc, parts := read(1, limit)
		for _, code := range []string{gofastcore.WarnImageAsStored, boundPictures.Message(1, 0)[:40], "what follows page", "the data of some images is not included"} {
			if strings.Contains(doc, code) {
				cut[code] = true
			}
		}
		for _, workers := range []int{2, 5, 16} {
			for range again {
				if d, p := read(workers, limit); d != doc || p != parts {
					t.Errorf("limit %d: %d workers give another document than one", limit, workers)
				}
			}
		}
	}
	if len(cut) != 4 {
		t.Errorf("the limits cut only %v", cut)
	}
}

// TestPictureMadeOnce: a picture on many pages is made once: it counts
// once against the room for pictures.
func TestPictureMadeOnce(t *testing.T) {
	b := pdftest.New()
	j := flatJPEG(pdftest.JPEG{Width: 160, Height: 120, Components: 4})
	b.AddStream("/Type /XObject /Subtype /Image /BitsPerComponent 8 /Width 160 /Height 120 /ColorSpace /DeviceCMYK /Filter /DCTDecode", j)
	var specs []pdftest.PageSpec
	for range 30 {
		specs = append(specs, pdftest.PageSpec{Content: "q 90 0 0 60 72 300 cm /I Do Q", Resources: "/XObject << /I 1 0 R >>"})
	}
	f, err := OpenBytes(pdftest.Doc(pdftest.DocOptions{Base: b}, specs...).Bytes(), &gofastcore.Options{Images: gofastcore.ImagesData, Workers: 8})
	if err != nil {
		t.Fatal(err)
	}
	h, _ := corepicture.ReadJPEG(j)
	_, counts := h.Cost(4 * 160 * 120)
	_, st := f.begin(context.Background())
	defer st.end()
	before := *st.pictures
	for i := range 30 {
		out := f.readPage(i, want{}, nil)
		if !st.finish(&out) || !st.deliver(&out.part, out.shown) {
			t.Fatal("not whole")
		}
		im := out.part.Blocks[0].Image
		if (len(im.Data) > 0) != (i == 0) || im.MIME != mimeJPEG || im.Width != 160 {
			t.Errorf("page %d: %d bytes, %s, %d wide", i+1, len(im.Data), im.MIME, im.Width)
		}
	}
	if work, files := before.work-st.pictures.work, before.files-st.pictures.files; work != counts || files != int64(len(j)) {
		t.Errorf("counts for %d and %d, want %d and %d", work, files, counts, len(j))
	}
}

// TestPictureMaker: no more pictures are made at a time than there are
// workers, nor than fit the memory for them, but one that does not fit it
// alone is made by itself; a panic is kept; and nothing is left running.
func TestPictureMaker(t *testing.T) {
	p := newPictureMaker(context.Background(), 4)
	defer p.end()
	var now, most, held, mostHeld atomic.Int64
	raise := func(to *atomic.Int64, v int64) {
		for {
			if old := to.Load(); v <= old || to.CompareAndSwap(old, v) {
				return
			}
		}
	}
	var all []*givenImage
	for i := range 60 {
		size := int64(40 << 20)
		switch {
		case i >= 40:
			size = maxMakingBytes / 2
		case i == 30:
			size = 2 * maxMakingBytes
		}
		g := &givenImage{}
		all = append(all, g)
		p.start(g, &making{held: size, run: func(*atomic.Bool) (picture, error) {
			raise(&most, now.Add(1))
			raise(&mostHeld, held.Add(size))
			if size > maxMakingBytes && now.Load() != 1 {
				t.Errorf("%d made beside the one that needs all", now.Load()-1)
			}
			time.Sleep(time.Millisecond)
			held.Add(-size)
			now.Add(-1)
			if i == 7 {
				panic("seven")
			}
			return picture{mime: mimePNG, width: i}, nil
		}})
	}
	p.wait()
	if now.Load() != 0 || p.held != 0 || p.busy != 0 || most.Load() > 4 || most.Load() < 2 || mostHeld.Load() > 2*maxMakingBytes {
		t.Errorf("%d at a time with %d bytes, %d left", most.Load(), mostHeld.Load(), now.Load())
	}
	for i, g := range all {
		<-g.done
		if i == 7 {
			if !strings.Contains(g.failed, "seven") || g.pic.mime != "" {
				t.Errorf("a panic: %q, %+v", g.failed, g.pic)
			}
		} else if g.pic.width != i || g.failed != "" {
			t.Errorf("picture %d: %+v, %s", i, g.pic, g.failed)
		}
	}
	// The block of a picture that panicked stays, and its page says it. All
	// that show it say the same of it.
	st := &state{making: p}
	im, again := &gofastcore.Image{ID: "obj-1", MIME: mimePNG, Width: 3}, &gofastcore.Image{ID: "obj-1", MIME: mimePNG, Width: 3}
	var part gofastcore.Part
	if !st.deliver(&part, []shownImage{{im, all[7], true}, {again, all[7], false}}) || im.MIME != "" || im.Data != nil || !part.Has(gofastcore.WarnPartFailed) || again.MIME != "" {
		t.Errorf("%+v, %v", im, part.Warnings)
	}
}

// TestPicturesEnd: the end of the context, or of the loop over the parts,
// ends the making of the pictures, and nothing is left running.
func TestPicturesEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := newPictureMaker(ctx, 3)
	defer p.end()
	started := make(chan bool, 3)
	for range 3 {
		p.start(&givenImage{}, &making{run: func(stop *atomic.Bool) (picture, error) {
			started <- true
			for !stopped(stop) {
				time.Sleep(time.Millisecond)
			}
			return picture{}, errStopped
		}})
	}
	for range 3 {
		<-started
	}
	cancel()
	p.wait() // ends only if they do

	data := manyPictures(12)
	f, err := OpenBytes(data, &gofastcore.Options{Images: gofastcore.ImagesData, Workers: 6})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for part, err := range f.Parts(context.Background()) {
		if err != nil || len(part.Blocks) == 0 {
			t.Fatal(err)
		}
		if n++; n == 2 {
			break
		}
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	n = 0
	var last error
	for _, err := range f.Parts(ctx) {
		if n, last = n+1, err; n == 2 {
			cancel()
		}
	}
	if !errors.Is(last, context.Canceled) {
		t.Errorf("cancelled after two parts: %d, %v", n, last)
	}
}

// TestWorkersShared: the pages being read, the picture being read and the
// pictures being made are together no more than the workers, and their
// memory with that of the picture being read, and of one made in its turn,
// no more than there is for them.
func TestWorkersShared(t *testing.T) {
	const workers = 3
	p := newPictureMaker(context.Background(), workers)
	defer p.end()
	var now, most, held, mostHeld atomic.Int64
	raise := func(to *atomic.Int64, v int64) {
		for old := to.Load(); v > old && !to.CompareAndSwap(old, v); old = to.Load() {
		}
	}
	busy := func() {
		raise(&most, now.Add(1))
		time.Sleep(200 * time.Microsecond)
		now.Add(-1)
	}
	var pages sync.WaitGroup
	for range 8 {
		pages.Go(func() {
			for range 40 {
				p.page()
				busy()
				p.leave()
			}
		})
	}
	for i := range 60 {
		const samples, size = 60 << 20, 100 << 20
		p.work()
		p.hold(samples)
		raise(&mostHeld, held.Add(samples))
		busy()
		held.Add(-samples)
		p.leave()
		if i%10 == 9 { // it could not be read
			p.let()
			continue
		}
		p.start(&givenImage{}, &making{held: size, inTurn: i%3 == 0, run: func(*atomic.Bool) (picture, error) {
			raise(&mostHeld, held.Add(size))
			busy()
			held.Add(-size)
			return picture{mime: mimePNG}, nil
		}})
	}
	pages.Wait()
	p.wait()
	if most.Load() != workers || mostHeld.Load() > maxMakingBytes || p.busy != 0 || p.held != 0 {
		t.Errorf("%d at a time, want %d; %d bytes, at most %d; left %d, %d bytes", most.Load(), workers, mostHeld.Load(), maxMakingBytes, p.busy, p.held)
	}
}

// TestWaitingPagesLeaveTheirWorker: pages that wait for the bytes that the
// pages before them hold do not keep the workers from the first of them,
// nor from its pictures.
func TestWaitingPagesLeaveTheirWorker(t *testing.T) {
	b := pdftest.New()
	j := flatJPEG(pdftest.JPEG{Width: 64, Height: 48, Components: 4})
	var specs []pdftest.PageSpec
	content := strings.Repeat(" ", 900_000)
	for i := range 40 {
		n := b.AddStream("/Type /XObject /Subtype /Image /BitsPerComponent 8 /Width 64 /Height 48 /ColorSpace /DeviceCMYK /Filter /DCTDecode", j)
		specs = append(specs, pdftest.PageSpec{Content: content + "q 90 0 0 60 72 300 cm /I Do Q", Resources: fmt.Sprintf("/XObject << /I %d 0 R >>", n), Extra: fmt.Sprintf("/Nth %d", i)})
	}
	data := pdftest.Doc(pdftest.DocOptions{Base: b}, specs...).Bytes()
	for _, workers := range []int{2, 4} {
		doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: 1 << 20}})
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Parts) != 1 || !strings.HasPrefix(string(doc.Parts[0].Blocks[0].Image.Data), "\xFF\xD8") {
			t.Errorf("%d workers: %d pages", workers, len(doc.Parts))
		}
		doc, err = Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: 37 << 20}})
		if err != nil || len(doc.Parts) != 40 {
			t.Errorf("%d workers: %v", workers, err)
		}
	}
}

// TestDataCut: whatever the order the pictures are done in, the data that is
// handed on ends at the same one, and what is held is never more than there
// is for it, beside one for each worker.
func TestDataCut(t *testing.T) {
	const n, workers = 200, 8
	r := rand.New(rand.NewPCG(7, 1))
	for range 50 {
		sizes := make([]int, n)
		sum, end := 0, 0
		for i := range sizes {
			sizes[i] = r.IntN(40)
			if sum += sizes[i]; end == 0 && sum > 3000 {
				end = i + 1
			}
		}
		p := newPictureMaker(context.Background(), workers)
		p.data = 3000
		var given []*givenImage
		for i := range n {
			g := &givenImage{}
			given = append(given, g)
			if p.next(g, pictureRoom{}) {
				continue
			}
			p.start(g, &making{run: func(*atomic.Bool) (picture, error) {
				if i%17 == 0 {
					time.Sleep(50 * time.Microsecond)
				}
				return picture{mime: mimePNG, data: make([]byte, sizes[i])}, nil
			}})
			p.mu.Lock()
			held := int64(0)
			for _, g := range p.images {
				held += g.size
			}
			if held != p.given || held > p.data {
				t.Errorf("%d bytes held, %d counted, at most %d", held, p.given, p.data)
			}
			p.mu.Unlock()
		}
		p.wait()
		for i, g := range given {
			if past := p.past(g); past != (end > 0 && i+1 >= end) || past == (len(g.pic.data) == sizes[i] && sizes[i] > 0) && sizes[i] > 0 {
				t.Fatalf("image %d of %d bytes: past %v with %d bytes, the end is at %d", i+1, sizes[i], past, len(g.pic.data), end)
			}
		}
		p.end()
	}
}

// roomFor returns the room for pictures under a limit on decoded bytes, as
// a document of its own has it.
func roomFor(limit int64) pictureRoom {
	_, dec := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: limit}, 0)
	return *newPictureRoom(limit, dec)
}

// TestSharedRoom: the room for pictures is that of the count that a
// document shares with others, and what was taken of it is taken there,
// never more than there is and nothing given back.
func TestSharedRoom(t *testing.T) {
	const gib = 1 << 30
	if r := roomFor(gib); r != (pictureRoom{work: pictureWork * gib, files: gib, data: gib, layers: pictureWork * gib}) {
		t.Errorf("%+v", r)
	}
	_, dec := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: gib}, 0)
	var r, other pictureRoom
	r.from(dec)
	for _, c := range []struct{ work, data, workLeft, dataLeft int64 }{
		{81, 500, pictureWork*gib - 81, gib - 500},
		{0, 0, pictureWork*gib - 81, gib - 500},
		{pictureWork * gib, gib, 0, 0}, // more than there is
		{0, 0, 0, 0},
	} {
		r.work -= c.work
		r.data -= c.data
		r.settle(dec)
		if other.from(dec); other.work != c.workLeft || other.data != c.dataLeft {
			t.Errorf("%d and %d taken: %+v", c.work, c.data, other)
		}
	}
	// What another took meanwhile stays taken.
	_, dec = gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: gib}, 0)
	r.from(dec)
	dec.TakePicture(0, 1000)
	dec.TakePictureData(1000)
	if r.settle(dec); dec.PictureLeft() != pictureWork*gib-1000 || dec.PictureDataLeft() != gib-1000 {
		t.Errorf("%d and %d left", dec.PictureLeft(), dec.PictureDataLeft())
	}
}
