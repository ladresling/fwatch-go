package main

import (
	"sort"
	"time"
)

// Debouncer coalesces bursts of events inside a fixed window.
type Debouncer struct {
	window  time.Duration
	pending map[string]Event
}

// NewDebouncer returns a debouncer with the given quiet window.
func NewDebouncer(window time.Duration) *Debouncer {
	return &Debouncer{window: window, pending: make(map[string]Event)}
}

// Add merges events, keeping one entry per path, and returns the events whose
// quiet window has elapsed at now.
func (d *Debouncer) Add(events []Event, now time.Time) []Event {
	for _, ev := range events {
		ev.At = now
		if prev, ok := d.pending[ev.Path]; ok {
			ev.Kind = mergeKind(prev.Kind, ev.Kind)
		}
		d.pending[ev.Path] = ev
	}
	return d.Flush(now)
}

// Flush releases pending events older than the debounce window.
func (d *Debouncer) Flush(now time.Time) []Event {
	var out []Event
	for p, ev := range d.pending {
		if ev.At.Add(d.window).After(now) {
			continue
		}
		out = append(out, ev)
		delete(d.pending, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// mergeKind folds two change kinds for the same path into one.
func mergeKind(a, b Kind) Kind {
	if a == KindCreated && b == KindRemoved {
		return KindRemoved
	}
	if a == KindRemoved && b == KindCreated {
		return KindModified
	}
	if b == KindCreated {
		return a
	}
	return b
}
