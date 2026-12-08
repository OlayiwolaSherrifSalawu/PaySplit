// Package domain holds the identity rules that need no database, network or
// framework: what a valid email, name and password are, how tokens are made
// and when a session has expired. Everything here is pure and unit-tested.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// Role separates customers from administrators. The database enforces the
// same two values with a CHECK constraint.
type Role string

const (
	RoleCustomer Role = "customer"
	RoleAdmin    Role = "admin"
)

// User is a PaySplit account. It never carries the password hash: that
// stays in the adapter layer and is only handed to the hasher.
type User struct {
	ID              uuid.UUID
	FirstName       string
	LastName        string
	Email           string
	Phone           string // admins only; a customer's phone is in verification
	Role            Role
	EmailVerifiedAt *time.Time
	ClosedAt        *time.Time // set when the customer closed the account (FR-25)
	CreatedAt       time.Time
}

func (u User) EmailVerified() bool { return u.EmailVerifiedAt != nil }

// Closed reports whether the account was closed. A closed account can't
// sign in; its records stay.
func (u User) Closed() bool { return u.ClosedAt != nil }
