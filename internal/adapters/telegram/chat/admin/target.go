package admin

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

func (f flow) askTarget(kind kind) error {
	d := &Dialog{input: kind}
	if f.Picker != nil {
		d.choose = d.row(messages(f.m).Choose, action{kind: actionChoose})
	}
	return f.Show(d, f.targetPrompt(d), d.choose, f.back())
}

func (f flow) targetPrompt(d *Dialog) string {
	m := messages(f.m)
	prompt := m.AskGrant
	if d.input == actionAskPersonal {
		prompt = m.AskPersonal
	}
	if len(d.choose) != 0 {
		prompt += "\n" + m.ChooseHint
	}
	return prompt + "\n" + m.TargetInput
}

func (f flow) retryTarget(d *Dialog, notice string) error {
	return f.Say(notice+"\n\n"+f.targetPrompt(d), d.choose, f.back())
}

func validTargetID(id int64) bool { return id > 0 && id <= application.MaxAdminID }

func (f flow) targetByID(d *Dialog, text string) error {
	m := messages(f.m)
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil || !validTargetID(id) || strconv.FormatInt(id, 10) != text {
		return f.retryTarget(d, m.BadID)
	}
	if id == f.AdminID {
		return f.retryTarget(d, m.AdminFixed)
	}
	user, found, err := f.ACL.User(f.ctx, id)
	if err != nil {
		return f.StorageError()
	}
	if found && user.Blocked {
		if d.input == actionAskPersonal {
			return f.retryTarget(d, m.TargetBlocked)
		}
		if !user.Guest {
			// A manually typed ID can restore an organizer only via an explicit confirmation.
			return f.confirmTarget(fmt.Sprintf(m.ConfirmRestore, id), action{kind: actionRestore, id: id})
		}
	}
	return f.previewTarget(d.input, id, "", false)
}

func (f flow) forwardTarget(d *Dialog) error {
	forward := f.u.Forward
	m := messages(f.m)
	switch {
	case forward.Kind == "hidden_user":
		return f.retryTarget(d, m.TargetHidden)
	case forward.Kind != "user":
		return f.retryTarget(d, m.TargetOrigin)
	case forward.Bot:
		return f.retryTarget(d, m.TargetBot)
	default:
		return f.identifiedTarget(d, forward.ID, forward.Name, forward.Username)
	}
}

func (f flow) identifiedTarget(d *Dialog, id int64, name, username string) error {
	m := messages(f.m)
	if !validTargetID(id) {
		return f.retryTarget(d, m.TargetInvalid)
	}
	if id == f.AdminID {
		return f.retryTarget(d, m.AdminFixed)
	}
	user, found, err := f.ACL.User(f.ctx, id)
	if err != nil {
		return f.StorageError()
	}
	if found {
		if notice := f.knownTargetNotice(user, d.input == actionAskGrant); notice != "" {
			return f.retryTarget(d, notice)
		}
	}
	identity := application.AdminUserName(name)
	if handle := targetUsername(username); handle != "" {
		identity += " · " + handle
	}
	return f.previewTarget(d.input, id, identity, true)
}

func targetUsername(username string) string {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if len(username) == 0 || len(username) > 32 || strings.ContainsFunc(username, func(ch rune) bool {
		return !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_')
	}) {
		return ""
	}
	return "@" + username
}

func (f flow) knownTargetNotice(user access.User, grant bool) string {
	m := messages(f.m)
	switch {
	case user.Blocked:
		return m.TargetBlocked
	case !user.Guest:
		return m.TargetOrganizer
	case grant:
		return f.guestGrantText(user)
	default:
		return ""
	}
}

func (f flow) previewTarget(kind kind, id int64, identity string, identified bool) error {
	m := messages(f.m)
	a := action{kind: actionGrant, id: id, identified: identified}
	text := fmt.Sprintf(m.ConfirmGrant, id)
	if kind == actionAskPersonal {
		a.kind = actionInvite
		text = fmt.Sprintf(m.ConfirmPersonal, id)
	}
	if identity != "" {
		text += "\n" + identity
	}
	return f.confirmTarget(text, a)
}

func (f flow) confirmTarget(text string, a action) error {
	return f.confirm(&Dialog{confirmingTarget: true}, text, a)
}

func (f flow) issueTargetInvite(a action) error {
	if a.id > 0 {
		user, found, err := f.ACL.User(f.ctx, a.id)
		if err != nil {
			return f.StorageError()
		}
		if found && (user.Blocked || a.identified) {
			if notice := f.knownTargetNotice(user, false); notice != "" {
				return f.Show(nil, notice, f.back())
			}
		}
	}
	return f.issueInvite(a.id)
}
