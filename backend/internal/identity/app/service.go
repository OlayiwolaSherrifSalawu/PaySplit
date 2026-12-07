package app

import (
	"context"
	"time"
)

type Service struct {
	Store   Store
	Hasher  PasswordHasher
	Now     func() time.Time
	BaseURL string // e.g. https://paysplit-5kze.onrender.com; used in email links

	// dummyPHC is verified against when a login email doesn't exist, so an
	// unknown email takes as long as a wrong password (no timing leak).
	dummyPHC string
}

func NewService(store Store, h PasswordHasher, now func() time.Time, baseURL string) (*Service, error) {
	dummy, err := h.Hash("dummy-password-for-timing-1")
	if err != nil {
		return nil, err
	}
	return &Service{Store: store, Hasher: h, Now: now, BaseURL: baseURL, dummyPHC: dummy}, nil
}

type window struct {
	length time.Duration
	limit  int
}

// emailWindows limits actions that send email: 1 per minute, 5 per hour.
var emailWindows = []window{{time.Minute, 1}, {time.Hour, 5}}

// allow enforces rate limits for (action, key) and records the event when
// allowed. Blocked attempts are not recorded, so waiting always helps.
// Known limit: count-then-insert isn't atomic, so a burst of simultaneous
// requests can slightly exceed the limit. That's fine for abuse protection.
func (s *Service) allow(ctx context.Context, tx Tx, action, key string, windows []window) error {
	if err := s.limited(ctx, tx, action, key, windows); err != nil {
		return err
	}
	return tx.RecordRateEvent(ctx, action, key, s.Now())
}

// limited returns RateLimitedError if any window is full, without recording.
func (s *Service) limited(ctx context.Context, tx Tx, action, key string, windows []window) error {
	now := s.Now()
	for _, w := range windows {
		since := now.Add(-w.length)
		n, err := tx.CountRateEvents(ctx, action, key, since)
		if err != nil {
			return err
		}
		if n >= w.limit {
			oldest, err := tx.OldestRateEventSince(ctx, action, key, since)
			if err != nil {
				return err
			}
			return RateLimitedError{RetryAfter: oldest.Add(w.length).Sub(now)}
		}
	}
	return nil
}
