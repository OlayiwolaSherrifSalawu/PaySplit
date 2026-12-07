package identityhttp

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	for _, tc := range []struct {
		name        string
		hops        int
		xff, remote string
		want        string
	}{
		{"no trusted proxy ignores the header", 0, "6.6.6.6", "10.0.0.5:5555", "10.0.0.5"},
		{"one hop takes the rightmost entry", 1, "6.6.6.6, 203.0.113.9", "10.0.0.5:5555", "203.0.113.9"},
		{"two hops skip the nearest proxy", 2, "6.6.6.6, 203.0.113.9, 104.16.0.1", "10.0.0.5:5555", "203.0.113.9"},
		{"fewer entries than hops falls back", 2, "203.0.113.9", "10.0.0.5:5555", "10.0.0.5"},
		{"garbage entry falls back", 1, "not-an-ip", "10.0.0.5:5555", "10.0.0.5"},
		{"missing header falls back", 1, "", "10.0.0.5:5555", "10.0.0.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := clientIP(r, tc.hops); got != tc.want {
				t.Fatalf("clientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

// A proxy may add a second header line instead of appending; both count.
func TestClientIPMultipleHeaderLines(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.5:5555"
	r.Header.Add("X-Forwarded-For", "6.6.6.6")
	r.Header.Add("X-Forwarded-For", "203.0.113.9")
	if got := clientIP(r, 1); got != "203.0.113.9" {
		t.Fatalf("clientIP = %q", got)
	}
}
