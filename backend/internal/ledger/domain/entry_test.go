package domain_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
)

func TestEntryValidate(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	cases := []struct {
		name string
		e    domain.Entry
		want error
	}{
		{"balanced", domain.Entry{Reference: "r", Kind: "salary_in", Postings: []domain.Posting{{a, -500}, {b, 500}}}, nil},
		{"three-way", domain.Entry{Reference: "r", Kind: "split", Postings: []domain.Posting{{a, -500}, {b, 200}, {c, 300}}}, nil},
		{"unbalanced", domain.Entry{Reference: "r", Kind: "k", Postings: []domain.Posting{{a, -500}, {b, 499}}}, domain.ErrUnbalanced},
		{"one posting", domain.Entry{Reference: "r", Kind: "k", Postings: []domain.Posting{{a, 0}}}, domain.ErrTooFewPostings},
		{"zero posting", domain.Entry{Reference: "r", Kind: "k", Postings: []domain.Posting{{a, 0}, {b, 0}}}, domain.ErrZeroPosting},
		{"no reference", domain.Entry{Kind: "k", Postings: []domain.Posting{{a, -1}, {b, 1}}}, domain.ErrNoReference},
		{"no kind", domain.Entry{Reference: "r", Postings: []domain.Posting{{a, -1}, {b, 1}}}, domain.ErrNoKind},
		{"same account twice", domain.Entry{Reference: "r", Kind: "k", Postings: []domain.Posting{{a, -1}, {a, 1}}}, domain.ErrSameAccount},
	}
	for _, tc := range cases {
		if err := tc.e.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%s: Validate() = %v; want %v", tc.name, err, tc.want)
		}
	}
}

// Overflow must not make an unbalanced entry look balanced.
func TestEntryValidateOverflow(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	const max = int64(^uint64(0) >> 1)
	e := domain.Entry{Reference: "r", Kind: "k", Postings: []domain.Posting{{a, max}, {b, max}, {c, 2}}}
	if err := e.Validate(); !errors.Is(err, domain.ErrUnbalanced) {
		t.Fatalf("Validate() = %v; want ErrUnbalanced", err)
	}
}
