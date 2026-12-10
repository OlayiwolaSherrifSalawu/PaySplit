package destinationshttp_test

import (
	"bytes"
	"context"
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

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/bankdir"
	destinationshttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/http"
	destinationspg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

func TestDestinationsOverHTTP(t *testing.T) {
	pool := dbtest.Pool(t)
	hasher := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	// The withdraw guard records that it ran; the KYC guard itself is
	// tested in the kyc and splitting packages.
	guarded := false
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { guarded = true; next.ServeHTTP(w, r) })
	}
	dh := destinationshttp.NewHandler(app.NewService(destinationspg.NewStore(pool), bankdir.New(&fakebank.Provider{}), time.Now), logger, guard)
	h := httpserver.NewRouter(httpserver.Deps{DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) { ih.Mount(r); dh.Mount(r) }})
	do := func(method, path string, body any, c *http.Cookie) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	email := dbtest.UniqueEmail(t)
	phc, _ := hasher.Hash("Salary2026")
	_, _ = pool.Exec(context.Background(), `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at) VALUES ('A','B',$1,$2,now())`, email, phc)
	var c *http.Cookie
	for _, ck := range do("POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil).Result().Cookies() {
		c = ck
	}

	if rec := do("GET", "/api/wallets", nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous = %d", rec.Code)
	}
	rec := do("POST", "/api/wallets", map[string]string{"name": "Rent", "category": "savings", "target": "500000"}, c)
	var w app.WalletView
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &w) != nil || w.Target != "500,000.00" {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if time.Since(w.CreatedAt).Abs() > time.Minute {
		t.Fatalf("created at = %v", w.CreatedAt)
	}
	if rec := do("GET", "/api/wallets", nil, c); !bytes.Contains(rec.Body.Bytes(), []byte(`"createdAt":"`)) {
		t.Fatalf("list has no createdAt: %s", rec.Body)
	}
	if rec := do("POST", "/api/wallets", map[string]string{"name": "rent", "category": "savings"}, c); rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"name"`)) {
		t.Fatalf("duplicate = %d %s", rec.Code, rec.Body)
	}
	if rec := do("PATCH", "/api/wallets/"+w.ID.String(), map[string]string{"name": "House", "category": "savings"}, c); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"House"`)) {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	if rec := do("DELETE", "/api/wallets/not-a-uuid", nil, c); rec.Code != 404 {
		t.Fatalf("bad id = %d", rec.Code)
	}
	if rec := do("DELETE", "/api/wallets/"+w.ID.String(), nil, c); rec.Code != 204 {
		t.Fatalf("archive = %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/wallets", nil, c); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"wallets":[]`)) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}

	if rec := do("GET", "/api/banks", nil, c); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"Access Bank"`)) {
		t.Fatalf("banks = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/beneficiaries/resolve", map[string]string{"bankCode": "044", "accountNumber": "1234567890"}, c); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"Ahamad Musa"`)) {
		t.Fatalf("resolve = %d %s", rec.Code, rec.Body)
	}
	// The browser can't supply the name: unknown fields are refused, and the
	// name saved is the bank's answer.
	if rec := do("POST", "/api/beneficiaries", map[string]string{"bankCode": "044", "accountNumber": "1234567890", "accountName": "Someone Else"}, c); rec.Code != 400 {
		t.Fatalf("client-supplied name = %d", rec.Code)
	}
	rec = do("POST", "/api/beneficiaries", map[string]string{"bankCode": "044", "accountNumber": "1234567890", "category": "family"}, c)
	if rec.Code != 201 || !bytes.Contains(rec.Body.Bytes(), []byte(`"accountName":"Ahamad Musa"`)) {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/beneficiaries", map[string]string{"bankCode": "044", "accountNumber": "1234567890", "category": "family"}, c); rec.Code != 409 {
		t.Fatalf("duplicate beneficiary = %d", rec.Code)
	}
	// Editing: name, category and narration only. The account number can't be
	// changed in place (delete and add again, which re-runs the lookup).
	var ben struct {
		ID uuid.UUID `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ben)
	if rec := do("PATCH", "/api/beneficiaries/"+ben.ID.String(), map[string]string{"nickname": "Mum", "category": "family", "accountNumber": "0987654321"}, c); rec.Code != 400 {
		t.Fatalf("account number edit = %d %s", rec.Code, rec.Body)
	}
	if rec := do("PATCH", "/api/beneficiaries/"+ben.ID.String(), map[string]string{"nickname": "Mum", "category": "family"}, c); rec.Code != 200 ||
		!bytes.Contains(rec.Body.Bytes(), []byte(`"nickname":"Mum"`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"accountNumber":"1234567890"`)) {
		t.Fatalf("edit = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/beneficiaries/resolve", map[string]string{"bankCode": "058", "accountNumber": "0000000000"}, c); rec.Code != 400 {
		t.Fatalf("unknown account = %d %s", rec.Code, rec.Body)
	}
	// The lookup costs a provider call and reveals account holders' names,
	// so it is limited per customer: 10 a minute.
	limited := 0
	for i := 0; i < 10; i++ {
		if do("POST", "/api/beneficiaries/resolve", map[string]string{"bankCode": "044", "accountNumber": "1234567890"}, c).Code == 429 {
			limited++
		}
	}
	if limited != 2 { // 2 lookups above, 8 more allowed, then refused
		t.Fatalf("refused lookups = %d, want 2", limited)
	}

	// Withdraw: an empty wallet refuses, and the KYC guard is on the route.
	rec = do("POST", "/api/wallets", map[string]string{"name": "Savings", "category": "savings"}, c)
	_ = json.Unmarshal(rec.Body.Bytes(), &w)
	if rec := do("POST", "/api/wallets/"+w.ID.String()+"/withdraw", map[string]string{"amount": "10", "requestId": uuid.NewString()}, c); rec.Code != 400 || !guarded ||
		!bytes.Contains(rec.Body.Bytes(), []byte(`"amount"`)) {
		t.Fatalf("withdraw = %d %s (guarded %v)", rec.Code, rec.Body, guarded)
	}
	// A withdraw without a request ID can't be retried safely, so it's refused.
	if rec := do("POST", "/api/wallets/"+w.ID.String()+"/withdraw", map[string]string{"amount": "10"}, c); rec.Code != 400 ||
		!bytes.Contains(rec.Body.Bytes(), []byte(`"requestId"`)) {
		t.Fatalf("withdraw without request = %d %s", rec.Code, rec.Body)
	}

	// FR-31: an admin sees a customer's wallets and beneficiaries, with
	// account numbers masked; a customer can't use the admin routes.
	ctx := context.Background()
	var user uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&user)
	if _, err := pool.Exec(ctx, `INSERT INTO beneficiaries (user_id, bank_code, bank_name, account_number, account_name, category)
		VALUES ($1, '058', 'GTBank', '0987654321', 'Bola Ade', 'rent')`, user); err != nil {
		t.Fatal(err)
	}
	adminEmail := dbtest.UniqueEmail(t)
	_, _ = pool.Exec(ctx, `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at,role) VALUES ('A','D',$1,$2,now(),'admin')`, adminEmail, phc)
	var admin *http.Cookie
	for _, ck := range do("POST", "/api/admin/auth/login", map[string]string{"email": adminEmail, "password": "Salary2026"}, nil).Result().Cookies() {
		admin = ck
	}
	base := "/api/admin/users/" + user.String()
	if rec := do("GET", base+"/beneficiaries", nil, admin); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"******4321"`)) ||
		bytes.Contains(rec.Body.Bytes(), []byte("0987654321")) || !bytes.Contains(rec.Body.Bytes(), []byte(`"category":"rent"`)) {
		t.Fatalf("admin beneficiaries = %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", base+"/wallets", nil, admin); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"Savings"`)) {
		t.Fatalf("admin wallets = %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{base + "/beneficiaries", base + "/wallets"} {
		if rec := do("GET", path, nil, c); rec.Code != 403 {
			t.Errorf("customer %s = %d", path, rec.Code)
		}
	}
	if rec := do("GET", "/api/admin/users/not-a-uuid/wallets", nil, admin); rec.Code != 404 {
		t.Errorf("bad id = %d", rec.Code)
	}
}
