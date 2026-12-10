package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/domain"
)

type Service struct {
	Store    Store
	Provider AccountProvider
	Codec    WebhookCodec
	SealKey  []byte // opens the sealed BVN/NIN in provision jobs (the KYC ID key)
	Now      func() time.Time

	// Payouts sends transfers. SimulatePayouts (PAYOUTS_SIMULATED) delivers
	// each outcome as a signed webhook to ourselves instead of waiting for
	// the provider: the Monnify sandbox wants an OTP for every transfer.
	Payouts         PayoutProvider
	SimulatePayouts bool
	// RealMoneyOut is set when payouts are real Monnify disbursements. The
	// admin's simulated pay-in is then refused: its credit isn't backed by
	// money in the wallet, and the split would send it out for real.
	RealMoneyOut bool
}

func NewService(store Store, provider AccountProvider, codec WebhookCodec, sealKey []byte, now func() time.Time) *Service {
	return &Service{Store: store, Provider: provider, Codec: codec, SealKey: sealKey, Now: now}
}

// SalaryView is the expected salary day and the next date it falls on. The
// date is an estimate for display: nothing is triggered by it (FR-08).
type SalaryView struct {
	Day              int    `json:"day"`
	NextExpectedDate string `json:"nextExpectedDate"` // YYYY-MM-DD, Lagos; "" when unset
	// Awaiting: this cycle's expected date has passed with no salary since
	// it (FR-21). AwaitingDate is that date, for "expected … hasn't arrived".
	Awaiting     bool   `json:"awaiting"`
	AwaitingDate string `json:"awaitingDate,omitempty"`
}

func (s *Service) view(ctx context.Context, userID uuid.UUID, day int) (SalaryView, error) {
	now := s.Now()
	v := SalaryView{Day: day, NextExpectedDate: domain.NextExpectedDate(day, now).Format("2006-01-02")}
	recent, err := s.Store.RecentSalaryPayments(ctx, userID, 1)
	if err != nil {
		return SalaryView{}, err
	}
	var last *time.Time
	if len(recent) > 0 {
		last = &recent[0].PaidAt
	}
	if domain.Awaiting(day, now, last) {
		v.Awaiting, v.AwaitingDate = true, domain.CycleDate(day, now).Format("2006-01-02")
	}
	return v, nil
}

func (s *Service) GetSalarySchedule(ctx context.Context, userID uuid.UUID) (SalaryView, error) {
	day, err := s.Store.SalaryDay(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return SalaryView{}, nil
	}
	if err != nil {
		return SalaryView{}, err
	}
	return s.view(ctx, userID, day)
}

func (s *Service) SetSalaryDay(ctx context.Context, userID uuid.UUID, day int) (SalaryView, error) {
	if err := domain.ValidateSalaryDay(day); err != nil {
		return SalaryView{}, ValidationError{Fields: map[string]string{"day": err.Error()}}
	}
	if err := s.Store.SetSalaryDay(ctx, userID, day, s.Now()); err != nil {
		return SalaryView{}, err
	}
	return s.view(ctx, userID, day)
}
