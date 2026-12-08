// Package paymentshttp exposes payment settings over HTTP. In M2 that is
// only the expected salary day; money routes arrive in M3/M4.
package paymentshttp

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

type Handler struct {
	svc *paymentsapp.Service
	log *slog.Logger
}

func NewHandler(svc *paymentsapp.Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Mount adds customer-only routes in a Group (never api.Use; see kychttp).
// Setting the salary day is configuration, so it is allowed before KYC
// approval: no eligibility check here.
func (h *Handler) Mount(api chi.Router) {
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/salary-schedule", h.get)
		r.Put("/salary-schedule", h.put)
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
