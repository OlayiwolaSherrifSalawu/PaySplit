package httpserver

import (
	"testing"
	"time"
)

func TestKeyLimiterWindows(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	l := NewKeyLimiter(func() time.Time { return now }, Window{Max: 3, Per: time.Minute}, Window{Max: 5, Per: 24 * time.Hour})
	for i := 0; i < 3; i++ {
		if !l.Allow("a") {
			t.Fatalf("call %d refused", i+1)
		}
	}
	if l.Allow("a") {
		t.Fatal("4th call in a minute allowed")
	}
	if !l.Allow("b") {
		t.Fatal("another key was limited")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("new minute: calls refused")
	}
	if l.Allow("a") {
		t.Fatal("6th call in a day allowed")
	}
}
