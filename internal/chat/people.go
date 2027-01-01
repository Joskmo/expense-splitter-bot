package chat

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const inspectMember actionKind = 90

func (r request) personAction(id string, a action) error {
	switch a.kind {
	case reissueInvite:
		return r.issueLink(id, a.member, "")
	case confirmKick:
		r.clear()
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
	case inspectMember:
		if m.ID != 1 {
			return r.memberDetail(e, m)
		}
	case chooseSponsor:
		if m.Sponsor == 0 {
			d := &dialogue{step: manualStep, eventID: id, sponsor: m.ID}
			return r.show(d, fmt.Sprintf(r.m.AskManual, line(m.Name)), r.backButton(id))
		}
	case askKick:
		if m.ID != 1 {
			d := &dialogue{eventID: id}
			return r.show(d, fmt.Sprintf(r.m.KickWarning, line(m.Name)),
				d.button(r.m.ConfirmKick, confirmKick, m.ID), eventButton(r.m.Cancel, "people", id))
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
			return application.ErrDenied
		}
		if _, err := e.Add(r.u.UserID, name, d.sponsor); err != nil {
			return errInput
		}
		updated = e
		return nil
	})
	if err != nil {
		return r.writeFailure(err, d.eventID, r.m.BadName)
	}
	return r.eventView(updated, r.m.AddedPerson)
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
		return r.writeFailure(err, id, r.m.BadName)
	}
	link := "https://t.me/" + r.username + "?start=" + token
	return r.show(nil, fmt.Sprintf(r.m.InviteLink, title, participant, link, expiry.UTC().Format("2006-01-02 15:04 UTC")),
		r.inviteAnotherButton(id), eventButton(r.m.People, "people", id), r.backButton(id))
}

func (r request) claimInvite(token string, allowed bool) error {
	joined, err := r.repo.ClaimEvent(r.ctx, token, r.u.UserID, r.u.Name, time.Now(), r.adminID)
	if err != nil {
		return r.inviteFailure(err, allowed)
	}
	if !allowed {
		r.guest = true
		r.scopes = make(map[string]bool, 1)
	}
	if r.guest {
		r.scopes[joined.ID] = true
	}
	return r.eventView(joined, r.m.Joined)
}

func validToken(token string) bool {
	return application.ValidToken(token)
}

func (r request) setDays(id, text string) error {
	days, err := strconv.Atoi(text)
	if err != nil || days < 1 || days > 365 {
		return r.say(r.m.BadTTL, r.backButton(id))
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
		return r.writeFailure(err, id, r.m.BadTTL)
	}
	return r.eventView(updated, fmt.Sprintf(r.m.TtlSet, days))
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
		return r.stale()
	}
	if err != nil {
		return r.writeFailure(err, id, r.m.Stale)
	}
	return r.eventView(updated, r.m.Kicked)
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
