// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"sort"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Cuts counts what the fixed bounds of the library left out of what
// reaches the output, by bound. Each bound gives one limit.exceeded, an
// error, made when the counting is over, with what was counted: so the
// warning does not depend on the order in which pages or objects were
// read. The zero Cuts is empty.
//
// What is read through a repair and is to be said with a count is
// counted the same way (Bound.Repair), and gives one input.repaired.
type Cuts struct {
	by map[string]*cutCount
}

// A Bound says what a fixed bound leaves out. Its message is made from
// the counts: n things, and where the bound cuts text, bytes left out.
type Bound struct {
	// Key names the bound; bounds are given in the order of their keys.
	Key     string
	Message func(n, bytes int64) string
	// First, when set, names the first of what was counted by an id
	// (AddOnce), in the order of the ids: its text is put at the end of
	// the message. Ids for it sort in the order they are to be named in.
	First func(id string) string
	// Repair is set for what is counted in the same way and is no bound:
	// something of the file that is not as the format has it, read all
	// the same, nothing left out. Its warning is input.repaired, info.
	Repair bool
}

type cutCount struct {
	bound    *Bound
	n, bytes int64
	// seen is what AddOnce counted, by id: n and bytes of each, so that
	// two counts of the same things add up to them once (AddAll).
	seen map[string][2]int64
}

// Add counts n things, and bytes, that the bound left out.
func (c *Cuts) Add(b *Bound, n, bytes int64) {
	if c.by == nil {
		c.by = map[string]*cutCount{}
	}
	cc := c.by[b.Key]
	if cc == nil {
		cc = &cutCount{bound: b}
		c.by[b.Key] = cc
	}
	cc.n += n
	cc.bytes += bytes
}

// AddOnce counts n things, and bytes, that the bound left out of what id
// names, unless they were counted for id already: what more than one
// path of the reading reaches, such as the name of a form field, is
// counted once.
func (c *Cuts) AddOnce(b *Bound, id string, n, bytes int64) {
	if c.by == nil {
		c.by = map[string]*cutCount{}
	}
	cc := c.by[b.Key]
	if cc == nil {
		cc = &cutCount{bound: b}
		c.by[b.Key] = cc
	}
	if _, ok := cc.seen[id]; ok {
		return
	}
	if cc.seen == nil {
		cc.seen = map[string][2]int64{}
	}
	cc.seen[id] = [2]int64{n, bytes}
	cc.n += n
	cc.bytes += bytes
}

// Warnings gives the warning of each bound that left something out.
func (c *Cuts) Warnings() []gofastcore.Warning {
	keys := make([]string, 0, len(c.by))
	for k := range c.by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]gofastcore.Warning, 0, len(keys))
	for _, k := range keys {
		cc := c.by[k]
		msg := cc.bound.Message(cc.n, cc.bytes)
		if cc.bound.First != nil && len(cc.seen) > 0 {
			first := ""
			for id := range cc.seen {
				if first == "" || id < first {
					first = id
				}
			}
			// Inside the closing parenthesis of the count, if it has one.
			if extra := cc.bound.First(first); strings.HasSuffix(msg, ")") {
				msg = msg[:len(msg)-1] + extra + ")"
			} else {
				msg += extra
			}
		}
		if cc.bound.Repair {
			out = append(out, gofastcore.Warning{Code: gofastcore.WarnInputRepaired, Severity: gofastcore.SeverityInfo,
				Message: msg})
			continue
		}
		out = append(out, gofastcore.Warning{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError,
			Message: msg})
	}
	return out
}

// AddAll counts what o counted. What o counted by an id (AddOnce) and c
// has counted by the same id is counted once: an object that two pages
// read is one object, however the pages were read.
func (c *Cuts) AddAll(o *Cuts) {
	for _, oc := range o.by {
		n, bytes := oc.n, oc.bytes
		for id, was := range oc.seen {
			n -= was[0]
			bytes -= was[1]
			c.AddOnce(oc.bound, id, was[0], was[1])
		}
		// What o counted by no id.
		c.Add(oc.bound, n, bytes)
	}
}

// Reset empties c, keeping its room.
func (c *Cuts) Reset() { clear(c.by) }

// The two shapes of the messages, the same in every go-fast library:
// what was cut at a length, and what was not read past a number.

// CutMessage is "X longer than N bytes were cut there (K units, B bytes
// left out)", for a bound on the length of a text.
func CutMessage(things, units string, limit int) func(n, bytes int64) string {
	return func(n, bytes int64) string {
		return fmt.Sprintf("%s longer than %d bytes were cut there (%d %s, %d bytes left out)", things, limit, n, units, bytes)
	}
}

// PastMessage is "X past N were not read (K units)", for a bound on a
// number of things that are counted.
func PastMessage(things, units string, limit int) func(n, bytes int64) string {
	return func(n, _ int64) string {
		return fmt.Sprintf("%s past %d were not read (%d %s)", things, limit, n, units)
	}
}

// MoreMessage is "the W has more than N X; the rest were not read", for
// a bound where reading stops and what follows is not counted. n counts
// the places where it stopped, and is given when there were several.
func MoreMessage(where, things string, limit int) func(n, bytes int64) string {
	return func(n, _ int64) string {
		m := fmt.Sprintf("%s has more than %d %s; the rest were not read", where, limit, things)
		if n > 1 {
			m += fmt.Sprintf(" (%d times)", n)
		}
		return m
	}
}

// Cut counts what a bound left out of the document as a whole. A view
// counts it in its log (Apply).
func (f *File) Cut(b *Bound, n, bytes int64) {
	if f.log != nil {
		f.log.cuts.Add(b, n, bytes)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cuts.Add(b, n, bytes)
}

// CutOnce is Cut of what id names, counted once (Cuts.AddOnce).
func (f *File) CutOnce(b *Bound, id string, n, bytes int64) {
	if f.log != nil {
		f.log.cuts.AddOnce(b, id, n, bytes)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cuts.AddOnce(b, id, n, bytes)
}
