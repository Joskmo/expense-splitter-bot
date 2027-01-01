package admin

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

func (f flow) userList(page int) error {
	users, err := f.ACL.Users(f.ctx)
	if err != nil {
		f.Clear()
		return f.StorageError()
	}
	// Never display the configured administrator as a managed user, even if a row exists.
	managed := users[:0:0]
	for _, user := range users {
		if user.ID != f.AdminID {
			managed = append(managed, user)
		}
	}
	sort.SliceStable(managed, func(i, j int) bool {
		return application.PendingHostRequest(managed[i]) && !application.PendingHostRequest(managed[j])
	})
	page, last, from, to := pageBounds(len(managed), page)
	m := messages(f.m)
	text := m.NoUsers
	if len(managed) > 0 {
		text = fmt.Sprintf("%s · %d/%d", m.Users, page+1, last+1)
	}
	d := &Dialog{}
	rows := make([][]telegram.Button, 0, to-from+2)
	for _, user := range managed[from:to] {
		label := fmt.Sprintf("%d · %s · %s", user.ID, m.Status(user), application.AdminUserName(user.Name))
		rows = append(rows, d.row(label, action{kind: actionUser, id: user.ID, page: page}))
	}
	rows = append(rows, f.page(d, actionUsers, page, last), f.back())
	return f.Show(d, text, rows...)
}

func (f flow) showUser(a action) error {
	if a.id <= 0 || a.id == f.AdminID {
		return f.Stale()
	}
	user, found, err := f.ACL.User(f.ctx, a.id)
	if err != nil {
		f.Clear()
		return f.StorageError()
	}
	if !found {
		return f.Stale()
	}
	m := messages(f.m)
	switch a.kind {
	case actionAskBlock:
		if !user.Blocked {
			return f.confirm(&Dialog{}, fmt.Sprintf(m.ConfirmBlock, a.id), action{kind: actionBlock, id: a.id})
		}
	case actionAskRestore:
		if user.Blocked {
			return f.confirm(&Dialog{}, fmt.Sprintf(m.ConfirmRestore, a.id), action{kind: actionRestore, id: a.id})
		}
	case actionAskApprove:
		if application.PendingHostRequest(user) {
			return f.confirm(&Dialog{}, fmt.Sprintf(m.ConfirmApprove, a.id), action{kind: actionApprove, id: a.id})
		}
		f.Clear()
		return f.Stale()
	}
	label, next := m.Block, actionAskBlock
	if user.Blocked {
		label, next = m.Restore, actionAskRestore
	}
	d := &Dialog{}
	text := fmt.Sprintf("Telegram ID: %d\n%s\n%s", a.id, m.Status(user), application.AdminUserName(user.Name))
	rows := make([][]telegram.Button, 0, 4)
	if application.PendingHostRequest(user) {
		rows = append(rows, d.row(m.Approve, action{kind: actionAskApprove, id: a.id}))
	}
	rows = append(rows, d.row(label, action{kind: next, id: a.id}),
		d.row(m.Users, action{kind: actionUsers, page: a.page}), f.back())
	return f.Show(d, text, rows...)
}

func (f flow) setUser(a action) error {
	id := a.id
	if id <= 0 || id == f.AdminID {
		return f.Stale()
	}
	release, err := f.AcquireUser(id)
	if err != nil {
		return f.StorageError()
	}
	defer release()
	m := messages(f.m)
	if a.kind != actionBlock {
		user, found, err := f.ACL.User(f.ctx, id)
		if err != nil {
			return f.StorageError()
		}
		if a.kind == actionRestore && (!found || !user.Blocked) {
			return f.Stale()
		}
		if a.kind == actionGrant && found {
			if a.identified {
				if notice := f.knownTargetNotice(user, true); notice != "" {
					return f.Show(nil, notice, f.back())
				}
			}
			if user.Guest {
				return f.guestGrantHint(user)
			}
			if user.Blocked {
				return f.Show(nil, m.TargetBlocked, f.back())
			}
		}
	}
	blocked := a.kind == actionBlock
	switch err := f.ACL.SetUser(f.ctx, id, blocked, f.AdminID); {
	case errors.Is(err, access.ErrFull):
		return f.Show(nil, fmt.Sprintf(m.Full, access.MaxUsers), f.back())
	case err != nil:
		return f.StorageError()
	}
	if blocked {
		f.Invalidate(id)
		return f.Show(nil, fmt.Sprintf("%d · %s", id, m.Blocked), f.back())
	}
	user, found, err := f.ACL.User(f.ctx, id)
	if err != nil {
		return f.StorageError()
	}
	if !found {
		return f.Show(nil, fmt.Sprintf("%d · %s", id, m.NoAccess), f.back())
	}
	if a.kind == actionGrant && user.Guest {
		return f.guestGrantHint(user)
	}
	return f.Show(nil, fmt.Sprintf("%d · %s", id, m.Status(user)), f.back())
}

func (f flow) guestGrantHint(user access.User) error {
	return f.Show(nil, f.guestGrantText(user), f.back())
}

func (f flow) guestGrantText(user access.User) string {
	m := messages(f.m)
	if user.Blocked {
		return m.BlockedGuestLink
	}
	if application.PendingHostRequest(user) {
		return m.PendingGuestLink
	}
	return m.GuestLink
}

func (f flow) promoteGuest(id int64) error {
	if id <= 0 || id == f.AdminID {
		return f.Stale()
	}
	release, err := f.AcquireUser(id)
	if err != nil {
		return f.StorageError()
	}
	defer release()
	promoted, err := f.ACL.PromoteGuest(f.ctx, id)
	if err != nil {
		return f.StorageError()
	}
	if !promoted {
		return f.Stale()
	}
	f.Invalidate(id)
	return f.Show(nil, fmt.Sprintf(messages(f.m).Approved, id), f.back())
}
