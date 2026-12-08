package kychttp

import (
	"net/http"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	kycapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

// RequireEligible guards a restricted route on the server. Hiding a button
// in the UI is a convenience; this is the protection: a direct API call by
// an unverified customer gets 403 with the step they need to finish.
//
// Usage (M3/M4): r.With(kycHTTP.RequireEligible(kycapp.ActionRunSplit)).Post(...)
func (h *Handler) RequireEligible(action kycapp.Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := identityhttp.PrincipalFrom(r.Context())
			if !ok {
				httpserver.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Please sign in.", nil)
				return
			}
			d, err := h.svc.CheckEligibility(r.Context(), p.User.ID, action)
			if err != nil {
				h.writeErr(w, r, err)
				return
			}
			if !d.Allowed {
				httpserver.WriteJSON(w, http.StatusForbidden, struct {
					httpserver.ErrorBody
					NextStep string `json:"nextStep"`
				}{httpserver.ErrorBody{Error: "kyc_required", Message: d.Reason}, d.NextStep})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
