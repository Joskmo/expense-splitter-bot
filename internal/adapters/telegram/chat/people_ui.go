package chat

import (
	"fmt"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) people(e *domain.Event, page int) error {
	from, to, ok := pageBounds(len(e.Members), page)
	if !ok {
		return r.stale()
	}

	owner := e.Owner == r.u.UserID
	d := &dialogue{eventID: e.ID}
	var rows [][]telegram.Button
	if owner {
		rows = append(rows, eventButton(r.m.Invite, "invite", e.ID), eventButton(r.m.Manual, "manual", e.ID))
	}
	var text strings.Builder
	fmt.Fprintln(&text, r.m.People)
	for _, m := range e.Members[from:to] {
		label := memberLabel(m)
		fmt.Fprintln(&text, label+r.memberStatus(e, m))
		if owner && m.Active && m.ID != 1 {
			rows = append(rows, d.button(label, inspectMember, m.ID))
		}
	}
	rows = r.paginate(rows, "people:"+e.ID, page, len(e.Members))
	if len(d.actions) == 0 {
		d = nil
	}
	return r.show(d, text.String(), append(rows, r.backButton(e.ID))...)
}

func (r request) memberDetail(e *domain.Event, m domain.Member) error {
	reissue, remove, back := "Reissue link", "Remove participant", "Back to participants"
	if r.m == &i18n.RU {
		reissue, remove, back = "Выпустить новую ссылку", "Удалить участника", "К участникам"
	}
	d := &dialogue{eventID: e.ID}
	var rows [][]telegram.Button
	if pending(m) {
		rows = append(rows, d.button(reissue, reissueInvite, m.ID))
	}
	rows = append(rows, d.button(remove, askKick, m.ID), eventButton(back, "people", e.ID))
	return r.show(d, line(e.Title)+"\n\n"+memberLabel(m)+r.memberStatus(e, m), rows...)
}

func memberLabel(m domain.Member) string {
	// Put the ID first so names stay distinguishable even if Telegram clips them.
	return fmt.Sprintf("%d. %s", m.ID, line(m.Name))
}

func (r request) memberStatus(e *domain.Event, m domain.Member) string {
	switch {
	case !m.Active:
		return r.m.RemovedTag
	case m.ID == 1:
		return r.m.OwnerTag
	case m.Sponsor != 0:
		return fmt.Sprintf(r.m.SponsorTag, memberName(e, m.Sponsor))
	case pending(m):
		return r.m.PendingTag
	case r.m == &i18n.RU:
		return " (вступил)"
	default:
		return " (joined)"
	}
}

func (r request) inviteAnotherButton(id string) []telegram.Button {
	label := "Invite another"
	if r.m == &i18n.RU {
		label = "Пригласить ещё"
	}
	return eventButton(label, "invite", id)
}

func (r request) sponsors(e *domain.Event, page int) error {
	var sponsors []domain.Member
	for _, m := range e.Members {
		if m.Active && m.Sponsor == 0 {
			sponsors = append(sponsors, m)
		}
	}
	from, to, ok := pageBounds(len(sponsors), page)
	if !ok {
		return r.stale()
	}
	d := &dialogue{eventID: e.ID}
	var rows [][]telegram.Button
	for _, m := range sponsors[from:to] {
		label := memberLabel(m)
		if pending(m) {
			label += r.m.PendingTag
		}
		rows = append(rows, d.button(label, chooseSponsor, m.ID))
	}
	rows = r.paginate(rows, "manual:"+e.ID, page, len(sponsors))
	return r.show(d, r.m.ChooseSponsor, append(rows, r.backButton(e.ID))...)
}
