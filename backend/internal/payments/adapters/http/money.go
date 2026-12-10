package paymentshttp

import (
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

// A real Monnify webhook is about 2 KB.
const maxWebhookBytes = 64 << 10

// webhook answers 401 for a bad signature, 400 for a signed body we can't
// read, and 200 for everything else (credited, duplicate, ignored, unknown
// account) so the provider stops retrying. 5xx only when we failed: then a
// retry is exactly what we want.
func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBytes))
	if err != nil {
		httpserver.WriteError(w, http.StatusRequestEntityTooLarge, "body_too_large", "Request body too large.", nil)
		return
	}
	out, err := h.svc.HandleWebhook(r.Context(), body, r.Header.Get("monnify-signature"))
	switch {
	case errors.Is(err, paymentsapp.ErrBadSignature):
		h.log.Warn("webhook signature rejected", "provider", "monnify")
		httpserver.WriteError(w, http.StatusUnauthorized, "bad_signature", "Signature invalid.", nil)
		return
	case errors.Is(err, paymentsapp.ErrBadPayload):
		h.log.Warn("webhook payload unreadable", "provider", "monnify")
		httpserver.WriteError(w, http.StatusBadRequest, "bad_payload", "Payload invalid.", nil)
		return
	case err != nil:
		h.log.Error("webhook failed", "provider", "monnify", "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Try again later.", nil)
		return
	}
	switch out {
	case paymentsapp.OutcomeUnknownAccount, paymentsapp.OutcomeClosedAccount, paymentsapp.OutcomeUnknownTransfer, paymentsapp.OutcomeAmountMismatch,
		paymentsapp.OutcomeStatusConflict:
		// Acknowledged so the provider stops retrying, but a person needs
		// to look: money we can't match, or an amount that disagrees.
		h.log.Error("webhook needs attention", "provider", "monnify", "outcome", out)
	default:
		h.log.Info("webhook processed", "provider", "monnify", "outcome", out)
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]string{"status": string(out)})
}

func (h *Handler) salaryAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	v, err := h.svc.SalaryAccount(r.Context(), p.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) retryProvision(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	v, err := h.svc.RetryProvision(r.Context(), p.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, v)
}

// payIn is the admin's simulated salary payment (FR-32): only for a
// customer who passed KYC and already has a salary account.
func (h *Handler) payIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"userId"`
		Amount string `json:"amount"`
	}
	if !httpserver.DecodeJSON(w, r, &body) {
		return
	}
	userID, err := uuid.Parse(body.UserID)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.",
			map[string]string{"userId": "Choose a customer from the list"})
		return
	}
	ok, err := h.admin.Eligible(r.Context(), userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !ok {
		httpserver.WriteError(w, http.StatusForbidden, "kyc_required", "This customer can't receive a pay-in: their verification isn't finished or their account is closed.", nil)
		return
	}
	admin, _ := identityhttp.PrincipalFrom(r.Context())
	res, err := h.svc.PayIn(r.Context(), admin.User.ID, userID, body.Amount)
	var ve paymentsapp.ValidationError
	switch {
	case err == nil:
		h.log.Info("admin pay-in", "admin", admin.User.ID, "customer", userID, "run", res.ID, "reference", res.Reference, "outcome", res.Outcome)
		httpserver.WriteJSON(w, http.StatusOK, res)
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", ve.Fields)
	case errors.Is(err, paymentsapp.ErrPayInDisabled):
		httpserver.WriteError(w, http.StatusForbidden, "pay_in_disabled", "Test pay-ins are off while transfers use real money.", nil)
	case errors.Is(err, paymentsapp.ErrNoSalaryAccount):
		httpserver.WriteError(w, http.StatusConflict, "no_salary_account", "This customer's salary account is still being set up.", nil)
	default:
		h.fail(w, r, err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("request failed", "path", r.URL.Path, "err", err)
	httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
}
