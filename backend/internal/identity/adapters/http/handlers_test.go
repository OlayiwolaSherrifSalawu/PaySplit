package identityhttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

type testAPI struct {
	h    http.Handler
	pool *pgxpool.Pool
	svc  *app.Service
}

func newAPI(t *testing.T, production bool) *testAPI {
	t.Helper()
	pool := dbtest.Pool(t)
	svc, err := app.NewService(postgres.NewStore(pool), argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}, time.Now, "https://app.test")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(svc, identityhttp.CookieConfigFor(production), logger, 0)
	h := httpserver.NewRouter(httpserver.Deps{
		DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, Logger: logger,
		Mount: func(api chi.Router) { ih.Mount(api) },
	})
	return &testAPI{h: h, pool: pool, svc: svc}
}

// do sends a JSON request with optional cookies and extra headers.
func (a *testAPI) do(t *testing.T, method, path string, body any, cookies []*http.Cookie, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

func (a *testAPI) latestEmailLink(t *testing.T, to string) string {
	t.Helper()
	var link string
	err := a.pool.QueryRow(context.Background(),
		`SELECT payload->'data'->>'link' FROM jobs WHERE kind='email.send' AND payload->>'to'=$1 ORDER BY id DESC LIMIT 1`, to).Scan(&link)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func token(t *testing.T, link string) string {
	u, _ := url.Parse(link)
	return u.Query().Get("token")
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not JSON: %v", rec.Body, err)
	}
	return m
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", name, rec.Result().Header["Set-Cookie"])
	return nil
}

func register(t *testing.T, a *testAPI) string {
	email := dbtest.UniqueEmail(t)
	rec := a.do(t, "POST", "/api/auth/register", map[string]string{
		"firstName": "Ada", "lastName": "Obi", "email": email, "password": "Salary2026", "confirmPassword": "Salary2026",
	}, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}
	return email
}

func loginCustomer(t *testing.T, a *testAPI) (string, *http.Cookie) {
	email := register(t, a)
	if rec := a.do(t, "POST", "/api/auth/verify-email", map[string]string{"token": token(t, a.latestEmailLink(t, email))}, nil); rec.Code != 200 {
		t.Fatalf("verify = %d %s", rec.Code, rec.Body)
	}
	rec := a.do(t, "POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil)
	if rec.Code != 200 {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	return email, sessionCookie(t, rec, "ps_session")
}

func TestRegisterVerifyLoginMeLogoutFlow(t *testing.T) {
	a := newAPI(t, false)
	email := register(t, a)

	if rec := a.do(t, "POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil); rec.Code != 403 || decode(t, rec)["error"] != "email_not_verified" {
		t.Fatalf("login before verify = %d %s, want 403 email_not_verified", rec.Code, rec.Body)
	}
	if rec := a.do(t, "POST", "/api/auth/verify-email", map[string]string{"token": token(t, a.latestEmailLink(t, email))}, nil); rec.Code != 200 {
		t.Fatalf("verify = %d %s", rec.Code, rec.Body)
	}

	rec := a.do(t, "POST", "/api/auth/login", map[string]string{"email": strings.ToUpper(email), "password": "Salary2026"}, nil)
	if rec.Code != 200 {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	c := sessionCookie(t, rec, "ps_session")
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Secure {
		t.Fatalf("dev cookie flags = %+v", c)
	}

	rec = a.do(t, "GET", "/api/auth/me", nil, []*http.Cookie{c})
	user, _ := decode(t, rec)["user"].(map[string]any)
	if rec.Code != 200 || user["email"] != email || user["role"] != "customer" || user["emailVerified"] != true ||
		!strings.HasPrefix(fmt.Sprint(user["createdAt"]), "20") {
		t.Fatalf("me = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(strings.ToLower(rec.Body.String()), "password") {
		t.Fatalf("me leaks password data: %s", rec.Body)
	}

	if rec := a.do(t, "POST", "/api/auth/logout", nil, []*http.Cookie{c}); rec.Code != 204 {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body)
	} else if cleared := sessionCookie(t, rec, "ps_session"); cleared.MaxAge >= 0 {
		t.Fatalf("logout should clear the cookie: %+v", cleared)
	}
	if rec := a.do(t, "GET", "/api/auth/me", nil, []*http.Cookie{c}); rec.Code != 401 {
		t.Fatalf("me after logout = %d, want 401", rec.Code)
	}
}

func TestProductionCookieFlags(t *testing.T) {
	a := newAPI(t, true)
	email := register(t, a)
	a.do(t, "POST", "/api/auth/verify-email", map[string]string{"token": token(t, a.latestEmailLink(t, email))}, nil)
	rec := a.do(t, "POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil)
	c := sessionCookie(t, rec, "__Host-ps_session")
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("production cookie flags = %+v", c)
	}
}

func TestCrossSitePostRejected(t *testing.T) {
	a := newAPI(t, false)
	_, c := loginCustomer(t, a)
	rec := a.do(t, "POST", "/api/auth/logout", nil, []*http.Cookie{c}, "Sec-Fetch-Site", "cross-site")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site logout = %d, want 403", rec.Code)
	}
	if rec := a.do(t, "GET", "/api/auth/me", nil, []*http.Cookie{c}); rec.Code != 200 {
		t.Fatalf("session should survive the blocked request: me = %d", rec.Code)
	}
}

func TestRegisterValidationShape(t *testing.T) {
	a := newAPI(t, false)
	rec := a.do(t, "POST", "/api/auth/register", map[string]string{
		"firstName": "Ada", "lastName": "Obi", "email": dbtest.UniqueEmail(t), "password": "abcdefgh", "confirmPassword": "abcdefgh",
	}, nil)
	body := decode(t, rec)
	fields, _ := body["fields"].(map[string]any)
	if rec.Code != 400 || body["error"] != "validation_failed" || fields["password"] == nil {
		t.Fatalf("= %d %s", rec.Code, rec.Body)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	a := newAPI(t, false)
	rec := a.do(t, "POST", "/api/auth/login", map[string]any{"email": "a@x.com", "password": "x", "admin": true}, nil)
	if rec.Code != 400 {
		t.Fatalf("= %d %s, want 400", rec.Code, rec.Body)
	}
}

func TestNonJSONRejected(t *testing.T) {
	a := newAPI(t, false)
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader("email=a%40x.com&password=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("= %d, want 415", rec.Code)
	}
}

func TestLoginWrongPasswordIs401(t *testing.T) {
	a := newAPI(t, false)
	email, _ := loginCustomer(t, a)
	rec := a.do(t, "POST", "/api/auth/login", map[string]string{"email": email, "password": "Wrong2026"}, nil)
	if rec.Code != 401 || decode(t, rec)["error"] != "invalid_credentials" {
		t.Fatalf("= %d %s", rec.Code, rec.Body)
	}
}

func TestAdminMeForbiddenForCustomer(t *testing.T) {
	a := newAPI(t, false)
	_, c := loginCustomer(t, a)
	if rec := a.do(t, "GET", "/api/admin/me", nil, []*http.Cookie{c}); rec.Code != 403 || decode(t, rec)["error"] != "forbidden" {
		t.Fatalf("= %d %s, want 403 forbidden", rec.Code, rec.Body)
	}
}

func TestAdminMeUnauthenticated(t *testing.T) {
	a := newAPI(t, false)
	if rec := a.do(t, "GET", "/api/admin/me", nil, nil); rec.Code != 401 {
		t.Fatalf("= %d, want 401", rec.Code)
	}
}

func TestAdminLoginAndMe(t *testing.T) {
	a := newAPI(t, false)
	email := dbtest.UniqueEmail(t)
	if _, err := a.svc.CreateAdmin(context.Background(), "Ade", "Admin", email, "Admin2026pass"); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(t, "POST", "/api/auth/login", map[string]string{"email": email, "password": "Admin2026pass"}, nil); rec.Code != 401 {
		t.Fatalf("admin at customer door = %d, want 401", rec.Code)
	}
	rec := a.do(t, "POST", "/api/admin/auth/login", map[string]string{"email": email, "password": "Admin2026pass"}, nil)
	if rec.Code != 200 {
		t.Fatalf("admin login = %d %s", rec.Code, rec.Body)
	}
	c := sessionCookie(t, rec, "ps_session")
	if rec := a.do(t, "GET", "/api/admin/me", nil, []*http.Cookie{c}); rec.Code != 200 {
		t.Fatalf("admin me = %d %s", rec.Code, rec.Body)
	}
}

func TestRateLimitedHasRetryAfter(t *testing.T) {
	a := newAPI(t, false)
	email := dbtest.UniqueEmail(t)
	a.do(t, "POST", "/api/auth/resend-verification", map[string]string{"email": email}, nil)
	rec := a.do(t, "POST", "/api/auth/resend-verification", map[string]string{"email": email}, nil)
	secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if rec.Code != 429 || err != nil || secs < 1 || secs > 60 {
		t.Fatalf("= %d Retry-After=%q, want 429 with 1..60", rec.Code, rec.Header().Get("Retry-After"))
	}
	if v, _ := decode(t, rec)["retryAfterSeconds"].(float64); int(v) != secs {
		t.Fatalf("retryAfterSeconds = %v, want %d", v, secs)
	}
}

func TestEnumerationSafeResponses(t *testing.T) {
	a := newAPI(t, false)
	existing, _ := loginCustomer(t, a)
	unknown := dbtest.UniqueEmail(t)
	for _, path := range []string{"/api/auth/forgot-password", "/api/auth/resend-verification"} {
		r1 := a.do(t, "POST", path, map[string]string{"email": existing}, nil)
		r2 := a.do(t, "POST", path, map[string]string{"email": unknown}, nil)
		if r1.Code != 202 || r2.Code != 202 || r1.Body.String() != r2.Body.String() {
			t.Fatalf("%s: existing=%d %s unknown=%d %s; must be identical 202s", path, r1.Code, r1.Body, r2.Code, r2.Body)
		}
	}
}

func TestResetPasswordEndpoint(t *testing.T) {
	a := newAPI(t, false)
	email, c := loginCustomer(t, a)
	a.do(t, "POST", "/api/auth/forgot-password", map[string]string{"email": email}, nil)
	tok := token(t, a.latestEmailLink(t, email))
	rec := a.do(t, "POST", "/api/auth/reset-password", map[string]string{"token": tok, "password": "NewSalary2027", "confirmPassword": "NewSalary2027"}, nil)
	if rec.Code != 200 {
		t.Fatalf("reset = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "GET", "/api/auth/me", nil, []*http.Cookie{c}); rec.Code != 401 {
		t.Fatalf("old session after reset = %d, want 401", rec.Code)
	}
	rec = a.do(t, "POST", "/api/auth/reset-password", map[string]string{"token": tok, "password": "NewSalary2027", "confirmPassword": "NewSalary2027"}, nil)
	if rec.Code != 400 || decode(t, rec)["error"] != "invalid_or_expired_token" {
		t.Fatalf("reused token = %d %s", rec.Code, rec.Body)
	}
}

// FR-25: the signed-in user edits their profile and changes their password;
// a wrong current password is a field error, not a sign-in failure.
func TestProfileAndPasswordRoutes(t *testing.T) {
	a := newAPI(t, false)
	_, c := loginCustomer(t, a)
	cookies := []*http.Cookie{c}
	rec := a.do(t, "PATCH", "/api/auth/me", map[string]string{"firstName": "Adaeze", "lastName": "Obi", "phone": ""}, cookies)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"firstName":"Adaeze"`) {
		t.Fatalf("profile = %d %s", rec.Code, rec.Body)
	}
	rec = a.do(t, "POST", "/api/auth/me/password", map[string]string{"currentPassword": "Wrong2026x", "newPassword": "Payday2027", "confirmPassword": "Payday2027"}, cookies)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"currentPassword"`) {
		t.Fatalf("wrong current = %d %s", rec.Code, rec.Body)
	}
	rec = a.do(t, "POST", "/api/auth/me/password", map[string]string{"currentPassword": "Salary2026", "newPassword": "Payday2027", "confirmPassword": "Payday2027"}, cookies)
	if rec.Code != 200 {
		t.Fatalf("change = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "GET", "/api/auth/me", nil, cookies); rec.Code != 200 {
		t.Fatalf("this session should stay signed in: %d", rec.Code)
	}
	if rec := a.do(t, "PATCH", "/api/auth/me", map[string]string{"firstName": "A", "lastName": "B"}, nil); rec.Code != 401 {
		t.Fatalf("signed out = %d", rec.Code)
	}
}

// FR-25: close needs the password, signs this browser out, and a closed
// account's sign-in gets its own message.
func TestCloseAccountRoute(t *testing.T) {
	a := newAPI(t, false)
	blocker := "Move the money out of your wallets and salary account first"
	a.svc.Closure = func(context.Context, uuid.UUID) (string, error) { return blocker, nil }
	email, c := loginCustomer(t, a)
	cookies := []*http.Cookie{c}
	rec := a.do(t, "POST", "/api/auth/me/close", map[string]string{"password": "Wrong2026x"}, cookies)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"password":"That isn't your password"`) {
		t.Fatalf("wrong password = %d %s", rec.Code, rec.Body)
	}
	rec = a.do(t, "POST", "/api/auth/me/close", map[string]string{"password": "Salary2026"}, cookies)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), blocker) {
		t.Fatalf("blocked = %d %s", rec.Code, rec.Body)
	}
	blocker = ""
	rec = a.do(t, "POST", "/api/auth/me/close", map[string]string{"password": "Salary2026"}, cookies)
	if rec.Code != 204 {
		t.Fatalf("close = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "GET", "/api/auth/me", nil, cookies); rec.Code != 401 {
		t.Fatalf("after closing, me = %d", rec.Code)
	}
	rec = a.do(t, "POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "account_closed") {
		t.Fatalf("closed login = %d %s", rec.Code, rec.Body)
	}
}

// "Remember me" decides how long the browser keeps the cookie. Unticked, the
// cookie has no expiry, so it ends when the browser closes; ticked, it lasts
// as long as the session itself. The server-side limits apply either way.
func TestLoginRememberMeSetsCookieLifetime(t *testing.T) {
	a := newAPI(t, false)
	email := register(t, a)
	a.do(t, "POST", "/api/auth/verify-email", map[string]string{"token": token(t, a.latestEmailLink(t, email))}, nil)

	rec := a.do(t, "POST", "/api/auth/login", map[string]any{"email": email, "password": "Salary2026"}, nil)
	if c := sessionCookie(t, rec, "ps_session"); !c.Expires.IsZero() || c.MaxAge != 0 {
		t.Fatalf("without remember the cookie should end with the browser: %+v", c)
	}

	rec = a.do(t, "POST", "/api/auth/login", map[string]any{"email": email, "password": "Salary2026", "remember": true}, nil)
	c := sessionCookie(t, rec, "ps_session")
	if until := time.Until(c.Expires); until < 6*24*time.Hour || until > 7*24*time.Hour+time.Minute {
		t.Fatalf("with remember the cookie should last the 7-day session, expires in %v", until)
	}
}

// FR-29: every admin read of one customer's data is audited (wallets,
// beneficiaries, rules, splits, transactions), not only the details page.
func TestAdminCustomerReadsAreAudited(t *testing.T) {
	pool := dbtest.Pool(t)
	svc, err := app.NewService(postgres.NewStore(pool), argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}, time.Now, "https://app.test")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(svc, identityhttp.CookieConfigFor(false), logger, 0)
	a := &testAPI{pool: pool, svc: svc, h: httpserver.NewRouter(httpserver.Deps{
		DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, Logger: logger,
		Mount: func(api chi.Router) {
			ih.Mount(api)
			api.Get("/admin/users/{id}/wallets", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
		},
	})}
	email := dbtest.UniqueEmail(t)
	admin, err := svc.CreateAdmin(context.Background(), "Ade", "Admin", email, "Admin2026pass")
	if err != nil {
		t.Fatal(err)
	}
	c := sessionCookie(t, a.do(t, "POST", "/api/admin/auth/login", map[string]string{"email": email, "password": "Admin2026pass"}, nil), "ps_session")
	customer := uuid.New()
	if rec := a.do(t, "GET", "/api/admin/users/"+customer.String()+"/wallets", nil, []*http.Cookie{c}); rec.Code != 200 {
		t.Fatalf("read = %d %s", rec.Code, rec.Body)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE actor_user_id = $1
		AND action = 'admin_viewed_user_wallets' AND target_id = $2`, admin.ID, customer.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
}
