// Package domain holds KYC's business rules: the verification state machine,
// identity matching, phone rules and masking. No database, HTTP or provider
// code lives here.
package domain

import (
	"errors"
	"regexp"
	"strings"
)

// Status is a customer's overall verification status (PRD FR-05).
type Status string

const (
	StatusNotStarted             Status = "not_started"
	StatusInProgress             Status = "in_progress"
	StatusActionRequired         Status = "action_required"
	StatusPendingReview          Status = "pending_review" // a rejected customer asked for a review
	StatusApproved               Status = "approved"
	StatusRejected               Status = "rejected"
	StatusReverificationRequired Status = "reverification_required" // an admin asked them to verify again
)

// IDType is the Nigerian identifier the customer verifies with.
type IDType string

const (
	IDTypeBVN IDType = "bvn"
	IDTypeNIN IDType = "nin"
)

var (
	ErrInvalidIDType   = errors.New("Choose BVN or NIN")
	ErrInvalidIDNumber = errors.New("Enter the 11-digit number")
	idNumber           = regexp.MustCompile(`^[0-9]{11}$`)
)

func ParseIDType(s string) (IDType, error) {
	switch t := IDType(strings.ToLower(strings.TrimSpace(s))); t {
	case IDTypeBVN, IDTypeNIN:
		return t, nil
	}
	return "", ErrInvalidIDType
}

// ValidateIDNumber accepts exactly 11 digits (both BVN and NIN are 11).
func ValidateIDNumber(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !idNumber.MatchString(s) {
		return "", ErrInvalidIDNumber
	}
	return s, nil
}
