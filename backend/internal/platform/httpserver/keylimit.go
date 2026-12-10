package httpserver

import (
	"sync"
	"time"
)

// Window is one limit: at most Max allowed calls per Per.
type Window struct {
	Max int
	Per time.Duration
}

// KeyLimiter is an in-memory, per-key limiter for calls that cost money or
// leak data at a provider (e.g. bank account-name lookups). It counts only
// allowed calls, so a refused call never pushes the wait further out.
// In memory is enough for one instance; more instances would each allow
// the limit, which only loosens it by that factor.
type KeyLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	windows []Window
	calls   map[string][]time.Time
}

func NewKeyLimiter(now func() time.Time, windows ...Window) *KeyLimiter {
	return &KeyLimiter{now: now, windows: windows, calls: map[string][]time.Time{}}
}

// Allow records and allows a call for key when every window has room.
func (l *KeyLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var longest time.Duration
	for _, w := range l.windows {
		longest = max(longest, w.Per)
	}
	kept := l.calls[key][:0]
	for _, at := range l.calls[key] {
		if now.Sub(at) < longest {
			kept = append(kept, at)
		}
	}
	for _, w := range l.windows {
		n := 0
		for _, at := range kept {
			if now.Sub(at) < w.Per {
				n++
			}
		}
		if n >= w.Max {
			l.calls[key] = kept
			return false
		}
	}
	l.calls[key] = append(kept, now)
	return true
}
