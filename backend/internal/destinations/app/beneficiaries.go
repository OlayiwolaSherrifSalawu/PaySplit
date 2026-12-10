package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/mask"
)

type BeneficiaryView struct {
	ID            uuid.UUID `json:"id"`
	BankCode      string    `json:"bankCode"`
	BankName      string    `json:"bankName"`
	AccountNumber string    `json:"accountNumber"`
	AccountName   string    `json:"accountName"`
	Nickname      string    `json:"nickname"` // the customer's own name for them; "" = use AccountName
	Category      string    `json:"category"`
	Narration     string    `json:"narration"`
	CreatedAt     time.Time `json:"createdAt"`
}

func beneficiaryView(b Beneficiary) BeneficiaryView {
	return BeneficiaryView{ID: b.ID, BankCode: b.BankCode, BankName: b.BankName, AccountNumber: b.AccountNumber,
		AccountName: b.AccountName, Nickname: b.Nickname, Category: b.Category, Narration: b.Narration, CreatedAt: b.CreatedAt}
}

// BeneficiaryInput is what the customer submits. There is no account name:
// the server looks it up from the bank.
type BeneficiaryInput struct {
	BankCode      string `json:"bankCode"`
	AccountNumber string `json:"accountNumber"`
	Nickname      string `json:"nickname"`
	Category      string `json:"category"`
	Narration     string `json:"narration"`
}

// beneficiaryDetails validates the editable fields (name, category,
// narration), shared by add and edit.
func beneficiaryDetails(rawNickname, rawCategory, rawNarration string) (nickname, category, narration string, fields map[string]string) {
	fields = map[string]string{}
	var ok bool
	if nickname, ok = domain.Text(rawNickname, domain.MaxNickname); !ok {
		fields["nickname"] = "Keep the name under 60 characters"
	}
	var err error
	if category, err = domain.Category(rawCategory, domain.BeneficiaryCategories); err != nil {
		fields["category"] = err.Error()
	}
	if narration, ok = domain.Text(rawNarration, domain.MaxNarration); !ok {
		fields["narration"] = "Keep the narration under 100 characters"
	}
	return nickname, category, narration, fields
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
func (s *Service) AddBeneficiary(ctx context.Context, userID uuid.UUID, in BeneficiaryInput) (BeneficiaryView, error) {
	nickname, category, narration, fields := beneficiaryDetails(in.Nickname, in.Category, in.Narration)
	if len(fields) > 0 {
		return BeneficiaryView{}, ValidationError{Fields: fields}
	}
	bank, num, name, err := s.lookup(ctx, in.BankCode, in.AccountNumber)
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
		b, err = tx.InsertBeneficiary(ctx, userID, Beneficiary{BankCode: bank.Code, BankName: bank.Name, AccountNumber: num, AccountName: name,
			Nickname: nickname, Category: category, Narration: narration})
		if err != nil {
			return err
		}
		return tx.Audit(ctx, userID, "beneficiary.added", b.ID, map[string]any{"bank": b.BankName, "account": mask.AccountNumber(b.AccountNumber)})
	})
	return beneficiaryView(b), err
}

// UpdateBeneficiary changes the customer's name for them, the category and
// the narration. Bank and account number can't change: a different account
// is a new beneficiary, so it always goes through the bank lookup (FR-12).
func (s *Service) UpdateBeneficiary(ctx context.Context, userID, id uuid.UUID, rawNickname, rawCategory, rawNarration string) (BeneficiaryView, error) {
	nickname, category, narration, fields := beneficiaryDetails(rawNickname, rawCategory, rawNarration)
	if len(fields) > 0 {
		return BeneficiaryView{}, ValidationError{Fields: fields}
	}
	var b Beneficiary
	err := s.Store.InTx(ctx, func(tx Tx) error {
		var err error
		if b, err = tx.UpdateBeneficiary(ctx, userID, id, nickname, category, narration); err != nil {
			return err
		}
		return tx.Audit(ctx, userID, "beneficiary.updated", id, nil)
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

// GetBeneficiary is one of the customer's saved beneficiaries.
func (s *Service) GetBeneficiary(ctx context.Context, userID, id uuid.UUID) (BeneficiaryView, error) {
	bs, err := s.ListBeneficiaries(ctx, userID)
	if err != nil {
		return BeneficiaryView{}, err
	}
	for _, b := range bs {
		if b.ID == id {
			return b, nil
		}
	}
	return BeneficiaryView{}, ErrNotFound
}

// DeleteBeneficiary takes the salary account lock first, like a split, so
// a split running now finishes before the beneficiary goes, and one after
// sees it removed and skips it.
func (s *Service) DeleteBeneficiary(ctx context.Context, userID, id uuid.UUID) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockSalary(ctx, userID); err != nil {
			return err
		}
		if err := tx.ArchiveBeneficiary(ctx, userID, id, s.Now()); err != nil {
			return err
		}
		return tx.Audit(ctx, userID, "beneficiary.removed", id, nil)
	})
}
