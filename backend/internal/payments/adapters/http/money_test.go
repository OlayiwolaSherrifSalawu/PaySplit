package paymentshttp_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	paymentshttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	paymentspg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/sealed"
)

var whsec = []byte("whsec-http-test")

type moneyHTTP struct {
	h      http.Handler
	pool   *pgxpool.Pool
	svc    *paymentsapp.Service
	hasher argon2.Hasher
	// eligible marks which customers pass the (stubbed) KYC check.
	eligible map[uuid.UUID]bool
}

func newMoneyHTTP(t *testing.T) *moneyHTTP {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &moneyHTTP{pool: pool, hasher: argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}, eligible: map[uuid.UUID]bool{}}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), e.hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	e.svc = paymentsapp.NewService(paymentspg.NewStore(pool), &fakebank.Provider{}, monnify.Webhook{Secret: whsec}, []byte("seal-key"), time.Now)
	ph := paymentshttp.NewHandler(e.svc, logger, paymentshttp.AdminDeps{
		Eligible: func(_ context.Context, id uuid.UUID) (bool, error) { return e.eligible[id], nil },
	})
	e.h = httpserver.NewRouter(httpserver.Deps{
		DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) { ih.Mount(r); ph.Mount(r) },
	})
	return e
}

func (e *moneyHTTP) do(method, path string, body []byte, header map[string]string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// user inserts a verified user with this role and signs them in.
func (e *moneyHTTP) user(t *testing.T, role string) (uuid.UUID, string, *http.Cookie) {
	t.Helper()
	email := dbtest.UniqueEmail(t)
	phc, _ := e.hasher.Hash("Salary2026")
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at,role) VALUES ('John','Musa',$1,$2,now(),$3) RETURNING id`,
		email, phc, role).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := "/api/auth/login"
	if role == "admin" {
		path = "/api/admin/auth/login"
	}
	b, _ := json.Marshal(map[string]string{"email": email, "password": "Salary2026"})
	var cookie *http.Cookie
	for _, c := range e.do("POST", path, b, nil, nil).Result().Cookies() {
		cookie = c
	}
	if cookie == nil {
		t.Fatal("login failed")
	}
	return id, email, cookie
}

func (e *moneyHTTP) provision(t *testing.T, id uuid.UUID, email string) {
	t.Helper()
	s, _ := sealed.Seal([]byte("seal-key"), "70123456789")
	b, _ := json.Marshal(paymentsapp.ProvisionAccountJob{UserID: id.String(), Name: "John Musa", Email: email, IDType: "nin", IDSealed: s})
	if err := e.svc.HandleProvisionJob(context.Background(), b); err != nil {
		t.Fatal(err)
	}
}

func sign(body []byte) string {
	m := hmac.New(sha512.New, whsec)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func balance(t *testing.T, e *moneyHTTP, c *http.Cookie) int64 {
	t.Helper()
	rec := e.do("GET", "/api/salary-account", nil, nil, c)
	var v paymentsapp.AccountView
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
		t.Fatalf("salary account = %d %s", rec.Code, rec.Body)
	}
	return v.BalanceKobo
}

func TestSalaryAccountPendingThenReady(t *testing.T) {
	e := newMoneyHTTP(t)
	id, email, c := e.user(t, "customer")
	rec := e.do("GET", "/api/salary-account", nil, nil, c)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"pending"`)) {
		t.Fatalf("pending = %d %s", rec.Code, rec.Body)
	}
	e.provision(t, id, email)
	rec = e.do("GET", "/api/salary-account", nil, nil, c)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"ready"`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"balance":"0.00"`)) {
		t.Fatalf("ready = %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("GET", "/api/salary-account", nil, nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous = %d", rec.Code)
	}
}

func TestWebhookOverHTTP(t *testing.T) {
	e := newMoneyHTTP(t)
	id, email, c := e.user(t, "customer")
	e.provision(t, id, email)
	body, _, _ := monnify.Webhook{Secret: whsec}.Build(paymentsapp.PaymentEvent{
		AccountReference: id.String(), TransactionReference: "MNFY|" + uuid.NewString(), AmountKobo: 7500000, PaidAt: time.Now()})

	// No cookie, no CSRF token: the provider calls us server to server.
	if rec := e.do("POST", "/api/webhooks/monnify", body, map[string]string{"monnify-signature": "00"}, nil); rec.Code != 401 {
		t.Fatalf("bad signature = %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("POST", "/api/webhooks/monnify", body, nil, nil); rec.Code != 401 {
		t.Fatalf("no signature = %d", rec.Code)
	}
	if got := balance(t, e, c); got != 0 {
		t.Fatalf("balance after forged webhooks = %d", got)
	}
	for i, want := range []string{"credited", "duplicate"} {
		rec := e.do("POST", "/api/webhooks/monnify", body, map[string]string{"monnify-signature": sign(body)}, nil)
		if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(want)) {
			t.Fatalf("delivery %d = %d %s", i, rec.Code, rec.Body)
		}
	}
	if got := balance(t, e, c); got != 7500000 {
		t.Fatalf("balance = %d; want 7500000", got)
	}
	bad := []byte(`{"eventType":`)
	if rec := e.do("POST", "/api/webhooks/monnify", bad, map[string]string{"monnify-signature": sign(bad)}, nil); rec.Code != 400 {
		t.Fatalf("signed garbage = %d", rec.Code)
	}
	big := bytes.Repeat([]byte("x"), 70<<10)
	if rec := e.do("POST", "/api/webhooks/monnify", big, map[string]string{"monnify-signature": sign(big)}, nil); rec.Code != 413 {
		t.Fatalf("oversized = %d", rec.Code)
	}
}

func TestAdminPayIn(t *testing.T) {
	e := newMoneyHTTP(t)
	_, _, admin := e.user(t, "admin")
	id, email, customer := e.user(t, "customer")
	// The admin picks the customer from the user list, so the body carries
	// their ID, not an email.
	payIn := func(c *http.Cookie, userID, amount string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"userId": userID, "amount": amount})
		return e.do("POST", "/api/admin/pay-ins", b, nil, c)
	}
	user := id.String()

	if rec := payIn(customer, user, "1000"); rec.Code != 403 {
		t.Fatalf("customer calling admin route = %d", rec.Code)
	}
	if rec := payIn(admin, "not-a-uuid", "1000"); rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"userId"`)) {
		t.Fatalf("bad user ID = %d %s", rec.Code, rec.Body)
	}
	if rec := payIn(admin, uuid.NewString(), "1000"); rec.Code != 403 || !bytes.Contains(rec.Body.Bytes(), []byte("kyc_required")) {
		t.Fatalf("unknown customer = %d %s", rec.Code, rec.Body)
	}
	if rec := payIn(admin, user, "1000"); rec.Code != 403 || !bytes.Contains(rec.Body.Bytes(), []byte("kyc_required")) {
		t.Fatalf("unverified customer = %d %s", rec.Code, rec.Body)
	}
	e.eligible[id] = true
	if rec := payIn(admin, user, "1000"); rec.Code != 409 || !bytes.Contains(rec.Body.Bytes(), []byte("no_salary_account")) {
		t.Fatalf("no account yet = %d %s", rec.Code, rec.Body)
	}
	e.provision(t, id, email)
	if rec := payIn(admin, user, "1.234"); rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"amount"`)) {
		t.Fatalf("bad amount = %d %s", rec.Code, rec.Body)
	}
	rec := payIn(admin, user, "350000")
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"outcome":"credited"`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"id":"`)) {
		t.Fatalf("pay-in = %d %s", rec.Code, rec.Body)
	}
	if got := balance(t, e, customer); got != 35000000 {
		t.Fatalf("balance = %d", got)
	}
}
