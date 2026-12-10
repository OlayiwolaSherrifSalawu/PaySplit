package identityhttp

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

type Handler struct {
	svc       *app.Service
	cookie    CookieConfig
	log       *slog.Logger
	proxyHops int // trusted proxies in front of us (see clientIP)
}

func NewHandler(svc *app.Service, cookie CookieConfig, log *slog.Logger, proxyHops int) *Handler {
	return &Handler{svc: svc, cookie: cookie, log: log, proxyHops: proxyHops}
}

// Mount registers the session middleware and the identity routes on /api.
func (h *Handler) Mount(api chi.Router) {
	api.Use(h.Authenticate, h.auditAdminReads)

	api.Route("/auth", func(r chi.Router) {
		r.Post("/register", h.register)
		r.Post("/verify-email", h.verifyEmail)
		r.Post("/resend-verification", h.resendVerification)
		r.Post("/login", h.login(domain.RoleCustomer))
		r.Post("/forgot-password", h.forgotPassword)
		r.Post("/reset-password", h.resetPassword)
		r.With(RequireAuth).Post("/logout", h.logout)
		r.With(RequireAuth).Get("/me", h.me)
		r.With(RequireAuth).Patch("/me", h.updateProfile)
		r.With(RequireAuth).Post("/me/password", h.changePassword)
		r.With(RequireAuth).Post("/me/close", h.closeAccount)
	})
	api.Route("/admin", func(r chi.Router) {
		r.Post("/auth/login", h.login(domain.RoleAdmin))
		r.With(RequireRole(domain.RoleAdmin)).Get("/me", h.me)
	})
}

// userJSON is the only user shape the API ever returns: no hash, no tokens.
type userJSON struct {
	ID            string    `json:"id"`
	FirstName     string    `json:"firstName"`
	LastName      string    `json:"lastName"`
	Email         string    `json:"email"`
	Phone         string    `json:"phone"`
	Role          string    `json:"role"`
	EmailVerified bool      `json:"emailVerified"`
	CreatedAt     time.Time `json:"createdAt"`
}

func toJSON(u domain.User) userJSON {
	return userJSON{ID: u.ID.String(), FirstName: u.FirstName, LastName: u.LastName, Email: u.Email, Phone: u.Phone,
		Role: string(u.Role), EmailVerified: u.EmailVerified(), CreatedAt: u.CreatedAt}
}

type message struct {
	Message string `json:"message"`
}

// Identical text whether or not the account exists: no enumeration.
const (
	msgRegistered = "If that email can be registered, we've sent a verification link. Check your inbox."
	msgResent     = "If that account needs verifying, we've sent a new link."
	msgForgot     = "If an account exists for that email, we've sent a password reset link."
)

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FirstName       string `json:"firstName"`
		LastName        string `json:"lastName"`
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	err := h.svc.Register(r.Context(), app.RegisterInput{FirstName: in.FirstName, LastName: in.LastName,
		Email: in.Email, Password: in.Password, ConfirmPassword: in.ConfirmPassword}, h.requestMeta(r))
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusAccepted, message{msgRegistered})
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), in.Token, h.requestMeta(r)); err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, message{"Email verified. You can now sign in."})
}

func (h *Handler) resendVerification(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.ResendVerification(r.Context(), in.Email, h.requestMeta(r)); err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusAccepted, message{msgResent})
}

func (h *Handler) login(role domain.Role) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
			Remember bool   `json:"remember"` // "Remember me" on the sign-in form
		}
		if !httpserver.DecodeJSON(w, r, &in) {
			return
		}
		raw, sess, user, err := h.svc.Login(r.Context(), in.Email, in.Password, role, h.requestMeta(r))
		if err != nil {
			h.writeErr(w, r, err)
			return
		}
		// Without "Remember me" the cookie has no expiry, so the browser drops
		// it when it closes. The session's own limits apply either way.
		var keepUntil time.Time
		if in.Remember {
			keepUntil = sess.ExpiresAt
		}
		h.cookie.set(w, raw, keepUntil)
		httpserver.WriteJSON(w, http.StatusOK, map[string]userJSON{"user": toJSON(user)})
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	if err := h.svc.Logout(r.Context(), p.Session.ID, p.User, h.requestMeta(r)); err != nil {
		h.writeErr(w, r, err)
		return
	}
	h.cookie.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	httpserver.WriteJSON(w, http.StatusOK, map[string]userJSON{"user": toJSON(p.User)})
}

// updateProfile serves both roles (FR-25, FR-33); only an admin's phone is
// kept here.
func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		Phone     string `json:"phone"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := PrincipalFrom(r.Context())
	u, err := h.svc.UpdateProfile(r.Context(), p.User, in.FirstName, in.LastName, in.Phone, h.requestMeta(r))
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]userJSON{"user": toJSON(u)})
}

// closeAccount closes a customer's account (FR-25) and signs this browser
// out with it.
func (h *Handler) closeAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := PrincipalFrom(r.Context())
	err := h.svc.CloseAccount(r.Context(), p.User, in.Password, h.requestMeta(r))
	if errors.Is(err, app.ErrWrongPassword) {
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.",
			map[string]string{"password": "That isn't your password"})
		return
	}
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	h.cookie.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

// changePassword keeps this session and signs out every other one.
func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := PrincipalFrom(r.Context())
	err := h.svc.ChangePassword(r.Context(), p.User, p.Session.ID, in.CurrentPassword, in.NewPassword, in.ConfirmPassword, h.requestMeta(r))
	if errors.Is(err, app.ErrWrongPassword) {
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.",
			map[string]string{"currentPassword": "That isn't your current password"})
		return
	}
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, message{"Password changed. Other devices have been signed out."})
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.ForgotPassword(r.Context(), in.Email, h.requestMeta(r)); err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusAccepted, message{msgForgot})
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token           string `json:"token"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if !httpserver.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.ResetPassword(r.Context(), in.Token, in.Password, in.ConfirmPassword, h.requestMeta(r)); err != nil {
		h.writeErr(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, message{"Password changed. Sign in with your new password."})
}

// writeErr maps use-case errors to HTTP statuses and stable error codes.
// Anything unexpected is logged and answered with a generic 500, so internal
// details never reach the client.
func (h *Handler) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var ve app.ValidationError
	var rl app.RateLimitedError
	switch {
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", ve.Fields)
	case errors.As(err, &rl):
		secs := int(math.Ceil(rl.RetryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		httpserver.WriteJSON(w, http.StatusTooManyRequests, struct {
			httpserver.ErrorBody
			RetryAfterSeconds int `json:"retryAfterSeconds"`
		}{httpserver.ErrorBody{Error: "rate_limited", Message: "Too many attempts. Try again in " + strconv.Itoa(secs) + " seconds."}, secs})
	case errors.Is(err, app.ErrInvalidOrExpiredToken):
		httpserver.WriteError(w, http.StatusBadRequest, "invalid_or_expired_token", "This link is invalid or has expired. Request a new one.", nil)
	case errors.Is(err, app.ErrInvalidCredentials):
		httpserver.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Incorrect email or password.", nil)
	case errors.Is(err, app.ErrAccountClosed):
		httpserver.WriteError(w, http.StatusForbidden, "account_closed", "This account is closed. Contact support to reopen it.", nil)
	case errors.Is(err, app.ErrEmailNotVerified):
		httpserver.WriteError(w, http.StatusForbidden, "email_not_verified", "Verify your email before signing in.", nil)
	case errors.Is(err, app.ErrUnauthenticated):
		httpserver.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Please sign in.", nil)
	case errors.Is(err, app.ErrForbidden):
		httpserver.WriteError(w, http.StatusForbidden, "forbidden", "You don't have access to this.", nil)
	default:
		h.log.Error("request failed", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
	}
}
