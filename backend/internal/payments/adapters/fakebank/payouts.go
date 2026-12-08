package fakebank

import (
	"context"
	"sync"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

// Payouts stands in for Monnify's transfers in tests and when payouts are
// simulated. Like Monnify it remembers every reference, so sending one
// twice returns the first payout's status instead of paying again.
type Payouts struct {
	mu sync.Mutex
	// Outcome is the status a new payout gets (default pending).
	Outcome app.PayoutStatus
	// FailAfterAccept makes the next N sends record the payout and then
	// return ErrProviderUnavailable: a timeout after the provider said yes.
	FailAfterAccept int
	// Reject, when set, refuses every new payout with this reason.
	Reject string

	status map[string]app.PayoutStatus
	last   app.Payout
}

var _ app.PayoutProvider = (*Payouts)(nil)

func (p *Payouts) Disburse(_ context.Context, po app.Payout) (app.PayoutResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status == nil {
		p.status = map[string]app.PayoutStatus{}
	}
	p.last = po
	if s, seen := p.status[po.Reference]; seen {
		return app.PayoutResult{Status: s, ProviderReference: "FAKE-" + po.Reference}, nil
	}
	if p.Reject != "" {
		return app.PayoutResult{}, app.PayoutRejected{Reason: p.Reject}
	}
	s := p.Outcome
	if s == "" {
		s = app.PayoutPending
	}
	p.status[po.Reference] = s
	if p.FailAfterAccept > 0 {
		p.FailAfterAccept--
		return app.PayoutResult{}, app.ErrProviderUnavailable
	}
	return app.PayoutResult{Status: s, ProviderReference: "FAKE-" + po.Reference}, nil
}

func (p *Payouts) PayoutStatus(_ context.Context, ref string) (app.PayoutResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.status[ref]
	if !ok {
		return app.PayoutResult{}, app.ErrPayoutNotFound
	}
	return app.PayoutResult{Status: s, ProviderReference: "FAKE-" + ref}, nil
}

// SetStatus changes a payout's status, as the bank would.
func (p *Payouts) SetStatus(ref string, s app.PayoutStatus) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[ref] = s
}

// Sent is how many distinct payouts were made.
func (p *Payouts) Sent() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.status)
}

// Last is the most recent payout request, for checking what was sent.
func (p *Payouts) Last() app.Payout {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}
