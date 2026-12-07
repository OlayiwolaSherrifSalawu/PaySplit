// Package brevo sends transactional email through Brevo's HTTP API.
package brevo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
)

type Mailer struct {
	APIKey    string
	FromEmail string // must be a sender verified in Brevo
	FromName  string
	BaseURL   string // default https://api.brevo.com; tests point it at httptest
	Client    *http.Client
}

type address struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

func (m Mailer) Send(ctx context.Context, msg app.Message) error {
	body, err := json.Marshal(map[string]any{
		"sender":      address{Email: m.FromEmail, Name: m.FromName},
		"to":          []address{{Email: msg.To, Name: msg.ToName}},
		"subject":     msg.Subject,
		"htmlContent": msg.HTML,
	})
	if err != nil {
		return err
	}
	base := m.BaseURL
	if base == "" {
		base = "https://api.brevo.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v3/smtp/email", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", m.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := m.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("brevo: send: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 == 2 {
		return nil
	}
	// Report Brevo's error code, never our request (it carries the key).
	var e struct{ Code, Message string }
	_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&e)
	return fmt.Errorf("brevo: status %d: %s: %s", res.StatusCode, e.Code, e.Message)
}
