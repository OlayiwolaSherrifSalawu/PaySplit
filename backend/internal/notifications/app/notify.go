package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// KindNotify is the one job other contexts queue for an event the customer
// should hear about (FR-24), in the event's own transaction (outbox). Its
// handler writes the in-app notice, then queues one delivery job per
// channel the customer's preferences allow.
const KindNotify = "notifications.notify"

// Delivery job kinds. Push and SMS are handled from Tasks 13 and 14.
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
)

// Channels a notice can go out on, besides the in-app notice (always).
const (
	ChannelEmail = "email"
	ChannelPush  = "push"
	ChannelSMS   = "sms"
)

// Required events can't be switched off: a customer must always hear that
// money didn't arrive where they sent it.
var Required = map[string]bool{EventTransferFailed: true}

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
}

func NewService(store Store, ch Channels, now func() time.Time) *Service {
	return &Service{Store: store, Channels: ch, Now: now}
}

// links are where a push notice opens.
var links = map[string]string{
	EventSalaryReceived:  "/",
	EventSplitSummary:    "/splits",
	EventTransferReceipt: "/transactions",
	EventTransferFailed:  "/transactions",
}

// HandleNotify writes the in-app notice and queues the deliveries, in one
// transaction. A replay (same key) does nothing, so a retried job never
// sends twice.
func (s *Service) HandleNotify(ctx context.Context, payload json.RawMessage) error {
	var job NotifyJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("notifications: decode notify job: %w", err)
	}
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
