package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
)

func (r request) adminAskTarget(kind adminKind) error {
	d := &adminDialog{input: kind}
	if _, ok := r.tg.(adminUserPicker); ok {
		d.choose = d.row(r.adminMessages().choose, adminAction{kind: adminChoose})
	}
	return r.show(&dialogue{admin: d}, r.adminTargetPrompt(d), d.choose, r.adminBack())
}

func (r request) adminTargetPrompt(d *adminDialog) string {
	m := r.adminMessages()
	prompt := m.askGrant
	if d.input == adminAskPersonal {
		prompt = m.askPersonal
	}
	if len(d.choose) != 0 {
		prompt += "\n" + m.chooseHint
	}
	return prompt + "\n" + m.targetInput
}

func (r request) adminRetryTarget(d *adminDialog, notice string) error {
	return r.say(notice+"\n\n"+r.adminTargetPrompt(d), d.choose, r.adminBack())
}

func validAdminTargetID(id int64) bool { return id > 0 && id <= maxAccessAdminID }

func (r request) adminTargetByID(d *adminDialog, text string) error {
	m := r.adminMessages()
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil || !validAdminTargetID(id) || strconv.FormatInt(id, 10) != text {
		return r.adminRetryTarget(d, m.badID)
	}
	if id == r.adminID {
		return r.adminRetryTarget(d, m.adminFixed)
	}
	user, found, err := r.acl.User(r.ctx, id)
	if err != nil {
		return r.storageError()
	}
	if found && user.Blocked {
		if d.input == adminAskPersonal {
			return r.adminRetryTarget(d, m.targetBlocked)
		}
		if !user.Guest {
			// A manually typed ID can restore an organizer only via an explicit confirmation.
			return r.adminConfirmTarget(fmt.Sprintf(m.confirmRestore, id), adminAction{kind: adminRestore, id: id})
		}
	}
	return r.adminPreviewTarget(d.input, id, "", false)
}

func (r request) adminForwardTarget(d *adminDialog) error {
	f := r.u.Forward
	m := r.adminMessages()
	switch {
	case f.Kind == "hidden_user":
		return r.adminRetryTarget(d, m.targetHidden)
	case f.Kind != "user":
		return r.adminRetryTarget(d, m.targetOrigin)
	case f.Bot:
		return r.adminRetryTarget(d, m.targetBot)
	default:
		return r.adminIdentifiedTarget(d, f.ID, f.Name, f.Username)
	}
}

func (r request) adminIdentifiedTarget(d *adminDialog, id int64, name, username string) error {
	m := r.adminMessages()
	if !validAdminTargetID(id) {
		return r.adminRetryTarget(d, m.targetInvalid)
	}
	if id == r.adminID {
		return r.adminRetryTarget(d, m.adminFixed)
	}
	user, found, err := r.acl.User(r.ctx, id)
	if err != nil {
		return r.storageError()
	}
	if found {
		if notice := r.adminKnownTargetNotice(user, d.input == adminAskGrant); notice != "" {
			return r.adminRetryTarget(d, notice)
		}
	}
	identity := adminUserName(name)
	if handle := adminTargetUsername(username); handle != "" {
		identity += " · " + handle
	}
	return r.adminPreviewTarget(d.input, id, identity, true)
}

func adminTargetUsername(username string) string {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if len(username) == 0 || len(username) > 32 || strings.ContainsFunc(username, func(ch rune) bool {
		return !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_')
	}) {
		return ""
	}
	return "@" + username
}

func (r request) adminKnownTargetNotice(user access.User, grant bool) string {
	m := r.adminMessages()
	switch {
	case user.Blocked:
		return m.targetBlocked
	case !user.Guest:
		return m.targetOrganizer
	case grant:
		return r.adminGuestGrantText(user)
	default:
		return ""
	}
}

func (r request) adminPreviewTarget(kind adminKind, id int64, identity string, identified bool) error {
	m := r.adminMessages()
	a := adminAction{kind: adminGrant, id: id, identified: identified}
	text := fmt.Sprintf(m.confirmGrant, id)
	if kind == adminAskPersonal {
		a.kind = adminInvite
		text = fmt.Sprintf(m.confirmPersonal, id)
	}
	if identity != "" {
		text += "\n" + identity
	}
	return r.adminConfirmTarget(text, a)
}

func (r request) adminConfirmTarget(text string, a adminAction) error {
	d := &adminDialog{confirmingTarget: true}
	return r.show(&dialogue{admin: d}, text, d.row(r.adminMessages().confirm, a), r.adminBack())
}

func (r request) adminIssueTargetInvite(a adminAction) error {
	if a.id > 0 {
		user, found, err := r.acl.User(r.ctx, a.id)
		if err != nil {
			return r.storageError()
		}
		if found && (user.Blocked || a.identified) {
			if notice := r.adminKnownTargetNotice(user, false); notice != "" {
				return r.show(nil, notice, r.adminBack())
			}
		}
	}
	return r.adminIssueInvite(a.id)
}
