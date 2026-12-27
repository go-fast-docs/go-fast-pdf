// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import "sync"

// Pool bounds what the pages that are read side by side decode at once:
// the content of each page, its streams and forms as Result.Decoded
// counts them, the fonts it loads and the patterns it looks into. Each
// page takes from the pool as it decodes and gives all of it back when
// it is done (Ticket.Done). A page that would take more than is left
// waits until other pages have given back, unless it is the head: the
// first page that has not been handed on yet, which never waits, so that
// the reading always goes on.
//
// Waiting changes when a page is read and never what is read: the limits
// of a page are its own (Options.MaxDecodedBytes), and the result is the
// same for any number of workers. Of the pages beyond the head, those
// that are read at once hold no more than the pool; the head holds no
// more than its own limit.
//
// A nil *Pool bounds nothing.
type Pool struct {
	// Waits and GoesOn, where they are set before the pool is used, are
	// called when a page begins to wait, with the pool locked, and when it
	// has ended waiting: whoever bounds how many pages are read at once
	// can let another go on meanwhile.
	Waits, GoesOn func()

	mu     sync.Mutex
	cond   sync.Cond
	left   int64
	head   int
	closed bool
}

// NewPool returns a pool of n bytes whose head is page first.
func NewPool(n int64, first int) *Pool {
	p := &Pool{left: n, head: first}
	p.cond.L = &p.mu
	return p
}

// Head says that page i is the first not handed on yet.
func (p *Pool) Head(i int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.head = i
	p.mu.Unlock()
	p.cond.Broadcast()
}

// Close lets every page that waits go on, and none wait any more: for a
// reading that has ended.
func (p *Pool) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.cond.Broadcast()
}

// Ticket returns the share of page i.
func (p *Pool) Ticket(i int) *Ticket {
	if p == nil {
		return nil
	}
	return &Ticket{p: p, page: i}
}

// Ticket is what one page holds of a Pool. A nil *Ticket holds nothing
// and never waits.
type Ticket struct {
	p    *Pool
	page int
	held int64
}

// take takes n bytes, waiting while the pool has less unless the page is
// the head. It reports false, and takes nothing, once the pool is closed:
// the reading has ended, and the page is to be abandoned. It takes
// nothing, and reports true, once ended (nil for never) says that the
// page needs none (Options.TextEnd), which wake makes it look at again.
func (t *Ticket) take(n int64, ended func() bool) bool {
	if t == nil || n <= 0 {
		return true
	}
	p := t.p
	waited := false
	defer func() {
		if waited && p.GoesOn != nil {
			p.GoesOn()
		}
	}()
	p.mu.Lock()
	for p.left < n && p.head != t.page && !p.closed && (ended == nil || !ended()) {
		if !waited && p.Waits != nil {
			p.Waits()
		}
		waited = true
		p.cond.Wait()
	}
	if p.closed {
		p.mu.Unlock()
		return false
	}
	if ended != nil && ended() {
		p.mu.Unlock()
		return true
	}
	p.left -= n
	p.mu.Unlock()
	t.held += n
	return true
}

// wake makes the pages that wait look again at what ends their waiting.
func (t *Ticket) wake() {
	if t != nil {
		// Under the lock, so that a page that has just found nothing to
		// end its waiting is waiting already.
		t.p.mu.Lock()
		t.p.cond.Broadcast()
		t.p.mu.Unlock()
	}
}

// give gives back n of the bytes taken.
func (t *Ticket) give(n int64) {
	if t == nil || n <= 0 {
		return
	}
	n = min(n, t.held)
	t.held -= n
	p := t.p
	p.mu.Lock()
	p.left += n
	p.mu.Unlock()
	p.cond.Broadcast()
}

// Done gives back all that the page took.
func (t *Ticket) Done() {
	if t != nil {
		t.give(t.held)
	}
}
