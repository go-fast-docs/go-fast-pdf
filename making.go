// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"image"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
)

// The pictures of a document are made several at a time.
//
// Everything that depends on the order of the pages is done in that
// order, by the one goroutine that puts them together (state.image):
// which block has the data of an image, what is read of the file, and
// what each picture counts for against the limits, which is known
// before it is made. What is left is a function of bytes that nobody
// changes any more: to decode a JPEG, to make colours of samples, to lay
// a mask over them and to write the PNG or JPEG (making). That is done
// beside the pages, and the blocks have the results before their part is
// handed on (deliver). So a document does not depend on how many are
// made at a time, nor on when each is done.
//
// go-fast-core's picture.Delivery does the same for the libraries whose
// pictures are all files that their documents hold. It cannot be used here:
// a picture of a PDF is mostly no file but samples, with a mask, a colour
// space and functions in other objects of the document, which are read in
// its order, under limits of their own, and only for the first block that
// shows the picture. Delivery takes the data of every block as it is
// stored. The images of an XPS document, which are files, go the same way
// as those of a PDF, for both share the workers, the room and the parts;
// what makes them is go-fast-core's (turnFile).

// making is the work that is left in a picture.
type making struct {
	// run makes the picture. It ends with errStopped once stop holds
	// true, and has no other error.
	run func(stop *atomic.Bool) (picture, error)
	// draw makes the picture as run does and leaves it as it is, not
	// written as a file, for one that is a layer of another (merged.go);
	// damaged is what run would say of its data. Where run would give
	// the file's own bytes instead, draw has an error.
	draw func(stop *atomic.Bool) (img image.Image, damaged, err error)
	// held is the most memory it takes, with what it keeps to be made of.
	held int64
	// inTurn is set where making it counts against a limit, which is
	// then only known when it is made.
	inTurn bool
	// coarse says that the picture is made with fewer pixels than its
	// mask has, for a limit (layers.go).
	coarse bool
}

// maxMakingBytes bounds the memory that pictures take that are made at
// the same time, with the samples of those that wait for it; one that
// takes more is made alone.
const maxMakingBytes = 1 << 30

// pictureMaker makes pictures, and shares the workers with what reads the
// pages: of the pages being read (page), the picture being read by the
// goroutine that puts the pages together (work) and the pictures being
// made, there are no more at a time than Options.Workers says.
//
// Nothing that has a worker waits for something that waits for one. Those
// who read a page leave theirs while they wait for the memory that the
// pages before it hold (extract.Pool), a picture being made waits for
// nothing, and the goroutine that puts the pages together waits for
// memory only until pictures are done.
type pictureMaker struct {
	workers int // one or fewer: each at once, by who asks for it
	stop    atomic.Bool
	release func() bool // lets go of the context whose end stops it
	mu      sync.Mutex
	less    sync.Cond // a worker is free, or memory is
	busy    int       // workers
	wanted  bool      // a picture waits for a worker: it is the next to have one
	running int       // pictures being made
	held    int64     // by them, and kept
	kept    int64     // by the picture being read (hold)

	// The data handed on: what there is for it, what that of the images
	// made takes, the images in the order they are read in, and the number
	// of the first that is past the end, 0 for none.
	data   int64
	given  int64
	images []*givenImage
	cut    int
}

// newPictureMaker returns one that the end of ctx stops, until its own
// (end).
func newPictureMaker(ctx context.Context, workers int) *pictureMaker {
	p := &pictureMaker{workers: workers}
	p.less.L = &p.mu
	p.release = context.AfterFunc(ctx, func() { p.stop.Store(true) })
	return p
}

// makeBy has the pictures of st made, where data is asked for, until the
// end of ctx.
func (st *state) makeBy(ctx context.Context, workers int) {
	if st.f.opts.Images == gofastcore.ImagesData {
		st.making = newPictureMaker(ctx, workers)
		st.stop = &st.making.stop
	}
}

// pictureWork is how many times the limit on decoded bytes may be decoded
// and made for pictures, which is go-fast-core's to say
// (DecodeBudget.TakePicture): here for what the messages say.
const pictureWork = gofastcore.PictureWork

// pictureRoom is what is left for the pictures of a document, and of the
// documents embedded in it.
//
// It is apart from the limit on decoded bytes, which is for the pages: no
// page and no text is lost for having asked for the data.
//
// The room itself is that of the count that this document shares with the
// documents embedded in it and with the one it is embedded in, of whatever
// kind (gofastcore.DecodeBudget). It is counted here while the pages are
// read and taken from there afterwards (settlePictures), for what the
// images past the end of the data took is given back, which a shared count
// does not do: how many of them are read depends on the number of workers.
type pictureRoom struct {
	// work is for what is decoded for pictures, and what making them counts
	// for (DecodeBudget.TakePicture).
	work int64
	// files is for the bytes of pictures that are files of their own, as
	// they are read (JPEG, JPEG 2000, the images of an XPS document): the
	// limit. They are not counted in work, so that such a file can be
	// handed on as it is where there is no work left to make it what the
	// page shows. One read again, for another position, is (again). No
	// other library has such a count, for theirs decompress a picture with
	// the rest of the document: it is this package's.
	files int64
	// data is for the data handed on, whatever it was made of
	// (DecodeBudget.TakePictureData).
	data int64
	// layers is for the pictures made of the layers of a scanned page
	// (merged.go), by their pixels: as much as work was when the document
	// began. It is apart from work so that no image is without its data
	// for pictures made of others before it: where layers is used up, the
	// images of a page are given each for itself, as without this. It is
	// this package's, and one for a PDF document and those embedded in it.
	layers int64
}

// again returns what a file that is read again is taken from, where took is
// what reading it took before: from work while there is enough of it, so
// that the files after it lose nothing by it; 0 is for one not read yet.
func (r *pictureRoom) again(took int64) *int64 {
	if took > 0 && took <= r.work {
		return &r.work
	}
	return &r.files
}

// read takes n for what is read of the file's objects for a picture, from
// work while there is any.
func (r *pictureRoom) read(n int64) {
	if r.work > 0 {
		r.work -= n
	} else {
		r.files -= n
	}
}

// from sets what is left for work and for data to what d has.
func (r *pictureRoom) from(d *gofastcore.DecodeBudget) {
	r.work, r.data = d.PictureLeft(), d.PictureDataLeft()
}

// settle takes from d what was taken here: no more is left there than is
// here. Nothing else takes from d meanwhile, because the documents that
// share a budget are read one after another.
func (r *pictureRoom) settle(d *gofastcore.DecodeBudget) {
	d.TakePicture(0, d.PictureLeft()-max(r.work, 0))
	d.TakePictureData(d.PictureDataLeft() - r.data)
}

// newPictureRoom returns the room of a document that is in no other PDF
// document: files for the files of its pictures, and what d has.
func newPictureRoom(files int64, d *gofastcore.DecodeBudget) *pictureRoom {
	r := &pictureRoom{files: files}
	r.from(d)
	r.layers = r.work
	return r
}

// pictureRoomKey is the key of the room for the files of pictures in a
// context.
type pictureRoomKey struct{}

// roomForPictures sets the room for the pictures of st, and returns a
// context that carries that for their files to the documents embedded in
// this one: a PDF in a PDF takes from the same.
//
// One that is embedded in a document of another kind has for files what is
// left of the limit they share, and what it takes of it is gone for what
// comes after it there (state.end), or a file of a thousand documents would
// have it a thousand times over.
func (st *state) roomForPictures(ctx context.Context) context.Context {
	room, ok := ctx.Value(pictureRoomKey{}).(*pictureRoom)
	if !ok {
		st.had, st.shared = max(st.budget, 0), st.embedded
		room = newPictureRoom(st.had, st.dec)
		ctx = context.WithValue(ctx, pictureRoomKey{}, room)
	}
	room.from(st.dec)
	st.pictures, st.making.data = room, room.data
	return ctx
}

// storedImage is an image as the file stores it, whatever the positions it
// is shown in.
type storedImage struct {
	id string
	// kind is how its data is delivered, once known is set.
	kind  imageKind
	known bool
	// took is what reading its file took, for a JPEG or an image of an XPS
	// document (pictureRoom.again).
	took int64
	// read is the first image whose data is to be that of the file, in the
	// order they are read in: no other is read or counted for it.
	read *givenImage
	// holder is the one whose block has the data under this ID, or had it,
	// once its part is handed on (deliver): all others with the ID say the
	// same of it.
	holder *givenImage
}

// storedImage returns what is known of the image with the ID id.
func (st *state) storedImage(id string) *storedImage {
	s := st.fileImages[id]
	if s == nil {
		if s = (&storedImage{id: id}); st.fileImages == nil {
			st.fileImages = map[string]*storedImage{}
		}
		st.fileImages[id] = s
	}
	return s
}

// givenImage is an image whose data was given, or was to be, in the
// position it is shown in.
type givenImage struct {
	// of is the image as it is stored, nil for one that has no number.
	of *storedImage
	// pic is its picture, once done is closed, or at once where done is
	// nil: its media type is empty where no data was given.
	pic    picture
	failed string // what reading or making it panicked with
	done   chan struct{}
	// again is set where the data is that of of.read, which has it.
	again bool
	// Why there is no data: a bound, or a reason in words. Both are said
	// when the part is handed on (deliver).
	bound *file.Bound
	why   string
	// notes is what reading it found in the file, done to the file when
	// the part is handed on (deliver), and room what there was for the
	// pictures before it was read.
	notes *file.Record
	room  pictureRoom
	// order is its number among the images read, from 1, and size the
	// bytes of its data that are counted (pictureMaker.finished).
	order int
	size  int64
}

// The data handed on is bounded in the order the images are read in,
// which is that of the pages: the first that does not fit what is left,
// and all after it, have none. Which that is, is known once all before it
// are made. But what the images made so far take is known at any time, and
// where it is too much already for one of them, with those before it that
// are made, that one is past the end, whatever the others take. So no more
// is ever held than the bound, beside the pictures being made.

// next gives the image its number, room being what there is for it, and
// reports whether it is past the end already: it need not be read. Whether
// one past the end is read depends on what is made by then, so nothing that
// reading it does may show but in the images after it, which are past the
// end too: the object streams it uses are no page's, what it finds in the
// file is not told (notes), and what it takes is given back
// (settlePictures).
func (p *pictureMaker) next(g *givenImage, room pictureRoom) (past bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.images = append(p.images, g)
	g.order, g.room = len(p.images), room
	return p.cut > 0 && g.order >= p.cut
}

// past reports whether the image is past the end of the data handed on.
// For one that is made, with all before it, that does not change.
func (p *pictureMaker) past(g *givenImage) bool {
	if g.order == 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cut > 0 && g.order >= p.cut
}

// finished counts the data of an image that is made.
func (p *pictureMaker) finished(g *givenImage) {
	g.pic.data = fitted(g.pic.data)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cut > 0 && g.order >= p.cut {
		g.pic.data = nil
		return
	}
	g.size = int64(len(g.pic.data))
	if p.given += g.size; p.given <= p.data {
		return
	}
	// One of them is past the end.
	sum := int64(0)
	for i, g := range p.images {
		if p.cut == 0 || i+1 < p.cut {
			if sum += g.size; sum <= p.data {
				continue
			}
			p.cut = i + 1
		}
		if g.size > 0 {
			p.given -= g.size
			g.size, g.pic.data = 0, nil
		}
	}
}

// fitted returns data in memory of its size, or an eighth more: what was
// written without knowing how long it gets has up to as much again, which
// nobody counts and the block would keep.
func fitted(data []byte) []byte {
	if cap(data)-len(data) > len(data)/8+64 {
		return bytes.Clone(data)
	}
	return data
}

// settlePictures takes what was handed on from the room for it, when all is
// made: nothing is left where there was an end. And it makes the count that
// this document shares with others say what is left.
func (st *state) settlePictures() {
	p := st.making
	if p == nil {
		return
	}
	p.wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.data -= p.given; p.cut > 0 {
		p.data = 0
		if p.cut < len(p.images) { // what the images after the first past the end took
			st.pictures.work, st.pictures.files = p.images[p.cut].room.work, p.images[p.cut].room.files
		}
	}
	p.given, p.images = 0, nil
	st.pictures.data = p.data
	st.pictures.settle(st.dec)
}

// page is called before a page is read and waits for a worker, and leave
// after it. Both do nothing without data to make, or with one worker.
func (p *pictureMaker) page() {
	if p == nil || p.workers <= 1 {
		return
	}
	p.mu.Lock()
	for p.busy >= p.workers || p.wanted {
		p.less.Wait()
	}
	p.busy++
	p.mu.Unlock()
}

func (p *pictureMaker) leave() {
	if p == nil || p.workers <= 1 {
		return
	}
	p.mu.Lock()
	p.busy--
	p.mu.Unlock()
	p.less.Broadcast()
}

// work is page for a picture, which goes before the pages: for the
// goroutine that puts them together.
func (p *pictureMaker) work() {
	if p.workers <= 1 {
		return
	}
	p.mu.Lock()
	p.wanted = true
	for p.busy >= p.workers {
		p.less.Wait()
	}
	p.wanted = false
	p.busy++
	p.mu.Unlock()
	p.less.Broadcast()
}

// hold counts n bytes that the picture being read is about to take, and
// waits until there is room for them beside the pictures being made. They
// are counted until start counts what making it takes, or let is called.
func (p *pictureMaker) hold(n int64) {
	if p.workers <= 1 {
		return
	}
	p.mu.Lock()
	for p.running > 0 && p.held+n > maxMakingBytes {
		p.less.Wait()
	}
	p.held += n
	p.kept += n
	p.mu.Unlock()
}

// let lets go of what was held for the picture being read.
func (p *pictureMaker) let() {
	p.mu.Lock()
	p.held -= p.kept
	p.kept = 0
	p.mu.Unlock()
}

// start has the picture of g made. It waits while there is no worker for
// it, or no memory.
func (p *pictureMaker) start(g *givenImage, m *making) {
	if p.workers <= 1 {
		p.make(g, m)
		return
	}
	p.let()
	p.hold(m.held)
	p.work()
	if m.inTurn {
		p.make(g, m)
		p.leave()
		p.let()
		return
	}
	p.mu.Lock()
	p.kept = 0 // what it takes is now the picture's, until it is done
	p.running++
	p.mu.Unlock()
	g.done = make(chan struct{})
	go func() {
		p.make(g, m)
		close(g.done)
		p.mu.Lock()
		p.running--
		p.held -= m.held
		p.busy--
		p.mu.Unlock()
		p.less.Broadcast()
	}()
}

// end gives up what is still being made, and returns when nothing is.
func (p *pictureMaker) end() {
	p.release()
	p.stop.Store(true)
	p.wait()
}

// wait returns when nothing is being made.
func (p *pictureMaker) wait() {
	p.mu.Lock()
	for p.running > 0 {
		p.less.Wait()
	}
	p.mu.Unlock()
}

// make makes the picture of g, unless it is past the end of the data
// handed on, and counts it.
func (p *pictureMaker) make(g *givenImage, m *making) {
	if !p.past(g) {
		g.make(m, &p.stop)
		p.finished(g)
	}
}

// make makes the picture. A panic in a decoder or an encoder is kept for
// the image's page to say.
func (g *givenImage) make(m *making, stop *atomic.Bool) {
	defer func() {
		if r := recover(); r != nil {
			g.pic, g.failed = picture{}, internalError(r)
		}
	}()
	if stopped(stop) {
		g.pic = picture{}
		return
	}
	pic, err := m.run(stop)
	if err != nil {
		pic = picture{}
	}
	pic.limit = pic.limit || m.coarse
	g.pic = pic
}

// shownImage is an image block that says what the data of its image is;
// first is set for the one that has it.
type shownImage struct {
	img   *gofastcore.Image
	given *givenImage
	first bool
}

// givePicture has the picture of g made, where todo is left to do of it,
// and counts its data.
func (st *state) givePicture(g *givenImage, todo *making) {
	if todo != nil {
		st.making.start(g, todo)
		st.making.let()
		return
	}
	st.making.let()
	if g.of != nil && g.pic.file && !g.of.reads(g) {
		g.pic.data = nil // the block that has it comes before
	}
	st.making.finished(g)
}

// reads reports whether g is the first whose data is that of the file, and
// marks it as another's where it is not.
func (s *storedImage) reads(g *givenImage) bool {
	if s.read == nil {
		s.read = g
	}
	g.again = s.read != g
	return !g.again
}

// deliver gives the images of a part their data, once it is made, and
// says on the part which have none, and of which it is not as the page
// shows it. It reports whether all of it was made: it is not where the
// reading was ended, and the part is then not handed on.
func (st *state) deliver(part *gofastcore.Part, shown []shownImage) bool {
	var unshown corepicture.AsStored
	var damaged damage
	var cuts file.Cuts
	for _, s := range shown {
		g, of := s.given, s.given.of
		if g.done != nil {
			<-g.done
		}
		pic := &g.pic
		if st.making.past(g) {
			// Whatever reading it found, which depends on when the end was
			// known.
			if pic = (&picture{}); s.first {
				cuts.Add(boundPictureData, 1, 0)
				st.imagesCut = true
			}
		} else {
			if g.notes != nil {
				st.f.f.Note(g.notes)
				g.notes = nil
			}
			if s.first {
				st.saySo(part, &cuts, g)
			}
			if g.failed != "" || g.again && of.read.failed != "" {
				// The image's block stays, without its data.
				if s.img.MIME = ""; g.failed != "" && s.first {
					imageFailed(part, g.failed)
				}
				continue
			}
		}
		if of != nil && (pic.file || s.img.ID == of.id) {
			// The file's own bytes are those of the image as it is
			// stored, in whatever position the page shows it: its ID says
			// so, and the document has them once.
			if of.holder == nil && pic.mime != "" && !g.again {
				of.holder = g
			}
			if has := of.holder; has == nil {
				continue
			} else if s.img.ID = of.id; has != g {
				pic.data, s.first = nil, false
				pic = &picture{mime: has.pic.mime, width: has.pic.width, height: has.pic.height, stored: pic.stored}
			}
		}
		if pic.mime == "" {
			continue
		}
		if s.first {
			s.img.Data, pic.data = pic.data, nil // held by the block alone
			if pic.damaged != nil {
				damaged.add(pic.damaged.Error())
			}
		}
		// The block says what the data is: where a JPEG could not be made
		// as the page shows it, that is the file's own, of the size it is
		// stored in.
		s.img.MIME = pic.mime
		if pic.width > 0 {
			s.img.Width, s.img.Height = pic.width, pic.height
		}
		if pic.stored != "" {
			unshown.Add(printable(pic.stored))
		}
	}
	unshown.Warn(part)
	damaged.warn(part)
	warnCuts(part, &cuts)
	return st.making == nil || !stopped(st.stop)
}

// saySo says why an image has no data, or has it as the file stores it
// for a limit, on the part that would have it.
func (st *state) saySo(part *gofastcore.Part, cuts *file.Cuts, g *givenImage) {
	if g.bound != nil {
		cuts.Add(g.bound, 1, 0)
		switch g.bound {
		case boundPictureRoom, boundPictureFiles:
			st.imagesCut = true
		case boundPictureStream:
			st.imagesLong++
		}
	}
	if g.pic.limit {
		cuts.Add(boundPictures, 1, 0)
	}
	if g.why != "" {
		undelivered(part, g.why)
	}
}

// undelivered says that an image of the part has no data, and why, once
// for a part.
func undelivered(part *gofastcore.Part, why string) {
	if !part.Has(gofastcore.WarnImageUnsupportedEncoding) {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnImageUnsupportedEncoding,
			"the data of an image on the page is not included: "+printable(why))
	}
}

// imageFailed says that an image of the part could not be read for a
// panic, once for a part.
func imageFailed(part *gofastcore.Part, why string) {
	if !part.Has(gofastcore.WarnPartFailed) {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "an image on the page could not be read: "+why)
	}
}
