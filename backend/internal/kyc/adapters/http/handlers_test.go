package kychttp_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/fake"
	kychttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/http"
	kycpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/postgres"
	kycapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

const password = "Salary2026"

// downProvider is a provider that is always unavailable.
type downProvider struct{}

func (downProvider) VerifyIdentity(context.Context, domain.IDType, string, string, string, time.Time) (kycapp.IdentityResult, error) {
	return kycapp.IdentityResult{}, kycapp.ErrProviderUnavailable
}

// slowProvider holds identity calls until release is closed.
type slowProvider struct{ started, release chan struct{} }

func (p slowProvider) VerifyIdentity(context.Context, domain.IDType, string, string, string, time.Time) (kycapp.IdentityResult, error) {
	p.started <- struct{}{}
	<-p.release
	return kycapp.IdentityResult{Found: true, FirstNameMatch: true, LastNameMatch: true, DOBMatch: true}, nil
}

type api struct {
	h    http.Handler
	pool *pgxpool.Pool
}

func newAPI(t *testing.T, idv kycapp.IdentityVerifier) *api {
	t.Helper()
	pool := dbtest.Pool(t)
	ids, err := identityapp.NewService(identitypg.NewStore(pool), argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}, time.Now, "https://app.test")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	ks := kycapp.NewService(kycpg.NewStore(pool), idv, fake.Provider{}, []byte(dbtest.UniqueEmail(t)), func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) })
	kh := kychttp.NewHandler(ks, 0, logger)
	h := httpserver.NewRouter(httpserver.Deps{
		DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, Logger: logger,
		Mount: func(r chi.Router) {
			ih.Mount(r)
			kh.Mount(r)
			// Test-only route: what M3/M4 money routes will look like.
			r.With(kh.RequireEligible(kycapp.ActionRunSplit)).Get("/test/eligible", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
		},
	})
	return &api{h: h, pool: pool}
}

func (a *api) do(t *testing.T, method, path string, body any, c *http.Cookie) *httptest.ResponseRecorder {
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
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

// login inserts a verified user with the role and signs them in.
func (a *api) login(t *testing.T, role string) *http.Cookie {
	t.Helper()
	email := dbtest.UniqueEmail(t)
	phc, _ := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}.Hash(password)
	if _, err := a.pool.Exec(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, role, email_verified_at) VALUES ('John','Musa',$1,$2,$3,now())`,
		email, phc, role); err != nil {
		t.Fatal(err)
	}
	path := "/api/auth/login"
	if role == "admin" {
		path = "/api/admin/auth/login"
	}
	rec := a.do(t, "POST", path, map[string]string{"email": email, "password": password}, nil)
	for _, c := range rec.Result().Cookies() {
		if c.Name == "ps_session" {
			return c
		}
	}
	t.Fatalf("login %s = %d %s", role, rec.Code, rec.Body)
	return nil
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return m
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	m := decode(t, rec)
	if rec.Code != status || (code != "" && m["error"] != code) {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
	return m
}

func jpegB64(size int) string {
	b := make([]byte, size)
	copy(b, []byte{0xFF, 0xD8, 0xFF, 0xE0})
	return base64.StdEncoding.EncodeToString(b)
}

func TestKycRoutesNeedCustomer(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	expect(t, a.do(t, "GET", "/api/kyc", nil, nil), 401, "unauthenticated")
	expect(t, a.do(t, "GET", "/api/kyc", nil, a.login(t, "admin")), 403, "forbidden")
}

func TestKycStatusJSON(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	rec := a.do(t, "GET", "/api/kyc", nil, a.login(t, "customer"))
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store (personal data)", cc)
	}
	m := expect(t, rec, 200, "")
	for _, k := range []string{"status", "nextStep", "country", "phoneMasked", "idType", "idMasked", "attemptsLeft", "lastFailure"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q in %v", k, m)
		}
	}
	if m["status"] != "not_started" || m["nextStep"] != "profile" {
		t.Fatalf("body = %v", m)
	}
}

// The whole customer journey over HTTP, using the fake provider.
func TestKycFlowOverHTTP(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	c := a.login(t, "customer")
	expect(t, a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c), 200, "")
	m := expect(t, a.do(t, "POST", "/api/kyc/identity", map[string]string{"idType": "nin", "number": "70123456789", "dob": "1982-01-01"}, c), 200, "")
	if m["nextStep"] != "selfie" {
		t.Fatalf("after identity: %v", m)
	}
	m = expect(t, a.do(t, "POST", "/api/kyc/selfie", map[string]string{"idType": "nin", "number": "70123456789", "image": jpegB64(2000)}, c), 200, "")
	if m["status"] != "approved" {
		t.Fatalf("after selfie: %v", m)
	}
	expect(t, a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c), 409, "kyc_closed")
}

func TestKycValidationAndStepErrors(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	c := a.login(t, "customer")
	m := expect(t, a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "123"}, c), 400, "validation_failed")
	if f, _ := m["fields"].(map[string]any); f["phone"] == nil {
		t.Fatalf("fields = %v", m["fields"])
	}
	expect(t, a.do(t, "POST", "/api/kyc/identity", map[string]string{"idType": "nin", "number": "70123456789", "dob": "1982-01-01"}, c), 409, "wrong_step")
}

// Review Focus #3: bad images are a 400 on the image field, never a 500.
func TestSelfieBodyValidation(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	c := a.login(t, "customer")
	a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c)
	a.do(t, "POST", "/api/kyc/identity", map[string]string{"idType": "nin", "number": "70123456789", "dob": "1982-01-01"}, c)
	png := base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G', 0, 0})
	for name, img := range map[string]string{
		"not base64": "%%%not-base64%%%",
		"png":        png,
		"too big":    jpegB64(720 * 1024), // over our 700 KB cap, under the 1 MiB body limit
		"empty":      "",
	} {
		m := expect(t, a.do(t, "POST", "/api/kyc/selfie", map[string]string{"idType": "nin", "number": "70123456789", "image": img}, c), 400, "validation_failed")
		if f, _ := m["fields"].(map[string]any); f["image"] == nil {
			t.Errorf("%s: fields = %v", name, m["fields"])
		}
	}
	// None of those used an attempt.
	if m := expect(t, a.do(t, "GET", "/api/kyc", nil, c), 200, ""); m["attemptsLeft"] != float64(3) {
		t.Fatalf("attemptsLeft = %v", m["attemptsLeft"])
	}
}

func TestProviderUnavailable503(t *testing.T) {
	a := newAPI(t, downProvider{})
	c := a.login(t, "customer")
	a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c)
	expect(t, a.do(t, "POST", "/api/kyc/identity", map[string]string{"idType": "nin", "number": "70123456789", "dob": "1982-01-01"}, c), 503, "provider_unavailable")
}

func TestRequireEligible(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	expect(t, a.do(t, "GET", "/api/test/eligible", nil, nil), 401, "unauthenticated")
	c := a.login(t, "customer")
	m := expect(t, a.do(t, "GET", "/api/test/eligible", nil, c), 403, "kyc_required")
	if m["nextStep"] != "profile" || m["message"] == "" {
		t.Fatalf("body = %v", m)
	}
	a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c)
	a.do(t, "POST", "/api/kyc/identity", map[string]string{"idType": "nin", "number": "70123456789", "dob": "1982-01-01"}, c)
	a.do(t, "POST", "/api/kyc/selfie", map[string]string{"idType": "nin", "number": "70123456789", "image": jpegB64(2000)}, c)
	if rec := a.do(t, "GET", "/api/test/eligible", nil, c); rec.Code != 200 {
		t.Fatalf("approved user got %d %s", rec.Code, rec.Body)
	}
}

func TestVerificationInProgress409(t *testing.T) {
	p := slowProvider{started: make(chan struct{}, 1), release: make(chan struct{})}
	a := newAPI(t, p)
	c := a.login(t, "customer")
	a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c)
	body := map[string]string{"idType": "nin", "number": "70123456789", "dob": "1982-01-01"}
	done := make(chan int, 1)
	go func() { done <- a.do(t, "POST", "/api/kyc/identity", body, c).Code }()
	<-p.started
	expect(t, a.do(t, "POST", "/api/kyc/identity", body, c), 409, "verification_in_progress")
	close(p.release)
	if code := <-done; code != 200 {
		t.Fatalf("first request = %d", code)
	}
}

// FR-05: only an admin can ask a customer to verify again.
func TestReviewRoutes(t *testing.T) {
	a := newAPI(t, fake.Provider{})
	c, admin := a.login(t, "customer"), a.login(t, "admin")
	var id string
	a.do(t, "PUT", "/api/kyc/profile", map[string]string{"country": "NG", "phone": "08031234567"}, c)
	me := expect(t, a.do(t, "GET", "/api/auth/me", nil, c), 200, "")
	id = me["user"].(map[string]any)["id"].(string)
	base := "/api/admin/users/" + id + "/kyc/"

	expect(t, a.do(t, "POST", base+"reverify", nil, nil), 401, "unauthenticated")
	expect(t, a.do(t, "POST", base+"reverify", nil, c), 403, "forbidden")
	expect(t, a.do(t, "POST", base+"reverify", nil, admin), 409, "kyc_not_reviewable")
	expect(t, a.do(t, "POST", "/api/admin/users/nope/kyc/reverify", nil, admin), 404, "not_found")
	expect(t, a.do(t, "POST", "/api/kyc/review", nil, c), 409, "kyc_not_reviewable")

	if _, err := a.pool.Exec(context.Background(), `UPDATE kyc_cases SET status = 'rejected', identity_attempts = 3 WHERE user_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if m := expect(t, a.do(t, "POST", "/api/kyc/review", nil, c), 200, ""); m["status"] != "pending_review" {
		t.Fatalf("review = %v", m)
	}
	if m := expect(t, a.do(t, "POST", base+"decline-review", nil, admin), 200, ""); m["status"] != "rejected" {
		t.Fatalf("decline = %v", m)
	}
	if m := expect(t, a.do(t, "POST", base+"reverify", nil, admin), 200, ""); m["status"] != "reverification_required" {
		t.Fatalf("reverify = %v", m)
	}
}
