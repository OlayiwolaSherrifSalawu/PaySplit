package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// WalletActivity is a wallet's lifetime totals (FR-10). Allocated minus
// moved back is the wallet's balance.
type WalletActivity struct {
	AllocatedKobo int64  `json:"allocatedKobo"`
	Allocated     string `json:"allocated"`
	MovedBackKobo int64  `json:"movedBackKobo"`
	MovedBack     string `json:"movedBack"`
}

// BeneficiaryActivity is what has reached a beneficiary and what is still
// on its way (FR-13). Failed and reversed transfers came back, so they
// count in neither.
type BeneficiaryActivity struct {
	SentKobo    int64  `json:"sentKobo"`
	Sent        string `json:"sent"`
	PendingKobo int64  `json:"pendingKobo"`
	Pending     string `json:"pending"`
}

func (s *Service) WalletActivity(ctx context.Context, userID, walletID uuid.UUID) (WalletActivity, error) {
	allocated, movedBack, err := s.Store.WalletActivity(ctx, userID, walletID)
	if err != nil {
		return WalletActivity{}, err
	}
	return WalletActivity{AllocatedKobo: allocated, Allocated: money.FormatNaira(allocated),
		MovedBackKobo: movedBack, MovedBack: money.FormatNaira(movedBack)}, nil
}

func (s *Service) BeneficiaryActivity(ctx context.Context, userID, beneficiaryID uuid.UUID) (BeneficiaryActivity, error) {
	sent, pending, err := s.Store.BeneficiaryActivity(ctx, userID, beneficiaryID)
	if err != nil {
		return BeneficiaryActivity{}, err
	}
	return BeneficiaryActivity{SentKobo: sent, Sent: money.FormatNaira(sent), PendingKobo: pending, Pending: money.FormatNaira(pending)}, nil
}
