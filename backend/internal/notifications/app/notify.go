package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// KindNotify is the one job other contexts queue for an event the customer
// should hear about (FR-24), in the event's own transaction (outbox). Its
// handler writes the in-app notice, then queues one delivery job per
// channel the customer's preferences allow.
const KindNotify = "notifications.notify"

// Delivery job kinds, handled in push.go and sms.go.
const (
	KindPushSend = "notifications.push"
	KindSMSSend  = "notifications.sms"
)

// Events a customer is notified about.
const (
	EventSalaryReceived  = "salary_received"
	EventSplitSummary    = "split_summary"
	EventTransferReceipt = "transfer_receipt"
	EventTransferFailed  = "transfer_failed"
	// Task 22: queued by kyc, and by the monthly job here.
	EventVerificationResult = "verification_result"
	EventMonthlySummary     = "monthly_summary"
)

// Channels a notice can go out on, besides the in-app notice (always).
const (
	ChannelEmail = "email"
	ChannelPush  = "push"
	ChannelSMS   = "sms"
)

// Required events can't be switched off: a customer must always hear that
// money didn't arrive where they sent it.
// The verification result is required too: it says whether they can use
// PaySplit at all.
var Required = map[string]bool{EventTransferFailed: true, EventVerificationResult: true}

// NotifyJob is the notify payload. Its JSON is a contract with every
// context that queues it (they can't import this package).
type NotifyJob struct {
	UserID uuid.UUID `json:"userId"`
	Event  string    `json:"event"`
	// Key is the event plus what it's about, e.g. "transfer_receipt:<id>".
	// It is unique, so the same event is never notified twice.
	Key   string   `json:"key"`
	Title string   `json:"title"`
	Body  string   `json:"body"` // no account numbers: it may show on a lock screen
	Email EmailJob `json:"email"`
}

// Channels says which optional channels this deployment can deliver.
type Channels struct{ Push, SMS bool }

// Notification is the in-app row.
type Notification struct {
	UserID                  uuid.UUID
	Event, Key, Title, Body string
	At                      time.Time
}

type Store interface {
	InTx(ctx context.Context, fn func(Tx) error) error
	Tx
	SetPreference(ctx context.Context, userID uuid.UUID, event, channel string, enabled bool, at time.Time) error
	// EnsureMonthlyJob books the monthly summaries run for NextMonthlyRun(now)
	// unless one is already booked for later.
	EnsureMonthlyJob(ctx context.Context, now time.Time) error
	// Inbox is the newest 30 notices and the unread count.
	Inbox(ctx context.Context, userID uuid.UUID) ([]NotificationView, int, error)
	MarkAllRead(ctx context.Context, userID uuid.UUID, at time.Time) error

	// Web push subscriptions (Task 13).
	PushSubscriptions(ctx context.Context, userID uuid.UUID) ([]PushSubscription, error)
	UpsertPushSubscription(ctx context.Context, userID uuid.UUID, sub PushSubscription) error
	DeletePushSubscription(ctx context.Context, endpoint string) error
	DeleteUserPushSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error

	// Phone is the number given in verification (kyc_cases.phone), or "".
	Phone(ctx context.Context, userID uuid.UUID) (string, error)
}

type Tx interface {
	// InsertNotification is false when the key was already notified.
	InsertNotification(ctx context.Context, n Notification) (bool, error)
	// Preferences are the customer's saved switches, by event then channel.
	// A missing entry means on.
	Preferences(ctx context.Context, userID uuid.UUID) (map[string]map[string]bool, error)
	Enqueue(ctx context.Context, kind string, payload any) error
}

type Service struct {
	Store    Store
	Channels Channels
	Now      func() time.Time
	// Monthly is where the monthly summary's figures come from (reporting,
	// wired in main). Nil: the monthly job does nothing.
	Monthly MonthlySource
	// Push sends web push messages; nil when push isn't configured.
	Push PushSender
	// SMS sends text messages; nil when SMS isn't offered.
	SMS SMSSender
	// Log is for notices that go nowhere (no phone); nil means slog.Default.
	Log *slog.Logger
}

func NewService(store Store, ch Channels, now func() time.Time) *Service {
	return &Service{Store: store, Channels: ch, Now: now}
}

// links are where a push notice opens.
var links = map[string]string{
	EventSalaryReceived:     "/",
	EventSplitSummary:       "/splits",
	EventTransferReceipt:    "/transactions",
	EventTransferFailed:     "/transactions",
	EventVerificationResult: "/onboarding",
	EventMonthlySummary:     "/splits",
}

// HandleNotify writes the in-app notice and queues the deliveries, in one
// transaction. A replay (same key) does nothing, so a retried job never
// sends twice.
func (s *Service) HandleNotify(ctx context.Context, payload json.RawMessage) error {
	var job NotifyJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("notifications: decode notify job: %w", err)
	}
	return s.notify(ctx, job)
}

// notify is HandleNotify for an already decoded job.
func (s *Service) notify(ctx context.Context, job NotifyJob) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		inserted, err := tx.InsertNotification(ctx, Notification{UserID: job.UserID, Event: job.Event, Key: job.Key,
			Title: job.Title, Body: job.Body, At: s.Now()})
		if err != nil || !inserted {
			return err
		}
		prefs, err := tx.Preferences(ctx, job.UserID)
		if err != nil {
			return err
		}
		allowed := func(channel string) bool {
			on, set := prefs[job.Event][channel]
			return Required[job.Event] || !set || on
		}
		if allowed(ChannelEmail) {
			if err := tx.Enqueue(ctx, KindEmailSend, job.Email); err != nil {
				return err
			}
		}
		if s.Channels.Push && allowed(ChannelPush) {
			if err := tx.Enqueue(ctx, KindPushSend, map[string]any{"userId": job.UserID, "title": job.Title,
				"body": job.Body, "url": links[job.Event]}); err != nil {
				return err
			}
		}
		if s.Channels.SMS && allowed(ChannelSMS) {
			if err := tx.Enqueue(ctx, KindSMSSend, map[string]any{"userId": job.UserID, "body": job.Body}); err != nil {
				return err
			}
		}
		return nil
	})
}
