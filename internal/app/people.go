package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (r request) people(e *domain.Event, page int) error {
	from, to, ok := pageBounds(len(e.Members), page)
	if !ok {
		return r.stale()
	}
	d := &dialogue{eventID: e.ID}
	var rows [][]telegram.Button
	var text strings.Builder
	fmt.Fprintln(&text, r.m.people)
	for _, m := range e.Members[from:to] {
		name := line(m.Name)
		description := name
		switch {
		case !m.Active:
			description += r.m.removedTag
		case m.ID == 1:
			description += r.m.ownerTag
		case m.Sponsor != 0:
			description += fmt.Sprintf(r.m.sponsorTag, memberName(e, m.Sponsor))
		case pending(m):
			description += r.m.pendingTag
		}
		fmt.Fprintln(&text, description)
		if e.Owner == r.u.UserID && m.Active && m.ID != 1 {
			rows = append(rows, d.button(fmt.Sprintf(r.m.removePerson, name), askKick, m.ID))
			if pending(m) {
				rows = append(rows, d.button(fmt.Sprintf(r.m.reissue, name), reissueInvite, m.ID))
			}
		}
	}
	rows = r.paginate(rows, "people:"+e.ID, page, len(e.Members))
	if e.Owner == r.u.UserID {
		rows = append(rows, eventButton(r.m.invite, "invite", e.ID), eventButton(r.m.manual, "manual", e.ID))
	}
	if len(d.actions) == 0 {
		d = nil
	}
	return r.show(d, text.String(), append(rows, r.backButton(e.ID))...)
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
		label := line(m.Name)
		if pending(m) {
			label += r.m.pendingTag
		}
		rows = append(rows, d.button(label, chooseSponsor, m.ID))
	}
	rows = r.paginate(rows, "manual:"+e.ID, page, len(sponsors))
	return r.show(d, r.m.chooseSponsor, append(rows, r.backButton(e.ID))...)
}

func (r request) personAction(id string, a action) error {
	switch a.kind {
	case reissueInvite:
		return r.issueLink(id, a.member, "")
	case confirmKick:
		return r.kick(id, a.member)
	}
	e := r.loadEvent(id, true)
	if e == nil {
		r.clear()
		return r.denied()
	}
	m, ok := member(e, a.member)
	if !ok || !m.Active {
		r.clear()
		return r.stale()
	}
	switch a.kind {
	case chooseSponsor:
		if m.Sponsor == 0 {
			d := &dialogue{step: manualStep, eventID: id, sponsor: m.ID}
			return r.show(d, fmt.Sprintf(r.m.askManual, line(m.Name)), r.backButton(id))
		}
	case askKick:
		if m.ID != 1 {
			d := &dialogue{eventID: id}
			return r.show(d, fmt.Sprintf(r.m.kickWarning, line(m.Name)),
				d.button(r.m.confirmKick, confirmKick, m.ID), eventButton(r.m.cancel, "people", id))
		}
	}
	return r.stale()
}

func (r request) addPerson(d *dialogue, name string) error {
	if d.step == inviteStep {
		return r.issueLink(d.eventID, 0, name)
	}
	var updated *domain.Event
	err := r.updateEvent(d.eventID, true, func(e *domain.Event) error {
		if sponsor, ok := member(e, d.sponsor); !ok || !sponsor.Active || sponsor.Sponsor != 0 {
			return errDenied
		}
		if _, err := e.Add(r.u.UserID, name, d.sponsor); err != nil {
			return errInput
		}
		updated = e
		return nil
	})
	if err != nil {
		return r.writeFailure(err, d.eventID, r.m.badName)
	}
	return r.eventView(updated, r.m.addedPerson)
}

func (r request) issueLink(id string, memberID int, name string) error {
	var token, title, participant string
	var expiry time.Time
	err := r.updateEvent(id, true, func(e *domain.Event) error {
		seat := memberID
		var err error
		if seat == 0 {
			seat, err = e.Add(r.u.UserID, name, 0)
			if err != nil {
				return errInput
			}
		}
		token, err = e.Issue(r.u.UserID, seat, time.Now())
		if err != nil {
			return errInput
		}
		m, _ := member(e, seat)
		title, participant = line(e.Title), line(m.Name)
		expiry = m.Expires
		return nil
	})
	if err != nil {
		if errors.Is(err, errInput) && memberID != 0 {
			r.clear()
			return r.stale()
		}
		return r.writeFailure(err, id, r.m.badName)
	}
	link := "https://t.me/" + r.username + "?start=" + token
	return r.show(nil, fmt.Sprintf(r.m.inviteLink, title, participant, link, expiry.UTC().Format("2006-01-02 15:04 UTC")),
		eventButton(r.m.people, "people", id), r.backButton(id))
}

func (r request) claimInvite(token string) error {
	if !validToken(token) {
		return r.say(r.m.badInvite, r.homeButton())
	}
	id, err := r.repo.FindInvite(r.ctx, domain.Hash(token))
	if err != nil || id == "" {
		return r.say(r.m.badInvite, r.homeButton())
	}
	var joined *domain.Event
	err = r.repo.Update(r.ctx, id, func(e *domain.Event) error {
		if e.Claim(r.u.UserID, token, time.Now()) != nil {
			return errInput
		}
		joined = e
		return nil
	})
	if errors.Is(err, errInput) {
		return r.say(r.m.badInvite, r.homeButton())
	}
	if err != nil {
		return r.storageError()
	}
	return r.eventView(joined, r.m.joined)
}

func validToken(token string) bool {
	return len(token) > 0 && len(token) <= 64 && !strings.ContainsFunc(token, func(c rune) bool {
		return !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-')
	})
}

func (r request) setDays(id, text string) error {
	days, err := strconv.Atoi(text)
	if err != nil || days < 1 || days > 365 {
		return r.say(r.m.badTTL, r.backButton(id))
	}
	var updated *domain.Event
	err = r.updateEvent(id, true, func(e *domain.Event) error {
		if err := e.SetDays(r.u.UserID, days); err != nil {
			return errInput
		}
		updated = e
		return nil
	})
	if err != nil {
		return r.writeFailure(err, id, r.m.badTTL)
	}
	return r.eventView(updated, fmt.Sprintf(r.m.ttlSet, days))
}

func (r request) kick(id string, memberID int) error {
	var updated *domain.Event
	err := r.updateEvent(id, true, func(e *domain.Event) error {
		if err := e.Kick(r.u.UserID, memberID); err != nil {
			return errInput
		}
		updated = e
		return nil
	})
	if errors.Is(err, errInput) {
		r.clear()
		return r.stale()
	}
	if err != nil {
		return r.writeFailure(err, id, r.m.stale)
	}
	return r.eventView(updated, r.m.kicked)
}

func member(e *domain.Event, id int) (domain.Member, bool) {
	if id < 1 || id > len(e.Members) || e.Members[id-1].ID != id {
		return domain.Member{}, false
	}
	return e.Members[id-1], true
}

func memberName(e *domain.Event, id int) string {
	m, _ := member(e, id)
	return line(m.Name)
}

func pending(m domain.Member) bool { return m.Active && m.UserID == 0 && m.Sponsor == 0 }
