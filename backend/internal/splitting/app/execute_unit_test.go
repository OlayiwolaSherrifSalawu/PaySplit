package app

import (
	"testing"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/domain"
)

func TestStatusFromLines(t *testing.T) {
	ok := LineRecord{Outcome: domain.Allocated}
	skipped := LineRecord{Outcome: domain.SkippedInsufficientFunds}
	cases := []struct {
		name  string
		lines []LineRecord
		want  string
	}{
		{"all allocated", []LineRecord{ok, ok}, "successful"},
		{"a transfer in flight", []LineRecord{ok, {Outcome: domain.Allocated, TransferStatus: "pending"}}, "pending"},
		{"one skipped", []LineRecord{ok, skipped}, "partial"},
		{"a transfer failed", []LineRecord{ok, {Outcome: domain.Allocated, TransferStatus: "failed"}}, "partial"},
		{"a transfer reversed", []LineRecord{ok, {Outcome: domain.Allocated, TransferStatus: "reversed"}}, "partial"},
		{"nothing landed", []LineRecord{skipped, {Outcome: domain.Allocated, TransferStatus: "failed"}}, "failed"},
		{"no lines", nil, "failed"},
	}
	for _, c := range cases {
		if got := Status(c.lines); got != c.want {
			t.Errorf("%s: Status = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFormatPercent(t *testing.T) {
	for bps, want := range map[int64]string{5000: "50", 1250: "12.5", 3333: "33.33", 5: "0.05", 10000: "100"} {
		if got := FormatPercent(bps); got != want {
			t.Errorf("FormatPercent(%d) = %q, want %q", bps, got, want)
		}
	}
}

func TestRuleName(t *testing.T) {
	if n, ok := ruleName("  Rent   and  bills "); !ok || n != "Rent and bills" {
		t.Fatalf("ruleName = %q, %v", n, ok)
	}
	for _, bad := range []string{"", "   ", string(make([]rune, 61)), "Rent\x00"} {
		if _, ok := ruleName(bad); ok {
			t.Errorf("ruleName(%q) accepted", bad)
		}
	}
}

// A rule whose destination is gone is skipped without touching the money,
// so the rules after it still get what they would have.
func TestPlanSkipsUnavailableDestination(t *testing.T) {
	gone := Rule{ID: uuid.New(), Priority: 1, Kind: domain.Fixed, AmountKobo: 50_000, DestinationActive: false}
	next := Rule{ID: uuid.New(), Priority: 2, Kind: domain.Fixed, AmountKobo: 80_000, DestinationActive: true}
	lines, total := plan(100_000, 100_000, []Rule{gone, next})
	if len(lines) != 2 || lines[0].line.Outcome != domain.SkippedDestinationUnavailable || lines[1].line.Allocated != 80_000 || total != 80_000 {
		t.Fatalf("lines = %+v, total = %d", lines, total)
	}
}
