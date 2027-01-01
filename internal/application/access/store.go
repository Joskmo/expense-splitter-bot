package access

import (
	"context"
	"errors"
	"time"
)

const (
	Lifetime = 7 * 24 * time.Hour
	Prefix   = "access_"
	MaxUsers = 50
)

var (
	ErrFull          = errors.New("access is full")
	ErrBlocked       = errors.New("access is blocked")
	ErrInvalidInvite = errors.New("invalid invite")
)

type User struct {
	ID        int64
	Name      string
	Blocked   bool
	Guest     bool // Access is limited to explicitly claimed events. False means full access unless blocked.
	Requested bool // An active guest has a pending request to host.
}

type Invite struct {
	ID      int64
	Target  int64
	Expires time.Time
}

// Reader provides the current access state for an account.
type Reader interface {
	// User reports whether the user was found. An unknown user is not an error.
	User(ctx context.Context, uid int64) (User, bool, error)
	// GuestEvents returns the guest's current explicitly claimed event IDs, not legacy memberships.
	GuestEvents(ctx context.Context, uid int64) ([]string, error)
}

type Store interface {
	Reader
	// Users lists all managed users, active and blocked, in stable order.
	Users(ctx context.Context) ([]User, error)
	// SetUser records an explicit admin decision, preserving any existing name and role.
	// Unblocking an absent user adds a full user. Restoring a blocked guest restores
	// only their current event grants; if none remain, it removes the row instead.
	// Blocking clears any pending host request and is allowed at capacity.
	SetUser(ctx context.Context, uid int64, blocked bool, adminID int64) error
	// RequestHost marks an active guest's host request as pending. If the user is
	// ineligible or already requested, it returns false, nil without changes.
	RequestHost(ctx context.Context, uid int64) (bool, error)
	// PromoteGuest grants full access to an active guest with a pending host request
	// and clears the request, without taking another slot. If ineligible, it returns
	// false, nil without changes.
	PromoteGuest(ctx context.Context, uid int64) (bool, error)
	// AddInvite stores a token hash and returns an auto-incremented positive ID.
	// A target of zero permits any eligible user.
	AddInvite(ctx context.Context, hash string, target int64, expires time.Time) (int64, error)
	// Invites lists pending invites in stable order, with now strictly before expiry.
	Invites(ctx context.Context, now time.Time) ([]Invite, error)
	// RevokeInvite returns true only once for an existing invite.
	RevokeInvite(ctx context.Context, id int64) (bool, error)
	// Redeem atomically consumes an unexpired invite and grants full access to an
	// absent user or active guest who matches its target, if set. Upgrading a guest
	// clears any pending host request and does not take another slot. An invalid
	// invite returns false, nil without being consumed. The caller passes a
	// domain.Hash result, not a raw token.
	Redeem(ctx context.Context, hash string, uid int64, name string, now time.Time, adminID int64) (bool, error)
}
