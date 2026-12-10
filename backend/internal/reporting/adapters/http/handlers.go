// Package reportinghttp serves the read-only views: for customers,
// transaction history and detail, receipts, statements and the dashboard
// (FR-21 to FR-23); for admins, platform figures, customers and salary
// payments (FR-29 to FR-31). Nothing here moves money.
package reportinghttp

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/pdf"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
)

type Handler struct {
	svc   *app.Service
	log   *slog.Logger
	audit AuditFunc
}

// AuditFunc records that an admin opened a customer's details (FR-29).
// main passes identity's audit log in, so reporting itself never writes.
type AuditFunc func(r *http.Request, adminID, userID uuid.UUID) error

func NewHandler(svc *app.Service, log *slog.Logger, audit AuditFunc) *Handler {
	return &Handler{svc: svc, log: log, audit: audit}
}

func (h *Handler) Mount(api chi.Router) {
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleCustomer))
		r.Get("/transactions", h.list)
		r.Get("/transactions/{id}", h.detail)
		r.Get("/transactions/{id}/receipt.pdf", h.receipt)
		r.Get("/statements", h.statement)
		r.Get("/dashboard", h.dashboard)
		r.Get("/dashboard/cash-flow", h.cashFlow)
		r.Get("/wallets/{id}/activity", h.walletActivity)
		r.Get("/beneficiaries/{id}/activity", h.beneficiaryActivity)
	})
	api.Group(func(r chi.Router) {
		r.Use(identityhttp.RequireRole(identitydomain.RoleAdmin))
		r.Get("/admin/stats", h.adminStats)
		r.Get("/admin/users", h.adminUsers)
		r.Get("/admin/users/{id}", h.adminUser)
		r.Get("/admin/users/{id}/transactions", h.adminTransactions)
		r.Get("/admin/salary-payments", h.adminSalaryPayments)
		r.Get("/admin/pay-ins", h.adminPayIns)
		r.Get("/admin/pay-ins/{id}", h.adminPayIn)
	})
}

func userID(r *http.Request) uuid.UUID {
	p, _ := identityhttp.PrincipalFrom(r.Context())
	return p.User.ID
}

const dateLayout = "2006-01-02"

// filter reads the list's query string. Dates are Lagos calendar days,
// both inclusive: to=2026-12-31 covers the whole of the 31st.
func filter(r *http.Request) (app.TxFilter, error) {
	q := r.URL.Query()
	f := app.TxFilter{Type: q.Get("type"), Status: q.Get("status"), Query: q.Get("q"), Cursor: q.Get("cursor")}
	bad := map[string]string{}
	switch q.Get("scope") {
	case "":
	case "wallets":
		f.WalletsOnly = true
	default:
		bad["scope"] = "Choose from the list"
	}
	for name, dst := range map[string]**uuid.UUID{"walletId": &f.WalletID, "beneficiaryId": &f.BeneficiaryID} {
		if v := q.Get(name); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				bad[name] = "Choose from the list"
				continue
			}
			*dst = &id
		}
	}
	if v := q.Get("from"); v != "" {
		t, err := time.ParseInLocation(dateLayout, v, app.Lagos)
		if err != nil {
			bad["from"] = "Enter the start date as YYYY-MM-DD"
		} else {
			f.From = &t
		}
	}
	if v := q.Get("to"); v != "" {
		t, err := time.ParseInLocation(dateLayout, v, app.Lagos)
		if err != nil {
			bad["to"] = "Enter the end date as YYYY-MM-DD"
		} else {
			next := t.AddDate(0, 0, 1)
			f.To = &next
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			bad["limit"] = "Ask for 1 to 100 transactions at a time"
		}
		f.Limit = n
	}
	if len(bad) > 0 {
		return f, app.ValidationError{Fields: bad}
	}
	return f, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	f, err := filter(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	page, err := h.svc.Transactions(r.Context(), userID(r), f)
	h.reply(w, r, page, err)
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, app.ErrNotFound
	}
	return id, nil
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	d, err := h.svc.Transaction(r.Context(), userID(r), id)
	h.reply(w, r, d, err)
}

func (h *Handler) receipt(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	d, err := h.svc.Receipt(r.Context(), userID(r), id)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	name, err := h.svc.CustomerName(r.Context(), userID(r))
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	b, err := pdf.Receipt(d, name)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	download(w, "application/pdf", "paysplit-receipt-"+safeName(d.Reference)+".pdf", b)
}

// statement defaults to the current Lagos month, as CSV.
func (h *Handler) statement(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := q.Get("format")
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "pdf" {
		h.reply(w, r, nil, app.ValidationError{Fields: map[string]string{"format": "Choose CSV or PDF"}})
		return
	}
	start, end := app.MonthOf(h.svc.Now())
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = start.Format(dateLayout)
	}
	if to == "" {
		to = end.AddDate(0, 0, -1).Format(dateLayout)
	}
	st, err := h.svc.Statement(r.Context(), userID(r), from, to)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	name := "paysplit-statement-" + st.From + "-to-" + st.To + "." + format
	if format == "pdf" {
		b, err := pdf.Statement(st)
		if err != nil {
			h.reply(w, r, nil, err)
			return
		}
		download(w, "application/pdf", name, b)
		return
	}
	setDownload(w, "text/csv; charset=utf-8", name)
	if err := app.WriteStatementCSV(w, st); err != nil {
		h.log.Error("statement csv", "err", err) // headers are sent; nothing else to do
	}
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Dashboard(r.Context(), userID(r))
	h.reply(w, r, d, err)
}

// cashFlow is the dashboard chart: ?months=1..12, default 9.
func (h *Handler) cashFlow(w http.ResponseWriter, r *http.Request) {
	n := 9
	if v := r.URL.Query().Get("months"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil {
			n = 0 // not a number: let the service reject it with its message
		}
	}
	flow, err := h.svc.CashFlow(r.Context(), userID(r), n)
	h.reply(w, r, map[string][]app.MonthFlow{"months": flow}, err)
}

func (h *Handler) walletActivity(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	v, err := h.svc.WalletActivity(r.Context(), userID(r), id)
	h.reply(w, r, v, err)
}

func (h *Handler) beneficiaryActivity(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	v, err := h.svc.BeneficiaryActivity(r.Context(), userID(r), id)
	h.reply(w, r, v, err)
}

// safeName keeps a file name to letters, digits, dot, dash and underscore.
var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeName(s string) string { return unsafeChars.ReplaceAllString(s, "-") }

// setDownload marks a response as a private file to save, never cached.
func setDownload(w http.ResponseWriter, contentType, name string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
}

func download(w http.ResponseWriter, contentType, name string, b []byte) {
	setDownload(w, contentType, name)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	var ve app.ValidationError
	switch {
	case err == nil:
		httpserver.WriteJSON(w, http.StatusOK, v)
	case errors.As(err, &ve):
		httpserver.WriteError(w, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", ve.Fields)
	case errors.Is(err, app.ErrNotFound):
		httpserver.WriteError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, app.ErrReceiptUnavailable):
		httpserver.WriteError(w, http.StatusConflict, "receipt_unavailable", "A receipt is available once the transaction succeeds.", nil)
	default:
		h.log.Error("request failed", "path", r.URL.Path, "err", err)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.", nil)
	}
}
