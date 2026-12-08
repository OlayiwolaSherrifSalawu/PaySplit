package monnify

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// Webhook reads and writes Monnify's transaction-completion webhook.
// Secret is the Monnify secret key: Monnify signs each webhook with it.
type Webhook struct{ Secret []byte }

var _ app.WebhookCodec = Webhook{}

// Monnify sends paidOn in Lagos time without a zone.
var lagos = time.FixedZone("WAT", 3600)

const paidOnLayout = "2006-01-02 15:04:05.0"

type event struct {
	EventType string `json:"eventType"`
	EventData struct {
		Product struct {
			Reference string `json:"reference"`
			Type      string `json:"type"`
		} `json:"product"`
		TransactionReference string      `json:"transactionReference"`
		PaymentReference     string      `json:"paymentReference,omitempty"`
		PaidOn               string      `json:"paidOn"`
		PaymentDescription   string      `json:"paymentDescription,omitempty"`
		AmountPaid           json.Number `json:"amountPaid"`
		TotalPayable         json.Number `json:"totalPayable,omitempty"`
		Currency             string      `json:"currency"`
		PaymentStatus        string      `json:"paymentStatus"`
		PaymentMethod        string      `json:"paymentMethod,omitempty"`
	} `json:"eventData"`
}

// Verify checks monnify-signature: hex HMAC-SHA512 of the RAW body bytes.
// It must run before parsing, and hmac.Equal compares in constant time so
// response timing can't leak how much of a forged signature was right.
func (w Webhook) Verify(body []byte, signature string) bool {
	got, err := hex.DecodeString(signature)
	if err != nil || len(got) == 0 {
		return false
	}
	m := hmac.New(sha512.New, w.Secret)
	m.Write(body)
	return hmac.Equal(got, m.Sum(nil))
}

// Parse accepts only a fully paid NGN payment into a reserved account.
// The amount goes json.Number -> string -> integer kobo: never a float.
func (w Webhook) Parse(body []byte) (app.PaymentEvent, error) {
	var e event
	if err := json.Unmarshal(body, &e); err != nil {
		return app.PaymentEvent{}, app.ErrBadPayload
	}
	d := e.EventData
	if e.EventType != "SUCCESSFUL_TRANSACTION" || d.Product.Type != "RESERVED_ACCOUNT" ||
		d.PaymentStatus != "PAID" || d.Currency != "NGN" {
		return app.PaymentEvent{}, app.ErrIgnoredEvent
	}
	kobo, err := money.ParseNaira(d.AmountPaid.String())
	if err != nil || d.TransactionReference == "" || d.Product.Reference == "" {
		return app.PaymentEvent{}, app.ErrBadPayload
	}
	paid, err := time.ParseInLocation(paidOnLayout, d.PaidOn, lagos)
	if err != nil {
		paid = time.Time{} // display only; the app falls back to "now"
	}
	return app.PaymentEvent{Provider: "monnify", AccountReference: d.Product.Reference,
		TransactionReference: d.TransactionReference, AmountKobo: kobo, PaidAt: paid}, nil
}

// Build writes a Monnify-shaped event and signs it, for the admin's
// simulated pay-in. It then goes through Verify and Parse like a real one.
func (w Webhook) Build(ev app.PaymentEvent) ([]byte, string, error) {
	var e event
	e.EventType = "SUCCESSFUL_TRANSACTION"
	e.EventData.Product.Reference = ev.AccountReference
	e.EventData.Product.Type = "RESERVED_ACCOUNT"
	e.EventData.TransactionReference = ev.TransactionReference
	e.EventData.PaymentReference = ev.TransactionReference
	e.EventData.PaidOn = ev.PaidAt.In(lagos).Format(paidOnLayout)
	e.EventData.PaymentDescription = "Simulated salary pay-in"
	e.EventData.AmountPaid = json.Number(money.KoboToDecimal(ev.AmountKobo))
	e.EventData.TotalPayable = e.EventData.AmountPaid
	e.EventData.Currency = "NGN"
	e.EventData.PaymentStatus = "PAID"
	e.EventData.PaymentMethod = "ACCOUNT_TRANSFER"
	body, err := json.Marshal(e)
	if err != nil {
		return nil, "", err
	}
	m := hmac.New(sha512.New, w.Secret)
	m.Write(body)
	return body, hex.EncodeToString(m.Sum(nil)), nil
}
