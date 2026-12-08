package app

import (
	"context"
	"errors"
	"time"
)

type Service struct {
	Store   Store
	Hasher  PasswordHasher
	Now     func() time.Time
	BaseURL string // e.g. https://paysplit-5kze.onrender.com; used in email links

	// Closure says whether a customer may close their account (FR-25):
	// "" when they may, otherwise what to do first. Reporting provides it.
	Closure ClosureCheck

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

// personWindows limit one person (an email from one IP) on actions that
// send email: 1 per minute, 5 per hour.
var personWindows = []window{{time.Minute, 1}, {time.Hour, 5}}

// inboxWindows cap how many of those requests one address gets from
// everyone combined: 10 per hour.
var inboxWindows = []window{{time.Hour, 10}}

// throttle applies both limits to an action that emails `email`:
//
//   - Per person (email + client IP): over the limit is a RateLimitedError,
//     honest feedback to whoever is clicking "resend" twice.
//   - Per inbox (email alone): over the limit the request still succeeds,
//     but send is false and no email goes out. A flood from many IPs can
//     neither bomb the inbox nor lock the real owner out with 429s.
//
// Before this split, the only key was the email, so anyone could spam
// sign-up with someone else's address and block that person for an hour.
func (s *Service) throttle(ctx context.Context, tx Tx, action, email, ip string) (send bool, err error) {
	if err := s.allow(ctx, tx, action, email+"|"+ip, personWindows); err != nil {
		return false, err
	}
	var rl RateLimitedError
	switch err := s.allow(ctx, tx, action+":inbox", email, inboxWindows); {
	case err == nil:
		return true, nil
	case errors.As(err, &rl):
		return false, nil
	default:
		return false, err
	}
}

// allow enforces rate limits for (action, key) and records the event when
// allowed. Blocked attempts are not recorded, so waiting always helps.
// The advisory lock makes count-then-record atomic: a burst of
// simultaneous requests can't all see "under the limit".
func (s *Service) allow(ctx context.Context, tx Tx, action, key string, windows []window) error {
	if err := tx.LockRateKey(ctx, action, key); err != nil {
		return err
	}
	if err := s.limited(ctx, tx, action, key, windows); err != nil {
		return err
	}
	return tx.RecordRateEvent(ctx, action, key, s.Now())
}

// limit is one rate limit to check for a request.
type limit struct {
	action, key string
	windows     []window
}

// reserve checks every limit and, only if all pass, records one event for
// each, atomically (advisory locks, taken in the caller's fixed order so two
// requests can't deadlock). It returns the event ids so a caller can release
// them when the attempt turns out fine (a correct password).
func (s *Service) reserve(ctx context.Context, limits []limit) ([]int64, error) {
	var ids []int64
	err := s.Store.InTx(ctx, func(tx Tx) error {
		ids = ids[:0]
		for _, l := range limits {
			if err := tx.LockRateKey(ctx, l.action, l.key); err != nil {
				return err
			}
		}
		for _, l := range limits {
			if err := s.limited(ctx, tx, l.action, l.key, l.windows); err != nil {
				return err
			}
		}
		now := s.Now()
		for _, l := range limits {
			id, err := tx.ReserveRateEvent(ctx, l.action, l.key, now)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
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
