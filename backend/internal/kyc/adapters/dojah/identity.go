package dojah

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// Pointer fields: a field Dojah left out is nil, which we treat as an error
// instead of silently reading it as false or "".
type ninResponse struct {
	Entity *struct {
		FirstName   *string `json:"first_name"`
		LastName    *string `json:"last_name"`
		DateOfBirth *string `json:"date_of_birth"`
	} `json:"entity"`
}

type flag struct {
	Status *bool `json:"status"`
}

type bvnResponse struct {
	Entity *struct {
		FirstName   *flag `json:"first_name"`
		LastName    *flag `json:"last_name"`
		DateOfBirth *flag `json:"date_of_birth"`
	} `json:"entity"`
}

func (c *Client) VerifyIdentity(ctx context.Context, t domain.IDType, number, first, last string, dob time.Time) (app.IdentityResult, error) {
	if t == domain.IDTypeBVN {
		return c.verifyBVN(ctx, number, first, last, dob)
	}
	return c.verifyNIN(ctx, number, first, last, dob)
}

// NIN: Dojah returns the record and we compare it ourselves.
func (c *Client) verifyNIN(ctx context.Context, number, first, last string, dob time.Time) (app.IdentityResult, error) {
	var r ninResponse
	err := c.do(ctx, http.MethodGet, "/api/v1/kyc/nin?nin="+url.QueryEscape(number), nil, &r)
	if errors.As(err, new(errNotFound)) {
		return app.IdentityResult{}, nil
	}
	if err != nil {
		return app.IdentityResult{}, err
	}
	e := r.Entity
	if e == nil || e.FirstName == nil || e.LastName == nil || e.DateOfBirth == nil {
		return app.IdentityResult{}, unavailable("NIN record fields")
	}
	born, err := parseDojahDate(*e.DateOfBirth)
	if err != nil {
		return app.IdentityResult{}, unavailable("a readable date of birth")
	}
	f, l := domain.NamesMatch(*e.FirstName, *e.LastName, first, last)
	return app.IdentityResult{Found: true, FirstNameMatch: f, LastNameMatch: l, DOBMatch: born.Equal(dob)}, nil
}

// BVN: Dojah compares (BVN "validate") and returns a status per field.
func (c *Client) verifyBVN(ctx context.Context, number, first, last string, dob time.Time) (app.IdentityResult, error) {
	q := url.Values{"bvn": {number}, "first_name": {first}, "last_name": {last}, "dob": {dob.Format("2006-01-02")}}
	var r bvnResponse
	err := c.do(ctx, http.MethodGet, "/api/v1/kyc/bvn?"+q.Encode(), nil, &r)
	if errors.As(err, new(errNotFound)) {
		return app.IdentityResult{}, nil
	}
	if err != nil {
		return app.IdentityResult{}, err
	}
	e := r.Entity
	if e == nil || e.FirstName == nil || e.FirstName.Status == nil || e.LastName == nil || e.LastName.Status == nil ||
		e.DateOfBirth == nil || e.DateOfBirth.Status == nil {
		return app.IdentityResult{}, unavailable("BVN match flags")
	}
	return app.IdentityResult{Found: true, FirstNameMatch: *e.FirstName.Status, LastNameMatch: *e.LastName.Status,
		DOBMatch: *e.DateOfBirth.Status}, nil
}
