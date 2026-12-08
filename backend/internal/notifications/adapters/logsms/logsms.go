// Package logsms is the SMS sender until a provider is added: it logs
// that a message would have gone out, with the number masked.
package logsms

import (
	"context"
	"log/slog"
)

type Sender struct{ Log *slog.Logger }

// Send logs, never sends. The phone is masked to its last 4 digits and the
// body is not logged (only its length), so no personal data reaches logs.
func (s Sender) Send(_ context.Context, phone, body string) error {
	s.Log.Info("sms not delivered (no provider)", "phone", mask(phone), "chars", len([]rune(body)))
	return nil
}

func mask(phone string) string {
	if len(phone) <= 4 {
		return "***"
	}
	return "***" + phone[len(phone)-4:]
}
