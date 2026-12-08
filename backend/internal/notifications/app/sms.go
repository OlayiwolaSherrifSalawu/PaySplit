package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
)

// SMSJob is the notifications.sms payload, queued by HandleNotify.
type SMSJob struct {
	UserID uuid.UUID `json:"userId"`
	Body   string    `json:"body"`
}

// SMSSender is the port an SMS provider would implement. Today only
// adapters/logsms does, which logs instead of sending.
type SMSSender interface {
	Send(ctx context.Context, phone, body string) error
}

// HandleSMS texts the notice to the phone given in verification. A
// customer without one (not verified yet) is skipped, not retried.
func (s *Service) HandleSMS(ctx context.Context, payload json.RawMessage) error {
	var job SMSJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("notifications: decode sms job: %w", err)
	}
	if s.SMS == nil {
		return nil
	}
	phone, err := s.Store.Phone(ctx, job.UserID)
	if err != nil {
		return err
	}
	if phone == "" {
		log := s.Log
		if log == nil {
			log = slog.Default()
		}
		log.Info("sms skipped: no phone on file", "user", job.UserID)
		return nil
	}
	return s.SMS.Send(ctx, phone, job.Body)
}
