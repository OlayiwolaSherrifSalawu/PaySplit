package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/domain"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func fixed(prio int, kobo int64, age int) domain.Rule {
	return domain.Rule{ID: uuid.New(), Priority: prio, CreatedAt: t0.Add(time.Duration(age) * time.Minute), Kind: domain.Fixed, AmountKobo: kobo}
}

func pct(prio int, bps int64, age int) domain.Rule {
	return domain.Rule{ID: uuid.New(), Priority: prio, CreatedAt: t0.Add(time.Duration(age) * time.Minute), Kind: domain.Percent, PercentBps: bps}
}

func TestPlanPriorityAndTies(t *testing.T) {
	a := fixed(2, 100, 0)
	b := fixed(1, 100, 5) // higher priority (lower number) goes first
	c := fixed(1, 100, 1) // same priority, older: before b
	lines := domain.Plan(1000, 1000, []domain.Rule{a, b, c})
	got := []uuid.UUID{lines[0].RuleID, lines[1].RuleID, lines[2].RuleID}
	if !slices.Equal(got, []uuid.UUID{c.ID, b.ID, a.ID}) {
		t.Fatalf("order = %v; want c, b, a", got)
	}
}

func TestPlanSkipsWithoutPartialFill(t *testing.T) {
	big := fixed(1, 800, 0)
	toobig := fixed(2, 300, 1) // 200 left: skipped, not partially paid
	small := fixed(3, 150, 2)  // still fits after the skip
	lines := domain.Plan(1000, 1000, []domain.Rule{big, toobig, small})
	want := []domain.Line{
		{RuleID: big.ID, Requested: 800, Allocated: 800, Outcome: domain.Allocated},
		{RuleID: toobig.ID, Requested: 300, Allocated: 0, Outcome: domain.SkippedInsufficientFunds},
		{RuleID: small.ID, Requested: 150, Allocated: 150, Outcome: domain.Allocated},
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("lines = %+v\nwant %+v", lines, want)
	}
}

// Percentages are of the base (the salary), not of what is left.
func TestPlanPercentOfBase(t *testing.T) {
	r1 := pct(1, 5000, 0) // 50%
	r2 := pct(2, 3000, 1) // 30% of the base, not of the remaining half
	lines := domain.Plan(100000, 100000, []domain.Rule{r1, r2})
	if lines[0].Allocated != 50000 || lines[1].Allocated != 30000 {
		t.Fatalf("lines = %+v", lines)
	}
}

// The base can be bigger than what is available (money already moved by an
// earlier Run Now): rules are checked against available.
func TestPlanAvailableBelowBase(t *testing.T) {
	r := pct(1, 5000, 0)
	lines := domain.Plan(100000, 40000, []domain.Rule{r})
	if lines[0].Outcome != domain.SkippedInsufficientFunds || lines[0].Requested != 50000 {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestPlanRoundsDown(t *testing.T) {
	r := pct(1, 3333, 0) // 33.33% of ₦100.01 = 3333.333 kobo -> 3333
	lines := domain.Plan(10001, 10001, []domain.Rule{r, pct(2, 3333, 1), pct(3, 3334, 2)})
	var total int64
	for _, l := range lines {
		total += l.Allocated
	}
	if lines[0].Allocated != 3333 || total > 10001 {
		t.Fatalf("lines = %+v total %d", lines, total)
	}
}

func TestPlanNothingToAllocate(t *testing.T) {
	r := pct(1, 1, 0) // 0.01% of 50 kobo = 0
	lines := domain.Plan(50, 50, []domain.Rule{r})
	if lines[0].Outcome != domain.SkippedNothingToAllocate || lines[0].Allocated != 0 {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestPlanHugeBaseDoesNotOverflow(t *testing.T) {
	const base = 999_999_999_999_999 // ₦9.99 trillion
	lines := domain.Plan(base, base, []domain.Rule{pct(1, 10000, 0)})
	if lines[0].Allocated != base {
		t.Fatalf("100%% of base = %d", lines[0].Allocated)
	}
}

func TestPlanNeverExceedsAvailable(t *testing.T) {
	rules := []domain.Rule{fixed(1, 400, 0), pct(1, 2500, 1), fixed(2, 333, 2), pct(3, 9999, 3), fixed(4, 1, 4)}
	for _, avail := range []int64{0, 1, 399, 400, 1000, 1500, 5000} {
		var total int64
		for _, l := range domain.Plan(1500, avail, rules) {
			if l.Allocated != 0 && l.Allocated != l.Requested {
				t.Fatalf("partial fill: %+v", l)
			}
			total += l.Allocated
		}
		if total > avail {
			t.Fatalf("available %d: allocated %d", avail, total)
		}
	}
}

func TestPlanDoesNotReorderInput(t *testing.T) {
	rules := []domain.Rule{fixed(3, 1, 0), fixed(1, 1, 1)}
	first := rules[0].ID
	domain.Plan(10, 10, rules)
	if rules[0].ID != first {
		t.Fatal("Plan sorted the caller's slice")
	}
}

func TestParsePercent(t *testing.T) {
	ok := map[string]int64{"12.5": 1250, "100": 10000, "0.01": 1, "33.33": 3333, "5": 500}
	for in, want := range ok {
		if got, err := domain.ParsePercent(in); err != nil || got != want {
			t.Errorf("ParsePercent(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "0.00", "100.01", "101", "12.345", "-5", "1e2", " 5", "5%"} {
		if _, err := domain.ParsePercent(in); !errors.Is(err, domain.ErrInvalidPercent) {
			t.Errorf("ParsePercent(%q) err = %v", in, err)
		}
	}
}
