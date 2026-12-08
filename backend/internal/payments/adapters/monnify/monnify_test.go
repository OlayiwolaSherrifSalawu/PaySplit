package monnify_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

// fakeMonnify answers like the sandbox did during the M3 probe.
type fakeMonnify struct {
	logins   atomic.Int32
	reserved map[string]bool
	lastBody map[string]any
}

func (f *fakeMonnify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/api/v1/auth/login" {
		if u, p, ok := r.BasicAuth(); !ok || u != "key" || p != "secret" {
			w.WriteHeader(401)
			return
		}
		f.logins.Add(1)
		io.WriteString(w, `{"requestSuccessful":true,"responseBody":{"accessToken":"tok","expiresIn":3599}}`)
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(401)
		return
	}
	account := `{"requestSuccessful":true,"responseCode":"0","responseBody":{"accountReference":"%s","accountName":"Joh","accounts":[{"accountName":"Joh","accountNumber":"0010867116","bankCode":"035","bankName":"Wema bank"},{"accountName":"Joh","accountNumber":"7008581660","bankCode":"232","bankName":"Sterling bank"}],"status":"ACTIVE"}}`
	switch {
	case r.Method == "POST" && r.URL.Path == "/api/v2/bank-transfer/reserved-accounts":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.lastBody = body
		ref, _ := body["accountReference"].(string)
		if f.reserved[ref] {
			w.WriteHeader(422)
			io.WriteString(w, `{"requestSuccessful":false,"responseCode":"99","responseMessage":"You cannot reserve an account with the same reference"}`)
			return
		}
		f.reserved[ref] = true
		io.WriteString(w, strings.Replace(account, "%s", ref, 1))
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v2/bank-transfer/reserved-accounts/"):
		ref := strings.TrimPrefix(r.URL.Path, "/api/v2/bank-transfer/reserved-accounts/")
		if !f.reserved[ref] {
			w.WriteHeader(404)
			io.WriteString(w, `{"requestSuccessful":false,"responseCode":"99","responseMessage":"Cannot find reserved account"}`)
			return
		}
		io.WriteString(w, strings.Replace(account, "%s", ref, 1))
	case r.URL.Path == "/api/v1/banks":
		io.WriteString(w, `{"requestSuccessful":true,"responseBody":[{"code":"058","name":"GTBank"},{"code":"044","name":"Access Bank"}]}`)
	case r.URL.Path == "/api/v2/disbursements/account/validate":
		if r.URL.Query().Get("accountNumber") == "1234567890" && r.URL.Query().Get("bankCode") == "044" {
			io.WriteString(w, `{"requestSuccessful":true,"responseCode":"0","responseBody":{"accountNumber":"1234567890","accountName":"Ahamad  Musa","bankCode":"044"}}`)
			return
		}
		w.WriteHeader(400)
		io.WriteString(w, `{"requestSuccessful":false,"responseMessage":"Invalid account details supplied","responseCode":"99"}`)
	default:
		w.WriteHeader(500)
	}
}

func newClient(t *testing.T) (*monnify.Client, *fakeMonnify) {
	f := &fakeMonnify{reserved: map[string]bool{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return monnify.New(srv.URL, "key", "secret", "contract"), f
}

func TestReserveAccount(t *testing.T) {
	c, f := newClient(t)
	va, err := c.ReserveAccount(context.Background(), app.ReserveRequest{
		Reference: "user-1", Name: "John Musa", Email: "j@example.com", IDType: "nin", IDNumber: "70123456789"})
	if err != nil {
		t.Fatal(err)
	}
	want := app.VirtualAccount{Provider: "monnify", Reference: "user-1", BankName: "Wema bank", BankCode: "035", AccountNumber: "0010867116", AccountName: "Joh"}
	if va != want {
		t.Fatalf("got %+v\nwant %+v", va, want)
	}
	if f.lastBody["nin"] != "70123456789" || f.lastBody["bvn"] != nil || f.lastBody["contractCode"] != "contract" || f.lastBody["currencyCode"] != "NGN" {
		t.Fatalf("request body = %v", f.lastBody)
	}
}

// The job can run twice: Monnify refuses a repeat reference, so we fetch it.
func TestReserveAccountSameReferenceFetchesExisting(t *testing.T) {
	c, _ := newClient(t)
	req := app.ReserveRequest{Reference: "user-2", Name: "Ada Obi", Email: "a@example.com", IDType: "bvn", IDNumber: "22222222222"}
	first, err := c.ReserveAccount(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.ReserveAccount(context.Background(), req)
	if err != nil || second != first {
		t.Fatalf("second = %+v, %v; want %+v", second, err, first)
	}
}

func TestTokenIsReused(t *testing.T) {
	c, f := newClient(t)
	ctx := context.Background()
	for range 3 {
		if _, err := c.Banks(ctx); err != nil {
			t.Fatal(err)
		}
		_, _ = c.ResolveAccountName(ctx, "044", "1234567890")
	}
	if n := f.logins.Load(); n != 1 {
		t.Fatalf("logged in %d times; want 1", n)
	}
}

func TestBanksSortedByName(t *testing.T) {
	c, _ := newClient(t)
	banks, err := c.Banks(context.Background())
	if err != nil || len(banks) != 2 || banks[0] != (app.Bank{Code: "044", Name: "Access Bank"}) {
		t.Fatalf("banks = %+v, %v", banks, err)
	}
}

func TestResolveAccountName(t *testing.T) {
	c, _ := newClient(t)
	name, err := c.ResolveAccountName(context.Background(), "044", "1234567890")
	if err != nil || name != "Ahamad Musa" {
		t.Fatalf("name = %q, %v", name, err)
	}
	if _, err := c.ResolveAccountName(context.Background(), "058", "0000000000"); !errors.Is(err, app.ErrAccountNotFound) {
		t.Fatalf("err = %v; want ErrAccountNotFound", err)
	}
}

func TestProviderDownIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }))
	t.Cleanup(srv.Close)
	c := monnify.New(srv.URL, "key", "secret", "contract")
	if _, err := c.Banks(context.Background()); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func sign(secret string, body []byte) string {
	m := hmac.New(sha512.New, []byte(secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

const event = `{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"product":{"reference":"user-1","type":"RESERVED_ACCOUNT"},"transactionReference":"MNFY|20|123","paidOn":"2026-12-08 10:10:10.0","amountPaid":5000.50,"currency":"NGN","paymentStatus":"PAID"}}`

func TestVerifySignature(t *testing.T) {
	w := monnify.Webhook{Secret: []byte("whsec")}
	body := []byte(event)
	if !w.Verify(body, sign("whsec", body)) {
		t.Fatal("good signature refused")
	}
	if w.Verify(body, sign("other", body)) || w.Verify(body, "") || w.Verify(body, "zz") {
		t.Fatal("bad signature accepted")
	}
	if w.Verify(append(body, ' '), sign("whsec", body)) {
		t.Fatal("changed body accepted")
	}
}

func TestParseEvent(t *testing.T) {
	w := monnify.Webhook{Secret: []byte("whsec")}
	ev, err := w.Parse([]byte(event))
	if err != nil {
		t.Fatal(err)
	}
	if ev.Provider != "monnify" || ev.AccountReference != "user-1" || ev.TransactionReference != "MNFY|20|123" || ev.AmountKobo != 500050 {
		t.Fatalf("event = %+v", ev)
	}
	if want := time.Date(2026, 12, 8, 10, 10, 10, 0, time.FixedZone("WAT", 3600)); !ev.PaidAt.Equal(want) {
		t.Fatalf("PaidAt = %v; want %v", ev.PaidAt, want)
	}

	ignored := []string{
		strings.Replace(event, "SUCCESSFUL_TRANSACTION", "SUCCESSFUL_DISBURSEMENT", 1),
		strings.Replace(event, `"PAID"`, `"OVERPAID"`, 1),
		strings.Replace(event, `"NGN"`, `"USD"`, 1),
		strings.Replace(event, "RESERVED_ACCOUNT", "WEB_SDK", 1),
	}
	for _, b := range ignored {
		if _, err := w.Parse([]byte(b)); !errors.Is(err, app.ErrIgnoredEvent) {
			t.Errorf("Parse(%s) err = %v; want ErrIgnoredEvent", b, err)
		}
	}
	bad := []string{
		`not json`,
		strings.Replace(event, "5000.50", "5000.505", 1),
		strings.Replace(event, "5000.50", "-5", 1),
		strings.Replace(event, "5000.50", "5e3", 1),
		strings.Replace(event, `"MNFY|20|123"`, `""`, 1),
		strings.Replace(event, `"user-1"`, `""`, 1),
	}
	for _, b := range bad {
		if _, err := w.Parse([]byte(b)); !errors.Is(err, app.ErrBadPayload) {
			t.Errorf("Parse(%s) err = %v; want ErrBadPayload", b, err)
		}
	}
}

func TestBuildEventRoundTrips(t *testing.T) {
	w := monnify.Webhook{Secret: []byte("whsec")}
	paid := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	body, sig, err := w.Build(app.PaymentEvent{AccountReference: "user-9", TransactionReference: "SIM-1", AmountKobo: 12345, PaidAt: paid})
	if err != nil {
		t.Fatal(err)
	}
	if !w.Verify(body, sig) {
		t.Fatal("built event fails its own signature")
	}
	ev, err := w.Parse(body)
	if err != nil || ev.AmountKobo != 12345 || ev.TransactionReference != "SIM-1" || ev.AccountReference != "user-9" || !ev.PaidAt.Equal(paid) {
		t.Fatalf("round trip = %+v, %v", ev, err)
	}
}
