package miniapp

import (
	"errors"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

func (r request) miniAdmin(in MiniInput) (MiniOutput, error) {
	if !r.isAdmin() {
		return MiniOutput{}, MiniError("denied")
	}
	if in.Action != "adminList" {
		if err := r.miniSetAccount(in.Action, in.Account); err != nil {
			return MiniOutput{}, err
		}
	}
	out, err := r.miniOutput(nil)
	if err != nil {
		return MiniOutput{}, err
	}
	users, err := r.acl.Users(r.ctx)
	if err != nil {
		return MiniOutput{}, MiniError("unavailable")
	}
	out.Accounts = make([]MiniAccount, 0, len(users))
	out.Capacity = access.MaxUsers
	for _, user := range users {
		if user.ID == r.adminID {
			continue
		}
		out.Accounts = append(out.Accounts, MiniAccount{
			ID:        user.ID,
			Name:      application.AdminUserName(user.Name),
			Blocked:   user.Blocked,
			Guest:     user.Guest,
			Requested: user.Requested,
		})
	}
	return out, nil
}

func (r request) miniSetAccount(action string, id int64) error {
	if id == r.ID {
		return MiniError("denied")
	}
	if id <= 0 || id > application.MaxAdminID {
		return MiniError("stale")
	}
	// Only the admin may hold a second user lane, and never its own.
	lease, err := r.runtime.Users.Acquire(r.ctx, id)
	if err != nil {
		return MiniError("unavailable")
	}
	defer lease.Release()

	// SetUser also supports chat-only grants. Require an existing managed
	// account before using it here, and allow only an actual state transition.
	user, found, err := r.acl.User(r.ctx, id)
	if err != nil {
		return MiniError("unavailable")
	}
	if !found {
		return MiniError("stale")
	}
	switch action {
	case "adminApprove":
		if !application.PendingHostRequest(user) {
			return MiniError("stale")
		}
		var promoted bool
		promoted, err = r.acl.PromoteGuest(r.ctx, id)
		if err == nil && !promoted {
			return MiniError("stale")
		}
	case "adminBlock", "adminRestore":
		blocked := action == "adminBlock"
		if user.Blocked == blocked {
			return MiniError("stale")
		}
		// The ACL reserves one of the seats for the configured admin.
		err = r.acl.SetUser(r.ctx, id, blocked, r.adminID)
	default:
		return MiniError("invalid")
	}
	switch {
	case errors.Is(err, access.ErrFull):
		return MiniError("limited")
	case err != nil:
		return MiniError("unavailable")
	}
	if r.chat != nil && (action == "adminBlock" || action == "adminApprove") {
		r.chat.Invalidate(id)
	}
	return nil
}
