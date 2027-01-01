package app

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

type adminKind uint8

const (
	adminInvite adminKind = iota + 1
	adminAskPersonal
	adminAskGrant
	adminUsers
	adminUser
	adminAskBlock
	adminAskRestore
	adminGrant
	adminBlock
	adminRestore
	adminLinks
	adminAskRevoke
	adminRevoke
	adminAskApprove
	adminApprove
	adminChoose
)

type adminAction struct {
	kind       adminKind
	id         int64
	page       int
	identified bool
}

type adminDialog struct {
	input            adminKind
	nonce            string
	actions          map[string]adminAction
	choose           []telegram.Button
	pickerRequestID  int32
	confirmingTarget bool
}

// A callback is only valid on the administrator's current keyboard.
func (d *adminDialog) control(label string, a adminAction) telegram.Button {
	if d.actions == nil {
		d.nonce = rand.Text()
		d.actions = make(map[string]adminAction)
	}
	data := "admin:" + d.nonce + ":" + strconv.Itoa(len(d.actions))
	d.actions[data] = a
	b := telegram.Button{Text: label, Data: data}
	switch a.kind {
	case adminGrant, adminApprove, adminRestore:
		b.Style = "success"
	case adminInvite:
		if a.id > 0 {
			b.Style = "success"
		}
	case adminRevoke, adminBlock:
		b.Style = "danger"
	case adminChoose:
		b.Style = "primary"
	}
	return b
}

func (d *adminDialog) row(label string, a adminAction) []telegram.Button {
	return []telegram.Button{d.control(label, a)}
}

func (r request) adminRoute() (bool, error) {
	d := r.steps[r.u.UserID]
	switch {
	case r.u.Forward != nil || r.u.Shared != nil:
		if r.u.CallbackID != "" || r.u.Data != "" {
			return true, nil
		}
		if r.u.Forward == nil {
			if r.isAdmin() && d != nil && d.admin != nil {
				return true, r.adminSharedTarget(d.admin)
			}
			return true, nil
		}
		if r.isAdmin() && d != nil && d.admin != nil {
			if d.admin.input != 0 {
				return true, r.adminForwardTarget(d.admin)
			}
			if d.admin.confirmingTarget {
				return true, r.say(r.adminMessages().targetPending)
			}
		}
		return false, nil
	case r.u.CallbackID != "":
		if r.u.Data != "admin" && !strings.HasPrefix(r.u.Data, "admin:") {
			return false, nil
		}
		r.editMessageID = r.u.MessageID
		if !r.isAdmin() || r.acl == nil {
			return true, r.denied()
		}
		if r.u.Data == "admin" {
			return true, r.adminPanel()
		}
		if d == nil || d.admin == nil || len(r.u.Data) > 64 {
			return true, r.stale()
		}
		a, ok := d.admin.actions[r.u.Data]
		if !ok {
			return true, r.stale()
		}
		return true, r.adminDispatch(d.admin, a)
	case r.u.Data != "" || r.u.PhotoID != "" || r.u.Text == "":
		return false, nil
	}

	text := strings.TrimSpace(r.u.Text)
	if strings.HasPrefix(text, "/") {
		command, user, addressed := strings.Cut(strings.Fields(text)[0], "@")
		if command != "/admin" {
			return false, nil
		}
		if addressed && !strings.EqualFold(user, strings.TrimPrefix(r.username, "@")) {
			return true, nil
		}
		if !r.isAdmin() || r.acl == nil {
			return true, r.denied()
		}
		return true, r.adminPanel()
	}
	if d == nil || d.admin == nil || d.admin.input == 0 {
		return false, nil
	}
	if !r.isAdmin() || r.acl == nil {
		r.clear()
		return true, r.denied()
	}
	return true, r.adminTargetByID(d.admin, r.u.Text)
}

func (r request) adminDispatch(d *adminDialog, a adminAction) error {
	switch a.kind {
	case adminAskGrant, adminAskPersonal:
		return r.adminAskTarget(a.kind)
	case adminChoose:
		return r.adminPickTarget(d)
	case adminUsers:
		return r.adminUserList(a.page)
	case adminUser, adminAskBlock, adminAskRestore, adminAskApprove:
		return r.adminShowUser(a)
	case adminLinks:
		return r.adminInviteList(a.page)
	case adminAskRevoke:
		return r.adminConfirmRevoke(a.id)
	case adminInvite, adminGrant, adminBlock, adminRestore, adminRevoke, adminApprove:
		// Consume the keyboard before a write, even if the store or send fails.
		r.clear()
		switch a.kind {
		case adminInvite:
			return r.adminIssueTargetInvite(a)
		case adminRevoke:
			return r.adminRevokeInvite(a.id)
		case adminApprove:
			return r.adminPromoteGuest(a.id)
		default:
			return r.adminSetUser(a)
		}
	}
	return r.stale()
}

func (r request) adminPanel() error {
	r.clear()
	users, err := r.acl.Users(r.ctx)
	if err != nil {
		return r.storageError()
	}
	active, requests := 1, 0 // The configured administrator always occupies one slot.
	for _, user := range users {
		if user.ID == r.adminID || user.Blocked {
			continue
		}
		active++
		if pendingHostRequest(user) {
			requests++
		}
	}
	m := r.adminMessages()
	d := &adminDialog{}
	return r.show(&dialogue{admin: d}, fmt.Sprintf(m.panel, r.adminID, active, access.MaxUsers, requests),
		d.row(m.invite, adminAction{kind: adminInvite}),
		d.row(m.personal, adminAction{kind: adminAskPersonal}),
		d.row(m.users, adminAction{kind: adminUsers}),
		d.row(m.links, adminAction{kind: adminLinks}),
		d.row(m.add, adminAction{kind: adminAskGrant}), r.homeButton())
}

func (r request) adminBack() []telegram.Button { return button(r.adminMessages().back, "admin") }

func (r request) adminConfirm(text string, a adminAction) error {
	d := &adminDialog{}
	return r.show(&dialogue{admin: d}, text, d.row(r.adminMessages().confirm, a), r.adminBack())
}

func (r request) adminPage(d *adminDialog, kind adminKind, page, last int) []telegram.Button {
	var row []telegram.Button
	if page > 0 {
		row = append(row, d.control(r.m.prev, adminAction{kind: kind, page: page - 1}))
	}
	if page < last {
		row = append(row, d.control(r.m.next, adminAction{kind: kind, page: page + 1}))
	}
	return row
}
