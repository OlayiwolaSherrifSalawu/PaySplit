// Package kychttp exposes the KYC journey over HTTP and provides the
// eligibility middleware that every restricted (money) route uses.
package kychttp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	kycapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

// maxSelfieBytes caps the decoded image. The browser sends a 640px JPEG at
// quality 0.85 (about 30-80 KB), so 700 KB is generous; the base64 form of
// 700 KB (~933 KB) still fits under DecodeJSON's 1 MiB body limit, so an
// oversized image gets a field error rather than a bare 413.
const maxSelfieBytes = 700 * 1024

var jpegMagic = []byte{0xFF, 0xD8, 0xFF}

type Handler struct {
	svc  *kycapp.Service
	hops int
	log  *slog.Logger
}

func NewHandler(svc *kycapp.Service, hops int, log *slog.Logger) *Handler {
	return &Handler{svc: svc, hops: hops, log: log}
}

// Mount adds the customer's KYC routes and the admin's two review actions
// (FR-05). It must not call api.Use: the
// identity handler has already added routes to api, and chi panics on Use
// after routes. A Group gets its own middleware stack instead.
func (h *Handler) Mount(api chi.Router) {
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/kyc", h.status)
		r.Put("/kyc/profile", h.profile)
		r.Post("/kyc/identity", h.identity)
		r.Post("/kyc/selfie", h.selfie)
		r.Post("/kyc/review", h.requestReview)
	})
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleAdmin))
		r.Post("/admin/users/{id}/kyc/reverify", h.adminReview(h.svc.Reverify))
		r.Post("/admin/users/{id}/kyc/decline-review", h.adminReview(h.svc.DeclineReview))
	})
}

// applicant reads the signed-in customer. RequireRole has already run, so
// the principal is always present here.
func (h *Handler) applicant(r *http.Request) (kycapp.Applicant, kycapp.RequestMeta) {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	ip, ua := identityhttp.RequestMeta(r, h.hops)
	return kycapp.Applicant{UserID: p.User.ID, FirstName: p.User.FirstName, LastName: p.User.LastName, Email: p.User.Email},
		kycapp.RequestMeta{IP: ip, UserAgent: ua}
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	a, _ := h.applicant(r)
	v, err := h.svc.Status(r.Context(), a.UserID)
	h.reply(w, r, v, err)
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Country string `json:"country"`
		Phone   string `json:"phone"`
	}
	if !httpserver.DecodeJSON(w, r, &body) {
		return
	}
	a, meta := h.applicant(r)
	v, err := h.svc.SaveProfile(r.Context(), a, body.Country, body.Phone, meta)
	h.reply(w, r, v, err)
}

func (h *Handler) identity(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDType string `json:"idType"`
		Number string `json:"number"`
		DOB    string `json:"dob"`
	}
	if !httpserver.DecodeJSON(w, r, &body) {
		return
	}
	a, meta := h.applicant(r)
	v, err := h.svc.SubmitIdentity(r.Context(), a, body.IDType, body.Number, body.DOB, meta)
	h.reply(w, r, v, err)
}

func (h *Handler) selfie(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDType string `json:"idType"`
		Number string `json:"number"`
		Image  string `json:"image"` // base64 JPEG, no data: prefix
	}
	if !httpserver.DecodeJSON(w, r, &body) {
		return
	}
	img, problem := decodeSelfie(body.Image)
	if problem != "" {
		h.reply(w, r, kycapp.View{}, kycapp.ValidationError{Fields: map[string]string{"image": problem}})
		return
	}
	a, meta := h.applicant(r)
	v, err := h.svc.SubmitSelfie(r.Context(), a, body.IDType, body.Number, img, meta)
	h.reply(w, r, v, err)
}

func (h *Handler) requestReview(w http.ResponseWriter, r *http.Request) {
	a, meta := h.applicant(r)
	v, err := h.svc.RequestReview(r.Context(), a, meta)
	h.reply(w, r, v, err)
}

func (h *Handler) adminReview(do func(ctx context.Context, adminID, userID uuid.UUID, meta kycapp.RequestMeta) (kycapp.View, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			h.writeErr(w, r, kycapp.ErrNotFound)
			return
		}
		admin, meta := h.applicant(r)
		v, err := do(r.Context(), admin.UserID, id, meta)
		h.reply(w, r, v, err)
	}
}

// decodeSelfie checks the image before it costs a provider call or an
// attempt. The magic-bytes check is cheap insurance, not image validation:
// the provider does the real analysis.
func decodeSelfie(s string) ([]byte, string) {
	if s == "" {
		return nil, "Take a selfie first"
	}
	img, err := base64.StdEncoding.DecodeString(s)
	switch {
	case err != nil:
		return nil, "The photo could not be read; please retake it"
	case len(img) > maxSelfieBytes:
		return nil, "The photo is too large; please retake it"
	case !bytes.HasPrefix(img, jpegMagic):
		return nil, "The photo must be a JPEG"
	}
	return img, ""
}

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, v kycapp.View, err error) {
	if err == nil {
		httpserver.WriteJSON(w, http.StatusOK, v)
		return
	}
	h.writeErr(w, r, err)
}

func (h *Handler) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var ve kycapp.ValidationError
	switch {
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", ve.Fields)
	case errors.Is(err, kycapp.ErrNotFound):
		httpserver.WriteError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, domain.ErrNotReviewable):
		httpserver.WriteError(w, http.StatusConflict, "kyc_not_reviewable", "That can't be done from the current verification status.", nil)
	case errors.Is(err, domain.ErrWrongStep):
		httpserver.WriteError(w, http.StatusConflict, "wrong_step", "Finish the earlier verification steps first.", nil)
	case errors.Is(err, domain.ErrCaseClosed):
		httpserver.WriteError(w, http.StatusConflict, "kyc_closed", "Your verification is already finished.", nil)
	case errors.Is(err, kycapp.ErrTooManyChecks):
		httpserver.WriteError(w, http.StatusTooManyRequests, "rate_limited", kycapp.ErrTooManyChecks.Error(), nil)
	case errors.Is(err, kycapp.ErrIDInUse):
		httpserver.WriteError(w, http.StatusConflict, "id_in_use", kycapp.ErrIDInUse.Error(), nil)
	case errors.Is(err, kycapp.ErrVerificationInProgress):
		httpserver.WriteError(w, http.StatusConflict, "verification_in_progress", kycapp.ErrVerificationInProgress.Error(), nil)
	case errors.Is(err, kycapp.ErrProviderUnavailable):
		httpserver.WriteError(w, http.StatusServiceUnavailable, "provider_unavailable", kycapp.ErrProviderUnavailable.Error(), nil)
	default:
		// Log the details; the client gets no internals.
		h.log.Error("request failed", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
	}
}
