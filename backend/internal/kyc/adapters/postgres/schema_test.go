package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

// Rules the DATABASE enforces for KYC and salary data, so they hold even if
// application code has a bug.

func newUser(t *testing.T) string {
	t.Helper()
	var id string
	err := dbtest.Pool(t).QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash) VALUES ('Ada','Obi',$1,'x') RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestKycStatusCheck(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(context.Background(), `INSERT INTO kyc_cases (user_id, status) VALUES ($1, 'bogus')`, newUser(t))
	if err == nil {
		t.Fatal("status 'bogus' accepted, want CHECK violation")
	}
}

func TestKycChecksAppendOnly(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	uid := newUser(t)
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO kyc_checks (user_id, kind, id_type, outcome, reason) VALUES ($1,'identity','nin','passed','') RETURNING id`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`UPDATE kyc_checks SET outcome = 'failed' WHERE id = $1`, `DELETE FROM kyc_checks WHERE id = $1`} {
		if _, err := pool.Exec(ctx, q, id); err == nil || !strings.Contains(err.Error(), "kyc_checks is append-only") {
			t.Fatalf("%s: err = %v, want append-only error", q, err)
		}
	}
}

func TestSalaryDayRange(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	for _, tc := range []struct {
		day int
		ok  bool
	}{{0, false}, {32, false}, {31, true}} {
		_, err := pool.Exec(ctx, `INSERT INTO salary_schedules (user_id, day) VALUES ($1, $2)`, newUser(t), tc.day)
		if (err == nil) != tc.ok {
			t.Errorf("day %d: err = %v, want ok=%v", tc.day, err, tc.ok)
		}
	}
}

func TestKycCaseNeedsUser(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(context.Background(), `INSERT INTO kyc_cases (user_id) VALUES ('00000000-0000-0000-0000-000000000001')`)
	if err == nil {
		t.Fatal("kyc_cases row without a user accepted, want FK violation")
	}
}
