// Package http serves a customer's in-app notices and notification
// preferences (FR-24).
package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

type Handler struct {
	svc *app.Service
	log *slog.Logger
	// PushPublicKey is the VAPID public key browsers subscribe with; ""
	// when push is off. It's public by design.
	PushPublicKey string
}

func NewHandler(svc *app.Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func (h *Handler) Mount(api chi.Router) {
	api.Get("/push/key", h.pushKey)
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/notification-preferences", h.preferences)
		r.Put("/notification-preferences", h.setPreference)
		r.Get("/notifications", h.inbox)
		r.Post("/notifications/read", h.markRead)
		r.Post("/push/subscriptions", h.subscribe)
		r.Delete("/push/subscriptions", h.unsubscribe)
	})
}

func (h *Handler) preferences(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	view, err := h.svc.Preferences(r.Context(), p.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) setPreference(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Event   string `json:"event"`
		Channel string `json:"channel"`
		Enabled bool   `json:"enabled"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := identityhttp.PrincipalFrom(r.Context())
	view, err := h.svc.SetPreference(r.Context(), p.User.ID, in.Event, in.Channel, in.Enabled)
	switch {
	case errors.Is(err, app.ErrUnknownPreference):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "There's no such notification setting.", nil)
	case errors.Is(err, app.ErrRequired):
		httpserver.WriteError(w, http.StatusConflict, "required", "Failed transfer notices can't be turned off.", nil)
	case err != nil:
		h.fail(w, r, err)
	default:
		httpserver.WriteJSON(w, http.StatusOK, view)
	}
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	view, err := h.svc.Inbox(r.Context(), p.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	if err := h.svc.MarkAllRead(r.Context(), p.User.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) pushKey(w http.ResponseWriter, r *http.Request) {
	if h.PushPublicKey == "" {
		httpserver.WriteError(w, http.StatusNotFound, "push_disabled", "Browser notifications aren't available here.", nil)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]string{"publicKey": h.PushPublicKey})
}

// subscribe takes the browser's PushSubscription.toJSON() as is.
func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := identityhttp.PrincipalFrom(r.Context())
	err := h.svc.Subscribe(r.Context(), p.User.ID, app.PushSubscription{Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth})
	var ve app.ValidationError
	switch {
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "This browser can't receive notifications from PaySplit.", ve.Fields)
	case err != nil:
		h.fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) unsubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := identityhttp.PrincipalFrom(r.Context())
	if err := h.svc.Unsubscribe(r.Context(), p.User.ID, in.Endpoint); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("request failed", "path", r.URL.Path, "err", err)
	httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
}
