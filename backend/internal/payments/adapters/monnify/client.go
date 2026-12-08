// Package monnify is the payments provider adapter for Monnify (sandbox and
// live): salary accounts (reserved accounts), the bank list, account-name
// lookup, and the webhook format.
//
// Anything unexpected is app.ErrProviderUnavailable. Response bodies are
// never logged: they carry names, emails and ID numbers.
package monnify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

type Client struct {
	BaseURL      string
	apiKey       string
	secretKey    string
	ContractCode string
	// WalletAccount is our Monnify wallet's account number: the source of
	// every payout (MONNIFY_WALLET_ACCOUNT).
	WalletAccount string
	HTTP          *http.Client
	Now           func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time

	banksMu sync.Mutex
	banks   []app.Bank
	banksAt time.Time
}

var (
	_ app.AccountProvider = (*Client)(nil)
	_ app.PayoutProvider  = (*Client)(nil)
)

func New(baseURL, apiKey, secretKey, contractCode string) *Client {
	return &Client{BaseURL: baseURL, apiKey: apiKey, secretKey: secretKey, ContractCode: contractCode,
		HTTP: &http.Client{Timeout: 15 * time.Second}, Now: time.Now}
}

// envelope is the wrapper on every Monnify response.
type envelope struct {
	RequestSuccessful bool            `json:"requestSuccessful"`
	ResponseMessage   string          `json:"responseMessage"`
	ResponseCode      string          `json:"responseCode"`
	ResponseBody      json.RawMessage `json:"responseBody"`
}

func unavailable(format string, a ...any) error {
	return fmt.Errorf("%w (monnify: %s)", app.ErrProviderUnavailable, fmt.Sprintf(format, a...))
}

// statusError is an unexpected HTTP status, kept as a number so a failed
// send can be summarised safely ("Provider error 503").
func statusError(code int) error {
	return fmt.Errorf("monnify: %w", app.ProviderStatusError{Code: code})
}

// accessToken logs in once and reuses the token until a minute before it
// expires (about an hour). Logging in on every call would double our
// traffic and trip Monnify's rate limits.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.Now().Before(c.expires) {
		return c.token, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/auth/login", nil)
	if err != nil {
		return "", unavailable("build login")
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.apiKey+":"+c.secretKey)))
	status, env, err := c.send(req)
	if err != nil {
		return "", err
	}
	var body struct {
		AccessToken string `json:"accessToken"`
		ExpiresIn   int    `json:"expiresIn"`
	}
	if status != 200 || !env.RequestSuccessful || json.Unmarshal(env.ResponseBody, &body) != nil || body.AccessToken == "" {
		return "", statusError(status)
	}
	c.token = body.AccessToken
	c.expires = c.Now().Add(time.Duration(body.ExpiresIn)*time.Second - time.Minute)
	return c.token, nil
}

// call sends an authenticated request. On a 401 (token revoked early) it
// logs in again and retries once.
func (c *Client) call(ctx context.Context, method, path string, body any) (int, envelope, error) {
	for attempt := 0; ; attempt++ {
		tok, err := c.accessToken(ctx)
		if err != nil {
			return 0, envelope{}, err
		}
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				return 0, envelope{}, err
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
		if err != nil {
			return 0, envelope{}, unavailable("build request")
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		status, env, err := c.send(req)
		if status == http.StatusUnauthorized && attempt == 0 {
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
			continue
		}
		return status, env, err
	}
}

// send does the round trip and decodes the envelope. A non-JSON body is
// only an error for statuses where we need the body.
func (c *Client) send(req *http.Request) (int, envelope, error) {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return 0, envelope{}, fmt.Errorf("%w (monnify)", app.ErrProviderTimeout)
		}
		return 0, envelope{}, unavailable("unreachable")
	}
	defer resp.Body.Close()
	var env envelope
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&env); err != nil {
		if resp.StatusCode == http.StatusUnauthorized {
			return resp.StatusCode, env, unavailable("status 401")
		}
		return resp.StatusCode, env, statusError(resp.StatusCode)
	}
	return resp.StatusCode, env, nil
}
