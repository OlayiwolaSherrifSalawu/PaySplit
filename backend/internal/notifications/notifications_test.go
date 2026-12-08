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
	"strings"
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
	kycapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	notifyhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/logsms"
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
	if rec := do("GET", "/api/notifications", nil, c); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"unread":0`)) {
		t.Fatalf("inbox = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/notifications/read", nil, c); rec.Code != 204 {
		t.Fatalf("read = %d %s", rec.Code, rec.Body)
	}
}

// The kind payments and splitting queue must be the kind we handle.
func TestNotifyKindMatches(t *testing.T) {
	if paymentsapp.KindNotify != app.KindNotify || splittingapp.KindNotify != app.KindNotify || kycapp.KindNotify != app.KindNotify {
		t.Fatalf("%q, %q, %q != %q", paymentsapp.KindNotify, splittingapp.KindNotify, kycapp.KindNotify, app.KindNotify)
	}
}

// fakeMonth stands in for reporting: one active customer and their month.
type fakeMonth struct {
	who      app.Recipient
	from, to time.Time
}

func (f *fakeMonth) ActiveCustomers(_ context.Context, from, to time.Time) ([]app.Recipient, error) {
	f.from, f.to = from, to
	return []app.Recipient{f.who}, nil
}

func (f *fakeMonth) MonthlyFigures(_ context.Context, _ uuid.UUID, _, _ time.Time) (app.MonthFigures, error) {
	return app.MonthFigures{SalaryReceived: 10000000, ToWallets: 3000000, ToBeneficiaries: 1000000, Skipped: 1, Runs: 2}, nil
}

var lagos = time.FixedZone("WAT", 60*60)

// FR-24: the summary of last month goes out once per customer, and the
// job books its next run for the 1st at 08:00 Lagos.
func TestMonthlySummaryOncePerMonth(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `DELETE FROM jobs WHERE kind = $1`, app.KindMonthlySummaries); err != nil {
		t.Fatal(err)
	}
	user, email := e.user(t)
	src := &fakeMonth{who: app.Recipient{UserID: user, FirstName: "Ada", Email: email}}
	e.svc.Monthly = src
	e.svc.Now = func() time.Time { return time.Date(2026, 12, 1, 8, 0, 3, 0, lagos) }
	for range 2 {
		if err := e.svc.HandleMonthlySummaries(ctx, json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if !src.from.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, lagos)) || !src.to.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, lagos)) {
		t.Fatalf("month = %v to %v; want November in Lagos", src.from, src.to)
	}
	if n := e.count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND key = 'monthly_summary:' || $1::text || ':2026-11'`, user); n != 1 {
		t.Fatalf("summaries = %d", n)
	}
	var data string
	if err := e.pool.QueryRow(ctx, `SELECT payload->'data'->>'salary' || '|' || (payload->'data'->>'month') FROM jobs WHERE kind = 'email.send' AND payload->>'to' = $1 AND payload->>'template' = 'monthly_summary'`, email).Scan(&data); err != nil || data != "100,000.00|November 2026" {
		t.Fatalf("email data = %q, %v", data, err)
	}
	var next time.Time
	var queued int
	if err := e.pool.QueryRow(ctx, `SELECT max(run_at), count(*) FROM jobs WHERE kind = $1 AND status = 'pending'`, app.KindMonthlySummaries).Scan(&next, &queued); err != nil {
		t.Fatal(err)
	}
	if queued != 1 || !next.Equal(time.Date(2027, 1, 1, 8, 0, 0, 0, lagos)) {
		t.Fatalf("next run = %v (%d queued); want one, 1 Jan 08:00 Lagos", next.In(lagos), queued)
	}
	// Switched off, the email stops but the in-app notice stays.
	if _, err := e.svc.SetPreference(ctx, user, app.EventMonthlySummary, app.ChannelEmail, false); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureMonthlyJobIdempotent(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `DELETE FROM jobs WHERE kind = $1`, app.KindMonthlySummaries); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, lagos)
	for range 2 {
		if err := notifypg.EnsureMonthlyJob(ctx, e.pool, now); err != nil {
			t.Fatal(err)
		}
	}
	var next time.Time
	var queued int
	if err := e.pool.QueryRow(ctx, `SELECT max(run_at), count(*) FROM jobs WHERE kind = $1 AND status = 'pending'`, app.KindMonthlySummaries).Scan(&next, &queued); err != nil {
		t.Fatal(err)
	}
	if queued != 1 || !next.Equal(time.Date(2027, 1, 1, 8, 0, 0, 0, lagos)) {
		t.Fatalf("queued %d, next %v", queued, next.In(lagos))
	}
}

// The in-app notification centre: newest first, unread count, mark read.
func TestInboxAndMarkRead(t *testing.T) {
	e := newEnv(t, app.Channels{})
	ctx := context.Background()
	user, email := e.user(t)
	other, _ := e.user(t)
	for _, ev := range []string{app.EventSalaryReceived, app.EventSplitSummary} {
		if err := e.svc.HandleNotify(ctx, job(user, email, ev)); err != nil {
			t.Fatal(err)
		}
	}
	inbox, err := e.svc.Inbox(ctx, user)
	if err != nil || inbox.Unread != 2 || len(inbox.Items) != 2 || inbox.Items[0].Event != app.EventSplitSummary || inbox.Items[0].ReadAt != nil {
		t.Fatalf("inbox = %+v, %v", inbox, err)
	}
	if err := e.svc.MarkAllRead(ctx, user); err != nil {
		t.Fatal(err)
	}
	inbox, err = e.svc.Inbox(ctx, user)
	if err != nil || inbox.Unread != 0 || len(inbox.Items) != 2 || inbox.Items[0].ReadAt == nil {
		t.Fatalf("after read = %+v, %v", inbox, err)
	}
	theirs, err := e.svc.Inbox(ctx, other)
	if err != nil || theirs.Unread != 0 || len(theirs.Items) != 0 {
		t.Fatalf("another customer sees %+v, %v", theirs, err)
	}
}

// fakePush records sends; endpoints in gone answer 410.
type fakePush struct {
	gone map[string]bool
	sent []string
}

func (f *fakePush) Send(_ context.Context, sub app.PushSubscription, payload []byte) (bool, error) {
	f.sent = append(f.sent, sub.Endpoint+" "+string(payload))
	return f.gone[sub.Endpoint], nil
}

const pushHost = "https://fcm.googleapis.com/fcm/send/"

func TestPushGoneDeletesSubscription(t *testing.T) {
	e := newEnv(t, app.Channels{Push: true})
	ctx := context.Background()
	user, _ := e.user(t)
	a, b := pushHost+uuid.NewString(), pushHost+uuid.NewString()
	for _, ep := range []string{a, b} {
		if err := e.svc.Subscribe(ctx, user, app.PushSubscription{Endpoint: ep, P256dh: "BKey", Auth: "auth"}); err != nil {
			t.Fatal(err)
		}
	}
	sender := &fakePush{gone: map[string]bool{a: true}}
	e.svc.Push = sender
	payload, _ := json.Marshal(app.PushJob{UserID: user, Title: "Salary received", Body: "₦1,000.00 arrived in your salary account.", URL: "/"})
	if err := e.svc.HandlePush(ctx, payload); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 2 || !strings.Contains(sender.sent[0], `"title":"Salary received"`) || !strings.Contains(sender.sent[0], `"url":"/"`) {
		t.Fatalf("sent = %v", sender.sent)
	}
	if n := e.count(t, `SELECT count(*) FROM push_subscriptions WHERE endpoint = $1`, a); n != 0 {
		t.Fatal("a gone subscription was kept")
	}
	if n := e.count(t, `SELECT count(*) FROM push_subscriptions WHERE endpoint = $1`, b); n != 1 {
		t.Fatal("a live subscription was deleted")
	}
	if err := e.svc.Unsubscribe(ctx, user, b); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM push_subscriptions WHERE user_id = $1`, user); n != 0 {
		t.Fatalf("subscriptions left = %d", n)
	}
}

func TestSubscribeValidation(t *testing.T) {
	e := newEnv(t, app.Channels{Push: true})
	ctx := context.Background()
	user, _ := e.user(t)
	other, _ := e.user(t)
	for _, ep := range []string{
		"http://fcm.googleapis.com/fcm/send/x",    // not https
		"https://10.0.0.5/push",                   // not a push service: we'd be made to call it
		"https://evil.example/fcm.googleapis.com", // the host is what counts
		pushHost + strings.Repeat("x", 2048),      // too long
	} {
		var ve app.ValidationError
		if err := e.svc.Subscribe(ctx, user, app.PushSubscription{Endpoint: ep, P256dh: "BKey", Auth: "auth"}); !errors.As(err, &ve) {
			t.Errorf("Subscribe(%.40s…) = %v, want ValidationError", ep, err)
		}
	}
	var ve app.ValidationError
	if err := e.svc.Subscribe(ctx, user, app.PushSubscription{Endpoint: pushHost + "k", P256dh: "", Auth: "auth"}); !errors.As(err, &ve) {
		t.Errorf("missing key: %v", err)
	}
	// The same browser signing in as someone else moves to them.
	ep := "https://updates.push.services.mozilla.com/wpush/v2/" + uuid.NewString()
	for _, u := range []uuid.UUID{user, other} {
		if err := e.svc.Subscribe(ctx, u, app.PushSubscription{Endpoint: ep, P256dh: "BKey", Auth: "auth"}); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM push_subscriptions WHERE endpoint = $1 AND user_id = $2`, ep, other); n != 1 {
		t.Fatal("the subscription didn't move to the new user")
	}
}

func TestPushRoutes(t *testing.T) {
	pool := dbtest.Pool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	off := notifyhttp.NewHandler(app.NewService(notifypg.NewStore(pool), app.Channels{}, time.Now), logger)
	on := notifyhttp.NewHandler(app.NewService(notifypg.NewStore(pool), app.Channels{Push: true}, time.Now), logger)
	on.PushPublicKey = "BPublicKey"
	for _, c := range []struct {
		h    *notifyhttp.Handler
		code int
		body string
	}{{off, 404, "push_disabled"}, {on, 200, `"publicKey":"BPublicKey"`}} {
		r := chi.NewRouter()
		c.h.Mount(r)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "/push/key", nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("key = %d %s", rec.Code, rec.Body)
		}
	}
}

type fakeSMS struct{ to, body []string }

func (f *fakeSMS) Send(_ context.Context, phone, body string) error {
	f.to, f.body = append(f.to, phone), append(f.body, body)
	return nil
}

// SMS goes to the phone given in verification, and the log-only sender
// never writes the full number.
func TestSMSUsesKycPhoneAndMasksLog(t *testing.T) {
	e := newEnv(t, app.Channels{SMS: true})
	ctx := context.Background()
	user, _ := e.user(t)
	if _, err := e.pool.Exec(ctx, `INSERT INTO kyc_cases (user_id, country, phone) VALUES ($1, 'NG', '+2348031234567')`, user); err != nil {
		t.Fatal(err)
	}
	sender := &fakeSMS{}
	e.svc.SMS = sender
	payload, _ := json.Marshal(app.SMSJob{UserID: user, Body: "₦1,000.00 arrived in your salary account."})
	if err := e.svc.HandleSMS(ctx, payload); err != nil {
		t.Fatal(err)
	}
	if len(sender.to) != 1 || sender.to[0] != "+2348031234567" || sender.body[0] != "₦1,000.00 arrived in your salary account." {
		t.Fatalf("sent to %v: %v", sender.to, sender.body)
	}

	var buf bytes.Buffer
	if err := (logsms.Sender{Log: slog.New(slog.NewTextHandler(&buf, nil))}).Send(ctx, "+2348031234567", "hello"); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); !strings.Contains(out, "***4567") || strings.Contains(out, "8031234567") || !strings.Contains(out, "chars=5") ||
		!strings.Contains(out, "sms not delivered (no provider)") {
		t.Fatalf("log = %s", out)
	}

	nobody, _ := e.user(t) // no verification yet, so no phone
	payload, _ = json.Marshal(app.SMSJob{UserID: nobody, Body: "x"})
	if err := e.svc.HandleSMS(ctx, payload); err != nil || len(sender.to) != 1 {
		t.Fatalf("no phone: %v, sent %d", err, len(sender.to))
	}
}
