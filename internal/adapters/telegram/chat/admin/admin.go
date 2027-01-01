package admin

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

// Delivery lets the admin handler use the current chat's message and dialogue lifecycle.
type Delivery struct {
	Show  func(*Dialog, string, ...[]telegram.Button) error
	Say   func(string, ...[]telegram.Button) error
	Clear func()

	Denied, Stale, StorageError func() error
	HomeButton                  func() []telegram.Button
	Picker                      Picker // Optional.
}

// Handler manages privileged access dialogs. The caller holds the actor's user gate.
type Handler struct {
	AdminID  int64
	Username string
	ACL      access.Store

	// AcquireUser locks a non-self target for role changes and invalidation.
	AcquireUser func(int64) (release func(), err error)
	Invalidate  func(int64)
	Delivery
}

// Handle returns whether the admin flow consumed the update.
func (h Handler) Handle(ctx context.Context, u telegram.Update, d *Dialog, m *i18n.Messages) (bool, error) {
	return flow{Handler: h, ctx: ctx, u: u, m: m}.route(d)
}

type flow struct {
	Handler
	ctx context.Context
	u   telegram.Update
	m   *i18n.Messages
}

type kind uint8

const (
	actionInvite kind = iota + 1
	actionAskPersonal
	actionAskGrant
	actionUsers
	actionUser
	actionAskBlock
	actionAskRestore
	actionGrant
	actionBlock
	actionRestore
	actionLinks
	actionAskRevoke
	actionRevoke
	actionAskApprove
	actionApprove
	actionChoose
)

type action struct {
	kind       kind
	id         int64
	page       int
	identified bool
}

// Dialog owns the administrator's current keyboard and pending input.
type Dialog struct {
	input            kind
	nonce            string
	actions          map[string]action
	choose           []telegram.Button
	pickerRequestID  int32
	confirmingTarget bool
}

// A callback is only valid on the administrator's current keyboard.
func (d *Dialog) control(label string, a action) telegram.Button {
	if d.actions == nil {
		d.nonce = rand.Text()
		d.actions = make(map[string]action)
	}
	data := "admin:" + d.nonce + ":" + strconv.Itoa(len(d.actions))
	d.actions[data] = a
	b := telegram.Button{Text: label, Data: data}
	switch a.kind {
	case actionGrant, actionApprove, actionRestore:
		b.Style = "success"
	case actionInvite:
		if a.id > 0 {
			b.Style = "success"
		}
	case actionRevoke, actionBlock:
		b.Style = "danger"
	case actionChoose:
		b.Style = "primary"
	}
	return b
}

func (d *Dialog) row(label string, a action) []telegram.Button {
	return []telegram.Button{d.control(label, a)}
}

func messages(m *i18n.Messages) *i18n.AdminMessages {
	if m == &i18n.RU {
		return &i18n.AdminRU
	}
	return &i18n.AdminEN
}

// PendingTarget reports the notice for input that cannot replace a target confirmation.
func (d *Dialog) PendingTarget(m *i18n.Messages) string {
	if d != nil && d.confirmingTarget {
		return messages(m).TargetPending
	}
	return ""
}

func (f flow) route(d *Dialog) (bool, error) {
	allowed := f.u.UserID > 0 && f.u.UserID == f.AdminID && f.ACL != nil
	switch {
	case f.u.Forward != nil || f.u.Shared != nil:
		if f.u.CallbackID != "" || f.u.Data != "" {
			return true, nil
		}
		if f.u.Forward == nil {
			if allowed && d != nil {
				return true, f.sharedTarget(d)
			}
			return true, nil
		}
		if allowed && d != nil {
			if d.input != 0 {
				return true, f.forwardTarget(d)
			}
			if notice := d.PendingTarget(f.m); notice != "" {
				return true, f.Say(notice)
			}
		}
		return false, nil
	case f.u.CallbackID != "":
		if f.u.Data != "admin" && !strings.HasPrefix(f.u.Data, "admin:") {
			return false, nil
		}
		if !allowed {
			return true, f.Denied()
		}
		if f.u.Data == "admin" {
			return true, f.panel()
		}
		if d == nil || len(f.u.Data) > 64 {
			return true, f.Stale()
		}
		a, ok := d.actions[f.u.Data]
		if !ok {
			return true, f.Stale()
		}
		return true, f.dispatch(d, a)
	case f.u.Data != "" || f.u.PhotoID != "" || f.u.Text == "":
		return false, nil
	}

	text := strings.TrimSpace(f.u.Text)
	if strings.HasPrefix(text, "/") {
		command, user, addressed := strings.Cut(strings.Fields(text)[0], "@")
		if command != "/admin" {
			return false, nil
		}
		if addressed && !strings.EqualFold(user, strings.TrimPrefix(f.Username, "@")) {
			return true, nil
		}
		if !allowed {
			return true, f.Denied()
		}
		return true, f.panel()
	}
	if d == nil || d.input == 0 {
		return false, nil
	}
	if !allowed {
		f.Clear()
		return true, f.Denied()
	}
	return true, f.targetByID(d, f.u.Text)
}

func (f flow) dispatch(d *Dialog, a action) error {
	switch a.kind {
	case actionAskGrant, actionAskPersonal:
		return f.askTarget(a.kind)
	case actionChoose:
		return f.pickTarget(d)
	case actionUsers:
		return f.userList(a.page)
	case actionUser, actionAskBlock, actionAskRestore, actionAskApprove:
		return f.showUser(a)
	case actionLinks:
		return f.inviteList(a.page)
	case actionAskRevoke:
		return f.confirmRevoke(a.id)
	case actionInvite, actionGrant, actionBlock, actionRestore, actionRevoke, actionApprove:
		// Consume the keyboard before a write, even if the store or send fails.
		f.Clear()
		switch a.kind {
		case actionInvite:
			return f.issueTargetInvite(a)
		case actionRevoke:
			return f.revokeInvite(a.id)
		case actionApprove:
			return f.promoteGuest(a.id)
		default:
			return f.setUser(a)
		}
	}
	return f.Stale()
}

func (f flow) panel() error {
	f.Clear()
	users, err := f.ACL.Users(f.ctx)
	if err != nil {
		return f.StorageError()
	}
	active, requests := 1, 0 // The configured administrator always occupies one slot.
	for _, user := range users {
		if user.ID == f.AdminID || user.Blocked {
			continue
		}
		active++
		if application.PendingHostRequest(user) {
			requests++
		}
	}
	m := messages(f.m)
	d := &Dialog{}
	return f.Show(d, fmt.Sprintf(m.Panel, f.AdminID, active, access.MaxUsers, requests),
		d.row(m.Invite, action{kind: actionInvite}),
		d.row(m.Personal, action{kind: actionAskPersonal}),
		d.row(m.Users, action{kind: actionUsers}),
		d.row(m.Links, action{kind: actionLinks}),
		d.row(m.Add, action{kind: actionAskGrant}), f.HomeButton())
}

func (f flow) back() []telegram.Button {
	return []telegram.Button{{Text: messages(f.m).Back, Data: "admin"}}
}

func (f flow) confirm(d *Dialog, text string, a action) error {
	return f.Show(d, text, d.row(messages(f.m).Confirm, a), f.back())
}

func (f flow) page(d *Dialog, kind kind, page, last int) []telegram.Button {
	var row []telegram.Button
	if page > 0 {
		row = append(row, d.control(f.m.Prev, action{kind: kind, page: page - 1}))
	}
	if page < last {
		row = append(row, d.control(f.m.Next, action{kind: kind, page: page + 1}))
	}
	return row
}

const pageSize = 8

func pageBounds(count, requested int) (page, last, from, to int) {
	last = max(0, count-1) / pageSize
	page = min(max(0, requested), last)
	from = page * pageSize
	return page, last, from, min(from+pageSize, count)
}
