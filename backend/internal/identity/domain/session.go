package domain

import "time"

// SessionPolicy says how long a login lasts: Absolute from login no matter
// what, Idle since the last request. Admin sessions are much shorter because
// an admin session is far more powerful.
type SessionPolicy struct {
	Absolute time.Duration
	Idle     time.Duration
}

func PolicyFor(r Role) SessionPolicy {
	if r == RoleAdmin {
		return SessionPolicy{Absolute: 12 * time.Hour, Idle: 30 * time.Minute}
	}
	return SessionPolicy{Absolute: 7 * 24 * time.Hour, Idle: 24 * time.Hour}
}

// Expired reports whether a session must no longer be accepted.
// "At or after" the limit counts as expired.
func (p SessionPolicy) Expired(createdAt, lastSeenAt, now time.Time) bool {
	return !now.Before(createdAt.Add(p.Absolute)) || !now.Before(lastSeenAt.Add(p.Idle))
}
