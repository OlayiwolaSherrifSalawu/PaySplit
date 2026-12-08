package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestRenderVerifyEmail(t *testing.T) {
	msg, err := Render(EmailJob{
		To: "ada@x.com", ToName: "Ada", Template: "verify_email",
		Data: map[string]string{"firstName": "Ada<script>", "link": "https://app.test/verify-email?token=abc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if msg.Subject != "Verify your PaySplit email" || msg.To != "ada@x.com" || msg.ToName != "Ada" {
		t.Fatalf("message header = %+v", msg)
	}
	if !strings.Contains(msg.HTML, "https://app.test/verify-email?token=abc") {
		t.Fatal("body is missing the verification link")
	}
	if strings.Contains(msg.HTML, "<script>") || !strings.Contains(msg.HTML, "Ada&lt;script&gt;") {
		t.Fatal("first name was not HTML-escaped")
	}
}

func TestRenderAllTemplates(t *testing.T) {
	data := map[string]string{"firstName": "Ada", "link": "https://x/l", "loginLink": "https://x/login", "resetLink": "https://x/reset"}
	subjects := map[string]string{
		"verify_email":       "Verify your PaySplit email",
		"already_registered": "You already have a PaySplit account",
		"reset_password":     "Reset your PaySplit password",
		"password_changed":   "Your PaySplit password was changed",
		"account_closed":     "Your PaySplit account is closed",
	}
	for tmpl, subject := range subjects {
		msg, err := Render(EmailJob{To: "a@x.com", Template: tmpl, Data: data})
		if err != nil || msg.Subject != subject {
			t.Errorf("Render(%s) = %q, %v; want subject %q", tmpl, msg.Subject, err, subject)
		}
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	if _, err := Render(EmailJob{To: "a@x.com", Template: "nope"}); err == nil {
		t.Fatal("want error for unknown template")
	}
}

func TestRenderMissingDataIsError(t *testing.T) {
	// A typo in a data key must fail loudly, not send an email with a blank link.
	if _, err := Render(EmailJob{To: "a@x.com", Template: "verify_email", Data: map[string]string{"firstName": "Ada"}}); err == nil {
		t.Fatal("want error when the link is missing")
	}
}

type fakeMailer struct {
	sent []Message
	err  error
}

func (f *fakeMailer) Send(_ context.Context, m Message) error {
	f.sent = append(f.sent, m)
	return f.err
}

func TestHandleEmailJobSends(t *testing.T) {
	m := &fakeMailer{}
	payload, _ := json.Marshal(EmailJob{To: "a@x.com", Template: "password_changed", Data: map[string]string{"firstName": "Ada"}})
	if err := HandleEmailJob(m)(context.Background(), payload); err != nil {
		t.Fatal(err)
	}
	if len(m.sent) != 1 || m.sent[0].Subject != "Your PaySplit password was changed" {
		t.Fatalf("sent = %+v", m.sent)
	}
}

func TestHandleEmailJobPropagatesSendError(t *testing.T) {
	m := &fakeMailer{err: errors.New("brevo down")}
	payload, _ := json.Marshal(EmailJob{To: "a@x.com", Template: "password_changed", Data: map[string]string{"firstName": "Ada"}})
	if err := HandleEmailJob(m)(context.Background(), payload); err == nil {
		t.Fatal("want error so the job queue retries")
	}
}

func TestEmailJobJSONShape(t *testing.T) {
	// identity/app writes this JSON; the field names are the contract.
	b, _ := json.Marshal(EmailJob{To: "a", ToName: "b", Template: "c", Data: map[string]string{"k": "v"}})
	if string(b) != `{"to":"a","toName":"b","template":"c","data":{"k":"v"}}` {
		t.Fatalf("json = %s", b)
	}
}

// The receipt for a transfer that landed (FR-24): every key it needs is
// present, so missingkey=error can't fire in production.
func TestRenderTransferReceipt(t *testing.T) {
	msg, err := Render(EmailJob{To: "a@x.com", Template: "transfer_receipt", Data: map[string]string{
		"firstName": "Ada", "amount": "40,000.00", "recipient": "Ahamad Musa", "bank": "Access Bank",
		"reference": "PS-abc", "date": "9 Dec 2026, 10:00"}})
	if err != nil || msg.Subject != "Transfer receipt" {
		t.Fatalf("render = %+v, %v", msg.Subject, err)
	}
	for _, want := range []string{"PS-abc", "40,000.00", "Ahamad Musa", "Access Bank", "9 Dec 2026, 10:00", "Fee: ₦0.00"} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("receipt lacks %q", want)
		}
	}
}

// The three FR-24 notices added in Task 22 render with exactly the keys
// their senders provide.
func TestRenderNoticeTemplates(t *testing.T) {
	cases := []struct {
		tmpl, subject string
		data          map[string]string
		want          string
	}{
		{"welcome", "Welcome to PaySplit", map[string]string{"firstName": "Ada"}, "Ada"},
		{"verification_result", "Your PaySplit verification", map[string]string{"firstName": "Ada", "title": "You're verified", "message": "Your salary account is being set up."}, "Your salary account is being set up."},
		{"monthly_summary", "Your PaySplit month", map[string]string{"firstName": "Ada", "month": "November 2026", "salary": "100,000.00",
			"wallets": "30,000.00", "beneficiaries": "10,000.00", "skipped": "1", "runs": "2"}, "November 2026"},
	}
	for _, c := range cases {
		msg, err := Render(EmailJob{To: "a@x.com", Template: c.tmpl, Data: c.data})
		if err != nil || msg.Subject != c.subject || !strings.Contains(msg.HTML, c.want) {
			t.Errorf("%s: subject %q, err %v", c.tmpl, msg.Subject, err)
		}
	}
}
