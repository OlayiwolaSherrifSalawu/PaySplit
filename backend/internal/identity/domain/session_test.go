package domain

import (
	"testing"
	"time"
)

func TestSessionPolicyExpired(t *testing.T) {
	T := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	c := PolicyFor(RoleCustomer)
	a := PolicyFor(RoleAdmin)
	tests := []struct {
		name               string
		p                  SessionPolicy
		created, seen, now time.Time
		want               bool
	}{
		{"active customer", c, T, T.Add(23 * time.Hour), T.Add(23*time.Hour + 59*time.Minute), false},
		{"customer idle >24h", c, T, T, T.Add(24*time.Hour + time.Second), true},
		{"customer absolute 7d even if just seen", c, T, T.Add(7*24*time.Hour - time.Minute), T.Add(7*24*time.Hour + time.Second), true},
		{"exactly at absolute boundary", c, T, T.Add(7*24*time.Hour - time.Minute), T.Add(7 * 24 * time.Hour), true},
		{"admin idle 29m", a, T, T, T.Add(29 * time.Minute), false},
		{"admin idle 30m", a, T, T, T.Add(30 * time.Minute), true},
		{"admin absolute 12h", a, T, T.Add(12*time.Hour - time.Minute), T.Add(12 * time.Hour), true},
	}
	for _, tt := range tests {
		if got := tt.p.Expired(tt.created, tt.seen, tt.now); got != tt.want {
			t.Errorf("%s: Expired = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestUserEmailVerified(t *testing.T) {
	now := time.Now()
	if (User{}).EmailVerified() || !(User{EmailVerifiedAt: &now}).EmailVerified() {
		t.Fatal("EmailVerified should reflect EmailVerifiedAt")
	}
}
