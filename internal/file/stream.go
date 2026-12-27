// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	zlib "github.com/go-fast-docs/go-fast-core/inflate"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// ErrTruncated is returned with the data read so far when a stream
// decodes to more than the limit.
var ErrTruncated = fmt.Errorf("%w: decoded stream is larger than the limit", gofastcore.ErrLimitExceeded)

// rawStream returns the bytes of a stream as stored in the file, before
// decryption and filters. The slice points into the input.
func (f *File) rawStream(stm syntax.Value, depth int) ([]byte, error) {
	start, end, repaired, err := f.rawBounds(stm, depth)
	if err != nil {
		return nil, err
	}
	switch repaired {
	case endByKeyword:
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			"some streams have a wrong or missing /Length; their end was found by their endstream keyword")
	case endByLength:
		f.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
			"some streams are not followed by an endstream keyword, where their /Length says they end or anywhere after; they were read as long as their /Length says")
	}
	return f.data[start:end], nil
}

// streamEnd says how the end of a stream was found, when not as the
// format has it.
type streamEnd uint8

const (
	// endAsWritten: endstream follows the data that /Length counts.
	endAsWritten streamEnd = iota
	// endByKeyword: /Length was wrong, or was missing, not a number or
	// past the end of the file, and the end was found by the endstream
	// keyword.
	endByKeyword
	// endByLength: no endstream follows where /Length says the data
	// ends, and none anywhere after it: the stream is as long as
	// /Length says.
	endByLength
)

// rawBounds returns where the data of a stream is in f.data, as written
// (still encoded and encrypted); repaired says how its end was found,
// when endstream does not follow the data that its /Length counts.
func (f *File) rawBounds(stm syntax.Value, depth int) (start, end int64, repaired streamEnd, err error) {
	start = stm.N
	if stm.Kind != syntax.Stream || start < 0 || start > int64(len(f.data)) {
		return 0, 0, endAsWritten, errors.New("not a stream")
	}
	length, ok := f.resolve(stm.Get("Length"), depth+1).Integer()
	// Compared without adding: a /Length near the greatest integer
	// added to start is a negative number, which is "inside the file".
	declared := ok && length >= 0 && length <= int64(len(f.data))-start
	if declared {
		// The length is right if endstream follows the data.
		if e := syntax.SkipSpace(f.data, int(start+length)); syntax.HasPrefixAt(f.data, e, "endstream") {
			return start, start + length, endAsWritten, nil
		}
	}
	// /Length is missing, not a number, or wrong: the stream ends where
	// endstream says it does.
	end = f.ends.next(f.data, start)
	if end < 0 {
		if declared {
			return start, start + length, endByLength, nil // the file is cut off; nothing better is known
		}
		return 0, 0, endAsWritten, errors.New("stream has no usable /Length and no endstream")
	}
	// The end-of-line before endstream is not part of the data.
	if end > start && f.data[end-1] == '\n' {
		end--
	}
	if end > start && f.data[end-1] == '\r' {
		end--
	}
	return start, end, endByKeyword, nil
}

// endstreams is the index of the endstream keywords of a file. It is
// made the first time a stream has to be ended by its keyword, in one
// pass over the file: a file of many streams with a wrong /Length, or
// with none, costs one pass and not one for each stream.
//
// The file is taken in blocks of endstreamBlock bytes, and the index
// keeps, for each block, where the first keyword at or after the
// beginning of the block begins. The first keyword at or after a
// position is then that of its block, when it is not before the
// position; or one found in what is left of the block, a search of
// less than endstreamBlock+8 bytes; or that of the next block.
//
// It takes four bytes for each block (eight in a file of 4 GiB or
// more): 1/64 of the size of the file, whatever the file holds, made at
// that size at once. It takes nothing in a file whose lengths are right.
type endstreams struct {
	once  sync.Once
	block int      // the size of a block; endstreamBlock when 0
	small []uint32 // a file below 4 GiB; noEndstream for none
	large []int64  // -1 for none
	// passes counts the passes made over the file, for the tests: one.
	passes atomic.Int32
	// searched counts the bytes searched for a keyword once the index is
	// made, for the tests: less than a block and a keyword for a stream.
	searched atomic.Int64
}

const (
	// endstreamBlock is the size of the blocks of the endstream index.
	endstreamBlock = 256
	// noEndstream is the entry of a block of a file below 4 GiB with no
	// keyword at or after its beginning: no keyword begins there, the
	// file being no longer than that.
	noEndstream = math.MaxUint32
)

var endstreamKeyword = []byte("endstream")

// make builds the index, in one pass over data.
func (e *endstreams) make(data []byte) {
	e.passes.Add(1)
	if e.block <= 0 {
		e.block = endstreamBlock
	}
	blocks := len(data)/e.block + 1
	wide := int64(len(data)) > math.MaxUint32
	if wide {
		e.large = make([]int64, blocks)
	} else {
		e.small = make([]uint32, blocks)
	}
	// The blocks up to that of a keyword that have no entry yet have it
	// as their first.
	b := 0
	set := func(upTo int, at int64) {
		for ; b <= upTo; b++ {
			if wide {
				e.large[b] = at
			} else {
				e.small[b] = uint32(at)
			}
		}
	}
	for pos := 0; ; {
		i := bytes.Index(data[pos:], endstreamKeyword)
		if i < 0 {
			break
		}
		set((pos+i)/e.block, int64(pos+i))
		pos += i + len(endstreamKeyword)
	}
	if wide {
		set(blocks-1, -1)
	} else {
		set(blocks-1, noEndstream)
	}
}

// first returns the entry of block b: where the first keyword at or
// after its beginning begins, or -1.
func (e *endstreams) first(b int64) int64 {
	if e.large != nil {
		if b >= int64(len(e.large)) {
			return -1
		}
		return e.large[b]
	}
	if b >= int64(len(e.small)) || e.small[b] == noEndstream {
		return -1
	}
	return int64(e.small[b])
}

// next returns where the first endstream keyword at or after start
// begins in data, or -1 if there is none.
func (e *endstreams) next(data []byte, start int64) int64 {
	e.once.Do(func() { e.make(data) })
	start = max(start, 0)
	if start >= int64(len(data)) {
		return -1
	}
	b := start / int64(e.block)
	at := e.first(b)
	if at < 0 || at >= start {
		return at
	}
	// The first keyword of the block is before start: another may begin
	// in what is left of the block.
	if to := min((b+1)*int64(e.block)+int64(len(endstreamKeyword))-1, int64(len(data))); start < to {
		e.searched.Add(to - start)
		if i := bytes.Index(data[start:to], endstreamKeyword); i >= 0 {
			return start + int64(i)
		}
	}
	return e.first(b + 1)
}

// StreamPlace returns where the data of a stream is in the input, as
// written (still encoded and encrypted): its offset from the first byte
// of the input, and its length. ok is false when it cannot be told.
func (f *File) StreamPlace(stm syntax.Value) (offset, length int64, ok bool) {
	start, end, _, err := f.rawBounds(stm, 0)
	if err != nil || end <= start {
		return 0, 0, false
	}
	return f.base + start, end - start, true
}

// Decode appends the decoded data of a stream to dst and returns the
// result. limit bounds the decoded size; 0 means the file's
// MaxStreamBytes.
//
// With ErrTruncated, and with an error from a damaged stream, the bytes
// decoded before the problem are returned too. The caller decides
// whether a prefix is useful.
func (f *File) Decode(stm syntax.Value, dst []byte, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = f.limits.MaxStreamBytes
	}
	return f.decode(stm, dst, limit, asStream, 0)
}

// DecodeCounted is Decode that also says what decoding took (filter), for
// what is counted against a limit: that is more than the length of the
// data where the stream has more than one filter, also with an error.
func (f *File) DecodeCounted(stm syntax.Value, dst []byte, limit int64) (data []byte, took int64, err error) {
	if limit <= 0 {
		limit = f.limits.MaxStreamBytes
	}
	return f.decodeTo(stm, dst, limit, asStream, 0, nil)
}

// DecodeAttached is Decode for the stream of an attached file: one that
// a file specification names in its /EF. In an encrypted file it is
// decrypted as the file encrypts its attached files (/EFF), which need
// not be how it encrypts its other streams; Decode decrypts as those.
// Which of the two a stream is, is decided by how it is reached and not
// by what the stream says of itself (cipherOf). took is as for
// DecodeCounted.
func (f *File) DecodeAttached(stm syntax.Value, dst []byte, limit int64) (data []byte, took int64, err error) {
	if limit <= 0 {
		limit = f.limits.MaxStreamBytes
	}
	return f.decodeTo(stm, dst, limit, asAttached, 0, nil)
}

// DecodeMetadata is Decode for the metadata stream of the document: the
// stream that the /Metadata of the catalog names. In a file whose
// encryption dictionary says /EncryptMetadata false it is not
// encrypted, and is read as written; in any other it is decrypted as
// any stream. Which stream that is, is decided by how it is reached and
// not by what the stream says of itself (cipherOf).
func (f *File) DecodeMetadata(stm syntax.Value, dst []byte, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = f.limits.MaxStreamBytes
	}
	return f.decode(stm, dst, limit, asMetadata, 0)
}

// reached says how a stream that is decoded was reached, which decides
// how it is decrypted.
type reached uint8

const (
	// asWritten: it is not decrypted: a cross-reference stream, which
	// is one because the cross-reference data is read from it
	// (readXRefStream), and not because it says /Type /XRef.
	asWritten reached = iota
	// asStream: as any stream of the file.
	asStream
	// asAttached: through the /EF of a file specification.
	asAttached
	// asMetadata: through the /Metadata of the catalog.
	asMetadata
)

// DecodeImage is Decode for the data of an image. An image can end its
// chain of filters with a codec of its own: JPEG (DCTDecode), JPEG 2000
// (JPXDecode), CCITT fax or JBIG2. Those are not decoded here: the data
// is returned as that codec has it, with the filter's name in codec.
// codec is empty when the data is the image's samples. took is as for
// DecodeCounted.
func (f *File) DecodeImage(stm syntax.Value, dst []byte, limit int64) (data []byte, codec string, took int64, err error) {
	if limit <= 0 {
		limit = f.limits.MaxStreamBytes
	}
	data, took, err = f.decodeTo(stm, dst, limit, asStream, 0, &codec)
	return data, codec, took, err
}

func (f *File) decode(stm syntax.Value, dst []byte, limit int64, how reached, depth int) ([]byte, error) {
	data, _, err := f.decodeTo(stm, dst, limit, how, depth, nil)
	return data, err
}

func (f *File) decodeTo(stm syntax.Value, dst []byte, limit int64, how reached, depth int, codec *string) (_ []byte, took int64, _ error) {
	raw, err := f.rawStream(stm, depth)
	if err != nil {
		return dst, 0, err
	}
	// A stream damaged in its encryption is decrypted as far as it goes;
	// the error is returned with whatever the filters make of the rest.
	var damage error
	if how != asWritten && f.enc != nil {
		kind, err := f.streamCipher(stm, depth, how)
		if err != nil {
			return dst, 0, err
		}
		n := len(raw)
		raw, damage = f.enc.decrypt(kind, raw, stm.Obj, stm.Gen)
		if damage != nil && len(raw) == 0 {
			return dst, int64(n), damage
		}
	}
	return f.filter(stm, raw, dst, limit, depth, codec, damage)
}

// DecodeImageBytes is DecodeImage for the data of an inline image: raw,
// with the filters its dictionary names. It is part of a content stream,
// decrypted with it, and is not decrypted again.
func (f *File) DecodeImageBytes(dict syntax.Value, raw, dst []byte, limit int64) (data []byte, codec string, took int64, err error) {
	if limit <= 0 {
		limit = f.limits.MaxStreamBytes
	}
	data, took, err = f.filter(dict, raw, dst, limit, 0, &codec, nil)
	return data, codec, took, err
}

// filter applies the filters that the dictionary of a stream names to
// its data, raw. damage is an error of decryption, returned when nothing
// worse happens.
//
// took is the work: the bytes that each filter put out, or took in where
// those are more and it was not ended by limit; also where the data ends in
// an error. Of one filter, or none, that is what the data decodes to; a
// chain of them can make much of little on the way, and nothing at its end.
// limit bounds what each of the 8 at most puts out, so took is no more than
// 8 times the greater of limit and the length of raw. Who gives a small
// limit for a stream of any length counts the length too (StreamPlace).
func (f *File) filter(stm syntax.Value, raw, dst []byte, limit int64, depth int, codec *string, damage error) (_ []byte, took int64, err error) {
	filters := f.resolve(stm.Get("Filter"), depth+1)
	parms := f.resolve(stm.Get("DecodeParms"), depth+1)
	var names, parmList []syntax.Value
	switch filters.Kind {
	case syntax.Null:
	case syntax.Name:
		names, parmList = []syntax.Value{filters}, []syntax.Value{parms}
	case syntax.Array:
		names = filters.List
		parmList = parms.Elems()
	default:
		return dst, 0, fmt.Errorf("%w: /Filter is a %s", gofastcore.ErrMalformed, filters.Kind)
	}
	if len(names) == 0 {
		if int64(len(raw)) > limit {
			return append(dst, raw[:limit]...), limit, ErrTruncated
		}
		if dst == nil {
			return raw, int64(len(raw)), damage // no copy: the caller must not modify it
		}
		return append(dst, raw...), int64(len(raw)), damage
	}
	if len(names) > 8 {
		return dst, 0, fmt.Errorf("%w: %d chained filters", gofastcore.ErrMalformed, len(names))
	}

	// Each filter's output is the next one's input. Only the last writes
	// into dst.
	data := raw
	for i, name := range names {
		name = f.resolve(name, depth+1)
		var parm syntax.Value
		if i < len(parmList) {
			parm = f.resolve(parmList[i], depth+1)
		}
		last := i == len(names)-1
		var out []byte
		start := 0
		if last {
			out, start = dst, len(dst)
		}
		predict := false
		switch filterName(name) {
		case "FlateDecode":
			out, err = inflate(out, data, limit)
			predict = true
		case "LZWDecode":
			early := true
			if e, ok := f.resolve(parm.Get("EarlyChange"), depth+1).Integer(); ok && e == 0 {
				early = false
			}
			out, err = lzwDecode(out, data, limit, early)
			predict = true
		case "ASCIIHexDecode":
			out, err = asciiHexDecode(out, data, limit)
		case "ASCII85Decode":
			out, err = ascii85Decode(out, data, limit)
		case "RunLengthDecode":
			out, err = runLengthDecode(out, data, limit)
		case "Crypt":
			// Decryption is done before the filters, with the cipher
			// this filter names (streamCipher). Here the data passes
			// through. In a file that is not encrypted, only the
			// Identity filter means anything.
			if n := f.resolve(parm.Get("Name"), depth+1); f.enc == nil && !n.IsNull() && !n.IsName("Identity") {
				return dst, took, fmt.Errorf("%w: crypt filter /%s in a file that is not encrypted", gofastcore.ErrUnsupported, n.NameString())
			}
			out = append(out, data...)
		case "DCTDecode", "DCT", "JPXDecode", "CCITTFaxDecode", "CCF", "JBIG2Decode":
			if codec == nil || !last {
				return dst, took, fmt.Errorf("%w: stream filter /%s", gofastcore.ErrUnsupported, name.NameString())
			}
			// What the filters before it produced is the codec's input.
			*codec = name.NameString()
			if int64(len(data)) > limit {
				data, damage = data[:limit], ErrTruncated
			}
			if i == 0 {
				took = int64(len(data))
			}
			return append(dst, data...), took, damage
		default:
			return dst, took, fmt.Errorf("%w: stream filter /%s", gofastcore.ErrUnsupported, name.NameString())
		}
		if n := int64(len(out) - start); err == ErrTruncated {
			took += n // how much of its input it read is not known
		} else {
			took += max(n, int64(len(data)))
		}
		if predict && parm.IsDict() {
			var perr error
			if out, perr = f.unpredict(out, start, parm, depth); err == nil {
				err = perr
			}
		}
		if err != nil {
			if last {
				return out, took, err
			}
			return dst, took, err
		}
		data = out
	}
	return data, took, damage
}

// filterName returns the full name of a stream filter. The abbreviations
// are defined for inline images only, but occur on streams and are
// accepted by other readers.
func filterName(v syntax.Value) string {
	switch name := v.NameString(); name {
	case "Fl":
		return "FlateDecode"
	case "LZW":
		return "LZWDecode"
	case "AHx":
		return "ASCIIHexDecode"
	case "A85":
		return "ASCII85Decode"
	case "RL":
		return "RunLengthDecode"
	default:
		return name
	}
}

// inflate appends the zlib-decompressed form of src to dst, with the
// decompressor of go-fast-core, which was this library's. It stops at
// limit bytes of output with ErrTruncated. On a damaged stream it returns
// what was decompressed before the damage, with the error.
func inflate(dst, src []byte, limit int64) ([]byte, error) {
	out, err := zlib.Zlib(dst, src, limit)
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, zlib.ErrLimit):
		return out, ErrTruncated
	}
	return out, fmt.Errorf("%w: %v", gofastcore.ErrMalformed, err)
}

// unpredict undoes the predictor named in a filter's parameters on
// data[start:], in place, and returns the possibly shortened slice.
func (f *File) unpredict(data []byte, start int, parm syntax.Value, depth int) ([]byte, error) {
	predictor, _ := f.resolve(parm.Get("Predictor"), depth+1).Integer()
	if predictor <= 1 {
		return data, nil
	}
	intParm := func(key string, def int64) int64 {
		if n, ok := f.resolve(parm.Get(key), depth+1).Integer(); ok && n > 0 {
			return n
		}
		return def
	}
	columns, colors, bpc := intParm("Columns", 1), intParm("Colors", 1), intParm("BitsPerComponent", 8)
	if columns > 1<<20 || colors > 32 || bpc > 16 {
		return data, fmt.Errorf("%w: predictor parameters out of range", gofastcore.ErrMalformed)
	}
	if predictor == 2 {
		return untiff(data, start, columns, colors, bpc)
	}
	if predictor < 10 {
		return data, fmt.Errorf("%w: predictor %d", gofastcore.ErrUnsupported, predictor)
	}
	bpp := int((colors*bpc + 7) / 8)            // bytes per pixel, rounded up
	rowLen := int((columns*colors*bpc + 7) / 8) // bytes per row, without the tag
	in := data[start:]
	out := in[:0]
	var prev []byte
	for len(in) >= 1 {
		tag := in[0]
		row := in[1:]
		if len(row) > rowLen {
			row = row[:rowLen]
		}
		in = in[1+len(row):]
		// Writing a row at out never overtakes reading it: the output is
		// one byte per row behind the input.
		cur := out[len(out) : len(out)+len(row)]
		for i, x := range row {
			var a, b, c byte // left, above, above-left
			if i >= bpp {
				a = cur[i-bpp]
			}
			if prev != nil && i < len(prev) {
				b = prev[i]
				if i >= bpp {
					c = prev[i-bpp]
				}
			}
			switch tag {
			case 1:
				x += a
			case 2:
				x += b
			case 3:
				x += byte((int(a) + int(b)) / 2)
			case 4:
				x += paeth(a, b, c)
			}
			cur[i] = x
		}
		out = out[:len(out)+len(row)]
		prev = cur
	}
	return data[:start+len(out)], nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// --- object streams ---

// objStm is a decoded object stream: the objects' text and where each
// one starts.
type objStm struct {
	data  []byte
	first int
	nums  []int64
	offs  []int32
	// byNum lists the indexes of nums in the order of the numbers there,
	// equal numbers in the order of their indexes. It is made the first
	// time an object is not at the index it was asked for at (find): a
	// stream whose indexes are right has none. It takes four bytes for
	// an entry of the header, which is not counted in size.
	byNum     []int32
	byNumOnce sync.Once
	// probes counts the entries of the header looked at to find objects
	// by their number, for the tests.
	probes atomic.Int64
}

// find returns the index of the first entry of the header for object
// num, or -1 if it has none. A stream of many objects whose indexes are
// all wrong is sorted once, and each object is then found by halving.
func (s *objStm) find(num int64) int {
	s.byNumOnce.Do(func() {
		s.byNum = make([]int32, len(s.nums))
		for i := range s.byNum {
			s.byNum[i] = int32(i)
		}
		slices.SortFunc(s.byNum, func(a, b int32) int {
			if c := cmp.Compare(s.nums[a], s.nums[b]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
	})
	steps := int64(0)
	i, ok := slices.BinarySearchFunc(s.byNum, num, func(at int32, num int64) int {
		steps++
		return cmp.Compare(s.nums[at], num)
	})
	s.probes.Add(steps)
	if !ok {
		return -1
	}
	return int(s.byNum[i])
}

// objStmCache keeps decoded object streams, up to a byte budget: what
// their data and their tables of objects take. Parsed objects are cached
// by the File itself, so a stream is only needed again for objects not
// read yet.
type objStmCache struct {
	mu    sync.Mutex
	stms  map[int64]*objStm
	order []int64
	bytes int64
	// recs holds, of each stream decoded once, what decoding it used and
	// found, kept when the stream is let go.
	recs map[int64]*stmRec
}

// stmRec is what decoding an object stream used and found. It is the
// same whoever decodes it: the stream is decoded to MaxStreamBytes, as
// far as it goes, through a view of its own (Record). The file is
// charged for it, against Limits.MaxDecodedBytes, once.
type stmRec struct {
	obj  int64 // the object number of the stream
	size int64 // what it decodes to
	// fx is what decoding it used and found: the object streams of the
	// objects its dictionary refers to, its warnings, and its cut at
	// MaxStreamBytes, when it decodes to more.
	fx *Record
	// charged is set once the file has been charged for it.
	charged atomic.Bool
}

// deps returns the keys of the object streams that decoding the stream
// used.
func (r *stmRec) deps() []int64 {
	if r.fx == nil {
		return nil
	}
	return r.fx.stms
}

// rec returns the record of the stream with the given key, or nil if it
// has not been decoded.
func (c *objStmCache) rec(key int64) *stmRec {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.recs[key]
}

// size is what a decoded object stream takes in the cache.
func (s *objStm) size() int64 { return int64(len(s.data)) + 12*int64(cap(s.nums)) }

// objStm returns the object stream with the given cache key, as
// loadObjStm does, if f may use it (useStm): errObjStmSpent if not.
func (f *File) objStm(key int64, depth int, get func(*File) syntax.Value) (*objStm, *stmRec, error) {
	if !f.mayDecode(key) {
		return nil, nil, errObjStmSpent
	}
	s, rec, err := f.loadObjStm(key, depth, get)
	if rec != nil && !f.useStm(key, rec) {
		return nil, rec, errObjStmSpent
	}
	return s, rec, err
}

// loadObjStm returns the object stream with the given cache key, and
// what decoding it used and found. get fetches the stream object when
// it is not cached. Whoever decodes it, and whenever, it decodes the
// same: as far as MaxStreamBytes, read through a view of its own. rec is
// nil only when the stream was not decoded: it is no stream.
func (f *File) loadObjStm(key int64, depth int, get func(*File) syntax.Value) (*objStm, *stmRec, error) {
	c := &f.stms
	c.mu.Lock()
	s, rec := c.stms[key], c.recs[key]
	c.mu.Unlock()
	if s != nil {
		return s, rec, nil
	}

	var data []byte
	var err error
	var n, first int64
	var obj int64
	stmOK := true
	fx := f.Record(func(v *File) {
		stm := get(v)
		if stm.Kind != syntax.Stream {
			err, stmOK = fmt.Errorf("an object stream is a %s", stm.Kind), false
			return
		}
		obj = int64(stm.Obj)
		data, err = v.decode(stm, nil, v.limits.MaxStreamBytes, asStream, depth+1)
		n, _ = v.resolve(stm.Get("N"), depth+1).Integer()
		first, _ = v.resolve(stm.Get("First"), depth+1).Integer()
	})
	if f.GaveUp() {
		return nil, nil, errNotRead
	}
	if rec == nil {
		rec = &stmRec{obj: obj, size: int64(len(data)), fx: fx}
		if err == ErrTruncated {
			// Counted with what else decoding it found, once.
			if fx == nil {
				fx = &Record{}
				rec.fx = fx
			}
			fx.cuts.Add(boundObjStm, 1, 0)
		}
		c.mu.Lock()
		if c.recs == nil {
			c.recs = map[int64]*stmRec{}
		}
		if have := c.recs[key]; have != nil {
			rec = have
		} else {
			c.recs[key] = rec
		}
		c.mu.Unlock()
	}
	if !stmOK {
		return nil, rec, err
	}
	if err != nil && len(data) == 0 {
		return nil, rec, fmt.Errorf("object stream %d: %v", obj, err)
	}
	if n < 0 || first < 0 || first > int64(len(data)) || n > int64(len(data)) {
		return nil, rec, fmt.Errorf("object stream %d has /N %d and /First %d for %d bytes", obj, n, first, len(data))
	}
	// The header is N pairs of object number and offset, each of four
	// bytes at least, before First: no more are made room for than it
	// can hold, whatever N says.
	room := min(n, first/4+1)
	s = &objStm{data: data, first: int(first), nums: make([]int64, 0, room), offs: make([]int32, 0, room)}
	pos := 0
	for i := int64(0); i < n; i++ {
		// Each number has a digit at least: ParseNumber reads none as 0,
		// and the header would never end.
		at := syntax.SkipSpace(data, pos)
		a, end := syntax.ParseNumber(data, at)
		at2 := syntax.SkipSpace(data, end)
		b, end2 := syntax.ParseNumber(data, at2)
		if a.Kind != syntax.Int || b.Kind != syntax.Int || end == at || end2 == at2 || end2 > int(first) || b.N < 0 {
			break
		}
		pos = end2
		s.nums = append(s.nums, a.N)
		// An offset past what an int32 holds is past the stream, and is
		// kept as that: cut to 32 bits it would be another offset, 0
		// for 4294967296, and the object would be read from there.
		s.offs = append(s.offs, int32(min(b.N, math.MaxInt32)))
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stms == nil {
		c.stms = map[int64]*objStm{}
	}
	if existing := c.stms[key]; existing != nil {
		return existing, rec, nil
	}
	c.stms[key] = s
	c.order = append(c.order, key)
	c.bytes += s.size()
	for c.bytes > f.limits.ObjStmCacheBytes && len(c.order) > 1 {
		oldest := c.order[0]
		c.order = c.order[1:]
		c.bytes -= c.stms[oldest].size()
		delete(c.stms, oldest)
	}
	return s, rec, nil
}

// errObjStmSpent is the error of an object stream that is not decoded
// because the limit on decoded bytes has been reached.
var errObjStmSpent = errors.New("not decoded: the limit on decoded bytes was reached")

// boundObjStm is the bound of one object stream: what it decodes to past
// Limits.MaxStreamBytes is not read.
var boundObjStm = &Bound{Key: "objstm", Message: func(n, _ int64) string {
	return fmt.Sprintf("object streams that decode to more than the limit for one stream were cut there; the objects past it are not read (%d streams)", n)
}}

// fromObjStm reads object num, expected at index idx of object stream
// stmNum. found says what reading it found: that it has more elements
// than maxElems, that it was not at idx and was found by its number,
// where bytes of it were read past.
func (f *File) fromObjStm(stmNum, num int64, idx, depth int, small bool) (v syntax.Value, found faults, err error) {
	s, _, err := f.objStm(stmNum, depth, func(v *File) syntax.Value { return v.object(stmNum, depth+1) })
	if errors.Is(err, errObjStmSpent) {
		return syntax.Value{}, faults{}, fmt.Errorf("object stream %d: %w", stmNum, err)
	}
	if err != nil {
		return syntax.Value{}, faults{}, err
	}
	return s.object(f, stmNum, num, idx, small)
}

// object reads object num from the stream, whose key is key (objStm),
// expected at index idx. found
// says what reading it found: cut, that it has more elements than
// maxElems, and was cut there; moved, that the stream has another object
// at idx, or none, and this one was found by its number in the header;
// skipped, where bytes of it were read past.
func (s *objStm) object(f *File, key, num int64, idx int, small bool) (_ syntax.Value, found faults, _ error) {
	if idx < 0 || idx >= len(s.nums) || s.nums[idx] != num {
		// The index is wrong; the header still says where the object is.
		if idx = s.find(num); idx < 0 {
			return syntax.Value{}, faults{}, fmt.Errorf("the object stream does not hold object %d", num)
		}
		found.moved = true
	}
	// Added as int64: on a system of 32 bits the sum of two numbers of
	// the file can be more than an int holds.
	at := int64(s.first) + int64(s.offs[idx])
	if at > int64(len(s.data)) {
		return syntax.Value{}, faults{}, fmt.Errorf("object %d lies outside its object stream", num)
	}
	p := syntax.NewParser(s.data, int(at), f.limits.MaxNesting)
	if small {
		// Read only as far as bigElems, to know whether the object is big:
		// found.cut says so. The value is not kept, and the big turn is not
		// taken (parseSmall).
		v, big, err := f.parseSmall(&p)
		found.cut, found.skipped = big, p.Skipped
		if err == io.EOF || errors.Is(err, syntax.ErrSyntax) {
			found.empty = true
			return syntax.Value{}, found, nil
		}
		return v, found, err
	}
	v, err := f.parse(&p, bigKey{stm: key, at: int(at)})
	found.cut, found.skipped = p.Cut, p.Skipped
	if err == io.EOF || errors.Is(err, syntax.ErrSyntax) {
		found.empty = true
		return syntax.Value{}, found, nil
	}
	return v, found, err
}

// detach gives an object that was just parsed from an object stream names and
// strings of its own, also the empty ones: kept, it does not keep the stream.
func detach(v *syntax.Value) {
	_, n := count(v)
	move(v, make([]byte, 0, n))
}

func move(v *syntax.Value, own []byte) []byte {
	if v.Data != nil {
		own = append(own, v.Data...)
		v.Data = own[len(own)-len(v.Data) : len(own) : len(own)]
	}
	for i := range v.List {
		if e := &v.List[i]; e.Data != nil || len(e.List) > 0 {
			own = move(e, own)
		}
	}
	return own
}

// movedInStm is the warning of objects that their object stream has at
// another index than the cross-reference data says.
var movedInStm = gofastcore.Warning{Code: gofastcore.WarnInputRepaired, Severity: gofastcore.SeverityInfo,
	Message: "the cross-reference data gives some objects an index in their object stream that another object has there, or none; they were found by their number in the stream's header"}
