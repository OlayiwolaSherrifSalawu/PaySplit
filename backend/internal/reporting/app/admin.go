package app

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/mask"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// The admin read side (FR-29 to FR-31). Admins see customers' money and
// identity status but never a full account number, and nothing here
// changes anything.

// AdminPageSize is how many rows an admin list returns at a time.
const AdminPageSize = 25

// StatsView is the admin home's figures (FR-30). Customers only.
type StatsView struct {
	TotalUsers         int    `json:"totalUsers"`
	VerifiedUsers      int    `json:"verifiedUsers"`
	UnverifiedUsers    int    `json:"unverifiedUsers"`
	PendingUsers       int    `json:"pendingUsers"`   // started verification, not finished (part of unverified)
	SalaryPaidKobo     int64  `json:"salaryPaidKobo"` // every salary payment, test pay-ins included
	SalaryPaid         string `json:"salaryPaid"`
	TestSalaryPaidKobo int64  `json:"testSalaryPaidKobo"` // the admin's simulated pay-ins (FR-32)
	TestSalaryPaid     string `json:"testSalaryPaid"`
}

// AdminUserRow is one customer in the admin list. Eligible means a salary
// pay-in can be simulated for them (FR-32): verified and with a salary
// account.
type AdminUserRow struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	KycStatus        string    `json:"kycStatus"`
	Closed           bool      `json:"closed"` // the customer closed the account (FR-25)
	Eligible         bool      `json:"eligible"`
	IneligibleReason string    `json:"ineligibleReason"`
	CreatedAt        time.Time `json:"createdAt"`
	// From the KYC case, empty until the customer gets that far.
	Country string `json:"country"` // ISO code, e.g. NG
	IDType  string `json:"idType"`  // bvn or nin
	// SalaryAccount is nil until it is provisioned.
	SalaryAccount *MaskedAccount `json:"salaryAccount"`
	TotalPaidKobo int64          `json:"totalPaidKobo"` // every salary payment, test pay-ins included
	TotalPaid     string         `json:"totalPaid"`
	SalaryDay     int            `json:"salaryDay"` // expected payday, 0 when not set
	// LastSalary is the most recent salary payment ("" when none):
	// PaySplit stores no expected salary amount.
	LastSalaryKobo int64  `json:"lastSalaryKobo"`
	LastSalary     string `json:"lastSalary"`
	PaidThisMonth  bool   `json:"paidThisMonth"` // a salary arrived in the current Lagos month
}

// UserFilter narrows the admin's customer list. Kyc is "", "verified" or
// "unverified"; Page counts from 1 (0 means 1).
type UserFilter struct {
	Query string
	Kyc   string
	Page  int
}

type UserPage struct {
	Items []AdminUserRow `json:"items"`
	Page  int            `json:"page"`
	Pages int            `json:"pages"`
	Total int            `json:"total"`
}

// MaskedAccount is a salary account with the number masked.
type MaskedAccount struct {
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
}

type AdminUserView struct {
	AdminUserRow
	Phone string `json:"phone"`
	// IDLast4 is all PaySplit keeps of the BVN or NIN.
	IDLast4          string      `json:"idLast4"`
	IdentityPassedAt *time.Time  `json:"identityPassedAt"`
	SelfiePassedAt   *time.Time  `json:"selfiePassedAt"`
	BalanceKobo      int64       `json:"balanceKobo"` // the salary account's unallocated money
	Balance          string      `json:"balance"`
	Payments         []SalaryRow `json:"payments"` // the most recent
}

// SalaryRow is one salary payment. SplitStatus is its automatic split's
// status (successful, partial, pending, failed) or not_split.
type SalaryRow struct {
	ID                uuid.UUID `json:"id"`
	UserID            uuid.UUID `json:"userId"`
	Customer          string    `json:"customer"`
	Email             string    `json:"email"`
	AmountKobo        int64     `json:"amountKobo"`
	Amount            string    `json:"amount"`
	ProviderReference string    `json:"providerReference"`
	PaidAt            time.Time `json:"paidAt"`
	SplitStatus       string    `json:"splitStatus"`
	Test              bool      `json:"test"` // an admin's simulated pay-in (FR-32)
}

type SalaryPage struct {
	Items []SalaryRow `json:"items"`
	Page  int         `json:"page"`
	Pages int         `json:"pages"`
	Total int         `json:"total"`
}

// SalaryFilter narrows the platform's salary payments (FR-31). From is
// inclusive and To exclusive; Page counts from 1 (0 means 1).
type SalaryFilter struct {
	Query       string
	From, To    *time.Time
	SplitStatus string
	Page        int
}

var splitStatuses = map[string]bool{"successful": true, "partial": true, "pending": true, "failed": true, "not_split": true}

// ValidSplitStatus reports whether s is a split status an admin can filter by.
func ValidSplitStatus(s string) bool { return splitStatuses[s] }

// Records the store returns.
type (
	StatsRecord struct {
		Total, Verified      int
		Pending              int
		SalaryPaid, TestPaid int64
	}
	UserRecord struct {
		ID                                      uuid.UUID
		Name, Email, KycStatus, Country, IDType string
		BankName, AccountNumber                 string
		HasAccount, Closed, PaidThisMonth       bool
		SalaryDay                               int
		TotalPaid, LastSalary                   int64
		CreatedAt                               time.Time
	}
	UserDetailRecord struct {
		UserRecord
		Phone, AccountName, IDLast4      string
		IdentityPassedAt, SelfiePassedAt *time.Time
		Balance                          int64
	}
	SalaryRecord struct {
		ID, UserID                                      uuid.UUID
		Customer, Email, ProviderReference, SplitStatus string
		AmountKobo                                      int64
		PaidAt                                          time.Time
	}
	// SalaryQuery is a SalaryFilter checked and ready for the store.
	SalaryQuery struct {
		UserID      *uuid.UUID
		Query       string
		From, To    *time.Time
		SplitStatus string
		Offset      int
	}
)

func (s *Service) AdminStats(ctx context.Context) (StatsView, error) {
	r, err := s.Store.AdminStats(ctx)
	if err != nil {
		return StatsView{}, err
	}
	return StatsView{TotalUsers: r.Total, VerifiedUsers: r.Verified, UnverifiedUsers: r.Total - r.Verified, PendingUsers: r.Pending,
		SalaryPaidKobo: r.SalaryPaid, SalaryPaid: money.FormatNaira(r.SalaryPaid),
		TestSalaryPaidKobo: r.TestPaid, TestSalaryPaid: money.FormatNaira(r.TestPaid)}, nil
}

// AdminUsers lists customers, newest first, searched by email or name and
// narrowed by verification.
func (s *Service) AdminUsers(ctx context.Context, f UserFilter) (UserPage, error) {
	if f.Page < 0 {
		return UserPage{}, invalid("page", "Pages start at 1")
	}
	var verified *bool
	switch f.Kyc {
	case "":
	case "verified", "unverified":
		v := f.Kyc == "verified"
		verified = &v
	default:
		return UserPage{}, invalid("kyc", "Choose verified or unverified")
	}
	page := max(f.Page, 1)
	rows, total, err := s.Store.AdminUsers(ctx, strings.TrimSpace(f.Query), verified, (page-1)*AdminPageSize)
	if err != nil {
		return UserPage{}, err
	}
	out := UserPage{Items: make([]AdminUserRow, 0, len(rows)), Page: page, Pages: pages(total), Total: total}
	for _, r := range rows {
		out.Items = append(out.Items, userRow(r))
	}
	return out, nil
}

// AdminUser is one customer's details; ErrNotFound for anyone who isn't a
// customer.
func (s *Service) AdminUser(ctx context.Context, id uuid.UUID) (AdminUserView, error) {
	r, err := s.Store.AdminUser(ctx, id)
	if err != nil {
		return AdminUserView{}, err
	}
	payments, err := s.salaryPage(ctx, SalaryQuery{UserID: &id}, 1)
	if err != nil {
		return AdminUserView{}, err
	}
	v := AdminUserView{AdminUserRow: userRow(r.UserRecord), Phone: r.Phone, IDLast4: r.IDLast4,
		IdentityPassedAt: r.IdentityPassedAt, SelfiePassedAt: r.SelfiePassedAt,
		BalanceKobo: r.Balance, Balance: money.FormatNaira(r.Balance), Payments: payments.Items}
	if v.SalaryAccount != nil {
		v.SalaryAccount.AccountName = r.AccountName
	}
	return v, nil
}

// AdminSalaryPayments lists every salary payment on the platform (FR-31).
func (s *Service) AdminSalaryPayments(ctx context.Context, f SalaryFilter) (SalaryPage, error) {
	if f.SplitStatus != "" && !splitStatuses[f.SplitStatus] {
		return SalaryPage{}, invalid("splitStatus", "Choose a split status from the list")
	}
	if f.Page < 0 {
		return SalaryPage{}, invalid("page", "Pages start at 1")
	}
	page := max(f.Page, 1)
	return s.salaryPage(ctx, SalaryQuery{Query: strings.TrimSpace(f.Query), From: f.From, To: f.To, SplitStatus: f.SplitStatus}, page)
}

func (s *Service) salaryPage(ctx context.Context, q SalaryQuery, page int) (SalaryPage, error) {
	q.Offset = (page - 1) * AdminPageSize
	rows, total, err := s.Store.AdminSalaryPayments(ctx, q)
	if err != nil {
		return SalaryPage{}, err
	}
	out := SalaryPage{Items: make([]SalaryRow, 0, len(rows)), Page: page, Pages: pages(total), Total: total}
	for _, r := range rows {
		out.Items = append(out.Items, SalaryRow{ID: r.ID, UserID: r.UserID, Customer: r.Customer, Email: r.Email,
			AmountKobo: r.AmountKobo, Amount: money.FormatNaira(r.AmountKobo), ProviderReference: r.ProviderReference,
			PaidAt: r.PaidAt, SplitStatus: r.SplitStatus, Test: strings.HasPrefix(r.ProviderReference, "SIM-")})
	}
	return out, nil
}

func userRow(r UserRecord) AdminUserRow {
	row := AdminUserRow{ID: r.ID, Name: r.Name, Email: r.Email, KycStatus: r.KycStatus, Closed: r.Closed, CreatedAt: r.CreatedAt,
		Country: r.Country, IDType: r.IDType, TotalPaidKobo: r.TotalPaid, TotalPaid: money.FormatNaira(r.TotalPaid),
		SalaryDay: r.SalaryDay, LastSalaryKobo: r.LastSalary, PaidThisMonth: r.PaidThisMonth}
	if r.LastSalary > 0 {
		row.LastSalary = money.FormatNaira(r.LastSalary)
	}
	if r.HasAccount {
		row.SalaryAccount = &MaskedAccount{BankName: r.BankName, AccountNumber: mask.AccountNumber(r.AccountNumber)}
	}
	switch {
	case r.Closed:
		row.IneligibleReason = "Account closed"
	case r.KycStatus != "approved":
		row.IneligibleReason = "Identity verification not finished"
	case !r.HasAccount:
		row.IneligibleReason = "Salary account is still being set up"
	default:
		row.Eligible = true
	}
	return row
}

// pages is how many pages total rows fill; an empty list is still 1 page.
func pages(total int) int {
	return max(1, (total+AdminPageSize-1)/AdminPageSize)
}
