package app

import (
	"errors"
	"sort"
	"strings"
)

// ErrProviderUnavailable means the verification provider couldn't give an
// answer (timeout, outage, quota, bad response). It never counts as an
// attempt and never changes the status.
var ErrProviderUnavailable = errors.New("Verification service is busy, please try again.")

// ValidationError carries one message per invalid field.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return "invalid: " + strings.Join(keys, ", ")
}

// ErrTooManyChecks means this user has used up their provider calls for now
// (each one is a paid Dojah lookup). Answered with 429.
var ErrTooManyChecks = errors.New("Too many verification attempts. Please try again later.")

// ErrIDInUse is the rare race where two accounts pass identity with the
// same ID at the same moment; the unique fingerprint index stops the second.
var ErrIDInUse = errors.New("This ID is already linked to another PaySplit account.")

// ErrVerificationInProgress means another submission for this user is still
// waiting on the provider. It is refused at once rather than queued, and it
// never counts as an attempt.
var ErrVerificationInProgress = errors.New("A verification is already running. Please wait for it to finish.")
