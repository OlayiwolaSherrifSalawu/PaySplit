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
	"github.com/jackc/pgx/v5/pgxpool"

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

type rig struct {
	pool     *pgxpool.Pool
	do       func(method, path string, c *http.Cookie) *httptest.ResponseRecorder
	customer func() (uuid.UUID, *http.Cookie)
	admin    func() (uuid.UUID, *http.Cookie)
	salary   func(uuid.UUID, int64)
}

func setup(t *testing.T) (do func(method, path string, c *http.Cookie) *httptest.ResponseRecorder, customer func() (uuid.UUID, *http.Cookie), salary func(uuid.UUID, int64)) {
	r := build(t)
	return r.do, r.customer, r.salary
}

func build(t *testing.T) *rig {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	hasher := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	// The audit port as main wires it: identity writes the row.
	audit := func(r *http.Request, adminID, userID uuid.UUID) error {
		return ids.AuditAdminView(r.Context(), adminID, userID, identityapp.RequestMeta{})
	}
	rh := reportinghttp.NewHandler(app.NewService(reportingpg.NewStore(pool), time.Now), logger, audit)
	h := httpserver.NewRouter(httpserver.Deps{DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) { ih.Mount(r); rh.Mount(r) }})
	rg := &rig{pool: pool}
	rg.do = func(method, path string, c *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	login := func(role, path string) (uuid.UUID, *http.Cookie) {
		email := dbtest.UniqueEmail(t)
		phc, _ := hasher.Hash("Salary2026")
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at,role) VALUES ('A','B',$1,$2,now(),$3) RETURNING id`,
			email, phc, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]string{"email": email, "password": "Salary2026"})
		req := httptest.NewRequest("POST", path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatalf("login = %d %s", rec.Code, rec.Body)
		}
		return id, cookies[len(cookies)-1]
	}
	rg.customer = func() (uuid.UUID, *http.Cookie) { return login("customer", "/api/auth/login") }
	rg.admin = func() (uuid.UUID, *http.Cookie) { return login("admin", "/api/admin/auth/login") }
	rg.salary = func(user uuid.UUID, kobo int64) {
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
	return rg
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
		"/api/transactions?scope=everything":              "scope",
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
	if rec := do("GET", "/api/dashboard/cash-flow?months=3", c); rec.Code != 200 || bytes.Count(rec.Body.Bytes(), []byte(`"toWalletsKobo":0`)) != 3 {
		t.Fatalf("cash flow = %d %s", rec.Code, rec.Body)
	}
	for _, q := range []string{"months=0", "months=13", "months=x"} {
		if rec := do("GET", "/api/dashboard/cash-flow?"+q, c); rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"months"`)) {
			t.Errorf("cash flow %s = %d %s", q, rec.Code, rec.Body)
		}
	}
}

// FR-31: an admin sees a customer's salary account with the number masked.
func TestAdminUserMasksAccounts(t *testing.T) {
	rg := build(t)
	ctx := context.Background()
	user, _ := rg.customer()
	if _, err := rg.pool.Exec(ctx, `INSERT INTO kyc_cases (user_id, status, phone) VALUES ($1, 'approved', '+2348012345678')`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := rg.pool.Exec(ctx, `INSERT INTO virtual_accounts (user_id, provider, account_reference, bank_name, bank_code, account_number, account_name)
		VALUES ($1, 'test', $2, 'Wema Bank', '035', '1234567890', 'PaySplit/A B')`, user, "ref-"+user.String()); err != nil {
		t.Fatal(err)
	}
	rg.salary(user, 5000000)
	_, admin := rg.admin()
	rec := rg.do("GET", "/api/admin/users/"+user.String(), admin)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"******7890"`)) || bytes.Contains(rec.Body.Bytes(), []byte("1234567890")) {
		t.Fatalf("user detail = %d %s", rec.Code, rec.Body)
	}
	var v app.AdminUserView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || !v.Eligible || v.Balance != "50,000.00" || len(v.Payments) != 1 || v.Phone != "+2348012345678" {
		t.Fatalf("user detail = %+v, %v", v, err)
	}
	// The customer's own transaction list, read-only for the admin.
	rec = rg.do("GET", "/api/admin/users/"+user.String()+"/transactions", admin)
	var txs app.TxPage
	if err := json.Unmarshal(rec.Body.Bytes(), &txs); rec.Code != 200 || err != nil || len(txs.Items) != 1 || txs.Items[0].Type != "salary" {
		t.Fatalf("admin transactions = %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"/api/admin/users/" + uuid.NewString(), "/api/admin/users/not-a-uuid"} {
		if rec := rg.do("GET", path, admin); rec.Code != 404 {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	// An admin is not a customer to look at.
	adminID, _ := rg.admin()
	if rec := rg.do("GET", "/api/admin/users/"+adminID.String(), admin); rec.Code != 404 {
		t.Errorf("admin as a user = %d", rec.Code)
	}
}

// FR-29: opening a customer's details is written to the audit log.
func TestAdminViewIsAudited(t *testing.T) {
	rg := build(t)
	user, _ := rg.customer()
	adminID, admin := rg.admin()
	if rec := rg.do("GET", "/api/admin/users/"+user.String(), admin); rec.Code != 200 {
		t.Fatalf("detail = %d %s", rec.Code, rec.Body)
	}
	var n int
	if err := rg.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events
		WHERE action = 'admin_viewed_user' AND actor_user_id = $1 AND actor_role = 'admin' AND target_type = 'user' AND target_id = $2`,
		adminID, user.String()).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
}

// FR-29: the admin read routes are for admins only. (The destinations and
// splitting packages test their own admin routes the same way.)
func TestAdminRoutesForbidCustomers(t *testing.T) {
	rg := build(t)
	user, customer := rg.customer()
	_, admin := rg.admin()
	for _, path := range []string{"/api/admin/stats", "/api/admin/users", "/api/admin/users/" + user.String(), "/api/admin/salary-payments",
		"/api/admin/users/" + user.String() + "/transactions"} {
		if rec := rg.do("GET", path, customer); rec.Code != 403 {
			t.Errorf("customer %s = %d", path, rec.Code)
		}
		if rec := rg.do("GET", path, nil); rec.Code != 401 {
			t.Errorf("anonymous %s = %d", path, rec.Code)
		}
		if rec := rg.do("GET", path, admin); rec.Code != 200 {
			t.Errorf("admin %s = %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := rg.do("GET", "/api/admin/salary-payments?splitStatus=bogus&from=yesterday", admin); rec.Code != 400 ||
		!bytes.Contains(rec.Body.Bytes(), []byte(`"splitStatus"`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"from"`)) {
		t.Errorf("bad filter = %d %s", rec.Code, rec.Body)
	}
	if rec := rg.do("GET", "/api/admin/users?kyc=maybe", admin); rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"kyc"`)) {
		t.Errorf("bad kyc = %d %s", rec.Code, rec.Body)
	}
	if rec := rg.do("GET", "/api/admin/users/"+user.String()+"/transactions?type=nonsense", admin); rec.Code != 400 {
		t.Errorf("bad transaction filter = %d %s", rec.Code, rec.Body)
	}
	if rec := rg.do("GET", "/api/admin/users?page=0", admin); rec.Code != 400 {
		t.Errorf("page 0 = %d %s", rec.Code, rec.Body)
	}
}
