package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// PushJob is the notifications.push payload, queued by HandleNotify.
type PushJob struct {
	UserID uuid.UUID `json:"userId"`
	Title  string    `json:"title"`
	Body   string    `json:"body"`
	URL    string    `json:"url"` // where the notice opens, a path in the app
}

// PushSubscription is one browser's push endpoint and its keys.
type PushSubscription struct{ Endpoint, P256dh, Auth string }

// PushSender delivers one encrypted message. gone means the browser
// unsubscribed (404/410): the subscription should be deleted.
type PushSender interface {
	Send(ctx context.Context, sub PushSubscription, payload []byte) (gone bool, err error)
}

// ValidationError lists fields a request got wrong.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string { return fmt.Sprintf("notifications: invalid %v", e.Fields) }

// pushServices are the browsers' push services. We only ever send to
// these: an endpoint is a URL the client gives us and our server then
// calls, so anything else would let a client make us call any address.
var pushServices = []string{"fcm.googleapis.com", "push.services.mozilla.com", "notify.windows.com", "push.apple.com"}

const maxEndpoint = 2048

func validEndpoint(raw string) bool {
	if len(raw) > maxEndpoint {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || net.ParseIP(u.Hostname()) != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, s := range pushServices {
		if host == s || strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

// Subscribe saves this browser's subscription for the user.
func (s *Service) Subscribe(ctx context.Context, userID uuid.UUID, sub PushSubscription) error {
	fields := map[string]string{}
	if !validEndpoint(sub.Endpoint) {
		fields["endpoint"] = "This browser's push address isn't supported"
	}
	if sub.P256dh == "" || sub.Auth == "" || len(sub.P256dh) > 256 || len(sub.Auth) > 256 {
		fields["keys"] = "The subscription keys are missing"
	}
	if len(fields) > 0 {
		return ValidationError{Fields: fields}
	}
	return s.Store.UpsertPushSubscription(ctx, userID, sub)
}

// Unsubscribe removes one of the user's subscriptions (only theirs).
func (s *Service) Unsubscribe(ctx context.Context, userID uuid.UUID, endpoint string) error {
	return s.Store.DeleteUserPushSubscription(ctx, userID, endpoint)
}

// HandlePush sends the notice to each of the user's browsers. A browser
// that has gone is forgotten. Any other failure is returned so the job
// retries; best effort, so a retry may repeat a browser that already got it.
func (s *Service) HandlePush(ctx context.Context, payload json.RawMessage) error {
	var job PushJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("notifications: decode push job: %w", err)
	}
	if s.Push == nil {
		return nil
	}
	subs, err := s.Store.PushSubscriptions(ctx, job.UserID)
	if err != nil {
		return err
	}
	msg, _ := json.Marshal(map[string]string{"title": job.Title, "body": job.Body, "url": job.URL})
	var failed error
	for _, sub := range subs {
		gone, err := s.Push.Send(ctx, sub, msg)
		switch {
		case gone:
			if err := s.Store.DeletePushSubscription(ctx, sub.Endpoint); err != nil {
				return err
			}
		case err != nil:
			failed = err
		}
	}
	return failed
}
