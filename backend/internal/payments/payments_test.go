// Integration tests for the payments use cases (M2: salary schedule only).
package payments_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

func setup(t *testing.T) (*app.Service, uuid.UUID) {
	t.Helper()
	pool := dbtest.Pool(t)
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash) VALUES ('Ada','Obi',$1,'x') RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, domain.Lagos)
	return app.NewService(postgres.NewStore(pool), &fakebank.Provider{}, monnify.Webhook{Secret: []byte("x")}, sealKey, func() time.Time { return now }), id
}

func TestSalaryScheduleUnset(t *testing.T) {
	svc, id := setup(t)
	v, err := svc.GetSalarySchedule(context.Background(), id)
	if err != nil || v.Day != 0 || v.NextExpectedDate != "" {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

func TestSetSalaryDayAndNextDate(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	v, err := svc.SetSalaryDay(ctx, id, 31)
	if err != nil || v.Day != 31 || v.NextExpectedDate != "2026-12-31" {
		t.Fatalf("day 31: %+v, %v", v, err)
	}
	v, err = svc.SetSalaryDay(ctx, id, 5)
	if err != nil || v.NextExpectedDate != "2027-01-05" {
		t.Fatalf("day 5: %+v, %v", v, err)
	}
	if got, _ := svc.GetSalarySchedule(ctx, id); got != v {
		t.Fatalf("GetSalarySchedule = %+v, want %+v", got, v)
	}
}

func TestSetSalaryDayInvalid(t *testing.T) {
	svc, id := setup(t)
	_, err := svc.SetSalaryDay(context.Background(), id, 32)
	var ve app.ValidationError
	if !errors.As(err, &ve) || ve.Fields["day"] == "" {
		t.Fatalf("err = %v, want ValidationError{day}", err)
	}
}
