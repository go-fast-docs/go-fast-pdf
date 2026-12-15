package gofastpdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

const saidReads = "the bound on what reading the objects of the file takes was reached"

// packedPages is a file of pages with everything in one compressed
// object stream: objects from 10 on as given, each at the place in the
// stream's body where it is written, and pages that have the entries.
func packedPages(pages int, entries string, objects ...string) []byte {
	var b, head, body bytes.Buffer
	n, size := 0, 10+len(objects)+pages+2
	rows := make([][3]int, size)
	obj := func(k int, s string) {
		fmt.Fprintf(&head, "%d %d ", k, body.Len())
		body.WriteString(s + " ")
		rows[k] = [3]int{2, size - 2, n}
		n++
	}
	var kids strings.Builder
	first := 10 + len(objects)
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", first+i)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] >>", kids.String(), pages))
	for i := range pages {
		obj(first+i, "<</Type/Page/Parent 2 0 R"+entries+">>")
	}
	for i, s := range objects {
		obj(10+i, s)
	}
	stream := func(dict string, data []byte) {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		w.Write(data)
		w.Close()
		fmt.Fprintf(&b, "<< %s /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj\n", dict, z.Len(), z.Bytes())
	}
	b.WriteString("%PDF-1.7\n")
	rows[size-2] = [3]int{1, b.Len(), 0}
	fmt.Fprintf(&b, "%d 0 obj\n", size-2)
	stream(fmt.Sprintf("/Type /ObjStm /N %d /First %d", n, head.Len()), append(head.Bytes(), body.Bytes()...))
	at := b.Len()
	rows[size-1] = [3]int{1, at, 0}
	var raw []byte
	for _, r := range rows {
		raw = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint32(append(raw, byte(r[0])), uint32(r[1])), uint16(r[2]))
	}
	fmt.Fprintf(&b, "%d 0 obj\n", size-1)
	stream(fmt.Sprintf("/Type /XRef /Size %d /W [1 4 2] /Root 1 0 R", size), raw)
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", at)
	return b.Bytes()
}

// within is a context in which a document may read n of its objects, as
// one that is embedded in a document that has n left.
func within(n int64) (context.Context, *atomic.Int64) {
	left := new(atomic.Int64)
	left.Store(n)
	return context.WithValue(context.Background(), readsLeft{}, left), left
}

func saysReads(ws []gofastcore.Warning) (n int) {
	for _, w := range ws {
		if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, saidReads) {
			n++
		}
	}
	return n
}

// An object that every page names, and that is more than is kept of the
// objects read, was parsed again for each of them: 400 pages of a file
// of 5 KB took 8 s, and the pages could be any number. The document ends
// at the bound, with the same pages whatever the number of workers, and
// says so.
func TestHeavyObjectOfEveryPageIsBounded(t *testing.T) {
	const vals, cost = 300000, 300000 * 66
	data := packedPages(60, "/Resources 10 0 R", "<< /Big ["+strings.Repeat("0 ", vals)+"] >>")
	var first []byte
	for _, workers := range []int{1, 2, 8} {
		ctx, left := within(8*cost + cost/2)
		doc, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Parts) != 8 || saysReads(doc.Warnings) != 1 || !strings.Contains(fmt.Sprint(doc.Warnings), "what follows page 8 is not read") {
			t.Errorf("%d workers: %d parts, %v; want the 8 pages that fit the bound, which is said", workers, len(doc.Parts), doc.Warnings)
		}
		if left.Load() < 0 || left.Load() > cost {
			t.Errorf("%d workers: %d left", workers, left.Load())
		}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = out
		} else if !bytes.Equal(first, out) {
			t.Errorf("%d workers: another document", workers)
		}
	}
	// Parts ends at the same page, with an error that says why, and a
	// file that stays open can be read again and again.
	ctx, _ := within(20 * cost)
	f, err := new(Extractor).openBytes(ctx, data, &gofastcore.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	for part, err := range f.Parts(context.Background()) {
		if err == nil {
			n = part.Number
			continue
		}
		if !strings.Contains(err.Error(), saidReads) {
			t.Errorf("Parts ends with %v", err)
		}
	}
	if n < 15 || n > 20 {
		t.Errorf("Parts gives %d pages; want those that fit the bound", n)
	}
}

// The resources that all the pages of a large file share are read for a
// few of them, and held: the pages after those are not charged for them,
// and a file of any number of pages is read whole.
func TestSharedResourcesOfManyPages(t *testing.T) {
	const pages, names = 600, 2000
	var b strings.Builder
	for i := range names {
		fmt.Fprintf(&b, "/Im%d 99999 0 R ", i)
	}
	data := packedPages(pages, "/Resources 10 0 R", "<< /XObject << "+b.String()+" >> >>")
	for _, workers := range []int{1, 4} {
		ctx, left := within(8 << 20) // each page reads 300 KB of them
		doc, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil || len(doc.Parts) != pages || saysReads(doc.Warnings) != 0 {
			t.Errorf("%d workers: %d pages, %v, %v; want %d", workers, len(doc.Parts), err, doc.Warnings, pages)
		}
		if left.Load() < 0 {
			t.Errorf("%d workers: %d left", workers, left.Load())
		}
	}
}

// A page that names many objects that each hold a copy of one string
// holds no more than its bound, and says what was not read.
func TestAnnotationsOfAPageAreBounded(t *testing.T) {
	const n, long = 120, 512 << 10
	objects := make([]string, n)
	var annots strings.Builder
	for i := range objects {
		objects[i] = `(\(`
		fmt.Fprintf(&annots, "%d 0 R ", 10+i)
	}
	objects[n-1] += strings.Repeat("a", long)
	data := packedPages(1, "/Annots ["+annots.String()+"]", objects...)
	doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
		&gofastcore.Options{Workers: 1, Limits: gofastcore.Limits{MaxDecodedBytes: 8 << 20}})
	if err != nil || len(doc.Parts) != 1 {
		t.Fatalf("%v, %v", doc, err)
	}
	// 120 objects of 512 KB are 60 MB; the page may read 16 MB, whatever
	// the size of the file.
	if saysReads(doc.Parts[0].Warnings) != 1 || saysReads(doc.Warnings) != 2 {
		t.Errorf("the page says %v, and the document %v; want the bound", doc.Parts[0].Warnings, doc.Warnings)
	}
}

// What a file that stays open holds of the objects it read is bounded
// with their strings: 100 objects of one string of 1 MB, in a file of 3
// KB, held 100 MB.
func TestObjectsHeldByAnOpenFileAreBounded(t *testing.T) {
	const n, long = 60, 1 << 20
	objects := make([]string, n)
	var annots strings.Builder
	for i := range objects {
		objects[i] = `(\(`
		fmt.Fprintf(&annots, "%d 0 R ", 10+i)
	}
	objects[n-1] += strings.Repeat("a", long)
	data := packedPages(1, "/Annots ["+annots.String()+"]", objects...)
	live := func() int64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := live()
	f, err := OpenBytes(data, &gofastcore.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for range 2 {
		if _, err := f.Document(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// 4 MB of objects, 16 MB of those read again, and the stream.
	if got := live() - before; got > 24<<20 {
		t.Errorf("the open file holds %d MB of %d objects", got>>20, n)
	}
	runtime.KeepAlive(f)
}

// Attached files share the bound of the document that holds them, as
// they share its limit on decoded bytes.
func TestAttachedFilesShareTheBoundOnReads(t *testing.T) {
	const vals, cost = 100000, 100000 * 66
	file := packedPages(4, "/Resources 10 0 R", "<< /Big ["+strings.Repeat("0 ", vals)+"] >>")
	var b bytes.Buffer
	var offs []int
	obj := func(s string) { offs = append(offs, b.Len()); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s) }
	b.WriteString("%PDF-1.7\n")
	const files = 6
	var names strings.Builder
	for i := range files {
		fmt.Fprintf(&names, "(f%d) %d 0 R ", i, 5+i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R /Names << /EmbeddedFiles << /Names [" + names.String() + "] >> >> >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
	obj(fmt.Sprintf("<< /Type /EmbeddedFile /Length %d >>\nstream\n%s\nendstream", len(file), file))
	for i := range files {
		obj(fmt.Sprintf("<< /Type /Filespec /F (f%d.pdf) /EF << /F 4 0 R >> >>", i))
	}
	at := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, at)
	// Each attached file takes two readings of its object, and is held
	// by its own reading after that.
	child := func(ctx context.Context, _, _ string, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
		return Extract(ctx, r, size, opts)
	}
	ctx, left := within(5 * cost)
	doc, err := Extract(ctx, bytes.NewReader(b.Bytes()), int64(b.Len()), &gofastcore.Options{Workers: 1, Child: child})
	if err != nil {
		t.Fatal(err)
	}
	pages, cut := 0, 0
	for _, c := range doc.Children {
		pages += len(c.Parts)
		cut += min(saysReads(c.Warnings), 1)
	}
	if pages >= files*4 || pages < 8 || cut+saysReads(doc.Warnings) == 0 {
		t.Errorf("%d attached files of 4 pages, %d pages read; the document says %v", len(doc.Children), pages, doc.Warnings)
	}
	if left.Load() > cost {
		t.Errorf("%d bytes left of %d", left.Load(), 5*cost)
	}
	// Without that, all are read.
	doc, err = Extract(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()), &gofastcore.Options{Workers: 1, Child: child})
	if err != nil || len(doc.Children) != files || saysReads(doc.Warnings) != 0 {
		t.Fatalf("%v, %v", doc, err)
	}
	for _, c := range doc.Children {
		if len(c.Parts) != 4 || saysReads(c.Warnings) != 0 {
			t.Errorf("an attached file has %d pages, %v", len(c.Parts), c.Warnings)
		}
	}
}
