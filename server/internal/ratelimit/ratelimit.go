// Package ratelimit counts the attempts of each key, a client address or an
// e-mail, and refuses those past a limit (ADR 0032).
//
// The counters live in the memory of the process: a restart forgets them, and
// two instances of a service would each allow the limit.
package ratelimit

import (
	"sync"
	"time"
)

// maxKeys bounds the keys of a Limiter, hence its memory: about 10 MB.
const maxKeys = 100_000

// window counts the attempts of a key, from its first one until end.
type window struct {
	attempts int
	end      time.Time
}

// Limiter allows each key a number of attempts per window. The window of a
// key starts with its first attempt: a key never waits longer than one, and
// can spend two budgets in a row, at the end of a window then at the start of
// the next. It is safe for concurrent use. Use New.
type Limiter[K comparable] struct {
	limit    int
	duration time.Duration

	mu      sync.Mutex
	windows map[K]window
	// sweepAt is when the ended windows are next removed.
	sweepAt time.Time
}

// New returns a Limiter that allows each key limit attempts per duration.
func New[K comparable](limit int, duration time.Duration) *Limiter[K] {
	return &Limiter[K]{limit: limit, duration: duration, windows: map[K]window{}}
}

// Allow counts an attempt of key, and reports whether it is within the limit.
// A refused attempt is not counted: insisting does not make the wait longer.
func (l *Limiter[K]) Allow(key K) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweep(now)

	current, known := l.windows[key]
	if !known || !now.Before(current.end) {
		current = window{end: now.Add(l.duration)}
	}
	if current.attempts >= l.limit {
		return false
	}
	if !known && len(l.windows) >= maxKeys {
		l.evictOne()
	}
	l.windows[key] = window{attempts: current.attempts + 1, end: current.end}
	return true
}

// Refund takes back an attempt that Allow counted, once it turns out not to
// be one to limit. Counting first and refunding after keeps concurrent
// attempts within the limit.
func (l *Limiter[K]) Refund(key K) {
	l.mu.Lock()
	defer l.mu.Unlock()
	current, known := l.windows[key]
	if !known || current.attempts == 0 {
		return
	}
	l.windows[key] = window{attempts: current.attempts - 1, end: current.end}
}

// sweep removes the ended windows, at most once per duration: going through
// every key on each attempt would cost too much.
func (l *Limiter[K]) sweep(now time.Time) {
	if now.Before(l.sweepAt) {
		return
	}
	for key, w := range l.windows {
		if !now.Before(w.end) {
			delete(l.windows, key)
		}
	}
	l.sweepAt = now.Add(l.duration)
}

// evictOne forgets a key, whichever comes first, to make room for a new one.
// Refusing the new key instead would lock everyone out while an attacker
// fills the table.
func (l *Limiter[K]) evictOne() {
	for key := range l.windows {
		delete(l.windows, key)
		return
	}
}
