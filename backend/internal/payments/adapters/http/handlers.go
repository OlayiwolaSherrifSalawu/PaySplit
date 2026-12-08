// Package paymentshttp exposes payments over HTTP: the salary day, the
// salary account, the provider's webhook and the admin's simulated pay-in.
package paymentshttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

type Handler struct {
	svc   *paymentsapp.Service
	log   *slog.Logger
	admin AdminDeps
}

// AdminDeps is what the pay-in route needs from other contexts, passed in
// by main so payments doesn't depend on identity or KYC internals.
type AdminDeps struct {
	// FindCustomer returns the customer's ID, or an error when no customer
	// has that email (any error is answered 404).
	FindCustomer func(ctx context.Context, email string) (uuid.UUID, error)
	// Eligible is the KYC eligibility check for receiving salary (FR-06).
	Eligible func(ctx context.Context, userID uuid.UUID) (bool, error)
}

func NewHandler(svc *paymentsapp.Service, log *slog.Logger, admin AdminDeps) *Handler {
	return &Handler{svc: svc, log: log, admin: admin}
}

// Mount adds customer-only routes in a Group (never api.Use; see kychttp).
// Setting the salary day is configuration, so it is allowed before KYC
// approval: no eligibility check here.
func (h *Handler) Mount(api chi.Router) {
	// Public: the provider calls it server to server. The signature on the
	// body is the authentication, checked before anything else.
	api.Post("/webhooks/monnify", h.webhook)

	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/salary-schedule", h.get)
		r.Put("/salary-schedule", h.put)
		r.Get("/salary-account", h.salaryAccount)
	})
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleAdmin))
		r.Post("/admin/pay-ins", h.payIn)
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	v, err := h.svc.GetSalarySchedule(r.Context(), p.User.ID)
	h.reply(w, r, v, err)
}

func (h *Handler) put(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Day int `json:"day"`
	}
	if !httpserver.DecodeJSON(w, r, &body) {
		return
	}
	p, _ := identityhttp.PrincipalFrom(r.Context())
	v, err := h.svc.SetSalaryDay(r.Context(), p.User.ID, body.Day)
	h.reply(w, r, v, err)
}

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, v paymentsapp.SalaryView, err error) {
	var ve paymentsapp.ValidationError
	switch {
	case err == nil:
		httpserver.WriteJSON(w, http.StatusOK, v)
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", ve.Fields)
	default:
		h.log.Error("request failed", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
	}
}
