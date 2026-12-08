// Package domain holds the split rules and the split algorithm (FR-15, FR-19).
// Plan is a pure function: no database, no clock, no provider, so every
// money rule here is unit tested in isolation.
package domain

import (
	"cmp"
	"errors"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type AmountKind string

const (
	Fixed   AmountKind = "fixed"
	Percent AmountKind = "percent"
)

// Rule is what Plan needs from a split rule.
type Rule struct {
	ID         uuid.UUID
	Priority   int // 1 runs first
	CreatedAt  time.Time
	Kind       AmountKind
	AmountKobo int64 // Fixed
	PercentBps int64 // Percent: basis points, 1 = 0.01%, 10000 = 100%
}

type Outcome string

const (
	Allocated                Outcome = "allocated"
	SkippedInsufficientFunds Outcome = "skipped_insufficient_funds"
	SkippedNothingToAllocate Outcome = "skipped_nothing_to_allocate"
)

// Line is one rule's result.
type Line struct {
	RuleID    uuid.UUID
	Requested int64
	Allocated int64 // 0 or Requested: never a partial amount
	Outcome   Outcome
}

// Ordered returns the rules in the order they run: priority, then the
// older rule first, then ID so the order is total (never random).
func Ordered(rules []Rule) []Rule {
	out := slices.Clone(rules) // never reorder the caller's slice
	slices.SortStableFunc(out, func(a, b Rule) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return out
}

// Requested is what a rule asks for. A percentage is of the base (the
// salary), rounded down, so allocations can't add up to more than the base.
func (r Rule) Requested(base int64) int64 {
	if r.Kind == Fixed {
		return r.AmountKobo
	}
	// base * bps / 10000 with big.Int: base * 10000 can exceed int64.
	n := new(big.Int).Mul(big.NewInt(base), big.NewInt(r.PercentBps))
	return n.Quo(n, big.NewInt(10000)).Int64()
}

// Plan applies the rules in order to the money available. A rule is paid in
// full or skipped: a rule that doesn't fit is skipped (and a later, smaller
// rule may still fit). Whatever is not allocated stays in the salary account.
func Plan(base, available int64, rules []Rule) []Line {
	lines := make([]Line, 0, len(rules))
	for _, r := range Ordered(rules) {
		req := r.Requested(base)
		l := Line{RuleID: r.ID, Requested: req}
		switch {
		case req <= 0:
			l.Outcome = SkippedNothingToAllocate
		case req > available:
			l.Outcome = SkippedInsufficientFunds
		default:
			l.Allocated, l.Outcome = req, Allocated
			available -= req
		}
		lines = append(lines, l)
	}
	return lines
}

var ErrInvalidPercent = errors.New("Enter a percentage from 0.01 to 100, like 12.5")

var percentPattern = regexp.MustCompile(`^([0-9]{1,3})(?:\.([0-9]{1,2}))?$`)

// ParsePercent turns "12.5" into 1250 basis points, with integer maths.
func ParsePercent(s string) (int64, error) {
	m := percentPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, ErrInvalidPercent
	}
	whole, _ := strconv.ParseInt(m[1], 10, 64)
	frac, _ := strconv.ParseInt((m[2] + "00")[:2], 10, 64)
	bps := whole*100 + frac
	if bps < 1 || bps > 10000 {
		return 0, ErrInvalidPercent
	}
	return bps, nil
}

// SkippedDestinationUnavailable is set by the executor, not by Plan: the
// rule's wallet was archived or its beneficiary removed after the rule was
// made, so there is nowhere to send the money.
const SkippedDestinationUnavailable Outcome = "skipped_destination_unavailable"
