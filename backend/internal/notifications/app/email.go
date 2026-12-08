// Package app holds the notifications use cases: turning an email job into a
// rendered message and handing it to a Mailer (Brevo in production).
package app

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
)

// Message is a rendered email, ready for a Mailer.
type Message struct {
	To, ToName, Subject, HTML string
}

// Mailer is the port; adapters/brevo and adapters/logmail implement it.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// KindEmailSend is the job kind other contexts enqueue to send an email.
const KindEmailSend = "email.send"

// EmailJob is the job payload. Its JSON field names are a contract with
// every context that enqueues emails.
type EmailJob struct {
	To       string            `json:"to"`
	ToName   string            `json:"toName"`
	Template string            `json:"template"`
	Data     map[string]string `json:"data"`
}

var subjects = map[string]string{
	"verify_email":        "Verify your PaySplit email",
	"already_registered":  "You already have a PaySplit account",
	"reset_password":      "Reset your PaySplit password",
	"password_changed":    "Your PaySplit password was changed",
	"account_closed":      "Your PaySplit account is closed",
	"transfer_receipt":    "Transfer receipt",
	"welcome":             "Welcome to PaySplit",
	"verification_result": "Your PaySplit verification",
	"monthly_summary":     "Your PaySplit month",
	"salary_received":     "Your salary has arrived",
	"split_summary":       "Your salary was split",
	"transfer_failed":     "A transfer did not go through",
}

//go:embed templates/*.html
var templateFS embed.FS

// html/template escapes data automatically, so a name like "<script>" is
// shown as text, never run. missingkey=error turns a misspelt data key into
// an error instead of an email with a blank link.
var templates = template.Must(template.New("").Option("missingkey=error").ParseFS(templateFS, "templates/*.html"))

// Render builds the message for a job.
func Render(job EmailJob) (Message, error) {
	subject, ok := subjects[job.Template]
	if !ok {
		return Message{}, fmt.Errorf("notifications: unknown email template %q", job.Template)
	}
	var body bytes.Buffer
	if err := templates.ExecuteTemplate(&body, job.Template+".html", job.Data); err != nil {
		return Message{}, fmt.Errorf("notifications: render %s: %w", job.Template, err)
	}
	return Message{To: job.To, ToName: job.ToName, Subject: subject, HTML: body.String()}, nil
}

// HandleEmailJob adapts a Mailer to the job queue's handler signature. An
// error makes the queue retry with backoff, so a Brevo outage delays emails
// instead of losing them.
func HandleEmailJob(m Mailer) func(ctx context.Context, payload json.RawMessage) error {
	return func(ctx context.Context, payload json.RawMessage) error {
		var job EmailJob
		if err := json.Unmarshal(payload, &job); err != nil {
			return fmt.Errorf("notifications: decode email job: %w", err)
		}
		msg, err := Render(job)
		if err != nil {
			return err
		}
		return m.Send(ctx, msg)
	}
}
