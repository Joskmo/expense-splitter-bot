package app

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (r request) adminUserList(page int) error {
	users, err := r.acl.Users(r.ctx)
	if err != nil {
		return r.storageError()
	}
	// Never display the configured administrator as a managed user, even if a row exists.
	managed := users[:0:0]
	for _, user := range users {
		if user.ID != r.adminID {
			managed = append(managed, user)
		}
	}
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
		label := fmt.Sprintf("%d · %s · %s", user.ID, m.status(user.Blocked), adminUserName(user.Name))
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
	}
	label, action := m.block, adminAskBlock
	if user.Blocked {
		label, action = m.restore, adminAskRestore
	}
	d := &adminDialog{}
	text := fmt.Sprintf("Telegram ID: %d\n%s\n%s", a.id, m.status(user.Blocked), adminUserName(user.Name))
	return r.show(&dialogue{admin: d}, text,
		d.row(label, adminAction{kind: action, id: a.id}),
		d.row(m.users, adminAction{kind: adminUsers, page: a.page}), r.adminBack())
}

func (r request) adminSetUser(id int64, blocked bool) error {
	if id <= 0 || id == r.adminID {
		return r.stale()
	}
	if err := r.acl.SetUser(r.ctx, id, blocked); err != nil {
		return r.storageError()
	}
	if blocked {
		delete(r.steps, id)
	}
	return r.show(nil, fmt.Sprintf("%d · %s", id, r.adminMessages().status(blocked)), r.adminBack())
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
