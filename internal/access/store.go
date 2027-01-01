package access

import (
	"context"
	"time"
)

const (
	Lifetime = 7 * 24 * time.Hour
	Prefix   = "access_"
)

type User struct {
	ID      int64
	Name    string
	Blocked bool
}

type Invite struct {
	ID      int64
	Target  int64
	Expires time.Time
}

type Store interface {
	// User reports whether the user was found. An unknown user is not an error.
	User(ctx context.Context, uid int64) (User, bool, error)
	// Users lists all managed users, active and blocked, in stable order.
	Users(ctx context.Context) ([]User, error)
	// SetUser upserts an explicit admin decision, preserving any existing name.
	SetUser(ctx context.Context, uid int64, blocked bool) error
	// AddInvite stores a token hash and returns an auto-incremented positive ID.
	// A target of zero permits any eligible user.
	AddInvite(ctx context.Context, hash string, target int64, expires time.Time) (int64, error)
	// Invites lists pending invites in stable order, with now strictly before expiry.
	Invites(ctx context.Context, now time.Time) ([]Invite, error)
	// RevokeInvite returns true only once for an existing invite.
	RevokeInvite(ctx context.Context, id int64) (bool, error)
	// Redeem atomically consumes an unexpired invite and grants access to an absent
	// user who matches its target, if set. Otherwise it returns false, nil without
	// consuming the invite. The caller passes a domain.Hash result, not a raw token.
	Redeem(ctx context.Context, hash string, uid int64, name string, now time.Time) (bool, error)
}
