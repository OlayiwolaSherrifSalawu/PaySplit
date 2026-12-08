// Package webpush sends web push messages (FR-24) with our own VAPID keys:
// no third-party account, the browsers' push services deliver them.
package webpush

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
)

type Sender struct {
	PublicKey, PrivateKey string
	// Subscriber identifies us to push services: the app's URL, not a
	// person's email.
	Subscriber string
	client     *http.Client
}

func New(publicKey, privateKey, subscriber string) *Sender {
	return &Sender{PublicKey: publicKey, PrivateKey: privateKey, Subscriber: subscriber, client: &http.Client{
		Timeout: 10 * time.Second,
		// The endpoint came from a browser; never follow it somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Send encrypts and posts one message. 404 and 410 mean the browser
// unsubscribed: gone.
func (s *Sender) Send(ctx context.Context, sub app.PushSubscription, payload []byte) (bool, error) {
	res, err := wp.SendNotificationWithContext(ctx, payload, &wp.Subscription{
		Endpoint: sub.Endpoint, Keys: wp.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &wp.Options{HTTPClient: s.client, Subscriber: s.Subscriber, TTL: 3600,
		VAPIDPublicKey: s.PublicKey, VAPIDPrivateKey: s.PrivateKey})
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return true, nil
	case res.StatusCode >= 300:
		return false, fmt.Errorf("webpush: push service answered %d", res.StatusCode)
	}
	return false, nil
}
