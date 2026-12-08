package paymentshttp_test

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

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	paymentshttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	paymentspg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

func TestSalaryScheduleRoutes(t *testing.T) {
	pool := dbtest.Pool(t)
	hasher := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	ps := paymentsapp.NewService(paymentspg.NewStore(pool), &fakebank.Provider{}, monnify.Webhook{Secret: []byte("x")}, []byte("k"), func() time.Time { return time.Date(2026, 12, 8, 9, 0, 0, 0, domain.Lagos) })
	h := httpserver.NewRouter(httpserver.Deps{
		DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) {
			ih.Mount(r)
			paymentshttp.NewHandler(ps, logger, paymentshttp.AdminDeps{}).Mount(r)
		},
	})
	do := func(method, path string, body any, c *http.Cookie) *httptest.ResponseRecorder {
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
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := do("GET", "/api/salary-schedule", nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous = %d", rec.Code)
	}
	email := dbtest.UniqueEmail(t)
	phc, _ := hasher.Hash("Salary2026")
	_, _ = pool.Exec(context.Background(), `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at) VALUES ('A','B',$1,$2,now())`, email, phc)
	var cookie *http.Cookie
	for _, c := range do("POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil).Result().Cookies() {
		cookie = c
	}

	if rec := do("GET", "/api/salary-schedule", nil, cookie); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"day":0`)) {
		t.Fatalf("unset = %d %s", rec.Code, rec.Body)
	}
	rec := do("PUT", "/api/salary-schedule", map[string]int{"day": 31}, cookie)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"nextExpectedDate":"2026-12-31"`)) {
		t.Fatalf("set 31 = %d %s", rec.Code, rec.Body)
	}
	rec = do("PUT", "/api/salary-schedule", map[string]int{"day": 40}, cookie)
	if rec.Code != 400 || !bytes.Contains(rec.Body.Bytes(), []byte(`"day"`)) {
		t.Fatalf("set 40 = %d %s", rec.Code, rec.Body)
	}
}
