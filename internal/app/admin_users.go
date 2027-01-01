package app

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func pendingHostRequest(user access.User) bool {
	return user.Guest && user.Requested && !user.Blocked
}

func (r request) adminUserList(page int) error {
	users, err := r.acl.Users(r.ctx)
	if err != nil {
		r.clear()
		return r.storageError()
	}
	// Never display the configured administrator as a managed user, even if a row exists.
	managed := users[:0:0]
	for _, user := range users {
		if user.ID != r.adminID {
			managed = append(managed, user)
		}
	}
	sort.SliceStable(managed, func(i, j int) bool {
		return pendingHostRequest(managed[i]) && !pendingHostRequest(managed[j])
	})
	last := max(0, len(managed)-1) / pageSize
	page = min(page, last)
	from, to, _ := pageBounds(len(managed), page)
	m := r.adminMessages()
	text := m.noUsers
	if len(managed) > 0 {
		text = fmt.Sprintf("%s · %d/%d", m.users, page+1, last+1)
	}
	d := &adminDialog{}
	rows := make([][]telegram.Button, 0, to-from+2)
	for _, user := range managed[from:to] {
		label := fmt.Sprintf("%d · %s · %s", user.ID, m.status(user), adminUserName(user.Name))
		rows = append(rows, d.row(label, adminAction{kind: adminUser, id: user.ID, page: page}))
	}
	rows = append(rows, r.adminPage(d, adminUsers, page, last), r.adminBack())
	return r.show(&dialogue{admin: d}, text, rows...)
}

func (r request) adminShowUser(a adminAction) error {
	if a.id <= 0 || a.id == r.adminID {
		return r.stale()
	}
	user, found, err := r.acl.User(r.ctx, a.id)
	if err != nil {
		r.clear()
		return r.storageError()
	}
	if !found {
		return r.stale()
	}
	m := r.adminMessages()
	switch a.kind {
	case adminAskBlock:
		if !user.Blocked {
			return r.adminConfirm(fmt.Sprintf(m.confirmBlock, a.id), adminAction{kind: adminBlock, id: a.id})
		}
	case adminAskRestore:
		if user.Blocked {
			return r.adminConfirm(fmt.Sprintf(m.confirmRestore, a.id), adminAction{kind: adminRestore, id: a.id})
		}
	case adminAskApprove:
		if pendingHostRequest(user) {
			return r.adminConfirm(fmt.Sprintf(m.confirmApprove, a.id), adminAction{kind: adminApprove, id: a.id})
		}
		r.clear()
		return r.stale()
	}
	label, action := m.block, adminAskBlock
	if user.Blocked {
		label, action = m.restore, adminAskRestore
	}
	d := &adminDialog{}
	text := fmt.Sprintf("Telegram ID: %d\n%s\n%s", a.id, m.status(user), adminUserName(user.Name))
	rows := make([][]telegram.Button, 0, 4)
	if pendingHostRequest(user) {
		rows = append(rows, d.row(m.approve, adminAction{kind: adminAskApprove, id: a.id}))
	}
	rows = append(rows, d.row(label, adminAction{kind: action, id: a.id}),
		d.row(m.users, adminAction{kind: adminUsers, page: a.page}), r.adminBack())
	return r.show(&dialogue{admin: d}, text, rows...)
}

func (r request) adminSetUser(a adminAction) error {
	id := a.id
	if id <= 0 || id == r.adminID {
		return r.stale()
	}
	m := r.adminMessages()
	if a.kind != adminBlock {
		user, found, err := r.acl.User(r.ctx, id)
		if err != nil {
			return r.storageError()
		}
		if a.kind == adminRestore && (!found || !user.Blocked) {
			return r.stale()
		}
		if a.kind == adminGrant && found {
			if a.identified {
				if notice := r.adminKnownTargetNotice(user, true); notice != "" {
					return r.show(nil, notice, r.adminBack())
				}
			}
			if user.Guest {
				return r.adminGuestGrantHint(user)
			}
			if user.Blocked {
				return r.show(nil, m.targetBlocked, r.adminBack())
			}
		}
	}
	blocked := a.kind == adminBlock
	switch err := r.acl.SetUser(r.ctx, id, blocked, r.adminID); {
	case errors.Is(err, access.ErrFull):
		return r.show(nil, fmt.Sprintf(m.full, access.MaxUsers), r.adminBack())
	case err != nil:
		return r.storageError()
	}
	if blocked {
		delete(r.steps, id)
		return r.show(nil, fmt.Sprintf("%d · %s", id, m.blocked), r.adminBack())
	}
	user, found, err := r.acl.User(r.ctx, id)
	if err != nil {
		return r.storageError()
	}
	if !found {
		return r.show(nil, fmt.Sprintf("%d · %s", id, m.noAccess), r.adminBack())
	}
	if a.kind == adminGrant && user.Guest {
		return r.adminGuestGrantHint(user)
	}
	return r.show(nil, fmt.Sprintf("%d · %s", id, m.status(user)), r.adminBack())
}

func (r request) adminGuestGrantHint(user access.User) error {
	return r.show(nil, r.adminGuestGrantText(user), r.adminBack())
}

func (r request) adminGuestGrantText(user access.User) string {
	m := r.adminMessages()
	if user.Blocked {
		return m.blockedGuestLink
	}
	if pendingHostRequest(user) {
		return m.pendingGuestLink
	}
	return m.guestLink
}

func (r request) adminPromoteGuest(id int64) error {
	if id <= 0 || id == r.adminID {
		return r.stale()
	}
	promoted, err := r.acl.PromoteGuest(r.ctx, id)
	if err != nil {
		return r.storageError()
	}
	if !promoted {
		return r.stale()
	}
	delete(r.steps, id)
	return r.show(nil, fmt.Sprintf(r.adminMessages().approved, id), r.adminBack())
}

func adminUserName(name string) string {
	// Collapse whitespace and strip non-graphic runes, including bidi controls.
	name = strings.Join(strings.FieldsFunc(name, func(ch rune) bool {
		return unicode.IsSpace(ch) || !unicode.IsGraphic(ch)
	}), " ")
	if name == "" {
		return "—"
	}
	if chars := []rune(name); len(chars) > 32 {
		return string(chars[:31]) + "…"
	}
	return name
}
