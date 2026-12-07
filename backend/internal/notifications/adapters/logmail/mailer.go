// Package logmail is a development-only Mailer that prints emails to the log
// instead of sending them. The server refuses to use it in production.
package logmail

import (
	"context"
	"log/slog"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
)

type Mailer struct{ Logger *slog.Logger }

func (m Mailer) Send(_ context.Context, msg app.Message) error {
	// The body holds a live link with a token: acceptable on a developer's
	// own machine, which is why this mailer is never used in production.
	m.Logger.Info("DEV EMAIL (not sent)", "to", msg.To, "subject", msg.Subject, "html", msg.HTML)
	return nil
}
