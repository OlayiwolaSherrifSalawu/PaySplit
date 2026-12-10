// Package destinationshttp exposes wallets and beneficiaries over HTTP.
// All routes are customer-only. Only withdraw moves money, so only it
// carries the KYC guard (wallet_to_salary).
package destinationshttp

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/mask"
)

type Handler struct {
	svc           *app.Service
	log           *slog.Logger
	withdrawGuard func(http.Handler) http.Handler
	// resolveLimit caps account-name lookups per customer: each costs a
	// provider call and reveals an account holder's name.
	resolveLimit *httpserver.KeyLimiter
}

// NewHandler takes the KYC guard for withdraw (kycHTTP.RequireEligible),
// so this package doesn't depend on KYC.
func NewHandler(svc *app.Service, log *slog.Logger, withdrawGuard func(http.Handler) http.Handler) *Handler {
	return &Handler{svc: svc, log: log, withdrawGuard: withdrawGuard,
		resolveLimit: httpserver.NewKeyLimiter(time.Now, httpserver.Window{Max: 10, Per: time.Minute}, httpserver.Window{Max: 60, Per: 24 * time.Hour})}
}

func (h *Handler) Mount(api chi.Router) {
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/wallets", h.listWallets)
		r.Post("/wallets", h.createWallet)
		r.Get("/wallets/{id}", h.getWallet)
		r.Patch("/wallets/{id}", h.updateWallet)
		r.Delete("/wallets/{id}", h.archiveWallet)
		r.With(h.withdrawGuard).Post("/wallets/{id}/withdraw", h.withdraw)
		r.Get("/banks", h.banks)
		r.Post("/beneficiaries/resolve", h.resolve)
		r.Get("/beneficiaries", h.listBeneficiaries)
		r.Post("/beneficiaries", h.addBeneficiary)
		r.Get("/beneficiaries/{id}", h.getBeneficiary)
		r.Patch("/beneficiaries/{id}", h.updateBeneficiary)
		r.Delete("/beneficiaries/{id}", h.deleteBeneficiary)
	})
	// FR-31: admins read a customer's wallets and beneficiaries; nothing
	// here changes them.
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleAdmin))
		r.Get("/admin/users/{id}/wallets", h.adminWallets)
		r.Get("/admin/users/{id}/beneficiaries", h.adminBeneficiaries)
	})
}

func userID(r *http.Request) uuid.UUID {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	return p.User.ID
}

// pathID reads {id}; a malformed one is simply "not found".
func pathID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *Handler) adminWallets(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.ListWallets(r.Context(), id)
	h.reply(w, r, http.StatusOK, map[string]any{"wallets": v}, err)
}

// adminBeneficiaries masks every account number: an admin can see who a
// customer pays, but not the full account (FR-31).
func (h *Handler) adminBeneficiaries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.ListBeneficiaries(r.Context(), id)
	for i := range v {
		v[i].AccountNumber = mask.AccountNumber(v[i].AccountNumber)
	}
	h.reply(w, r, http.StatusOK, map[string]any{"beneficiaries": v}, err)
}

func (h *Handler) listWallets(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListWallets(r.Context(), userID(r))
	h.reply(w, r, http.StatusOK, map[string]any{"wallets": v}, err)
}

func (h *Handler) createWallet(w http.ResponseWriter, r *http.Request) {
	var b app.WalletInput
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	v, err := h.svc.CreateWallet(r.Context(), userID(r), b)
	h.reply(w, r, http.StatusCreated, v, err)
}

func (h *Handler) updateWallet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	var b app.WalletInput
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	v, err := h.svc.UpdateWallet(r.Context(), userID(r), id, b)
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) archiveWallet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.ArchiveWallet(r.Context(), userID(r), id))
}

func (h *Handler) withdraw(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	var b struct {
		Amount    string `json:"amount"`
		RequestID string `json:"requestId"`
	}
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	// The browser makes the request ID once per withdraw and resends it on a
	// retry, so a repeat can't move the money twice (FR-11).
	req, err := uuid.Parse(b.RequestID)
	if err != nil {
		h.reply(w, r, 0, nil, app.ValidationError{Fields: map[string]string{"requestId": "Send a request ID (a UUID) with each withdraw"}})
		return
	}
	v, err := h.svc.Withdraw(r.Context(), userID(r), id, req, b.Amount)
	if err == nil {
		h.log.Info("wallet withdraw", "user", userID(r), "wallet", id, "amount", b.Amount)
	}
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) banks(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListBanks(r.Context())
	h.reply(w, r, http.StatusOK, map[string]any{"banks": v}, err)
}

type accountBody struct {
	BankCode      string `json:"bankCode"`
	AccountNumber string `json:"accountNumber"`
}

func (h *Handler) resolve(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	if !h.resolveLimit.Allow(p.User.ID.String()) {
		httpserver.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many account lookups. Wait a minute and try again.", nil)
		return
	}
	var b accountBody
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	name, err := h.svc.ResolveAccount(r.Context(), b.BankCode, b.AccountNumber)
	h.reply(w, r, http.StatusOK, map[string]string{"accountName": name}, err)
}

func (h *Handler) getWallet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.GetWallet(r.Context(), userID(r), id)
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) getBeneficiary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.GetBeneficiary(r.Context(), userID(r), id)
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) listBeneficiaries(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListBeneficiaries(r.Context(), userID(r))
	h.reply(w, r, http.StatusOK, map[string]any{"beneficiaries": v}, err)
}

// addBeneficiary deliberately has no accountName field: the server looks
// the name up itself, and DecodeJSON refuses unknown fields.
func (h *Handler) addBeneficiary(w http.ResponseWriter, r *http.Request) {
	var b app.BeneficiaryInput
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	v, err := h.svc.AddBeneficiary(r.Context(), userID(r), b)
	h.reply(w, r, http.StatusCreated, v, err)
}

// updateBeneficiary takes only the editable details; an accountNumber in
// the body is an unknown field, so it is refused with 400.
func (h *Handler) updateBeneficiary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	var b struct {
		Nickname  string `json:"nickname"`
		Category  string `json:"category"`
		Narration string `json:"narration"`
	}
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	v, err := h.svc.UpdateBeneficiary(r.Context(), userID(r), id, b.Nickname, b.Category, b.Narration)
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) deleteBeneficiary(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.DeleteBeneficiary(r.Context(), userID(r), id))
}

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	var ve app.ValidationError
	switch {
	case err == nil && status == http.StatusNoContent:
		w.WriteHeader(status)
	case err == nil:
		httpserver.WriteJSON(w, status, v)
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", ve.Fields)
	case errors.Is(err, app.ErrNotFound):
		httpserver.WriteError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, app.ErrWalletNotEmpty):
		httpserver.WriteError(w, http.StatusConflict, "wallet_not_empty", "Move the money out of this wallet before archiving it.", nil)
	case errors.Is(err, app.ErrBeneficiaryExists):
		httpserver.WriteError(w, http.StatusConflict, "beneficiary_exists", "You've already saved this account.", nil)
	case errors.Is(err, app.ErrProviderUnavailable):
		h.log.Warn("bank lookup unavailable", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusServiceUnavailable, "provider_unavailable", "We couldn't reach the bank. Try again in a minute.", nil)
	default:
		h.log.Error("request failed", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
	}
}
