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
	payouts  map[string]string // our reference → status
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
	case r.Method == "POST" && r.URL.Path == "/api/v2/disbursements/single":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.lastBody = body
		ref, _ := body["reference"].(string)
		if _, ok := f.payouts[ref]; ok {
			w.WriteHeader(400)
			io.WriteString(w, `{"requestSuccessful":false,"responseMessage":"Supplied reference already exists!","responseCode":"D05"}`)
			return
		}
		if body["destinationAccountNumber"] == "0000000000" {
			w.WriteHeader(400)
			io.WriteString(w, `{"requestSuccessful":false,"responseMessage":"Invalid destination account","responseCode":"99"}`)
			return
		}
		f.payouts[ref] = "PENDING_AUTHORIZATION"
		io.WriteString(w, `{"requestSuccessful":true,"responseCode":"0","responseBody":{"amount":400.00,"reference":"`+ref+`","status":"PENDING_AUTHORIZATION","comment":"Pending OTP authorization"}}`)
	case r.Method == "GET" && r.URL.Path == "/api/v2/disbursements/single/summary":
		ref := r.URL.Query().Get("reference")
		st, ok := f.payouts[ref]
		if !ok {
			w.WriteHeader(404)
			io.WriteString(w, `{"requestSuccessful":false,"responseMessage":"Could not find transfer with reference","responseCode":"99"}`)
			return
		}
		io.WriteString(w, `{"requestSuccessful":true,"responseCode":"0","responseBody":{"amount":400.00,"reference":"`+ref+`","status":"`+st+`","transactionReference":"MFDS-1","transactionDescription":"Approved or completed successfully"}}`)
	default:
		w.WriteHeader(500)
	}
}

func newClient(t *testing.T) (*monnify.Client, *fakeMonnify) {
	f := &fakeMonnify{reserved: map[string]bool{}, payouts: map[string]string{}}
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

func payout(ref, number string) app.Payout {
	return app.Payout{Reference: ref, AmountKobo: 40000, BankCode: "044", AccountNumber: number, AccountName: "Ahamad Musa", Narration: "PaySplit transfer"}
}

func TestDisburse(t *testing.T) {
	c, f := newClient(t)
	c.WalletAccount = "8000000001"
	res, err := c.Disburse(context.Background(), payout("PS-1", "1234567890"))
	if err != nil || res.Status != app.PayoutPending {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if f.lastBody["sourceAccountNumber"] != "8000000001" || f.lastBody["destinationAccountName"] != "Ahamad Musa" ||
		f.lastBody["amount"] != 400.0 || f.lastBody["currency"] != "NGN" {
		t.Fatalf("body = %v", f.lastBody)
	}
}

// A repeated reference (our retry after a timeout) reads the status
// instead of failing or paying twice.
func TestDisburseDuplicateReadsStatus(t *testing.T) {
	c, f := newClient(t)
	if _, err := c.Disburse(context.Background(), payout("PS-2", "1234567890")); err != nil {
		t.Fatal(err)
	}
	f.payouts["PS-2"] = "SUCCESS"
	res, err := c.Disburse(context.Background(), payout("PS-2", "1234567890"))
	if err != nil || res.Status != app.PayoutSuccess || res.ProviderReference != "MFDS-1" {
		t.Fatalf("res = %+v, %v", res, err)
	}
}

func TestDisburseRejected(t *testing.T) {
	c, _ := newClient(t)
	_, err := c.Disburse(context.Background(), payout("PS-3", "0000000000"))
	var rej app.PayoutRejected
	if !errors.As(err, &rej) || rej.Reason != "Invalid destination account" {
		t.Fatalf("err = %v", err)
	}
}

func TestPayoutStatus(t *testing.T) {
	c, f := newClient(t)
	if _, err := c.PayoutStatus(context.Background(), "PS-none"); !errors.Is(err, app.ErrPayoutNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	for monnifyStatus, want := range map[string]app.PayoutStatus{"SUCCESS": app.PayoutSuccess, "FAILED": app.PayoutFailed,
		"REVERSED": app.PayoutReversed, "PENDING_AUTHORIZATION": app.PayoutPending, "IN_PROGRESS": app.PayoutPending} {
		f.payouts["PS-4"] = monnifyStatus
		if res, err := c.PayoutStatus(context.Background(), "PS-4"); err != nil || res.Status != want {
			t.Errorf("%s: %+v, %v", monnifyStatus, res, err)
		}
	}
}

func TestParseTransferEvent(t *testing.T) {
	w := monnify.Webhook{Secret: []byte("s")}
	body := []byte(`{"eventType":"FAILED_DISBURSEMENT","eventData":{"amount":400.00,"transactionReference":"MFDS-9","fee":35,"transactionDescription":"Insufficient balance","destinationAccountNumber":"1234567890","reference":"PS-9","currency":"NGN","status":"FAILED"}}`)
	ev, err := w.ParseTransfer(body)
	if err != nil || ev.Reference != "PS-9" || ev.AmountKobo != 40000 || ev.Status != app.PayoutFailed ||
		ev.ProviderReference != "MFDS-9" || ev.Reason != "Insufficient balance" {
		t.Fatalf("ev = %+v, %v", ev, err)
	}
	if _, err := w.ParseTransfer([]byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{}}`)); !errors.Is(err, app.ErrIgnoredEvent) {
		t.Fatalf("pay-in event: %v", err)
	}
	if _, err := w.ParseTransfer([]byte(`{"eventType":"SUCCESSFUL_DISBURSEMENT","eventData":{"amount":"x","reference":"PS-9"}}`)); !errors.Is(err, app.ErrBadPayload) {
		t.Fatalf("bad amount: %v", err)
	}
	built, sig, err := w.BuildTransfer(app.TransferEvent{Reference: "PS-9", ProviderReference: "SIM-1", AmountKobo: 40013, Status: app.PayoutReversed})
	if err != nil || !w.Verify(built, sig) {
		t.Fatalf("build: %v", err)
	}
	if back, err := w.ParseTransfer(built); err != nil || back.AmountKobo != 40013 || back.Status != app.PayoutReversed {
		t.Fatalf("round trip = %+v, %v", back, err)
	}
}

// A failed send is stored as a safe summary, so the adapter says what kind
// of failure it was: an HTTP status, or a timeout.
func TestProviderFailuresAreTyped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	t.Cleanup(srv.Close)
	c := monnify.New(srv.URL, "key", "secret", "contract")
	_, err := c.Banks(context.Background())
	if got := app.AttemptSummary(err); got != "Provider error 503" || !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("503: %v → %q", err, got)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(slow.Close)
	c = monnify.New(slow.URL, "key", "secret", "contract")
	c.HTTP.Timeout = 50 * time.Millisecond
	_, err = c.Banks(context.Background())
	if got := app.AttemptSummary(err); got != "Provider timed out" || !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("timeout: %v → %q", err, got)
	}
}
