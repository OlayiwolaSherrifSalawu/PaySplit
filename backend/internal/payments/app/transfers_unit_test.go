package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCheckDelayDoublesUpToAnHour(t *testing.T) {
	// 30 s, doubling per attempt; 30 s·2^7 = 64 min is capped at an hour.
	cases := map[int]time.Duration{0: 30 * time.Second, 1: 30 * time.Second, 2: time.Minute, 3: 2 * time.Minute,
		7: 32 * time.Minute, 8: time.Hour, 20: time.Hour}
	for attempt, want := range cases {
		if got := checkDelay(attempt); got != want {
			t.Errorf("checkDelay(%d) = %v, want %v", attempt, got, want)
		}
	}
}

func TestAttemptSummaryNeverLeaksDetail(t *testing.T) {
	long := strings.Repeat("x", 300)
	cases := []struct {
		err  error
		want string
	}{
		{PayoutRejected{Reason: "Invalid account"}, "Rejected: Invalid account"},
		{PayoutRejected{Reason: long}, "Rejected: " + long[:120]},
		{ErrProviderTimeout, "Provider timed out"},
		{fmt.Errorf("send: %w", context.DeadlineExceeded), "Provider timed out"},
		{fmt.Errorf("wrapped: %w", ProviderStatusError{Code: 502}), "Provider error 502"},
		{fmt.Errorf("dial tcp 10.0.0.1:443: secret detail"), "Provider unavailable"},
	}
	for _, c := range cases {
		if got := AttemptSummary(c.err); got != c.want {
			t.Errorf("AttemptSummary(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}

func TestSendGaveUpCheckMarksTheFollowUp(t *testing.T) {
	id := uuid.New()
	send, _ := json.Marshal(TransferJob{TransferID: id})
	b, err := SendGaveUpCheck(send)
	if err != nil {
		t.Fatal(err)
	}
	job, err := decodeTransferJob(b)
	if err != nil || job.TransferID != id || !job.SendGaveUp || job.Attempt != 1 {
		t.Fatalf("job = %+v, %v", job, err)
	}
	if _, err := SendGaveUpCheck(json.RawMessage(`{"transferId":""}`)); err == nil {
		t.Fatal("a payload without a transfer ID was accepted")
	}
}

func TestPayoutStatusFinal(t *testing.T) {
	if PayoutPending.final() || !PayoutSuccess.final() || !PayoutFailed.final() {
		t.Fatal("only pending is not final")
	}
}
