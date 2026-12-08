package reportinghttp_test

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
	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	reportinghttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/http"
	reportingpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
)

func setup(t *testing.T) (do func(method, path string, c *http.Cookie) *httptest.ResponseRecorder, customer func() (uuid.UUID, *http.Cookie), salary func(uuid.UUID, int64)) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	hasher := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	rh := reportinghttp.NewHandler(app.NewService(reportingpg.NewStore(pool), time.Now), logger)
	h := httpserver.NewRouter(httpserver.Deps{DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) { ih.Mount(r); rh.Mount(r) }})
	do = func(method, path string, c *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	customer = func() (uuid.UUID, *http.Cookie) {
		email := dbtest.UniqueEmail(t)
		phc, _ := hasher.Hash("Salary2026")
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at) VALUES ('A','B',$1,$2,now()) RETURNING id`, email, phc).Scan(&id); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]string{"email": email, "password": "Salary2026"})
		req := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatalf("login = %d %s", rec.Code, rec.Body)
		}
		return id, cookies[len(cookies)-1]
	}
	salary = func(user uuid.UUID, kobo int64) {
		acct, _ := ledgerpg.EnsureAccount(ctx, pool, ledger.KindSalary, &user)
		clearing, _ := ledgerpg.ProviderClearing(ctx, pool)
		ref := "MNFY|" + uuid.NewString()
		entry, err := ledgerpg.Post(ctx, pool, ledger.Entry{Reference: "salary:test:" + ref, Kind: "salary_in",
			Postings: []ledger.Posting{{AccountID: clearing, Amount: -kobo}, {AccountID: acct, Amount: kobo}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
			VALUES ($1,'test',$2,$3,now(),$4)`, user, ref, kobo, entry); err != nil {
			t.Fatal(err)
		}
	}
	return do, customer, salary
}

func TestOtherCustomersTransactionIs404(t *testing.T) {
	do, customer, salary := setup(t)
	a, ca := customer()
	_, cb := customer()
	salary(a, 10000000)
	var page app.TxPage
	rec := do("GET", "/api/transactions", ca)
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 || len(page.Items) != 1 {
		t.Fatalf("A's list = %d %s", rec.Code, rec.Body)
	}
	id := page.Items[0].ID.String()
	if rec := do("GET", "/api/transactions/"+id, ca); rec.Code != 200 {
		t.Fatalf("A's detail = %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/transactions/"+id+"/receipt.pdf", ca); rec.Code != 200 || rec.Header().Get("Content-Type") != "application/pdf" ||
		!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("A's receipt = %d %s", rec.Code, rec.Header())
	}
	for _, path := range []string{"/api/transactions/" + id, "/api/transactions/" + id + "/receipt.pdf", "/api/transactions/not-a-uuid"} {
		if rec := do("GET", path, cb); rec.Code != 404 {
			t.Errorf("B %s = %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := do("GET", "/api/transactions", nil); rec.Code != 401 {
		t.Errorf("signed out = %d", rec.Code)
	}
}

func TestStatementDownloadHeaders(t *testing.T) {
	do, customer, salary := setup(t)
	a, c := customer()
	salary(a, 10000000)
	rec := do("GET", "/api/statements?from=2026-01-01&to=2026-12-31&format=csv", c)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="paysplit-statement-2026-01-01-to-2026-12-31.csv"` {
		t.Fatalf("csv = %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if rec := do("GET", "/api/statements?from=2026-01-01&to=2026-12-31&format=pdf", c); rec.Code != 200 || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("pdf = %d %v", rec.Code, rec.Header())
	}
	if rec := do("GET", "/api/statements", c); rec.Code != 200 { // defaults to this month, CSV
		t.Fatalf("default = %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/statements?format=xlsx", c); rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"format"`)) {
		t.Fatalf("bad format = %d %s", rec.Code, rec.Body)
	}
}

func TestTransactionsBadFilter(t *testing.T) {
	do, customer, _ := setup(t)
	_, c := customer()
	for path, field := range map[string]string{
		"/api/transactions?type=bogus":                    "type",
		"/api/transactions?from=yesterday":                "from",
		"/api/transactions?walletId=x":                    "walletId",
		"/api/transactions?limit=0":                       "limit",
		"/api/transactions?from=2026-12-10&to=2026-12-01": "to",
	} {
		rec := do("GET", path, c)
		if rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"`+field+`"`)) {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := do("GET", "/api/dashboard", c); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"canRunSplit":false`)) {
		t.Fatalf("dashboard = %d %s", rec.Code, rec.Body)
	}
}
