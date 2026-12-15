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
	return packedPagesWith(pages, func(int) string { return entries }, objects...)
}

// packedPagesWith is packedPages with entries of its own for each page.
func packedPagesWith(pages int, entries func(int) string, objects ...string) []byte {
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
		obj(first+i, "<</Type/Page/Parent 2 0 R"+entries(i)+">>")
	}
	for i, s := range objects {
		obj(10+i, s)
	}
	b.WriteString("%PDF-1.7\n")
	rows[size-2] = [3]int{1, b.Len(), 0}
	fmt.Fprintf(&b, "%d 0 obj\n", size-2)
	flateStream(&b, fmt.Sprintf("/Type /ObjStm /N %d /First %d", n, head.Len()), head.String()+body.String())
	at := b.Len()
	rows[size-1] = [3]int{1, at, 0}
	var raw []byte
	for _, r := range rows {
		raw = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint32(append(raw, byte(r[0])), uint32(r[1])), uint16(r[2]))
	}
	fmt.Fprintf(&b, "%d 0 obj\n", size-1)
	flateStream(&b, fmt.Sprintf("/Type /XRef /Size %d /W [1 4 2] /Root 1 0 R", size), string(raw))
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", at)
	return b.Bytes()
}

// flateStream writes a stream object after its header.
func flateStream(b *bytes.Buffer, dict, data string) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	io.WriteString(w, data)
	w.Close()
	fmt.Fprintf(b, "<< %s /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj\n", dict, z.Len(), z.Bytes())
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

// Objects that every page names, and that are more than is kept of the
// objects read, were parsed again for each page: 400 pages of a file of
// 5 KB took 8 s, and the pages could be any number. One is held, and the
// document is whole; of two in turn, each more than is held, the document
// ends at the bound, with the same pages whatever the number of workers,
// and says so.
func TestHeavyObjectsOfEveryPageAreBounded(t *testing.T) {
	const vals, cost = 300000, 300000 * 66
	big := "<< /Big [" + strings.Repeat("0 ", vals) + "] >>"
	data := packedPages(60, "/Resources 10 0 R", big)
	for _, workers := range []int{1, 2, 8} {
		ctx, _ := within(2 * cost)
		doc, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil || len(doc.Parts) != 60 || len(doc.Warnings) != 0 {
			t.Errorf("%d workers: %d parts, %v, %v; want 60", workers, len(doc.Parts), err, doc.Warnings)
		}
	}

	data = packedPages(60, "/Resources 10 0 R/Annots 11 0 R", big, big)
	var first []byte
	for _, workers := range []int{1, 2, 4, 8} {
		ctx, left := within(8*cost + cost/2)
		doc, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Parts) != 4 || saysReads(doc.Warnings) != 1 || !strings.Contains(fmt.Sprint(doc.Warnings), "what follows page 4 is not read") {
			t.Errorf("%d workers: %d parts, %v; want 4, the last past the bound, which is said", workers, len(doc.Parts), doc.Warnings)
		}
		if left.Load() >= 0 || left.Load() < -2*cost {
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
	// Parts ends at the same page, with an error that says why.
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
	if n < 9 || n > 11 {
		t.Errorf("Parts gives %d pages; want 10", n)
	}
}

// lowPages makes the bound on a page n for the test, with 256 times the
// size of the file.
func lowPages(t *testing.T, n int64) {
	was := pageReadBytes
	pageReadBytes = n
	t.Cleanup(func() { pageReadBytes = was })
}

func saysPage(ws []gofastcore.Warning) (n int) {
	for _, w := range ws {
		if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, "reading the objects of one page") {
			n++
		}
	}
	return n
}

// A page that reaches its own bound is cut and says so, and the pages
// after it are read: it ended the document.
func TestPageThatReachesItsBoundEndsNothingElse(t *testing.T) {
	const pages, heavy = 10, 5
	// Page 5 has annotations of 100 objects of 20,000 values each.
	objects := []string{"<< >>"}
	var refs strings.Builder
	for i := range 100 {
		objects = append(objects, "<< /Subtype /Link /X ["+strings.Repeat("0 ", 20000)+"] >>")
		fmt.Fprintf(&refs, "%d 0 R ", 11+i)
	}
	objects = append(objects, "["+refs.String()+"]")
	data := packedPagesWith(pages, func(i int) string {
		if i == heavy-1 {
			return "/Annots 111 0 R"
		}
		return ""
	}, objects...)
	lowPages(t, 20<<20)
	for _, workers := range []int{1, 4} {
		doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Parts) != pages || saysReads(doc.Warnings) != 0 {
			t.Fatalf("%d workers: %d pages of %d, %v", workers, len(doc.Parts), pages, doc.Warnings)
		}
		for _, p := range doc.Parts {
			if got, want := saysPage(p.Warnings), p.Number == heavy; got > 1 || (got == 1) != want {
				t.Errorf("%d workers: page %d says %v", workers, p.Number, p.Warnings)
			}
		}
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
	lowPages(t, 16<<20) // of 60 MB
	doc, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Workers: 1})
	if err != nil || len(doc.Parts) != 1 {
		t.Fatalf("%v, %v", doc, err)
	}
	if saysPage(doc.Parts[0].Warnings) != 1 || saysReads(doc.Warnings) != 0 {
		t.Errorf("the page says %v, and the document %v; want the bound, on the page", doc.Parts[0].Warnings, doc.Warnings)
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

// Where reading what a document says about itself ends at the bound, the
// warning says what is missing: one line said that the bound was reached,
// and nothing of the outline, the fields and the attached files.
func TestWhatTheDescriptionLeavesOutIsSaid(t *testing.T) {
	const entries = 5000
	data := outlined(20, entries, 64, 0).write()
	var first []byte
	for _, workers := range []int{1, 2, 4, 8} {
		ctx, _ := within(2 << 20)
		f, err := new(Extractor).openBytes(ctx, data, &gofastcore.Options{Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := f.Document(ctx)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		n := len(doc.Outline)
		if n == 0 || n >= entries {
			t.Fatalf("%d entries of the outline; want some of %d", n, entries)
		}
		said := fmt.Sprint(doc.Warnings)
		want := fmt.Sprintf("the outline ends after %d entries; not read: the actions and scripts of the document, the form fields, the attached files, the data that the file stores and shows on no page", n)
		if strings.Count(said, want) != 1 {
			t.Errorf("%d workers: %s; want %q", workers, said, want)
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
}
