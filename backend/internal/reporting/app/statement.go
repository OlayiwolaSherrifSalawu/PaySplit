package app

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// Lagos is West Africa Time. Nigeria has no daylight saving, so a fixed
// UTC+1 zone is exact and needs no zone database.
var Lagos = time.FixedZone("WAT", 60*60)

const (
	dateLayout   = "2006-01-02"
	maxSpanDays  = 366
	csvTimestamp = "2006-01-02 15:04"
)

var ErrReceiptUnavailable = errors.New("reporting: receipt only for successful transactions")

// StatementLine is one posting on one of the customer's accounts.
type StatementLine struct {
	Date        time.Time
	Reference   string
	Account     string // "Salary account" | "Wallet: Rent"
	Description string
	InKobo      int64
	OutKobo     int64
}

// Statement is the customer's money (salary account plus wallets) over a
// period (FR-23). Money that left for a beneficiary is "out"; moves between
// their own accounts show as one line out and one line in.
type Statement struct {
	Customer    string
	From, To    string // "2026-12-01", inclusive, Lagos
	OpeningKobo int64
	InKobo      int64
	OutKobo     int64
	ClosingKobo int64
	Lines       []StatementLine
}

// Reconciles checks the statement's arithmetic: the totals are the sums of
// the lines, and opening + in − out is the closing balance.
func (st Statement) Reconciles() bool {
	var in, out int64
	for _, l := range st.Lines {
		in += l.InKobo
		out += l.OutKobo
	}
	return in == st.InKobo && out == st.OutKobo && st.OpeningKobo+st.InKobo-st.OutKobo == st.ClosingKobo
}

// Statement takes Lagos calendar dates, both inclusive.
func (s *Service) Statement(ctx context.Context, userID uuid.UUID, from, to string) (Statement, error) {
	f, err := time.ParseInLocation(dateLayout, from, Lagos)
	if err != nil {
		return Statement{}, invalid("from", "Enter the start date as YYYY-MM-DD")
	}
	t, err := time.ParseInLocation(dateLayout, to, Lagos)
	if err != nil {
		return Statement{}, invalid("to", "Enter the end date as YYYY-MM-DD")
	}
	if t.Before(f) {
		return Statement{}, invalid("to", "The end date must be on or after the start date")
	}
	if t.Sub(f) > maxSpanDays*24*time.Hour {
		return Statement{}, invalid("to", "A statement can cover up to 366 days")
	}
	return s.StatementBetween(ctx, userID, f, t.AddDate(0, 0, 1))
}

// StatementBetween covers the instants [from, to).
func (s *Service) StatementBetween(ctx context.Context, userID uuid.UUID, from, to time.Time) (Statement, error) {
	name, err := s.Store.CustomerName(ctx, userID)
	if err != nil {
		return Statement{}, err
	}
	opening, lines, err := s.Store.StatementData(ctx, userID, from, to)
	if err != nil {
		return Statement{}, err
	}
	st := Statement{Customer: name, From: from.In(Lagos).Format(dateLayout), To: to.Add(-time.Nanosecond).In(Lagos).Format(dateLayout),
		OpeningKobo: opening, Lines: lines}
	for _, l := range lines {
		st.InKobo += l.InKobo
		st.OutKobo += l.OutKobo
	}
	st.ClosingKobo = st.OpeningKobo + st.InKobo - st.OutKobo
	return st, nil
}

// CustomerName is the name printed on statements and receipts.
func (s *Service) CustomerName(ctx context.Context, userID uuid.UUID) (string, error) {
	return s.Store.CustomerName(ctx, userID)
}

// Receipt is a transaction's detail, only once it has succeeded: a receipt
// for money that may still fail would be a promise we can't keep.
func (s *Service) Receipt(ctx context.Context, userID, id uuid.UUID) (TxDetail, error) {
	d, err := s.Transaction(ctx, userID, id)
	if err != nil {
		return TxDetail{}, err
	}
	if !d.ReceiptAvailable {
		return TxDetail{}, ErrReceiptUnavailable
	}
	return d, nil
}

// WriteStatementCSV writes the statement as CSV: a header, the opening
// balance, one row per line, and the closing balance. Amounts are plain
// decimals (30000.00) so spreadsheets read them as numbers; balances go in
// the "Money in" column.
func WriteStatementCSV(w io.Writer, st Statement) error {
	c := csv.NewWriter(w)
	rows := [][]string{
		{"Date", "Reference", "Account", "Description", "Money in", "Money out"},
		{st.From, "", "", "Opening balance", money.KoboToDecimal(st.OpeningKobo), ""},
	}
	for _, l := range st.Lines {
		rows = append(rows, []string{l.Date.In(Lagos).Format(csvTimestamp), cell(l.Reference), cell(l.Account),
			cell(l.Description), amount(l.InKobo), amount(l.OutKobo)})
	}
	rows = append(rows, []string{st.To, "", "", "Closing balance", money.KoboToDecimal(st.ClosingKobo), ""})
	if err := c.WriteAll(rows); err != nil {
		return err
	}
	return c.Error()
}

func amount(kobo int64) string {
	if kobo == 0 {
		return ""
	}
	return money.KoboToDecimal(kobo)
}

// cell stops CSV injection: a spreadsheet runs a cell that starts with
// = + - @ (or a tab or carriage return) as a formula, so customer text
// like a wallet name gets a leading ' that makes it plain text.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
