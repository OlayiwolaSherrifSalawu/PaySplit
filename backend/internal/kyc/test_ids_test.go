package kyc_test

import (
	"context"
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// The provider's sandbox has one test person, so without an exception the
// first reviewer to sign up would lock every other one out. A published test
// ID may verify any number of accounts, all the way to approved.
func TestSandboxTestIDVerifiesManyAccounts(t *testing.T) {
	e := newEnv(t)
	e.svc.TestIDs = []domain.TestID{{Type: domain.IDTypeNIN, Number: nin}}
	for i := 1; i <= 3; i++ {
		a := e.profiled(t)
		v, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta)
		if err != nil || v.NextStep != "selfie" {
			t.Fatalf("account %d identity = %+v, %v", i, v, err)
		}
		// The selfie is still tied to the ID that passed.
		_, err = e.svc.SubmitSelfie(context.Background(), a, "nin", "12345676789", jpeg, meta)
		fieldErr(t, err, "number")
		if v, err = e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta); err != nil || v.Status != "approved" {
			t.Fatalf("account %d selfie = %+v, %v", i, v, err)
		}
	}
}

// Only the listed type and number are shared: every real ID, and the same
// digits as the other ID type, keep "one ID, one account".
func TestOtherIDsStayOnePerAccount(t *testing.T) {
	for _, tc := range []struct{ idType, number string }{{"nin", "12345678901"}, {"bvn", nin}} {
		e := newEnv(t)
		e.svc.TestIDs = []domain.TestID{{Type: domain.IDTypeNIN, Number: nin}}
		if _, err := e.svc.SubmitIdentity(context.Background(), e.profiled(t), tc.idType, tc.number, dob, meta); err != nil {
			t.Fatal(err)
		}
		v, err := e.svc.SubmitIdentity(context.Background(), e.profiled(t), tc.idType, tc.number, dob, meta)
		if err != nil || v.LastFailure != "id_in_use" {
			t.Fatalf("%s %s second account = %+v, %v", tc.idType, tc.number, v, err)
		}
	}
}

// An account that passed identity with a test ID before this exception
// existed (so the ID's ordinary fingerprint is stored) can finish its selfie,
// and doesn't block anyone else.
func TestTestIDVerifiedBeforeTheExceptionStillWorks(t *testing.T) {
	e := newEnv(t)
	old := e.identified(t)
	e.svc.TestIDs = []domain.TestID{{Type: domain.IDTypeNIN, Number: nin}}
	if v, err := e.svc.SubmitSelfie(context.Background(), old, "nin", nin, jpeg, meta); err != nil || v.Status != "approved" {
		t.Fatalf("old account selfie = %+v, %v", v, err)
	}
	if v, err := e.svc.SubmitIdentity(context.Background(), e.profiled(t), "nin", nin, dob, meta); err != nil || v.NextStep != "selfie" {
		t.Fatalf("new account = %+v, %v", v, err)
	}
}
