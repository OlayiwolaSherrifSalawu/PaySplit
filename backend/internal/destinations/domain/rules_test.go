package domain_test

import (
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/domain"
)

func TestWalletName(t *testing.T) {
	if n, err := domain.WalletName("  School   fees "); err != nil || n != "School fees" {
		t.Fatalf("got %q, %v", n, err)
	}
	for _, bad := range []string{"", "   ", "a\x00b", string(make([]rune, 41))} {
		if _, err := domain.WalletName(bad); err == nil {
			t.Errorf("WalletName(%q) accepted", bad)
		}
	}
}

func TestProgress(t *testing.T) {
	target := int64(1000)
	cases := []struct {
		bal  int64
		tgt  *int64
		want int
	}{{0, &target, 0}, {250, &target, 25}, {999, &target, 99}, {1000, &target, 100}, {5000, &target, 100}, {500, nil, 0}, {-5, &target, 0}}
	for _, c := range cases {
		if got := domain.Progress(c.bal, c.tgt); got != c.want {
			t.Errorf("Progress(%d) = %d; want %d", c.bal, got, c.want)
		}
	}
}
