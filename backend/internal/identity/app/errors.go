package app

import (
	"errors"
	"fmt"
	"time"
)

// These map one-to-one to HTTP error codes in the http adapter.
var (
	ErrInvalidOrExpiredToken = errors.New("invalid or expired link")
	ErrInvalidCredentials    = errors.New("invalid email or password")
	ErrEmailNotVerified      = errors.New("email not verified")
	ErrUnauthenticated       = errors.New("not signed in")
	ErrForbidden             = errors.New("forbidden")
	ErrAccountClosed         = errors.New("account closed")
)

// ValidationError carries one message per invalid field, so the form can
// show every problem at once instead of one per submit.
type ValidationError struct {
	Fields map[string]string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("validation failed: %d field(s)", len(e.Fields))
}

type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e RateLimitedError) Error() string {
	return fmt.Sprintf("rate limited; retry after %s", e.RetryAfter)
}
