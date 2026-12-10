package domain

import "errors"

// ErrNotReviewable means the status doesn't allow that review step.
var ErrNotReviewable = errors.New("kyc: not allowed from this status")

// RequestReview is the rejected customer asking a person to look again.
func (c *Case) RequestReview() error {
	if c.Status != StatusRejected {
		return ErrNotReviewable
	}
	c.Status = StatusPendingReview
	return nil
}

// DeclineReview is an admin leaving the rejection as it was.
func (c *Case) DeclineReview() error {
	if c.Status != StatusPendingReview {
		return ErrNotReviewable
	}
	c.Status = StatusRejected
	return nil
}

// Reverify is an admin asking for both checks again, with fresh attempts.
// Until they pass, the customer isn't approved, so no money moves. The
// fingerprint stays, so nobody else can claim the same ID meanwhile.
func (c *Case) Reverify() error {
	switch c.Status {
	case StatusApproved, StatusRejected, StatusPendingReview:
	default:
		return ErrNotReviewable
	}
	c.Status, c.LastFailure = StatusReverificationRequired, ""
	c.IdentityPassedAt, c.SelfiePassedAt, c.ApprovedAt = nil, nil, nil
	c.IdentityAttempts, c.SelfieAttempts = 0, 0
	return nil
}
