// Integration tests for the notify job (FR-24): one in-app row per event,
// one delivery job per allowed channel, preferences that only switch
// notices (never money), and failed-transfer notices that can't be off.
package notifications_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	notifyhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/http"
	notifypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	splittingapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
)

type env struct {
	pool *pgxpool.Pool
	svc  *app.Service
}

func newEnv(t *testing.T, ch app.Channels) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	return &env{pool: pool, svc: app.NewService(notifypg.NewStore(pool), ch, time.Now)}
}

func (e *env) user(t *testing.T) (uuid.UUID, string) {
	t.Helper()
	email := dbtest.UniqueEmail(t)
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, email_verified_at) VALUES ('Ada','Obi',$1,'x',now()) RETURNING id`,
		email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id, email
}

// job is a notify payload as payments, splitting or reporting queue it.
func job(user uuid.UUID, email, event string) json.RawMessage {
	b, _ := json.Marshal(app.NotifyJob{UserID: user, Event: event, Key: event + ":" + uuid.NewString(),
		Title: "Salary received", Body: "₦1,000.00 arrived in your salary account.",
		Email: app.EmailJob{To: email, ToName: "Ada", Template: event, Data: map[string]string{"firstName": "Ada"}}})
	return b
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) emails(t *testing.T, to string) int {
	return e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'email.send' AND payload->>'to' = $1`, to)
}

func (e *env) inApp(t *testing.T, user uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM notifications WHERE user_id = $1`, user)
}

func TestNotifyTwiceSendsOnce(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	user, email := e.user(t)
	payload := job(user, email, app.EventSalaryReceived)
	for range 2 {
		if err := e.svc.HandleNotify(ctx, payload); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.inApp(t, user); n != 1 {
		t.Fatalf("in-app rows = %d", n)
	}
	if n := e.emails(t, email); n != 1 {
		t.Fatalf("emails = %d", n)
	}
}

func TestDisabledOptionalChannelNotSent(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	user, email := e.user(t)
	view, err := e.svc.SetPreference(ctx, user, app.EventSalaryReceived, app.ChannelEmail, false)
	if err != nil {
		t.Fatal(err)
	}
	if view.Events[0].Event != app.EventSalaryReceived || view.Events[0].Channels[app.ChannelEmail] {
		t.Fatalf("view = %+v", view)
	}
	if err := e.svc.HandleNotify(ctx, job(user, email, app.EventSalaryReceived)); err != nil {
		t.Fatal(err)
	}
	if n := e.emails(t, email); n != 0 {
		t.Fatalf("emails = %d; email was switched off", n)
	}
	if n := e.inApp(t, user); n != 1 {
		t.Fatalf("in-app rows = %d; the in-app notice always stays", n)
	}
	// Other events are untouched.
	if err := e.svc.HandleNotify(ctx, job(user, email, app.EventSplitSummary)); err != nil {
		t.Fatal(err)
	}
	if n := e.emails(t, email); n != 1 {
		t.Fatalf("split summary emails = %d", n)
	}
}

func TestRequiredEventIgnoresPreference(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	user, email := e.user(t)
	if _, err := e.pool.Exec(ctx, `INSERT INTO notification_preferences (user_id, event, channel, enabled) VALUES ($1, 'transfer_failed', 'email', false)`, user); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.HandleNotify(ctx, job(user, email, app.EventTransferFailed)); err != nil {
		t.Fatal(err)
	}
	if n := e.emails(t, email); n != 1 {
		t.Fatalf("emails = %d; a failed transfer is always told", n)
	}
	if _, err := e.svc.SetPreference(ctx, user, app.EventTransferFailed, app.ChannelEmail, false); !errors.Is(err, app.ErrRequired) {
		t.Fatalf("turning off a required notice: %v", err)
	}
	view, err := e.svc.Preferences(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	last := view.Events[len(view.Events)-1]
	if last.Event != app.EventTransferFailed || !last.Required || !last.Channels[app.ChannelEmail] || last.Label != "Failed transfers (always on)" {
		t.Fatalf("required event view = %+v", last)
	}
}

func TestPreferenceDoesNotTouchMoney(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	user, email := e.user(t)
	money := func() int {
		return e.count(t, `SELECT count(*) FROM postings p JOIN ledger_accounts a ON a.id = p.account_id WHERE a.owner_id = $1`, user)
	}
	jobs := func() int {
		return e.count(t, `SELECT count(*) FROM jobs WHERE kind <> 'notifications.notify' AND (payload->>'userId' = $1::text OR payload->>'to' = $2)`, user, email)
	}
	before, beforeJobs := money(), jobs()
	for _, ev := range []string{app.EventSalaryReceived, app.EventSplitSummary, app.EventTransferReceipt} {
		if _, err := e.svc.SetPreference(ctx, user, ev, app.ChannelEmail, false); err != nil {
			t.Fatal(err)
		}
	}
	if money() != before || jobs() != beforeJobs {
		t.Fatal("a preference change moved money or queued work")
	}
	if _, err := e.svc.SetPreference(ctx, user, "salary_stolen", app.ChannelEmail, false); !errors.Is(err, app.ErrUnknownPreference) {
		t.Fatalf("unknown event: %v", err)
	}
	if _, err := e.svc.SetPreference(ctx, user, app.EventSalaryReceived, app.ChannelPush, false); !errors.Is(err, app.ErrUnknownPreference) {
		t.Fatalf("push isn't available here: %v", err)
	}
}

func TestPushAndSMSOnlyWhenAvailable(t *testing.T) {
	ctx := context.Background()
	kinds := func(e *env, user uuid.UUID) (push, sms int) {
		return e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.push' AND payload->>'userId' = $1::text`, user),
			e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.sms' AND payload->>'userId' = $1::text`, user)
	}
	off := newEnv(t, app.Channels{})
	user, email := off.user(t)
	if err := off.svc.HandleNotify(ctx, job(user, email, app.EventSalaryReceived)); err != nil {
		t.Fatal(err)
	}
	if push, sms := kinds(off, user); push != 0 || sms != 0 {
		t.Fatalf("unavailable channels got jobs: push %d, sms %d", push, sms)
	}
	on := newEnv(t, app.Channels{Push: true, SMS: true})
	user, email = on.user(t)
	if err := on.svc.HandleNotify(ctx, job(user, email, app.EventSalaryReceived)); err != nil {
		t.Fatal(err)
	}
	if push, sms := kinds(on, user); push != 1 || sms != 1 {
		t.Fatalf("push %d, sms %d; want one each", push, sms)
	}
	var body string
	if err := on.pool.QueryRow(ctx, `SELECT payload->>'body' FROM jobs WHERE kind = 'notifications.sms' AND payload->>'userId' = $1::text`, user).Scan(&body); err != nil || body != "₦1,000.00 arrived in your salary account." {
		t.Fatalf("sms body = %q, %v", body, err)
	}
	view, _ := on.svc.Preferences(ctx, user)
	if len(view.Channels) != 3 {
		t.Fatalf("channels = %v", view.Channels)
	}
}

// The preference routes: unknown → 400, required → 409.
func TestPreferenceRoutes(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	hasher := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}
	ids, _ := identityapp.NewService(identitypg.NewStore(pool), hasher, time.Now, "https://app.test")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ih := identityhttp.NewHandler(ids, identityhttp.CookieConfigFor(false), logger, 0)
	nh := notifyhttp.NewHandler(app.NewService(notifypg.NewStore(pool), app.Channels{}, time.Now), logger)
	h := httpserver.NewRouter(httpserver.Deps{DB: pool, Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Logger: logger,
		Mount: func(r chi.Router) { ih.Mount(r); nh.Mount(r) }})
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
	if _, err := pool.Exec(ctx, `INSERT INTO users (first_name,last_name,email,password_hash,email_verified_at) VALUES ('A','B',$1,$2,now())`, email, phc); err != nil {
		t.Fatal(err)
	}
	rec := do("POST", "/api/auth/login", map[string]string{"email": email, "password": "Salary2026"}, nil)
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("login = %d", rec.Code)
	}
	c := cookies[len(cookies)-1]

	if rec := do("GET", "/api/notification-preferences", nil, nil); rec.Code != 401 {
		t.Fatalf("signed out = %d", rec.Code)
	}
	rec = do("GET", "/api/notification-preferences", nil, c)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"label":"Salary received"`)) {
		t.Fatalf("get = %d %s", rec.Code, rec.Body)
	}
	rec = do("PUT", "/api/notification-preferences", map[string]any{"event": "split_summary", "channel": "email", "enabled": false}, c)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"event":"split_summary"`)) {
		t.Fatalf("put = %d %s", rec.Code, rec.Body)
	}
	if rec := do("PUT", "/api/notification-preferences", map[string]any{"event": "nope", "channel": "email", "enabled": false}, c); rec.Code != 400 {
		t.Fatalf("unknown = %d %s", rec.Code, rec.Body)
	}
	rec = do("PUT", "/api/notification-preferences", map[string]any{"event": "transfer_failed", "channel": "email", "enabled": false}, c)
	if rec.Code != 409 || !bytes.Contains(rec.Body.Bytes(), []byte(`"required"`)) {
		t.Fatalf("required = %d %s", rec.Code, rec.Body)
	}
}

// The kind payments and splitting queue must be the kind we handle.
func TestNotifyKindMatches(t *testing.T) {
	if paymentsapp.KindNotify != app.KindNotify || splittingapp.KindNotify != app.KindNotify {
		t.Fatalf("%q, %q != %q", paymentsapp.KindNotify, splittingapp.KindNotify, app.KindNotify)
	}
}
