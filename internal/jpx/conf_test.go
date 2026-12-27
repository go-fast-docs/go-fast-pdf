// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// The files of the conformance tests, ITU-T T.803 (ISO/IEC 15444-4), and
// its Tables C.6 and C.7: what each component may differ by, at most and
// by the mean of the squares. Their terms let them be used to test a
// decoder; they are not in this repository. JPX_T803 says where they are:
// the directory J2KP4files of the electronic attachment to the
// Recommendation, which itu.int gives out. p0_08 is not here: its
// reference is of half the resolution, which this package does not make.

type tolerance struct {
	peak int
	mse  float64
}

var conformance = map[string][]tolerance{
	"p0_01": {{0, 0}}, "p0_02": {{0, 0}}, "p0_03": {{0, 0}},
	"p0_04": {{5, 0.776}, {4, 0.626}, {6, 1.070}},
	"p0_05": {{2, 0.302}, {2, 0.307}, {2, 0.269}, {0, 0}},
	"p0_06": {{635, 11287}, {403, 6124}, {378, 3968}, {0, 0}},
	"p0_07": {{0, 0}, {0, 0}, {0, 0}},
	"p0_09": {{0, 0}}, "p0_10": {{0, 0}, {0, 0}, {0, 0}},
	"p0_11": {{0, 0}}, "p0_12": {{0, 0}}, "p0_13": {{0, 0}, {0, 0}, {0, 0}, {0, 0}},
	"p0_14": {{0, 0}, {0, 0}, {0, 0}}, "p0_15": {{0, 0}}, "p0_16": {{0, 0}},
	"p1_01": {{0, 0}}, "p1_02": {{5, 0.765}, {4, 0.616}, {6, 1.051}},
	"p1_03": {{2, 0.300}, {2, 0.210}, {1, 0.200}, {0, 0}},
	"p1_04": {{624, 3080}}, "p1_05": {{40, 8.458}, {40, 9.716}, {40, 10.154}},
	"p1_06": {{2, 0.6}, {2, 0.6}, {2, 0.6}}, "p1_07": {{0, 0}, {0, 0}},
}

// pgx is a file of one component, as the attachment has them.
type pgx struct {
	signed               bool
	depth, width, height int
	samples              []int
}

func readPGX(t *testing.T, path string) pgx {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	line, body, _ := bytes.Cut(data, []byte("\n"))
	m := regexp.MustCompile(`^PG\s+(ML|LM)\s*([+-]?)\s*(\d+)\s+(\d+)\s+(\d+)`).FindStringSubmatch(string(line))
	if m == nil {
		t.Fatalf("%s: %q", path, line)
	}
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	p := pgx{signed: m[2] == "-", depth: num(m[3]), width: num(m[4]), height: num(m[5])}
	size := 1
	if p.depth > 8 {
		size = 2
	}
	for i := range p.width * p.height {
		v := int(body[i*size])
		if size == 2 {
			v = int(binary.BigEndian.Uint16(body[2*i:]))
			if m[1] == "LM" {
				v = int(binary.LittleEndian.Uint16(body[2*i:]))
			}
			if p.signed {
				v = int(int16(v))
			}
		} else if p.signed {
			v = int(int8(v))
		}
		p.samples = append(p.samples, v)
	}
	return p
}

func TestConformance(t *testing.T) {
	dir := os.Getenv("JPX_T803")
	if dir == "" {
		t.Skip("JPX_T803 does not say where the files of ITU-T T.803 are")
	}
	for name, want := range conformance {
		t.Run(name, func(t *testing.T) {
			profile := name[1:2]
			data, err := os.ReadFile(filepath.Join(dir, "codestreams_profile"+profile, name+".j2k"))
			if err != nil {
				t.Fatal(err)
			}
			var damage error
			for c, tol := range want {
				ref := readPGX(t, filepath.Join(dir, "reference_class1_profile"+profile, fmt.Sprintf("c1%s-%d.pgx", name, c)))
				got, img, err := decodeOne(data, c, 1<<30)
				if err != nil && !errors.Is(err, ErrDamaged) || got == nil {
					t.Fatalf("component %d: %v", c, err)
				}
				damage = err
				if img.Width != ref.width || img.Height != ref.height {
					t.Errorf("component %d: %d by %d, reference %d by %d", c, img.Width, img.Height, ref.width, ref.height)
					continue
				}
				half := 0
				if ref.signed {
					half = 1 << (img.Depth - 1)
				}
				peak, sum := 0, 0.0
				for i, v := range ref.samples {
					diff := got[i] - half - v
					peak = max(peak, diff, -diff)
					sum += float64(diff * diff)
				}
				mse := sum / float64(len(ref.samples))
				if peak > tol.peak || mse > tol.mse {
					t.Errorf("component %d: peak %d of %d, mean square %.3f of %.3f", c, peak, tol.peak, mse, tol.mse)
				} else {
					t.Logf("component %d: peak %d of %d, mean square %.3f of %.3f", c, peak, tol.peak, mse, tol.mse)
				}
			}
			if damage != nil {
				t.Error(damage)
			}
		})
	}
}
