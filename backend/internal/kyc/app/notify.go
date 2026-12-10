package app

import (
	"context"
	"fmt"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// KindNotify is the notifications context's job (FR-24), repeated here so
// kyc doesn't import it; a test checks the kinds match.
const KindNotify = "notifications.notify"

// results are what the customer is told when verification reaches an
// outcome. Never the ID number, not even its last digits.
var results = map[domain.Status]struct{ title, message string }{
	domain.StatusApproved:               {"You're verified", "Your identity is verified. Your salary account is being set up."},
	domain.StatusRejected:               {"We couldn't verify you", "We couldn't verify your identity. Contact support if you think this is wrong."},
	domain.StatusReverificationRequired: {"Please verify your identity again", "We need you to verify your identity again before money can move. Open PaySplit to continue."},
	domain.StatusActionRequired:         {"We need a bit more from you", "Your verification needs another try. Open PaySplit to continue."},
}

// notifyResult queues the verification result notice in the caller's
// transaction. It is required (it can't be switched off) and keyed by the
// moment of the change, so each new outcome is told once.
func notifyResult(ctx context.Context, tx Tx, a Applicant, c domain.Case, at int64) error {
	r, ok := results[c.Status]
	if !ok {
		return nil
	}
	return tx.Enqueue(ctx, KindNotify, map[string]any{
		"userId": a.UserID, "event": "verification_result",
		"key":   fmt.Sprintf("verification_result:%s:%s:%d", a.UserID, c.Status, at),
		"title": r.title, "body": r.message,
		"email": map[string]any{"to": a.Email, "toName": a.FirstName, "template": "verification_result",
			"data": map[string]string{"firstName": a.FirstName, "title": r.title, "message": r.message}},
	})
}
