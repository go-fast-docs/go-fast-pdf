package file

import (
	"math/rand"
	"testing"
)

// Whether a header begins at a place is read there (headerAt), and
// that is what the scan finds there (scanHeaders).
func TestHeaderAtIsWhatTheScanFinds(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	pieces := []string{"1", "23", "0", "4567890123", "12345678901", "65535", "123456", " ", "  ", "\n", "obj", "obj", "obj", "1 0 obj", "23 0 obj ", " 7 65535 obj\n", "9 0 obj(", "endobj", "object", "(", ")", "/", "x", "<<", "R"}
	headers := 0
	for round := range 3000 {
		var b []byte
		for range 3 + rng.Intn(40) {
			b = append(b, pieces[rng.Intn(len(pieces))]...)
		}
		const maxObjects = 100000
		at := map[int]bool{}
		scanHeaders(b, 0, maxObjects, nil, func(o found) bool { at[int(o.off)] = true; return true })
		headers += len(at)
		for i := -1; i <= len(b); i++ {
			if got := headerAt(b, i, maxObjects); got != at[i] {
				t.Fatalf("round %d: %q at %d: headerAt says %v, the scan %v", round, b, i, got, at[i])
			}
		}
	}
	if headers < 2000 {
		t.Errorf("%d headers in all: the data does not try them", headers)
	}
}
