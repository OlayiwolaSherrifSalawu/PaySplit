package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// WalletView is a wallet for the screen: kobo for logic, strings for display.
type WalletView struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	TargetKobo      *int64    `json:"targetKobo"`
	Target          string    `json:"target"` // "" when no target
	BalanceKobo     int64     `json:"balanceKobo"`
	Balance         string    `json:"balance"`
	ProgressPercent int       `json:"progressPercent"`
}

func view(w Wallet) WalletView {
	v := WalletView{ID: w.ID, Name: w.Name, TargetKobo: w.TargetKobo, BalanceKobo: w.BalanceKobo,
		Balance: money.FormatNaira(w.BalanceKobo), ProgressPercent: domain.Progress(w.BalanceKobo, w.TargetKobo)}
	if w.TargetKobo != nil {
		v.Target = money.FormatNaira(*w.TargetKobo)
	}
	return v
}

// walletInput validates a name and an optional target ("" = no target).
func walletInput(rawName, rawTarget string) (string, *int64, error) {
	fields := map[string]string{}
	name, err := domain.WalletName(rawName)
	if err != nil {
		fields["name"] = err.Error()
	}
	var target *int64
	if rawTarget != "" {
		kobo, err := money.ParseNaira(rawTarget)
		if err != nil {
			fields["target"] = "Enter a target like 500000 or 500000.50, or leave it empty"
		} else {
			target = &kobo
		}
	}
	if len(fields) > 0 {
		return "", nil, ValidationError{Fields: fields}
	}
	return name, target, nil
}

func (s *Service) ListWallets(ctx context.Context, userID uuid.UUID) ([]WalletView, error) {
	ws, err := s.Store.ListWallets(ctx, userID)
	out := make([]WalletView, 0, len(ws))
	for _, w := range ws {
		out = append(out, view(w))
	}
	return out, err
}

func (s *Service) CreateWallet(ctx context.Context, userID uuid.UUID, rawName, rawTarget string) (WalletView, error) {
	name, target, err := walletInput(rawName, rawTarget)
	if err != nil {
		return WalletView{}, err
	}
	var w Wallet
	err = s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockUser(ctx, userID); err != nil {
			return err
		}
		n, err := tx.CountWallets(ctx, userID)
		if err != nil {
			return err
		}
		if n >= MaxWallets {
			return invalid("name", "You can have up to 10 wallets. Archive one first.")
		}
		w, err = tx.InsertWallet(ctx, userID, name, target)
		return err
	})
	if errors.Is(err, ErrNameTaken) {
		return WalletView{}, invalid("name", "You already have a wallet with this name")
	}
	return view(w), err
}

func (s *Service) UpdateWallet(ctx context.Context, userID, id uuid.UUID, rawName, rawTarget string) (WalletView, error) {
	name, target, err := walletInput(rawName, rawTarget)
	if err != nil {
		return WalletView{}, err
	}
	var w Wallet
	err = s.Store.InTx(ctx, func(tx Tx) error {
		cur, err := tx.WalletForUpdate(ctx, userID, id)
		if err != nil {
			return err
		}
		w, err = tx.UpdateWallet(ctx, userID, id, name, target)
		w.BalanceKobo = cur.BalanceKobo
		return err
	})
	if errors.Is(err, ErrNameTaken) {
		return WalletView{}, invalid("name", "You already have a wallet with this name")
	}
	return view(w), err
}

// ArchiveWallet hides an empty wallet. One that still holds money can't be
// archived: the money would become invisible. A split pays wallets under
// the customer's salary account lock, so archiving takes that lock first
// (then the wallet row): a split can't land between check and archive, and
// a split that runs after sees the wallet archived and skips it.
func (s *Service) ArchiveWallet(ctx context.Context, userID, id uuid.UUID) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockSalary(ctx, userID); err != nil {
			return err
		}
		w, err := tx.WalletForUpdate(ctx, userID, id)
		if err != nil {
			return err
		}
		if w.BalanceKobo != 0 {
			return ErrWalletNotEmpty
		}
		return tx.ArchiveWallet(ctx, userID, id, s.Now())
	})
}

// Withdraw moves money from a wallet back to the salary account (FR-11).
// It takes the salary account lock and then the wallet row lock, the same
// order a split uses, so the two can't deadlock, and the balance check and
// the move happen under both locks, so concurrent withdrawals can't
// overdraw the wallet.
func (s *Service) Withdraw(ctx context.Context, userID, id uuid.UUID, rawAmount string) (WalletView, error) {
	amount, err := money.ParseNaira(rawAmount)
	if err != nil {
		return WalletView{}, invalid("amount", "Enter an amount in naira above 0, like 5000 or 5000.50")
	}
	var out Wallet
	err = s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockSalary(ctx, userID); err != nil {
			return err
		}
		w, err := tx.WalletForUpdate(ctx, userID, id)
		if err != nil {
			return err
		}
		if amount > w.BalanceKobo {
			return invalid("amount", "Your "+w.Name+" wallet holds ₦"+money.FormatNaira(w.BalanceKobo))
		}
		if err := tx.MoveToSalary(ctx, userID, id, amount); err != nil {
			return err
		}
		w.BalanceKobo -= amount
		out = w
		return nil
	})
	if err != nil {
		return WalletView{}, err
	}
	return view(out), nil
}
