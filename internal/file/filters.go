// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"math"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// The stream filters other than Flate. Each appends its output to dst,
// stops with ErrTruncated once it has produced limit bytes, and returns
// what it decoded before any damage together with the error.

// over reports whether more than limit bytes were appended to dst after
// base. It was asked as "limit+1 bytes or more", and a limit of the
// greatest integer, which is what no limit resolves to, has no
// successor: the sum is a negative number.
func over(dst []byte, base int, limit int64) bool {
	return int64(len(dst)-base) > limit
}

// asciiHexDecode decodes pairs of hexadecimal digits up to '>'. Anything
// that is not a digit is ignored, white space among the digits included,
// and an odd final digit is the high half of a byte. The limit is on the
// bytes decoded, not on the length of the source: data written with
// spaces or line breaks is longer than twice what it decodes to.
func asciiHexDecode(dst, src []byte, limit int64) ([]byte, error) {
	for i, c := range src {
		if c == '>' {
			src = src[:i]
			break
		}
	}
	// A source this short cannot decode to more than limit bytes.
	if (int64(len(src))+1)/2 <= limit {
		return syntax.Unhex(dst, src), nil
	}
	dst, more := syntax.UnhexMax(dst, src, limit)
	if more {
		return dst, ErrTruncated
	}
	return dst, nil
}

// ascii85Decode decodes groups of five characters to four bytes, up to
// the "~>" marker. White space is ignored; 'z' stands for four zero
// bytes; a final group of two to four characters gives one to three
// bytes.
//
// A group stands for a number of 32 bits. Five characters can say more
// (s8W-! is the greatest, 2^32-1), and a group that does is an error of
// the data, as a byte that is no part of it is: the bytes decoded
// before it are returned with the error. It was taken modulo 2^32, with
// nothing said. A short final group is filled up with 'u', the highest
// digit, and is held to the same: the groups that an encoder writes
// for one to three bytes stay within 32 bits when filled up so (the
// most that is added is 85^3-1, to a number that ends in three zero
// bytes).
func ascii85Decode(dst, src []byte, limit int64) ([]byte, error) {
	base := len(dst)
	if len(src) >= 2 && src[0] == '<' && src[1] == '~' {
		src = src[2:]
	}
	var group [5]byte
	n := 0
	flush := func(count int) bool {
		// Missing characters count as 'u', the highest digit.
		for i := count; i < 5; i++ {
			group[i] = 'u'
		}
		// At most 85^5-1, which 64 bits hold.
		var v uint64
		for _, c := range group {
			v = v*85 + uint64(c-'!')
		}
		if v > math.MaxUint32 {
			return false
		}
		out := [4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		dst = append(dst, out[:count-1]...)
		return true
	}
	past := func() ([]byte, error) {
		err := fmt.Errorf("%w: a group of ASCII85 data says more than 32 bits hold", gofastcore.ErrMalformed)
		if over(dst, base, limit) {
			return dst[:base+int(limit)], ErrTruncated
		}
		return dst, err
	}
	for _, c := range src {
		switch {
		case c == '~':
			if n >= 2 && !flush(n) {
				return past()
			}
			if over(dst, base, limit) {
				return dst[:base+int(limit)], ErrTruncated
			}
			return dst, nil
		case syntax.IsSpace(c):
		case c == 'z' && n == 0:
			dst = append(dst, 0, 0, 0, 0)
		case c >= '!' && c <= 'u':
			group[n] = c
			if n++; n == 5 {
				if !flush(5) {
					return past()
				}
				n = 0
			}
		default:
			return dst, fmt.Errorf("%w: byte %#x in ASCII85 data", gofastcore.ErrMalformed, c)
		}
		if over(dst, base, limit) {
			return dst[:base+int(limit)], ErrTruncated
		}
	}
	if n >= 2 && !flush(n) {
		return past()
	}
	if over(dst, base, limit) {
		return dst[:base+int(limit)], ErrTruncated
	}
	return dst, nil
}

// runLengthDecode expands runs: a length byte below 128 is followed by
// that many bytes plus one, copied; above 128 by one byte, repeated
// 257 minus the length times; 128 ends the data.
func runLengthDecode(dst, src []byte, limit int64) ([]byte, error) {
	base := len(dst)
	for i := 0; i < len(src); {
		n := int(src[i])
		i++
		switch {
		case n == 128:
			return dst, nil
		case n < 128:
			end := min(i+n+1, len(src))
			dst = append(dst, src[i:end]...)
			i = end
		default:
			if i >= len(src) {
				return dst, nil
			}
			for range 257 - n {
				dst = append(dst, src[i])
			}
			i++
		}
		if over(dst, base, limit) {
			return dst[:base+int(limit)], ErrTruncated
		}
	}
	return dst, nil
}

// lzwDecode decodes the LZW variant of PDF and TIFF: codes of 9 to 12
// bits, most significant bit first, 256 to clear the table and 257 to
// end. With earlyChange, the default in PDF, the code width grows one
// code earlier than the table strictly requires.
func lzwDecode(dst, src []byte, limit int64, earlyChange bool) ([]byte, error) {
	const (
		clear   = 256
		eod     = 257
		first   = 258
		maxCode = 4096
	)
	base := len(dst)
	var prefix [maxCode]uint16
	var suffix [maxCode]byte
	var scratch [maxCode]byte
	early := 0
	if earlyChange {
		early = 1
	}
	width, next, prev := uint(9), first, -1
	var bits uint32
	var nbits uint
	for _, c := range src {
		bits = bits<<8 | uint32(c)
		nbits += 8
		for nbits >= width {
			code := int(bits >> (nbits - width) & (1<<width - 1))
			nbits -= width
			switch {
			case code == clear:
				width, next, prev = 9, first, -1
				continue
			case code == eod:
				return dst, nil
			}
			if prev < 0 {
				if code >= clear {
					return dst, fmt.Errorf("%w: LZW data starts with code %d", gofastcore.ErrMalformed, code)
				}
				dst = append(dst, byte(code))
				prev = code
				// The limit holds here as after any other code: data
				// that is a clear code before every byte never comes to
				// the check below.
				if over(dst, base, limit) {
					return dst[:base+int(limit)], ErrTruncated
				}
				continue
			}
			// Expand the code into scratch, back to front.
			cur := code
			n := len(scratch)
			if code == next {
				// The code being defined: the previous string plus its
				// own first byte, which is filled in below.
				n--
				cur = prev
			} else if code > next {
				return dst, fmt.Errorf("%w: LZW code %d before it is defined", gofastcore.ErrMalformed, code)
			}
			for cur >= first {
				n--
				scratch[n] = suffix[cur]
				cur = int(prefix[cur])
			}
			n--
			scratch[n] = byte(cur)
			if code == next {
				scratch[len(scratch)-1] = scratch[n]
			}
			dst = append(dst, scratch[n:]...)
			if next < maxCode {
				prefix[next], suffix[next] = uint16(prev), scratch[n]
				next++
				if next+early >= 1<<width && width < 12 {
					width++
				}
			}
			prev = code
			if over(dst, base, limit) {
				return dst[:base+int(limit)], ErrTruncated
			}
		}
	}
	return dst, nil
}

// untiff undoes TIFF predictor 2 on data[start:], in place: every
// component is stored as the difference from the same component of the
// pixel to its left.
func untiff(data []byte, start int, columns, colors, bpc int64) ([]byte, error) {
	if bpc != 8 && bpc != 16 {
		return data, fmt.Errorf("%w: TIFF predictor with %d bits per component", gofastcore.ErrUnsupported, bpc)
	}
	bytesPer := int(bpc / 8)
	stride := int(colors) * bytesPer
	rowLen := int(columns) * stride
	if rowLen <= 0 {
		return data, nil
	}
	body := data[start:]
	for len(body) > 0 {
		row := body[:min(rowLen, len(body))]
		body = body[len(row):]
		if bytesPer == 1 {
			for i := stride; i < len(row); i++ {
				row[i] += row[i-stride]
			}
			continue
		}
		for i := stride; i+1 < len(row); i += 2 {
			v := uint16(row[i])<<8 | uint16(row[i+1])
			left := uint16(row[i-stride])<<8 | uint16(row[i-stride+1])
			v += left
			row[i], row[i+1] = byte(v>>8), byte(v)
		}
	}
	return data, nil
}
