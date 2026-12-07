package brevo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
)

const testKey = "xkeysib-test-secret-value"

func TestBrevoSendsExpectedRequest(t *testing.T) {
	var body struct {
		Sender      struct{ Name, Email string }   `json:"sender"`
		To          []struct{ Email, Name string } `json:"to"`
		Subject     string                         `json:"subject"`
		HTMLContent string                         `json:"htmlContent"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v3/smtp/email" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("api-key") != testKey {
			t.Error("api-key header missing")
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":"<1@brevo>"}`))
	}))
	defer srv.Close()

	m := Mailer{APIKey: testKey, FromEmail: "noreply@paysplit.dev", FromName: "PaySplit", BaseURL: srv.URL}
	err := m.Send(context.Background(), app.Message{To: "ada@x.com", ToName: "Ada", Subject: "Hi", HTML: "<p>x</p>"})
	if err != nil {
		t.Fatal(err)
	}
	if body.Sender.Email != "noreply@paysplit.dev" || len(body.To) != 1 || body.To[0].Email != "ada@x.com" ||
		body.Subject != "Hi" || body.HTMLContent != "<p>x</p>" {
		t.Fatalf("body = %+v", body)
	}
}

func TestBrevoErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthorized","message":"Key not found"}`))
	}))
	defer srv.Close()

	err := Mailer{APIKey: testKey, FromEmail: "a@b.c", BaseURL: srv.URL}.Send(context.Background(), app.Message{To: "x@y.z"})
	if err == nil {
		t.Fatal("want error on 401")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "unauthorized") {
		t.Fatalf("err = %v; want status and Brevo code", err)
	}
	if strings.Contains(err.Error(), testKey) {
		t.Fatal("error message leaks the API key")
	}
}
