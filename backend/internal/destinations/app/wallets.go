package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// WalletView is a wallet for the screen: kobo for logic, strings for display.
type WalletView struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	Description     string    `json:"description"`
	TargetKobo      *int64    `json:"targetKobo"`
	Target          string    `json:"target"` // "" when no target
	BalanceKobo     int64     `json:"balanceKobo"`
	Balance         string    `json:"balance"`
	ProgressPercent int       `json:"progressPercent"`
	CreatedAt       time.Time `json:"createdAt"`
}

func view(w Wallet) WalletView {
	v := WalletView{ID: w.ID, Name: w.Name, Category: w.Category, Description: w.Description, TargetKobo: w.TargetKobo, BalanceKobo: w.BalanceKobo,
		Balance: money.FormatNaira(w.BalanceKobo), ProgressPercent: domain.Progress(w.BalanceKobo, w.TargetKobo), CreatedAt: w.CreatedAt}
	if w.TargetKobo != nil {
		v.Target = money.FormatNaira(*w.TargetKobo)
	}
	return v
}

// WalletInput is what the customer submits. Target is naira ("" = none);
// Description is optional.
type WalletInput struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Target      string `json:"target"`
	Description string `json:"description"`
}

// walletInput validates the form and returns the wallet to save.
func walletInput(in WalletInput) (Wallet, error) {
	fields := map[string]string{}
	name, err := domain.WalletName(in.Name)
	if err != nil {
		fields["name"] = err.Error()
	}
	category, err := domain.Category(in.Category, domain.WalletCategories)
	if err != nil {
		fields["category"] = err.Error()
	}
	description, ok := domain.Text(in.Description, domain.MaxWalletDescription)
	if !ok {
		fields["description"] = "Keep the description under 200 characters"
	}
	var target *int64
	if in.Target != "" {
		kobo, err := money.ParseNaira(in.Target)
		if err != nil {
			fields["target"] = "Enter a target like 500000 or 500000.50, or leave it empty"
		} else {
			target = &kobo
		}
	}
	if len(fields) > 0 {
		return Wallet{}, ValidationError{Fields: fields}
	}
	return Wallet{Name: name, Category: category, Description: description, TargetKobo: target}, nil
}

func (s *Service) ListWallets(ctx context.Context, userID uuid.UUID) ([]WalletView, error) {
	ws, err := s.Store.ListWallets(ctx, userID)
	out := make([]WalletView, 0, len(ws))
	for _, w := range ws {
		out = append(out, view(w))
	}
	return out, err
}

// GetWallet is one of the customer's active wallets (ErrNotFound otherwise).
// A customer has at most a handful, so it reads the list.
func (s *Service) GetWallet(ctx context.Context, userID, id uuid.UUID) (WalletView, error) {
	ws, err := s.ListWallets(ctx, userID)
	if err != nil {
		return WalletView{}, err
	}
	for _, w := range ws {
		if w.ID == id {
			return w, nil
		}
	}
	return WalletView{}, ErrNotFound
}

func (s *Service) CreateWallet(ctx context.Context, userID uuid.UUID, in WalletInput) (WalletView, error) {
	want, err := walletInput(in)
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
		w, err = tx.InsertWallet(ctx, userID, want)
		return err
	})
	if errors.Is(err, ErrNameTaken) {
		return WalletView{}, invalid("name", "You already have a wallet with this name")
	}
	return view(w), err
}

func (s *Service) UpdateWallet(ctx context.Context, userID, id uuid.UUID, in WalletInput) (WalletView, error) {
	want, err := walletInput(in)
	if err != nil {
		return WalletView{}, err
	}
	var w Wallet
	err = s.Store.InTx(ctx, func(tx Tx) error {
		cur, err := tx.WalletForUpdate(ctx, userID, id)
		if err != nil {
			return err
		}
		w, err = tx.UpdateWallet(ctx, userID, id, want)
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
//
// The request ID is made by the browser when the customer reviews the move,
// and reused on a retry: a request that already moved money returns the
// wallet as it is now instead of moving it again (FR-11). The salary lock
// makes copies of one request run one after the other, so the second sees
// the first's ledger entry.
func (s *Service) Withdraw(ctx context.Context, userID, id, requestID uuid.UUID, rawAmount string) (WalletView, error) {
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
		done, found, err := tx.WithdrawnFrom(ctx, requestID)
		if err != nil {
			return err
		}
		if found {
			if done != id { // someone else's request ID, or another wallet's
				return ErrNotFound
			}
			out = w
			return nil
		}
		if amount > w.BalanceKobo {
			return invalid("amount", "Your "+w.Name+" wallet holds ₦"+money.FormatNaira(w.BalanceKobo))
		}
		if err := tx.MoveToSalary(ctx, userID, id, requestID, amount); err != nil {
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
