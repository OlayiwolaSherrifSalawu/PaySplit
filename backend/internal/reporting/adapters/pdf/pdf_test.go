package pdf

import (
	"bytes"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
)

func TestStatementPDF(t *testing.T) {
	compress = false // readable text, so the test can look inside
	defer func() { compress = true }()
	st := app.Statement{Customer: "Ada Obi", From: "2026-12-01", To: "2026-12-31", OpeningKobo: 0, InKobo: 10000000, ClosingKobo: 10000000,
		Lines: []app.StatementLine{{Date: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), Reference: "salary:x", Account: "Salary account",
			Description: "Salary received", InKobo: 10000000}}}
	b, err := Statement(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"%PDF", "NGN 100,000.00", "Closing balance", "Ada Obi"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("statement PDF lacks %q", want)
		}
	}
}

func TestReceiptPDF(t *testing.T) {
	compress = false
	defer func() { compress = true }()
	d := app.TxDetail{TxView: app.TxView{Reference: "PS-abc", Type: app.TypeTransfer, Source: "Salary account",
		Destination: "Ahamad Musa · Access Bank · ****7890", AmountKobo: 1000000, Amount: "10,000.00", Status: app.StatusSuccessful,
		CreatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}, ProviderReference: "MFDS-1", Fee: "0.00"}
	b, err := Receipt(d, "Ada Obi")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"%PDF", "PaySplit receipt", "PS-abc", "NGN 10,000.00", "Fee: NGN 0.00", "MFDS-1"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("receipt PDF lacks %q", want)
		}
	}
}
