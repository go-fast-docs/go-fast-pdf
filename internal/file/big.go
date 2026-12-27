// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// An object of more than bigElems elements is a big one: its values take
// more than the default of ObjCacheBytes (64 bytes each, on a system of 64
// bits), so it is let go as soon as it is
// kept (slot), and where many pages name it each of them parses it again.
// Pages read side by side each held one, of up to Limits.MaxDecodedBytes
// of values: a file of 5 KB took more than 2 GB with 8 workers.
//
// So one big object is parsed at a time, and the last one is kept for the
// readers that need it next. It is a variable for the tests.
var bigElems = minElems

// bigTurn is the turn to parse a big object, which one reader of the file
// has at a time. Nothing is looked up in the file by the one that has it:
// an object that leads to itself, or to another big one, waits for no one.
type bigTurn struct {
	once sync.Once
	free chan struct{} // holds one value while no one has the turn
	// watch, in tests, is called when a parse begins in the turn and when
	// it ends.
	watch func(key bigKey, begins bool)
	// closed is set once the file keeps no big object any more (LetGo).
	closed atomic.Bool
}

// askAgain is how long a reader waits for the turn before it asks whether
// its reading was given up.
const askAgain = 5 * time.Millisecond

// takeBigTurn waits for the turn. It returns the error of a reading that was given
// up, and then the turn was not taken.
func (f *File) takeBigTurn() error {
	b := &f.bigTurn
	b.once.Do(func() { b.free = make(chan struct{}, 1); b.free <- struct{}{} })
	select {
	case <-b.free:
	default:
		ask := time.NewTicker(askAgain)
		defer ask.Stop()
		for waits := true; waits; {
			select {
			case <-b.free:
				waits = false
			case <-ask.C:
				if f.stoppedNow() {
					return errNotRead
				}
			}
		}
	}
	if f.stoppedNow() {
		b.free <- struct{}{}
		return errNotRead
	}
	return nil
}

// bigKey says where an object is read from: the object stream with the key
// stm, or the file as far as end where stm is 0.
type bigKey struct {
	stm     int64
	at, end int
}

// bigObject is a big object as it was parsed, with what its parser said.
type bigObject struct {
	key           bigKey
	v             syntax.Value
	err           error
	cut, unclosed bool
	skipped, pos  int
}

// to gives p what it would have after parsing the object.
func (b *bigObject) to(p *syntax.Parser) (syntax.Value, error) {
	p.SetPos(b.pos)
	p.Cut, p.Unclosed, p.Skipped = b.cut, b.unclosed, b.skipped
	return b.v, b.err
}

// parseSmall reads the object that p is at, as far as bigElems, to know
// whether it is big: of more than bigElems elements. It is parse without
// the big turn and without lastBig: a big object is not read past its
// first bigElems elements, and nothing of it is kept. big is true for a
// big object, whose value is then null; otherwise the value is read as
// parse would read it where it is not big (but it is not detached, for
// the caller reads it again the ordinary way).
func (f *File) parseSmall(p *syntax.Parser) (v syntax.Value, big bool, err error) {
	p.Skipped, p.Unclosed = 0, false
	p.Limit(bigElems)
	v, err = p.Object()
	if p.Cut {
		return syntax.Value{}, true, err
	}
	return v, false, err
}

// parse reads the object that p is at, whose place is key, as far as
// maxElems. The names and strings of an object of an object stream (key.stm)
// are its own (detach).
//
// The first bigElems elements of a big object are parsed twice: how many an
// object has is known only once they are read.
func (f *File) parse(p *syntax.Parser, key bigKey) (syntax.Value, error) {
	if b := f.lastBig.Load(); b != nil && b.key == key {
		return b.to(p)
	}
	at, most := p.Pos(), f.maxElems()
	first := most
	if most <= 0 || most > bigElems {
		first = bigElems
	}
	p.Skipped, p.Unclosed = 0, false
	p.Limit(first)
	v, err := p.Object()
	if !p.Cut || first == most {
		if key.stm != 0 {
			detach(&v)
		}
		return v, err
	}
	v = syntax.Value{} // not held while waiting
	p.Cut, p.Skipped, p.Unclosed = false, 0, false
	if err := f.takeBigTurn(); err != nil {
		return v, err
	}
	defer func() { f.bigTurn.free <- struct{}{} }() // also where the parser panics
	if b := f.lastBig.Load(); b != nil && b.key == key {
		return b.to(p) // parsed while this reader waited
	}
	if watch := f.bigTurn.watch; watch != nil {
		watch(key, true)
		defer watch(key, false)
	}
	f.lastBig.Store(nil) // let go before the next one is made
	p.SetPos(at)
	p.Limit(most)
	v, err = p.Object()
	if key.stm != 0 {
		detach(&v)
	}
	// One that was cut is kept too: the limit on elements is the same for
	// every reader, which cuts it at the same element and is told so (Cut),
	// while an object stream that a reader may not use, or a reading that
	// was given up, ends before here (fromObjStm, takeBigTurn).
	// The strings of an object of the file itself are decrypted in its own
	// values: those of an encrypted file are not shared.
	if f.enc == nil || key.stm != 0 {
		f.lastBig.Store(&bigObject{key, v, err, p.Cut, p.Unclosed, p.Skipped, p.Pos()})
		if f.bigTurn.closed.Load() {
			f.lastBig.Store(nil)
		}
	}
	return v, err
}

// LetGo lets go of the big object that is kept, and keeps none from then
// on: what is read afterwards is read as before.
func (f *File) LetGo() {
	f.bigTurn.closed.Store(true)
	f.lastBig.Store(nil)
}
