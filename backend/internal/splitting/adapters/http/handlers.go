// Package splittinghttp exposes split rules and split runs over HTTP.
// Customer-only. Activating a rule and Run Now move (or arm) money, so they
// carry the KYC guard; creating, editing, pausing and deleting don't.
package splittinghttp

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
)

// Guards are the KYC middlewares (kycHTTP.RequireEligible) for the
// restricted routes, passed in so this package doesn't depend on KYC.
type Guards struct {
	Activate func(http.Handler) http.Handler
	Run      func(http.Handler) http.Handler
}

type Handler struct {
	svc    *app.Service
	log    *slog.Logger
	guards Guards
}

func NewHandler(svc *app.Service, log *slog.Logger, g Guards) *Handler {
	return &Handler{svc: svc, log: log, guards: g}
}

func (h *Handler) Mount(api chi.Router) {
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/split-rules", h.list)
		r.Post("/split-rules", h.create)
		r.Get("/split-rules/{id}", h.get)
		r.Get("/split-rules/{id}/history", h.ruleHistory)
		r.Patch("/split-rules/{id}", h.update)
		r.Delete("/split-rules/{id}", h.remove)
		// Two routes rather than a status body, so the KYC guard sits on
		// the route and needs no request parsing.
		r.With(h.guards.Activate).Post("/split-rules/{id}/activate", h.status(app.StatusActive))
		r.Post("/split-rules/{id}/pause", h.status(app.StatusPaused))
		r.Get("/splits", h.history)
		r.Get("/splits/preview", h.preview)
		r.With(h.guards.Run).Post("/splits/run", h.run)
	})
	// FR-30/31: admins read a customer's rules and split history.
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleAdmin))
		r.Get("/admin/users/{id}/split-rules", h.adminRules)
		r.Get("/admin/users/{id}/splits", h.adminHistory)
	})
}

func userID(r *http.Request) uuid.UUID {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	return p.User.ID
}

func pathID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *Handler) adminRules(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.ListRules(r.Context(), id)
	h.reply(w, r, http.StatusOK, map[string]any{"rules": v}, err)
}

func (h *Handler) adminHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.History(r.Context(), id)
	h.reply(w, r, http.StatusOK, map[string]any{"executions": v}, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListRules(r.Context(), userID(r))
	h.reply(w, r, http.StatusOK, map[string]any{"rules": v}, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in app.RuleInput
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	v, err := h.svc.CreateRule(r.Context(), userID(r), in)
	h.reply(w, r, http.StatusCreated, v, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.Rule(r.Context(), userID(r), id)
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) ruleHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	v, err := h.svc.RuleHistory(r.Context(), userID(r), id)
	h.reply(w, r, http.StatusOK, map[string]any{"runs": v}, err)
}

// ruleUpdate has no destination: a rule's destination never changes.
type ruleUpdate struct {
	Name       string `json:"name"`
	AmountKind string `json:"amountKind"`
	Amount     string `json:"amount"`
	Percent    string `json:"percent"`
	Priority   int    `json:"priority"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	var b ruleUpdate
	if !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	v, err := h.svc.UpdateRule(r.Context(), userID(r), id,
		app.RuleInput{Name: b.Name, AmountKind: b.AmountKind, Amount: b.Amount, Percent: b.Percent, Priority: b.Priority})
	h.reply(w, r, http.StatusOK, v, err)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.reply(w, r, 0, nil, app.ErrNotFound)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.DeleteRule(r.Context(), userID(r), id))
}

func (h *Handler) status(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			h.reply(w, r, 0, nil, app.ErrNotFound)
			return
		}
		v, err := h.svc.SetStatus(r.Context(), userID(r), id, status)
		h.reply(w, r, http.StatusOK, v, err)
	}
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.History(r.Context(), userID(r))
	h.reply(w, r, http.StatusOK, map[string]any{"executions": v}, err)
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Preview(r.Context(), userID(r))
	h.reply(w, r, http.StatusOK, v, err)
}

// run needs a request ID made by the browser when the preview opened. A
// retry with the same ID returns the first run (FR-18).
func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	var b struct {
		RequestID string `json:"requestId"`
	}
	if r.ContentLength != 0 && !httpserver.DecodeJSON(w, r, &b) {
		return
	}
	req, err := uuid.Parse(b.RequestID)
	if err != nil {
		h.reply(w, r, 0, nil, app.ValidationError{Fields: map[string]string{"requestId": "Send a request ID (a UUID) with each run"}})
		return
	}
	v, err := h.svc.RunNow(r.Context(), userID(r), req)
	if err == nil {
		h.log.Info("split run", "user", userID(r), "execution", v.ID, "allocatedKobo", v.AllocatedKobo, "status", v.Status)
	}
	h.reply(w, r, http.StatusOK, v, err)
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
	case errors.Is(err, app.ErrRuleExists):
		httpserver.WriteError(w, http.StatusConflict, "rule_exists", "This destination already has a split rule. Edit that one instead.", nil)
	case errors.Is(err, app.ErrDestinationUnavailable):
		httpserver.WriteError(w, http.StatusConflict, "destination_unavailable", "This rule's wallet or beneficiary was removed. Delete the rule instead.", nil)
	case errors.Is(err, app.ErrNothingToSplit):
		httpserver.WriteError(w, http.StatusConflict, "nothing_to_split", "There is no new salary to split. A salary is split once, and what's left stays in your salary account.", nil)
	case errors.Is(err, app.ErrNotVerified): // the route's guard normally answers first
		httpserver.WriteError(w, http.StatusForbidden, "kyc_required", "Verify your identity to use this feature.", nil)
	case errors.Is(err, app.ErrNoActiveRules):
		httpserver.WriteError(w, http.StatusConflict, "no_active_rules", "Activate at least one split rule first.", nil)
	default:
		h.log.Error("request failed", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
	}
}
