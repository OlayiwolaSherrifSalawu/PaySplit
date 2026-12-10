package reportinghttp

import (
	"net/http"
	"strconv"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
)

func (h *Handler) adminStats(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.AdminStats(r.Context())
	h.reply(w, r, v, err)
}

// page reads ?page=, which defaults to 1.
func page(r *http.Request, bad map[string]string) int {
	v := r.URL.Query().Get("page")
	if v == "" {
		return 1
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		bad["page"] = "Pages start at 1"
	}
	return n
}

func (h *Handler) adminUsers(w http.ResponseWriter, r *http.Request) {
	bad := map[string]string{}
	p := page(r, bad)
	if len(bad) > 0 {
		h.reply(w, r, nil, app.ValidationError{Fields: bad})
		return
	}
	v, err := h.svc.AdminUsers(r.Context(), app.UserFilter{Query: r.URL.Query().Get("q"), Kyc: r.URL.Query().Get("kyc"), Page: p})
	h.reply(w, r, v, err)
}

// adminTransactions is a customer's transaction list as they see it, with
// the same filters, read-only. The page around it already logged the view.
func (h *Handler) adminTransactions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	f, err := filter(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	page, err := h.svc.Transactions(r.Context(), id, f)
	h.reply(w, r, page, err)
}

// adminUser logs the view before answering: if it can't be logged, the
// details aren't shown (FR-29).
func (h *Handler) adminUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	v, err := h.svc.AdminUser(r.Context(), id)
	if err == nil {
		err = h.audit(r, userID(r), id)
	}
	h.reply(w, r, v, err)
}

// adminSalaryPayments reads ?q=&from=&to=&splitStatus=&page=. Dates are
// Lagos calendar days, both inclusive.
func (h *Handler) adminSalaryPayments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bad := map[string]string{}
	f := app.SalaryFilter{Query: q.Get("q"), SplitStatus: q.Get("splitStatus"), Page: page(r, bad)}
	if v := q.Get("from"); v != "" {
		if t, err := time.ParseInLocation(dateLayout, v, app.Lagos); err != nil {
			bad["from"] = "Enter the start date as YYYY-MM-DD"
		} else {
			f.From = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.ParseInLocation(dateLayout, v, app.Lagos); err != nil {
			bad["to"] = "Enter the end date as YYYY-MM-DD"
		} else {
			next := t.AddDate(0, 0, 1)
			f.To = &next
		}
	}
	if f.SplitStatus != "" && !app.ValidSplitStatus(f.SplitStatus) {
		bad["splitStatus"] = "Choose a split status from the list"
	}
	if len(bad) > 0 {
		h.reply(w, r, nil, app.ValidationError{Fields: bad})
		return
	}
	v, err := h.svc.AdminSalaryPayments(r.Context(), f)
	h.reply(w, r, v, err)
}

// recentPayIns is how many runs the admin home lists.
const recentPayIns = 20

func (h *Handler) adminPayIns(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.AdminPayIns(r.Context(), recentPayIns)
	h.reply(w, r, map[string]any{"runs": v}, err)
}

func (h *Handler) adminPayIn(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	v, err := h.svc.AdminPayIn(r.Context(), id)
	h.reply(w, r, v, err)
}
