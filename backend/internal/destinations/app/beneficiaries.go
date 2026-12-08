package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/domain"
)

type BeneficiaryView struct {
	ID            uuid.UUID `json:"id"`
	BankCode      string    `json:"bankCode"`
	BankName      string    `json:"bankName"`
	AccountNumber string    `json:"accountNumber"`
	AccountName   string    `json:"accountName"`
}

func beneficiaryView(b Beneficiary) BeneficiaryView {
	return BeneficiaryView{ID: b.ID, BankCode: b.BankCode, BankName: b.BankName, AccountNumber: b.AccountNumber, AccountName: b.AccountName}
}

func (s *Service) ListBanks(ctx context.Context) ([]Bank, error) { return s.Banks.Banks(ctx) }

// lookup validates the input and asks the bank whose account it is.
func (s *Service) lookup(ctx context.Context, bankCode, rawNumber string) (Bank, string, string, error) {
	number, err := domain.AccountNumber(rawNumber)
	if err != nil {
		return Bank{}, "", "", invalid("accountNumber", err.Error())
	}
	banks, err := s.Banks.Banks(ctx)
	if err != nil {
		return Bank{}, "", "", err
	}
	var bank Bank
	for _, b := range banks {
		if b.Code == bankCode {
			bank = b
		}
	}
	if bank.Code == "" {
		return Bank{}, "", "", invalid("bankCode", "Choose a bank from the list")
	}
	name, err := s.Banks.ResolveAccountName(ctx, bank.Code, number)
	if errors.Is(err, ErrAccountNotFound) {
		return Bank{}, "", "", invalid("accountNumber", "This bank has no account with that number")
	}
	return bank, number, name, err
}

// ResolveAccount shows the account holder's name before the customer saves it.
func (s *Service) ResolveAccount(ctx context.Context, bankCode, number string) (string, error) {
	_, _, name, err := s.lookup(ctx, bankCode, number)
	return name, err
}

// AddBeneficiary looks the name up again on the server: the name saved is
// the bank's answer, never a name sent by the browser.
func (s *Service) AddBeneficiary(ctx context.Context, userID uuid.UUID, bankCode, number string) (BeneficiaryView, error) {
	bank, num, name, err := s.lookup(ctx, bankCode, number)
	if err != nil {
		return BeneficiaryView{}, err
	}
	var b Beneficiary
	err = s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockUser(ctx, userID); err != nil {
			return err
		}
		n, err := tx.CountBeneficiaries(ctx, userID)
		if err != nil {
			return err
		}
		if n >= MaxBeneficiaries {
			return invalid("accountNumber", "You can save up to 20 beneficiaries. Remove one first.")
		}
		b, err = tx.InsertBeneficiary(ctx, userID, Beneficiary{BankCode: bank.Code, BankName: bank.Name, AccountNumber: num, AccountName: name})
		return err
	})
	return beneficiaryView(b), err
}

func (s *Service) ListBeneficiaries(ctx context.Context, userID uuid.UUID) ([]BeneficiaryView, error) {
	bs, err := s.Store.ListBeneficiaries(ctx, userID)
	out := make([]BeneficiaryView, 0, len(bs))
	for _, b := range bs {
		out = append(out, beneficiaryView(b))
	}
	return out, err
}

// DeleteBeneficiary takes the salary account lock first, like a split, so
// a split running now finishes before the beneficiary goes, and one after
// sees it removed and skips it.
func (s *Service) DeleteBeneficiary(ctx context.Context, userID, id uuid.UUID) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockSalary(ctx, userID); err != nil {
			return err
		}
		return tx.ArchiveBeneficiary(ctx, userID, id, s.Now())
	})
}
