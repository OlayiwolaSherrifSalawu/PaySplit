// Package dojah is the KYC provider adapter for Dojah (sandbox and live).
// It turns Dojah's responses into the app's IdentityResult/SelfieResult and
// fails closed: anything unexpected is ErrProviderUnavailable, never a pass.
// Response bodies are never logged (they contain personal data).
package dojah

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
)

type Client struct {
	BaseURL       string
	AppID, secret string
	HTTP          *http.Client
}

var (
	_ app.IdentityVerifier = (*Client)(nil)
	_ app.SelfieChecker    = (*Client)(nil)
)

func New(baseURL, appID, secret string) *Client {
	return &Client{BaseURL: baseURL, AppID: appID, secret: secret, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// errNotFound marks Dojah's own refusal: a 400/404/422 whose body is
// Dojah's JSON error ({"error": "..."}). It understood the request and said no.
type errNotFound struct{}

func (errNotFound) Error() string { return "dojah: not found" }

// do sends a request and decodes a 2xx JSON body into out.
//   - 400/404/422 with Dojah's JSON error body → errNotFound (the user's
//     input was refused: counted). Any other 4xx body (an HTML 404 from a
//     wrong base URL or a proxy) is our problem, so it must not burn attempts.
//   - anything else (401/403/429/5xx, network, timeout, bad JSON) →
//     ErrProviderUnavailable (our problem: not counted)
//
// Errors carry only the status or a generic cause, never the key or body.
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return fmt.Errorf("%w (build request)", app.ErrProviderUnavailable)
	}
	req.Header.Set("AppId", c.AppID)
	req.Header.Set("Authorization", c.secret) // Dojah wants the raw secret, no "Bearer"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w (dojah unreachable)", app.ErrProviderUnavailable)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 400 || resp.StatusCode == 404 || resp.StatusCode == 422:
		var e struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e) == nil && e.Error != "" {
			return errNotFound{}
		}
		return fmt.Errorf("%w (dojah status %d, not a Dojah error body)", app.ErrProviderUnavailable, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("%w (dojah status %d)", app.ErrProviderUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w (dojah response unreadable)", app.ErrProviderUnavailable)
	}
	return nil
}

func unavailable(what string) error {
	return fmt.Errorf("%w (dojah response missing %s)", app.ErrProviderUnavailable, what)
}

// parseDojahDate accepts both formats seen in the sandbox: 1982-01-01 and 28-Jun-2000.
func parseDojahDate(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", "02-Jan-2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("dojah: unknown date format")
}
