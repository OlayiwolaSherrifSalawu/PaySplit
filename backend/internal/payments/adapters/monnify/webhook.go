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

// transferEvent is Monnify's disbursement webhook.
type transferEvent struct {
	EventType string `json:"eventType"`
	EventData struct {
		Amount                 json.Number `json:"amount"`
		Reference              string      `json:"reference"`
		TransactionReference   string      `json:"transactionReference"`
		TransactionDescription string      `json:"transactionDescription,omitempty"`
		Currency               string      `json:"currency"`
		Status                 string      `json:"status"`
	} `json:"eventData"`
}

var transferEvents = map[string]app.PayoutStatus{
	"SUCCESSFUL_DISBURSEMENT": app.PayoutSuccess,
	"FAILED_DISBURSEMENT":     app.PayoutFailed,
	"REVERSED_DISBURSEMENT":   app.PayoutReversed,
}

// ParseTransfer reads the outcome of one of our payouts. The event type
// decides the outcome; the amount is checked against our record later.
func (w Webhook) ParseTransfer(body []byte) (app.TransferEvent, error) {
	var e transferEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return app.TransferEvent{}, app.ErrBadPayload
	}
	status, ok := transferEvents[e.EventType]
	if !ok {
		return app.TransferEvent{}, app.ErrIgnoredEvent
	}
	d := e.EventData
	kobo, err := money.ParseNaira(d.Amount.String())
	if err != nil || d.Reference == "" {
		return app.TransferEvent{}, app.ErrBadPayload
	}
	return app.TransferEvent{Reference: d.Reference, ProviderReference: d.TransactionReference, AmountKobo: kobo,
		Status: status, Reason: d.TransactionDescription}, nil
}

// BuildTransfer writes and signs a disbursement event (simulated payouts).
func (w Webhook) BuildTransfer(ev app.TransferEvent) ([]byte, string, error) {
	var e transferEvent
	for name, s := range transferEvents {
		if s == ev.Status {
			e.EventType = name
		}
	}
	e.EventData.Amount = json.Number(money.KoboToDecimal(ev.AmountKobo))
	e.EventData.Reference = ev.Reference
	e.EventData.TransactionReference = ev.ProviderReference
	e.EventData.TransactionDescription = ev.Reason
	e.EventData.Currency = "NGN"
	e.EventData.Status = map[app.PayoutStatus]string{app.PayoutSuccess: "SUCCESS", app.PayoutFailed: "FAILED", app.PayoutReversed: "REVERSED"}[ev.Status]
	body, err := json.Marshal(e)
	if err != nil {
		return nil, "", err
	}
	return body, w.sign(body), nil
}

func (w Webhook) sign(body []byte) string {
	m := hmac.New(sha512.New, w.Secret)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}
