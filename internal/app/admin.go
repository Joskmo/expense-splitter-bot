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
)

type adminAction struct {
	kind adminKind
	id   int64
	page int
}

type adminDialog struct {
	input   adminKind
	nonce   string
	actions map[string]adminAction
}

// A callback is only valid on the administrator's current keyboard.
func (d *adminDialog) control(label string, a adminAction) telegram.Button {
	if d.actions == nil {
		d.nonce = rand.Text()
		d.actions = make(map[string]adminAction)
	}
	data := "admin:" + d.nonce + ":" + strconv.Itoa(len(d.actions))
	d.actions[data] = a
	return telegram.Button{Text: label, Data: data}
}

func (d *adminDialog) row(label string, a adminAction) []telegram.Button {
	return []telegram.Button{d.control(label, a)}
}

func (r request) adminRoute() (bool, error) {
	d := r.steps[r.u.UserID]
	switch {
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
		return true, r.adminDispatch(a)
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
	return true, r.adminTarget(d.admin.input, r.u.Text)
}

func (r request) adminDispatch(a adminAction) error {
	switch a.kind {
	case adminAskGrant, adminAskPersonal:
		return r.adminAskTarget(a.kind, "")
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
			return r.adminIssueInvite(a.id)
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

func (r request) adminBack() []telegram.Button { return button(r.m.back, "admin") }

func (r request) adminAskTarget(kind adminKind, notice string) error {
	m := r.adminMessages()
	prompt := m.askGrant
	if kind == adminAskPersonal {
		prompt = m.askPersonal
	}
	return r.show(&dialogue{admin: &adminDialog{input: kind}}, notice+prompt, r.adminBack())
}

func (r request) adminTarget(kind adminKind, text string) error {
	m := r.adminMessages()
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil || id <= 0 || id >= 1<<52 || strconv.FormatInt(id, 10) != text {
		return r.adminAskTarget(kind, m.badID+"\n\n")
	}
	if id == r.adminID {
		return r.adminAskTarget(kind, m.adminFixed+"\n\n")
	}
	if kind == adminAskPersonal {
		return r.adminConfirm(fmt.Sprintf(m.confirmPersonal, id), adminAction{kind: adminInvite, id: id})
	}
	return r.adminConfirm(fmt.Sprintf(m.confirmGrant, id), adminAction{kind: adminGrant, id: id})
}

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
