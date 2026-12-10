package splittinghttp_test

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

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/fake"
	kychttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/http"
	kycpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/postgres"
	kycapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	splittinghttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/http"
	splittingpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
)

func TestSplittingOverHTTP(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	hasher := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	kh := kychttp.NewHandler(kycapp.NewService(kycpg.NewStore(pool), fake.Provider{}, fake.Provider{}, []byte(dbtest.UniqueEmail(t)), time.Now), 0, logger)
	sh := splittinghttp.NewHandler(app.NewService(splittingpg.NewStore(pool), time.Now), logger, splittinghttp.Guards{
		Activate: kh.RequireEligible(kycapp.ActionActivateRule), Run: kh.RequireEligible(kycapp.ActionRunSplit)})
	h := httpserver.NewRouter(httpserver.Deps{DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) { ih.Mount(r); sh.Mount(r) }})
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
	expect := func(rec *httptest.ResponseRecorder, code int, want string) {
		t.Helper()
		if rec.Code != code || !bytes.Contains(rec.Body.Bytes(), []byte(want)) {
			t.Fatalf("got %d %s; want %d containing %s", rec.Code, rec.Body, code, want)
		}
	}

	email := dbtest.UniqueEmail(t)
	phc, _ := hasher.Hash("Salary2026")
	var user, wallet uuid.UUID
	_ = pool.QueryRow(ctx, `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at) VALUES ('A','B',$1,$2,now()) RETURNING id`, email, phc).Scan(&user)
	_ = pool.QueryRow(ctx, `INSERT INTO wallets (user_id, name) VALUES ($1, 'Rent') RETURNING id`, user).Scan(&wallet)
	_, _ = ledgerpg.EnsureAccount(ctx, pool, ledger.KindWallet, &wallet)
	var c *http.Cookie
	for _, ck := range do("POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil).Result().Cookies() {
		c = ck
	}

	expect(do("GET", "/api/split-rules", nil, nil), 401, "unauthenticated")
	rule := map[string]any{"name": "Rent rule", "destinationType": "wallet", "destinationId": wallet, "amountKind": "fixed", "amount": "1000", "priority": 1}
	rec := do("POST", "/api/split-rules", rule, c)
	expect(rec, 201, `"status":"draft"`)
	var r app.RuleView
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if r.CreatedAt.IsZero() || time.Since(r.CreatedAt) > time.Minute {
		t.Fatalf("a new rule's createdAt = %v; want about now", r.CreatedAt)
	}
	expect(do("GET", "/api/split-rules", nil, c), 200, `"createdAt":"`)
	expect(do("POST", "/api/split-rules", rule, c), 409, "rule_exists")
	expect(do("POST", "/api/split-rules", map[string]any{"name": "Rent rule", "destinationType": "wallet", "destinationId": wallet, "amountKind": "fixed", "amount": "-1", "priority": 1}, c), 400, `"amount"`)

	// Activating and running need KYC; creating doesn't.
	expect(do("POST", "/api/split-rules/"+r.ID.String()+"/activate", nil, c), 403, "kyc_required")
	expect(do("POST", "/api/splits/run", nil, c), 403, "kyc_required")
	if _, err := pool.Exec(ctx, `INSERT INTO kyc_cases (user_id, status, approved_at) VALUES ($1, 'approved', now())`, user); err != nil {
		t.Fatal(err)
	}
	expect(do("POST", "/api/split-rules/"+r.ID.String()+"/activate", nil, c), 200, `"status":"active"`)
	expect(do("POST", "/api/split-rules/"+r.ID.String()+"/pause", nil, c), 200, `"status":"paused"`)
	expect(do("POST", "/api/split-rules/"+r.ID.String()+"/activate", nil, c), 200, `"status":"active"`)
	expect(do("PATCH", "/api/split-rules/"+r.ID.String(), map[string]any{"name": "Rent rule", "amountKind": "percent", "percent": "50", "priority": 2}, c), 200, `"percent":"50"`)
	expect(do("POST", "/api/splits/run", nil, c), 400, `"requestId"`)
	expect(do("POST", "/api/splits/run", map[string]string{"requestId": "not-a-uuid"}, c), 400, `"requestId"`)
	expect(do("POST", "/api/splits/run", map[string]string{"requestId": uuid.NewString()}, c), 409, "nothing_to_split")

	acct, _ := ledgerpg.EnsureAccount(ctx, pool, ledger.KindSalary, &user)
	clearing, _ := ledgerpg.ProviderClearing(ctx, pool)
	entry, _ := ledgerpg.Post(ctx, pool, ledger.Entry{Reference: "test:" + uuid.NewString(), Kind: "test",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -1000000}, {AccountID: acct, Amount: 1000000}}})
	if _, err := pool.Exec(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
		VALUES ($1,'test',$2,1000000,now(),$3)`, user, uuid.NewString(), entry); err != nil {
		t.Fatal(err)
	}
	expect(do("GET", "/api/splits/preview", nil, c), 200, `"allocated":"5,000.00"`)
	req := map[string]string{"requestId": uuid.NewString()}
	expect(do("POST", "/api/splits/run", req, c), 200, `"status":"successful"`)
	expect(do("POST", "/api/splits/run", req, c), 200, `"status":"successful"`) // a retry returns the same run
	expect(do("GET", "/api/splits", nil, c), 200, `"trigger":"manual"`)
	expect(do("GET", "/api/splits", nil, c), 200, `"ruleId":"`+r.ID.String()+`"`) // each line names its rule
	expect(do("DELETE", "/api/split-rules/"+r.ID.String(), nil, c), 204, "")
	expect(do("DELETE", "/api/split-rules/"+r.ID.String(), nil, c), 404, "not_found")

	// FR-30/31: an admin reads a customer's rules and split history; a
	// customer can't use the admin routes.
	adminEmail := dbtest.UniqueEmail(t)
	_, _ = pool.Exec(ctx, `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at,role) VALUES ('A','D',$1,$2,now(),'admin')`, adminEmail, phc)
	var admin *http.Cookie
	for _, ck := range do("POST", "/api/admin/auth/login", map[string]string{"email": adminEmail, "password": "Salary2026"}, nil).Result().Cookies() {
		admin = ck
	}
	base := "/api/admin/users/" + user.String()
	expect(do("GET", base+"/splits", nil, admin), 200, `"trigger":"manual"`)
	expect(do("GET", base+"/split-rules", nil, admin), 200, `"rules":[]`)
	expect(do("GET", base+"/splits", nil, c), 403, "forbidden")
	expect(do("GET", base+"/split-rules", nil, c), 403, "forbidden")
	expect(do("GET", "/api/admin/users/not-a-uuid/splits", nil, admin), 404, "not_found")
}
