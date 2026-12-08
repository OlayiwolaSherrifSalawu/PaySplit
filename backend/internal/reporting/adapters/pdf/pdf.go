// Package pdf renders statements and receipts as PDF (FR-23) with fpdf's
// built-in Helvetica. Those core fonts have no ₦ glyph, so amounts read
// "NGN 30,000.00"; text is converted from UTF-8 to cp1252, which keeps
// characters like "·".
package pdf

import (
	"bytes"
	"strconv"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// compress is switched off by tests so they can read the text.
var compress = true

// now stamps "Generated …"; a var so it's one place to change.
var now = time.Now

func ngn(kobo int64) string { return "NGN " + money.FormatNaira(kobo) }

type doc struct {
	*fpdf.Fpdf
	tr func(string) string
}

func newDoc(title string) doc {
	f := fpdf.New("P", "mm", "A4", "")
	f.SetCompression(compress)
	f.SetTitle(title, true)
	f.SetAuthor("PaySplit", true)
	f.SetMargins(10, 12, 10)
	f.SetAutoPageBreak(true, 15)
	f.AliasNbPages("")
	d := doc{Fpdf: f, tr: f.UnicodeTranslatorFromDescriptor("")}
	f.SetFooterFunc(func() {
		f.SetY(-12)
		f.SetFont("Helvetica", "", 8)
		f.SetTextColor(100, 116, 139)
		f.CellFormat(0, 5, d.tr("PaySplit · page ")+strconv.Itoa(f.PageNo())+" of {nb}", "", 0, "C", false, 0, "")
	})
	f.AddPage()
	return d
}

// text writes one cell of translated text, cut with "..." to fit its width.
func (d doc) text(w, h float64, s, border string, ln int, align string, fill bool) {
	s = d.tr(s)
	if w > 0 {
		for d.GetStringWidth(s) > w-2 && len(s) > 3 {
			s = s[:len(s)-4] + "..."
		}
	}
	d.CellFormat(w, h, s, border, ln, align, fill, 0, "")
}

func (d doc) bytes() ([]byte, error) {
	var b bytes.Buffer
	if err := d.Output(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Statement is an A4 table of every line, with the period's totals on top.
func Statement(st app.Statement) ([]byte, error) {
	d := newDoc("PaySplit statement " + st.From + " to " + st.To)
	d.SetFont("Helvetica", "B", 16)
	d.text(0, 8, "PaySplit statement", "", 1, "L", false)
	d.SetFont("Helvetica", "", 10)
	d.text(0, 5, st.Customer, "", 1, "L", false)
	d.text(0, 5, "Period: "+st.From+" to "+st.To+" (Lagos time)", "", 1, "L", false)
	d.SetTextColor(100, 116, 139)
	d.text(0, 5, "Generated "+now().In(app.Lagos).Format("2 Jan 2006 15:04")+" WAT", "", 1, "L", false)
	d.SetTextColor(0, 0, 0)
	d.Ln(3)

	// Totals box.
	d.SetFillColor(241, 245, 249)
	for _, row := range [][2]string{
		{"Opening balance", ngn(st.OpeningKobo)},
		{"Money in", ngn(st.InKobo)},
		{"Money out", ngn(st.OutKobo)},
		{"Closing balance", ngn(st.ClosingKobo)},
	} {
		d.SetFont("Helvetica", "", 10)
		d.text(60, 6, row[0], "", 0, "L", true)
		d.SetFont("Helvetica", "B", 10)
		d.text(50, 6, row[1], "", 1, "R", true)
	}
	d.Ln(4)

	widths := []float64{24, 38, 30, 52, 23, 23}
	head := []string{"Date", "Reference", "Account", "Description", "Money in", "Money out"}
	header := func() {
		d.SetFont("Helvetica", "B", 8)
		d.SetFillColor(226, 232, 240)
		for i, h := range head {
			align := "L"
			if i >= 4 {
				align = "R"
			}
			d.text(widths[i], 6, h, "B", 0, align, true)
		}
		d.Ln(-1)
		d.SetFont("Helvetica", "", 8)
	}
	header()
	if len(st.Lines) == 0 {
		d.text(0, 6, "No money moved in this period.", "", 1, "L", false)
	}
	for _, l := range st.Lines {
		if d.GetY() > 270 {
			d.AddPage()
			header()
		}
		in, out := "", ""
		if l.InKobo > 0 {
			in = money.FormatNaira(l.InKobo)
		}
		if l.OutKobo > 0 {
			out = money.FormatNaira(l.OutKobo)
		}
		cells := []string{l.Date.In(app.Lagos).Format("02 Jan 15:04"), l.Reference, l.Account, l.Description, in, out}
		for i, c := range cells {
			align := "L"
			if i >= 4 {
				align = "R"
			}
			d.text(widths[i], 5, c, "", 0, align, false)
		}
		d.Ln(-1)
	}
	return d.bytes()
}

// Receipt is one successful transaction on one page.
func Receipt(t app.TxDetail, customer string) ([]byte, error) {
	d := newDoc("PaySplit receipt " + t.Reference)
	d.SetFont("Helvetica", "B", 16)
	d.text(0, 8, "PaySplit receipt", "", 1, "L", false)
	d.SetFont("Helvetica", "", 10)
	d.text(0, 5, customer, "", 1, "L", false)
	d.Ln(4)
	d.SetFont("Helvetica", "B", 20)
	d.text(0, 10, ngn(t.AmountKobo), "", 1, "L", false)
	d.Ln(2)
	rows := [][2]string{
		{"Reference", t.Reference},
		{"Date", t.CreatedAt.In(app.Lagos).Format("2 Jan 2006 15:04") + " WAT"},
		{"Type", typeLabel(t.Type)},
		{"From", t.Source},
		{"To", t.Destination},
		{"Status", "Successful"},
	}
	if t.ProviderReference != "" {
		rows = append(rows, [2]string{"Provider reference", t.ProviderReference})
	}
	for _, r := range rows {
		d.SetFont("Helvetica", "", 10)
		d.SetTextColor(100, 116, 139)
		d.text(45, 7, r[0], "", 0, "L", false)
		d.SetTextColor(0, 0, 0)
		d.text(0, 7, r[1], "", 1, "L", false)
	}
	d.Ln(3)
	d.SetFont("Helvetica", "", 10)
	d.text(0, 6, "Fee: "+ngn(t.FeeKobo), "", 1, "L", false)
	d.SetTextColor(100, 116, 139)
	d.SetFont("Helvetica", "", 8)
	d.text(0, 5, "Generated "+now().In(app.Lagos).Format("2 Jan 2006 15:04")+" WAT", "", 1, "L", false)
	return d.bytes()
}

func typeLabel(t string) string {
	switch t {
	case app.TypeSalary:
		return "Salary received"
	case app.TypeWalletAllocation:
		return "Wallet allocation"
	case app.TypeTransfer:
		return "Transfer to beneficiary"
	case app.TypeRefund:
		return "Refund of a failed transfer"
	case app.TypeReversal:
		return "Reversal of a returned transfer"
	case app.TypeWithdrawal:
		return "Wallet to salary"
	}
	return t
}
