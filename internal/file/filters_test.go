// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"compress/lzw"
	"encoding/ascii85"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// Encoders, written here so that the decoders are checked against an
// independent implementation.

func encodeASCII85(data []byte) []byte {
	var buf bytes.Buffer
	w := ascii85.NewEncoder(&buf)
	w.Write(data)
	w.Close()
	buf.WriteString("~>")
	return buf.Bytes()
}

func encodeRunLength(data []byte) []byte {
	var out []byte
	for i := 0; i < len(data); {
		// A run of equal bytes, or a stretch of differing ones.
		run := 1
		for i+run < len(data) && run < 128 && data[i+run] == data[i] {
			run++
		}
		if run >= 2 {
			out = append(out, byte(257-run), data[i])
			i += run
			continue
		}
		n := 1
		for i+n < len(data) && n < 128 && (i+n+1 >= len(data) || data[i+n] != data[i+n+1]) {
			n++
		}
		out = append(out, byte(n-1))
		out = append(out, data[i:i+n]...)
		i += n
	}
	return append(out, 128)
}

// encodeLZW uses compress/lzw, which implements the variant without the
// early code-size change (/EarlyChange 0).
func encodeLZW(data []byte) []byte {
	var buf bytes.Buffer
	w := lzw.NewWriter(&buf, lzw.MSB, 8)
	w.Write(data)
	w.Close()
	return buf.Bytes()
}

// samples returns inputs of several kinds and sizes.
func samples() map[string][]byte {
	rng := rand.New(rand.NewPCG(1, 2))
	random := make([]byte, 70000)
	for i := range random {
		random[i] = byte(rng.Uint32())
	}
	var text strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&text, "line %d of some repetitive text. ", i)
	}
	return map[string][]byte{
		"empty":      nil,
		"one byte":   {0x41},
		"two bytes":  {0, 0xFF},
		"three":      []byte("abc"),
		"four zeros": {0, 0, 0, 0},
		"five":       []byte("hello"),
		"runs":       bytes.Repeat([]byte{7}, 1000),
		"mixed runs": append(bytes.Repeat([]byte("ab"), 300), bytes.Repeat([]byte{0}, 700)...),
		"all bytes": func() []byte {
			b := make([]byte, 256)
			for i := range b {
				b[i] = byte(i)
			}
			return b
		}(),
		"text":        []byte(text.String()),
		"random":      random,
		"random tail": random[:4097],
	}
}

func TestFilterRoundTrips(t *testing.T) {
	type filter struct {
		encode func([]byte) []byte
		decode func(dst, src []byte, limit int64) ([]byte, error)
	}
	filters := map[string]filter{
		"ASCIIHex":  {func(d []byte) []byte { return []byte(hex.EncodeToString(d) + ">") }, asciiHexDecode},
		"ASCII85":   {encodeASCII85, ascii85Decode},
		"RunLength": {encodeRunLength, runLengthDecode},
		"LZW":       {encodeLZW, func(dst, src []byte, limit int64) ([]byte, error) { return lzwDecode(dst, src, limit, false) }},
	}
	for fname, f := range filters {
		for sname, data := range samples() {
			enc := f.encode(data)
			got, err := f.decode(nil, enc, 1<<30)
			if err != nil || !bytes.Equal(got, data) {
				t.Errorf("%s, %s: %d bytes back from %d, error %v", fname, sname, len(got), len(data), err)
				continue
			}
			// Appending keeps the prefix.
			if got, _ := f.decode([]byte("head"), enc, 1<<30); !bytes.Equal(got, append([]byte("head"), data...)) {
				t.Errorf("%s, %s: appending changed the result", fname, sname)
			}
			// A limit below the size gives exactly the first limit bytes.
			if len(data) > 10 {
				limit := int64(len(data) / 2)
				got, err := f.decode(nil, enc, limit)
				if !errors.Is(err, gofastcore.ErrLimitExceeded) || !bytes.Equal(got, data[:limit]) {
					t.Errorf("%s, %s, limit %d: %d bytes, error %v", fname, sname, limit, len(got), err)
				}
				// A limit equal to the size is not exceeded.
				if got, err := f.decode(nil, enc, int64(len(data))); err != nil || !bytes.Equal(got, data) {
					t.Errorf("%s, %s, limit = size: %d bytes, error %v", fname, sname, len(got), err)
				}
			}
		}
	}
}

func TestLZWReferenceVectors(t *testing.T) {
	// The example of ISO 32000-1, 7.4.4.2.
	got, err := lzwDecode(nil, []byte{0x80, 0x0B, 0x60, 0x50, 0x22, 0x0C, 0x0C, 0x85, 0x01}, 1<<20, true)
	if err != nil || string(got) != "-----A---B" {
		t.Errorf("specification example: %q, %v", got, err)
	}
	// 26,400 bytes encoded by Ghostscript's LZWEncode, which changes the
	// code size early, as PDF does by default. The data is long enough
	// to fill the table and clear it several times.
	enc, err := os.ReadFile("testdata/lzw-ghostscript.bin")
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for i := range 400 {
		fmt.Fprintf(&want, "line %04d of some repetitive text for the LZW encoder to work on. ", i)
	}
	got, err = lzwDecode(nil, enc, 1<<20, true)
	if err != nil || string(got) != want.String() {
		t.Errorf("Ghostscript stream: %d bytes, error %v; want %d bytes", len(got), err, want.Len())
	}
	// Read with the wrong setting it must not come out right.
	if got, _ := lzwDecode(nil, enc, 1<<20, false); string(got) == want.String() {
		t.Error("the early-change setting makes no difference")
	}
}

func TestFilterDamage(t *testing.T) {
	cases := []struct {
		name string
		run  func() ([]byte, error)
		want string
		fail bool
	}{
		{"hex: odd digit count", func() ([]byte, error) { return asciiHexDecode(nil, []byte("48 65 6c 6c 6f 7>"), 99) }, "Hellop", false},
		{"hex: no end marker", func() ([]byte, error) { return asciiHexDecode(nil, []byte("4865"), 99) }, "He", false},
		{"hex: data after the marker", func() ([]byte, error) { return asciiHexDecode(nil, []byte("48>65"), 99) }, "H", false},
		{"85: z and white space", func() ([]byte, error) { return ascii85Decode(nil, []byte("z \n87cUR\tDZ~>"), 99) }, "\x00\x00\x00\x00Hello", false},
		{"85: start marker", func() ([]byte, error) { return ascii85Decode(nil, []byte("<~87cURDZ~>"), 99) }, "Hello", false},
		{"85: no end marker", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURDZ"), 99) }, "Hello", false},
		{"85: invalid byte", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cUR\x7fDZ~>"), 99) }, "Hell", true},
		{"85: single trailing character", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cUR8~>"), 99) }, "Hell", false},
		// A group stands for 32 bits: one that says more is a fault of
		// the data, and was taken modulo 2^32 with nothing said.
		{"85: the greatest group", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURs8W-!DZ~>"), 99) }, "Hell\xff\xff\xff\xffo", false},
		{"85: a group past 32 bits", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURs8W-\"DZ~>"), 99) }, "Hell", true},
		{"85: the highest digits", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURuuuuuDZ~>"), 99) }, "Hell", true},
		{"85: a group past 32 bits, and the limit before it", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURs8W-\"DZ~>"), 4) }, "Hell", true},
		{"85: a short last group for three bytes of 255", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURs8W*~>"), 99) }, "Hell\xff\xff\xff", false},
		{"85: a short last group filled up past 32 bits", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURs8W-~>"), 99) }, "Hell", true},
		{"85: a short last group past 32 bits as written", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURuuuu~>"), 99) }, "Hell", true},
		{"85: a short last group past 32 bits, no end marker", func() ([]byte, error) { return ascii85Decode(nil, []byte("87cURuuuu"), 99) }, "Hell", true},
		{"run length: no end marker", func() ([]byte, error) { return runLengthDecode(nil, []byte{2, 'a', 'b', 'c', 254, 'x'}, 99) }, "abcxxx", false},
		{"run length: literal cut short", func() ([]byte, error) { return runLengthDecode(nil, []byte{9, 'a', 'b'}, 99) }, "ab", false},
		{"run length: repeat cut short", func() ([]byte, error) { return runLengthDecode(nil, []byte{0, 'a', 200}, 99) }, "a", false},
		{"lzw: undefined code", func() ([]byte, error) { return lzwDecode(nil, []byte{0x80, 0x0B, 0x7F, 0xFF}, 99, true) }, "-", true},
		{"lzw: starts with a table code", func() ([]byte, error) { return lzwDecode(nil, []byte{0x81, 0x80}, 99, true) }, "", true},
		{"lzw: no end code", func() ([]byte, error) { return lzwDecode(nil, []byte{0x80, 0x0B, 0x60, 0x50}, 99, true) }, "---", false},
	}
	for _, c := range cases {
		got, err := c.run()
		if string(got) != c.want || (err != nil) != c.fail {
			t.Errorf("%s: %q, error %v; want %q, error %v", c.name, got, err, c.want, c.fail)
		}
	}
}

// Every filter stops at its limit however much the input claims: a few
// kilobytes that expand to hundreds of megabytes if followed.
func TestFilterBombs(t *testing.T) {
	const limit = 1 << 20
	rl := bytes.Repeat([]byte{129, 0}, 1<<20)                  // 128 MB of zeros
	a85 := append(bytes.Repeat([]byte{'z'}, 64<<20), '~', '>') // 256 MB of zeros
	lz := encodeLZW(make([]byte, 256<<20))                     // 256 MB of zeros
	for name, run := range map[string]func() ([]byte, error){
		"RunLength": func() ([]byte, error) { return runLengthDecode(nil, rl, limit) },
		"ASCII85":   func() ([]byte, error) { return ascii85Decode(nil, a85, limit) },
		"LZW":       func() ([]byte, error) { return lzwDecode(nil, lz, limit, false) },
	} {
		var out []byte
		var err error
		var n uint64
		collectorOff(func() { n = pdftest.AllocBytes(func() { out, err = run() }) })
		if !errors.Is(err, ErrTruncated) || len(out) != limit {
			t.Errorf("%s: %d bytes, error %v", name, len(out), err)
		}
		if n > 8*limit {
			t.Errorf("%s: allocated %d MB for a 1 MB limit", name, n>>20)
		}
	}
}

// Filters on real streams: each alone, by full and abbreviated name, and
// chained, with content read through the File.
func TestFiltersOnStreams(t *testing.T) {
	text := []byte(strings.Repeat("content stream text ", 500))
	flate := pdftest.Deflate(text)
	cases := []struct {
		name, dict string
		data       []byte
	}{
		{"ASCIIHexDecode", "/Filter /ASCIIHexDecode", []byte(hex.EncodeToString(text) + ">")},
		{"AHx", "/Filter /AHx", []byte(hex.EncodeToString(text) + ">")},
		{"ASCII85Decode", "/Filter /ASCII85Decode", encodeASCII85(text)},
		{"A85", "/Filter [/A85]", encodeASCII85(text)},
		{"RunLengthDecode", "/Filter /RunLengthDecode", encodeRunLength(text)},
		{"RL", "/Filter /RL", encodeRunLength(text)},
		{"LZW without early change", "/Filter /LZWDecode /DecodeParms << /EarlyChange 0 >>", encodeLZW(text)},
		{"LZW abbreviated", "/Filter /LZW /DecodeParms << /EarlyChange 0 >>", encodeLZW(text)},
		{"Fl", "/Filter /Fl", flate},
		{"hex then flate", "/Filter [/ASCIIHexDecode /FlateDecode]", []byte(hex.EncodeToString(flate) + ">")},
		{"85 then flate", "/Filter [/ASCII85Decode /FlateDecode]", encodeASCII85(flate)},
		{"85 then LZW with parameters", "/Filter [/A85 /LZW] /DecodeParms [null << /EarlyChange 0 >>]", encodeASCII85(encodeLZW(text))},
		{"three filters", "/Filter [/AHx /A85 /Fl]", []byte(hex.EncodeToString(encodeASCII85(flate)) + ">")},
		{"identity crypt filter", "/Filter [/Crypt /FlateDecode] /DecodeParms [<< /Name /Identity >> null]", flate},
		{"crypt filter without a name", "/Filter /Crypt", text},
	}
	for _, c := range cases {
		b := doc(nil, "")
		b.Set(4, pdftest.Stream(c.dict, string(c.data)))
		f := open(t, b.Bytes())
		if got := content(t, f, 0); got != string(text) {
			t.Errorf("%s: %d bytes, want %d", c.name, len(got), len(text))
		}
	}
	for name, dict := range map[string]string{
		"image filter":       "/Filter /DCTDecode",
		"unknown filter":     "/Filter /NoSuchDecode",
		"named crypt filter": "/Filter /Crypt /DecodeParms << /Name /StdCF >>",
	} {
		b := doc(nil, "")
		b.Set(4, pdftest.Stream(dict, "data"))
		f := open(t, b.Bytes())
		if _, err := f.Decode(f.Resolve(f.Pages()[0].rootDict().Get("Contents")), nil, 0); !errors.Is(err, gofastcore.ErrUnsupported) {
			t.Errorf("%s: error %v, want ErrUnsupported", name, err)
		}
	}
}

// Predictors, each checked against rows encoded here.
func TestTIFFPredictor(t *testing.T) {
	for _, c := range []struct {
		name                 string
		columns, colors, bpc int
	}{{"gray 8", 5, 1, 8}, {"rgb 8", 4, 3, 8}, {"gray 16", 3, 1, 16}, {"rgb 16", 2, 3, 16}} {
		rng := rand.New(rand.NewPCG(3, 4))
		rowLen := c.columns * c.colors * c.bpc / 8
		plain := make([]byte, rowLen*4)
		for i := range plain {
			plain[i] = byte(rng.Uint32())
		}
		enc := append([]byte{}, plain...)
		stride := c.colors * c.bpc / 8
		for r := range 4 {
			row := enc[r*rowLen : (r+1)*rowLen]
			if c.bpc == 8 {
				for i := len(row) - 1; i >= stride; i-- {
					row[i] -= row[i-stride]
				}
			} else {
				for i := len(row) - 2; i >= stride; i -= 2 {
					v := uint16(row[i])<<8 | uint16(row[i+1])
					v -= uint16(row[i-stride])<<8 | uint16(row[i-stride+1])
					row[i], row[i+1] = byte(v>>8), byte(v)
				}
			}
		}
		for _, lz := range []bool{false, true} {
			dict := fmt.Sprintf("/Filter /FlateDecode /DecodeParms << /Predictor 2 /Columns %d /Colors %d /BitsPerComponent %d >>", c.columns, c.colors, c.bpc)
			data := pdftest.Deflate(enc)
			if lz {
				dict = fmt.Sprintf("/Filter /LZWDecode /DecodeParms << /EarlyChange 0 /Predictor 2 /Columns %d /Colors %d /BitsPerComponent %d >>", c.columns, c.colors, c.bpc)
				data = encodeLZW(enc)
			}
			b := doc(nil, "")
			b.Set(4, pdftest.Stream(dict, string(data)))
			f := open(t, b.Bytes())
			if got := content(t, f, 0); got != string(plain) {
				t.Errorf("%s, lzw=%v: wrong data", c.name, lz)
			}
		}
	}
	b := doc(nil, "")
	b.Set(4, pdftest.Stream("/Filter /FlateDecode /DecodeParms << /Predictor 2 /BitsPerComponent 4 >>", string(pdftest.Deflate([]byte("xx")))))
	f := open(t, b.Bytes())
	if _, err := f.Decode(f.Resolve(f.Pages()[0].rootDict().Get("Contents")), nil, 0); !errors.Is(err, gofastcore.ErrUnsupported) {
		t.Errorf("4-bit TIFF predictor: error %v, want ErrUnsupported", err)
	}
}

// hexReference decodes ASCIIHexDecode data with encoding/hex: the digits
// up to '>', an odd last one as the high half of a byte.
func hexReference(src []byte) []byte {
	if i := bytes.IndexByte(src, '>'); i >= 0 {
		src = src[:i]
	}
	var digits []byte
	for _, c := range src {
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' {
			digits = append(digits, c)
		}
	}
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	out, err := hex.DecodeString(string(digits))
	if err != nil {
		panic(err)
	}
	return out
}

// marked is a buffer of three bytes, "pre", with room after them that
// holds other bytes, as a buffer used before does: what a filter appends
// to it must be what it decoded, and nothing of the room.
func marked(room int) []byte {
	buf := bytes.Repeat([]byte{0xA5}, 3+room)
	copy(buf, "pre")
	return buf[:3]
}

// hexWritten writes data as hexadecimal digits with sep after every per
// digits.
func hexWritten(data []byte, per int, sep string) []byte {
	digits := hex.EncodeToString(data)
	var b bytes.Buffer
	for i := 0; i < len(digits); i++ {
		b.WriteByte(digits[i])
		if (i+1)%per == 0 {
			b.WriteString(sep)
		}
	}
	return b.Bytes()
}

// The limit of ASCIIHexDecode is on the bytes decoded. Data with white
// space among its digits is longer than twice what it decodes to: cut
// at half the limit's length in digits, it was given the limit's length
// all the same, and the bytes past those decoded were what the buffer
// held, or the length was more than the buffer had (a panic). Data that
// decoded to no more than the limit was said to be cut.
func TestASCIIHexLimit(t *testing.T) {
	payload := make([]byte, 100)
	for i := range payload {
		payload[i] = byte(i*37 + 11)
	}
	type form struct {
		name string
		src  []byte
		want []byte
	}
	forms := []form{
		{"no white space", hexWritten(payload, 1000, ""), payload},
		{"a space after every 2 digits", hexWritten(payload, 2, " "), payload},
		{"a line break after every 16 digits", hexWritten(payload, 16, "\r\n"), payload},
		{"a line break after every 32 digits", hexWritten(payload, 32, "\n"), payload},
		{"a space after every digit", hexWritten(payload, 1, " "), payload},
		{"ended by >, with more after it", append(hexWritten(payload, 2, " "), "> 41 42 43"...), payload},
		{"an odd number of digits", append(hexWritten(payload, 2, " "), 'C'), append(append([]byte{}, payload...), 0xC0)},
		{"three digits", []byte("ABC"), []byte{0xAB, 0xC0}},
		{"white space only", []byte(" \r\n\t  \n"), nil},
		{"nothing", nil, nil},
	}
	for _, f := range forms {
		n := int64(len(f.want))
		for _, limit := range []int64{0, 1, n / 2, n - 1, n, n + 1, 2 * n, 1 << 20} {
			if limit < 0 {
				continue
			}
			for _, room := range []int{0, 16, 4096} {
				out, err := asciiHexDecode(marked(room), f.src, limit)
				want := f.want[:min(n, limit)]
				if string(out[:3]) != "pre" || !bytes.Equal(out[3:], want) {
					t.Errorf("%s, limit %d, room %d: %d bytes %x, want the first %d of the data", f.name, limit, room, len(out)-3, out[3:], len(want))
				}
				if cut := err == ErrTruncated; cut != (n > limit) || err != nil && !cut {
					t.Errorf("%s, limit %d, room %d: error %v; the data decodes to %d bytes", f.name, limit, room, err, n)
				}
			}
		}
	}
}

// A stream of the filter through File.Decode, into a buffer that held
// another stream: the bytes are the stream's own, and their count is
// what limit.exceeded reports.
func TestASCIIHexStreamCutAtItsLimit(t *testing.T) {
	text := strings.Repeat("0123456789 own bytes\n", 100) // 2,100 bytes
	b := doc(nil, "")
	b.Set(4, pdftest.Stream("/Filter /ASCIIHexDecode", string(hexWritten([]byte(text), 32, "\n"))+">"))
	f := open(t, b.Bytes())
	stm := f.Resolve(f.Pages()[0].rootDict().Get("Contents"))
	for _, limit := range []int64{1, 1000, 2099, 2100, 2101, 4000, 0} {
		buf := bytes.Repeat([]byte("other stream "), 400)
		out, err := f.Decode(stm, buf[:0], limit)
		want := text
		if limit > 0 && limit < int64(len(text)) {
			want = text[:limit]
		}
		if string(out) != want {
			t.Errorf("limit %d: %d bytes, want the first %d of the stream: %.60q", limit, len(out), len(want), out)
		}
		if cut := err == ErrTruncated; cut != (len(want) < len(text)) || err != nil && !cut {
			t.Errorf("limit %d: error %v", limit, err)
		}
	}
}

// lzwCodes packs codes of nine bits, as LZW data begins and as it is
// again after every clear code.
func lzwCodes(codes ...int) []byte {
	var out []byte
	var bits uint32
	var n uint
	for _, c := range codes {
		bits = bits<<9 | uint32(c)
		n += 9
		for n >= 8 {
			out = append(out, byte(bits>>(n-8)))
			n -= 8
		}
	}
	if n > 0 {
		out = append(out, byte(bits<<(8-n)))
	}
	return out
}

// The byte that follows a clear code was appended with no look at the
// limit: data that is a clear code before every byte was decoded whole,
// however far past the limit it went.
func TestLZWLimitAfterClearCode(t *testing.T) {
	const n = 5000
	codes := make([]int, 0, 2*n)
	want := make([]byte, 0, n)
	for i := range n {
		codes = append(codes, 256, 'a'+i%26)
		want = append(want, byte('a'+i%26))
	}
	data := lzwCodes(codes...)
	for _, early := range []bool{false, true} {
		for _, limit := range []int64{0, 1, 10, n - 1, n, n + 1} {
			got, err := lzwDecode([]byte("pre"), data, limit, early)
			cut := limit < n
			if int64(len(got)-3) != min(limit, n) || !bytes.Equal(got[3:], want[:len(got)-3]) || (err == ErrTruncated) != cut || !cut && err != nil {
				t.Errorf("early change %v, limit %d: %d bytes and error %v; want the first %d of %d, cut: %v", early, limit, len(got)-3, err, min(limit, n), n, cut)
			}
		}
	}
	// The same through a stream of the filter.
	b := pdftest.New()
	num := b.AddStream("/Filter /LZWDecode", data)
	pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{})
	f, err := Open(b.Bytes(), Limits{MaxStreamBytes: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := f.Decode(f.Object(int64(num)), nil, 0); err != ErrTruncated || !bytes.Equal(got, want[:100]) {
		t.Errorf("a stream with a limit of 100 bytes: %d bytes, %v; want 100 and ErrTruncated", len(got), err)
	}
}

func FuzzFilters(f *testing.F) {
	f.Add([]byte("48656c6c6f>"), uint8(0))
	f.Add([]byte("48 65 6c\r\n6c 6f 2>"), uint8(0))
	f.Add(hexWritten(bytes.Repeat([]byte("hex dump "), 40), 2, " "), uint8(0))
	f.Add(encodeASCII85([]byte("Hello, world")), uint8(1))
	f.Add(encodeRunLength([]byte("aaaaabcdeeee")), uint8(2))
	f.Add(encodeLZW([]byte("-----A---B-----A---B")), uint8(3))
	f.Add([]byte{0x80, 0x0B, 0x60, 0x50, 0x22, 0x0C, 0x0C, 0x85, 0x01}, uint8(4))
	f.Add(lzwCodes(256, 'a', 256, 'b', 256, 'c', 256, 'd', 257), uint8(3))
	f.Add(pdftest.Deflate([]byte("flate data flate data")), uint8(5))
	f.Fuzz(func(t *testing.T, data []byte, which uint8) {
		const limit = 1 << 16
		decode := func(dst []byte, limit int64) ([]byte, error) {
			switch which % 6 {
			case 0:
				return asciiHexDecode(dst, data, limit)
			case 1:
				return ascii85Decode(dst, data, limit)
			case 2:
				return runLengthDecode(dst, data, limit)
			case 3:
				return lzwDecode(dst, data, limit, false)
			case 4:
				return lzwDecode(dst, data, limit, true)
			}
			return inflate(dst, data, limit)
		}
		out, err := decode(nil, limit)
		if len(out) > limit {
			t.Fatalf("filter %d produced %d bytes with a limit of %d", which%6, len(out), limit)
		}
		if errors.Is(err, ErrTruncated) && len(out) != limit {
			t.Fatalf("filter %d reported truncation at %d bytes", which%6, len(out))
		}
		if which%6 == 0 {
			ref := hexReference(data)
			if !bytes.Equal(out, ref[:min(len(ref), limit)]) || (err == ErrTruncated) != (len(ref) > limit) || err != nil && err != ErrTruncated {
				t.Fatalf("ASCIIHexDecode: %d bytes and error %v; the data decodes to %d bytes", len(out), err, len(ref))
			}
		}
		if which%6 == 5 {
			return // go-fast-core's decompressor, which has its own tests
		}
		// The filters of this package again, with lower limits and into
		// a buffer that holds other bytes past its length: the result
		// is the first bytes of what the data decodes to, and never
		// anything of the buffer.
		n := int64(len(out))
		lower := []int64{0, 1, n / 2, n - 1, n}
		if !errors.Is(err, ErrTruncated) {
			lower = append(lower, n+1) // all of it, and room to spare
		}
		for _, small := range lower {
			if small < 0 {
				continue
			}
			got, gerr := decode(marked(int(n)+64), small)
			if len(got) < 3 || string(got[:3]) != "pre" {
				t.Fatalf("filter %d, limit %d: the bytes before the data are %q", which%6, small, got[:min(len(got), 3)])
			}
			got = got[3:]
			if int64(len(got)) > n || !bytes.Equal(got, out[:len(got)]) {
				t.Fatalf("filter %d, limit %d: %d bytes that are not the first of the %d the data decodes to", which%6, small, len(got), n)
			}
			if int64(len(got)) != min(n, small) {
				t.Fatalf("filter %d, limit %d: %d bytes, want the first %d of the %d the data decodes to", which%6, small, len(got), min(n, small), n)
			}
			switch cut := errors.Is(gerr, ErrTruncated); {
			case cut != (n > small || small == n && errors.Is(err, ErrTruncated)):
				t.Fatalf("filter %d, limit %d: error %v; the data decodes to %d bytes (error %v)", which%6, small, gerr, n, err)
			case !cut && (gerr == nil) != (err == nil):
				t.Fatalf("filter %d, limit %d: error %v, and %v with a limit of %d", which%6, small, gerr, err, limit)
			}
		}
	})
}

// Every group that an encoder writes is decoded, the short last one
// too: for one to four bytes of every value at the ends of the range,
// what is written by the rule of the format (the bytes filled up with
// zeros, the first characters of the group kept) is read back.
func TestASCII85EveryShortGroup(t *testing.T) {
	encode := func(b []byte) []byte {
		var four [4]byte
		copy(four[:], b)
		v := uint32(four[0])<<24 | uint32(four[1])<<16 | uint32(four[2])<<8 | uint32(four[3])
		var out [5]byte
		for i := 4; i >= 0; i-- {
			out[i] = byte(v%85) + '!'
			v /= 85
		}
		return out[:len(b)+1]
	}
	values := []byte{0, 1, 84, 85, 127, 128, 254, 255}
	for n := 1; n <= 4; n++ {
		b := make([]byte, n)
		var each func(i int)
		each = func(i int) {
			if i == n {
				src := append(encode(b), '~', '>')
				if got, err := ascii85Decode(nil, src, 99); err != nil || string(got) != string(b) {
					t.Fatalf("% x written as %q is read as % x, %v", b, src, got, err)
				}
				return
			}
			for _, v := range values {
				b[i] = v
				each(i + 1)
			}
		}
		each(0)
	}
}

// What decoding a stream counts for is the work of each of its filters,
// though nothing comes out of the last.
func TestDecodeCounted(t *testing.T) {
	const n = 1 << 20
	spaces := bytes.Repeat([]byte{' '}, n)
	once := pdftest.Deflate(spaces)
	twice := pdftest.Deflate(once)
	empty := bytes.Repeat([]byte{0, 0, 0, 0xFF, 0xFF}, 1000) // blocks of nothing
	for _, c := range []struct {
		name, filter string
		data         []byte
		out, took    int
		fails        bool
	}{
		{"no filter", "", []byte("the data"), 8, 8, false},
		{"one filter", "/FlateDecode", once, n, n, false},
		{"two filters", "[/FlateDecode /FlateDecode]", twice, n, n + len(once), false},
		{"nothing at the end", "[/FlateDecode /FlateDecode /ASCIIHexDecode]", twice, 0, n + len(once) + n, false},
		{"an error on the way", "[/FlateDecode /FlateDecode /FlateDecode /ASCIIHexDecode]", twice, 0, n + len(once) + n, true},
		{"an error of the last", "[/FlateDecode /FlateDecode /FlateDecode]", twice, 0, n + len(once) + n, true},
		{"a filter not known, at the end", "[/FlateDecode /FlateDecode /NoSuchDecode]", twice, 0, n + len(once), true},
		{"a codec in the middle", "[/FlateDecode /DCTDecode /FlateDecode]", once, 0, n, true},
		{"nothing of much", "/FlateDecode", append([]byte{0x78, 0x9C}, empty...), 0, len(empty) + 2, true},
	} {
		b := doc(nil, "")
		dict := ""
		if c.filter != "" {
			dict = "/Filter " + c.filter
		}
		num := b.AddStream(dict, c.data)
		f := open(t, b.Bytes())
		out, took, err := f.DecodeCounted(f.Object(int64(num)), nil, 0)
		if len(out) != c.out || took != int64(c.took) || (err != nil) != c.fails {
			t.Errorf("%s: %d bytes that took %d, %v; want %d that took %d", c.name, len(out), took, err, c.out, c.took)
		}
		// The limit is that of each filter.
		if _, took, _ := f.DecodeCounted(f.Object(int64(num)), nil, 1000); took > 8*int64(max(len(c.data), 1000)) {
			t.Errorf("%s, up to 1000 bytes: took %d", c.name, took)
		}
	}
	// A codec is given what the filters before it put out, which is
	// counted once.
	for filter, want := range map[string]int{"/DCTDecode": len(once), "[/FlateDecode /DCTDecode]": n} {
		b := doc(nil, "")
		num := b.AddStream("/Filter "+filter, once)
		f := open(t, b.Bytes())
		if data, codec, took, err := f.DecodeImage(f.Object(int64(num)), []byte{}, 0); err != nil || codec != "DCTDecode" || len(data) != want || took != int64(want) {
			t.Errorf("%s: %d bytes for %q that took %d, %v", filter, len(data), codec, took, err)
		}
	}
}
