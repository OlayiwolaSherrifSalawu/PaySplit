package monnify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// codeDuplicateReference is Monnify's answer to a reference it has seen.
const codeDuplicateReference = "D05"

type payoutBody struct {
	Status                 string `json:"status"`
	TransactionReference   string `json:"transactionReference"`
	TransactionDescription string `json:"transactionDescription"`
	Comment                string `json:"comment"`
}

// payoutStatus maps Monnify's statuses to ours. Anything not final
// (PENDING, PENDING_AUTHORIZATION, IN_PROGRESS, …) is pending.
func payoutStatus(s string) app.PayoutStatus {
	switch s {
	case "SUCCESS":
		return app.PayoutSuccess
	case "FAILED", "EXPIRED", "CANCELLED":
		return app.PayoutFailed
	case "REVERSED":
		return app.PayoutReversed
	}
	return app.PayoutPending
}

func (b payoutBody) result() app.PayoutResult {
	reason := b.TransactionDescription
	if reason == "" {
		reason = b.Comment
	}
	return app.PayoutResult{Status: payoutStatus(b.Status), ProviderReference: b.TransactionReference, Reason: reason}
}

// Disburse sends a single transfer from our Monnify wallet. A duplicate
// reference (D05: our retry after a timeout) reads the existing payout's
// status instead, so a retry can never pay twice.
func (c *Client) Disburse(ctx context.Context, p app.Payout) (app.PayoutResult, error) {
	req := map[string]any{
		"amount":                   json.Number(money.KoboToDecimal(p.AmountKobo)),
		"reference":                p.Reference,
		"narration":                p.Narration,
		"destinationBankCode":      p.BankCode,
		"destinationAccountNumber": p.AccountNumber,
		"destinationAccountName":   p.AccountName,
		"currency":                 "NGN",
		"sourceAccountNumber":      c.WalletAccount,
	}
	status, env, err := c.call(ctx, http.MethodPost, "/api/v2/disbursements/single", req)
	if err != nil {
		return app.PayoutResult{}, err
	}
	if env.ResponseCode == codeDuplicateReference {
		return c.PayoutStatus(ctx, p.Reference)
	}
	var body payoutBody
	if status == http.StatusOK && env.RequestSuccessful && json.Unmarshal(env.ResponseBody, &body) == nil {
		return body.result(), nil
	}
	// A plain refusal (bad account, insufficient wallet balance): no money
	// left, so it's final. 5xx, 429 and the like stay retryable.
	if (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity) && !env.RequestSuccessful {
		return app.PayoutResult{}, app.PayoutRejected{Reason: env.ResponseMessage}
	}
	return app.PayoutResult{}, unavailable("disburse status %d", status)
}

// PayoutStatus reads a payout by our reference (reconciliation).
func (c *Client) PayoutStatus(ctx context.Context, reference string) (app.PayoutResult, error) {
	q := url.Values{"reference": {reference}}
	status, env, err := c.call(ctx, http.MethodGet, "/api/v2/disbursements/single/summary?"+q.Encode(), nil)
	if err != nil {
		return app.PayoutResult{}, err
	}
	var body payoutBody
	if status == http.StatusOK && env.RequestSuccessful && json.Unmarshal(env.ResponseBody, &body) == nil {
		return body.result(), nil
	}
	if status == http.StatusNotFound || (status == http.StatusBadRequest && !env.RequestSuccessful) {
		return app.PayoutResult{}, app.ErrPayoutNotFound
	}
	return app.PayoutResult{}, unavailable("payout status %d", status)
}
