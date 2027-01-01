package chat

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	maxAccessAdminID = application.MaxAdminID
	inviteTokenSize  = 32 // Raw URL base64 encoding of 24 bytes.
)

var errAccessUnavailable = errors.New("bot access check unavailable")

func (r request) isAdmin() bool { return r.u.UserID > 0 && r.u.UserID == r.adminID }

func (r request) actor() application.Actor {
	return application.Actor{ID: r.u.UserID, Name: r.u.Name, Language: r.u.Language,
		Guest: r.guest, HostRequested: r.hostRequested, Scopes: r.scopes}
}

func (r *request) reloadActor() (found, blocked bool, err error) {
	a, found, blocked, err := application.LookupActor(r.ctx, r.acl, r.adminID, r.actor())
	r.guest, r.hostRequested, r.scopes = a.Guest, a.HostRequested, a.Scopes
	return found, blocked, err
}

func (r request) allowsEvent(id string) bool { return r.actor().AllowsEvent(id) }

func (r request) loadEvent(id string, owner bool) *domain.Event {
	e, _ := r.openEvent(id, owner)
	return e
}

func (r request) openEvent(id string, owner bool) (*domain.Event, error) {
	a := r.actor()
	e, err := a.Open(r.ctx, r.repo, id)
	if err != nil {
		return nil, err
	}
	if owner && !a.CanAccess(e, true) {
		return nil, application.ErrDenied
	}
	return e, nil
}

func (r request) openFailure(err error) error {
	if errors.Is(err, application.ErrDenied) || errors.Is(err, application.ErrInvalid) {
		return r.denied()
	}
	return r.storageError()
}

func (r request) canAccess(e *domain.Event, owner bool) bool {
	return r.actor().CanAccess(e, owner)
}

func (r request) updateEvent(id string, owner bool, mutate func(*domain.Event) error) error {
	return r.actor().UpdateEvent(r.ctx, r.repo, id, owner, mutate)
}

// admit sets the request's role and handles both kinds of invitation before
// normal routing. Only admitted users may continue to that routing.
func (r *request) admit() (bool, error) {
	allowed, blocked, err := r.reloadActor()
	if err != nil {
		return false, r.accessError()
	}
	if blocked {
		return false, r.accessBlocked()
	}
	if d := r.dialog(); allowed && d != nil && d.eventID != "" && !r.allowsEvent(d.eventID) {
		r.clear()
	}

	payload := r.startPayload()
	if payload == "" {
		if allowed {
			return true, nil
		}
		return false, r.accessRequired()
	}

	r.clear()
	if !allowed {
		r.Invalidate(r.u.UserID)
	}
	if !application.ValidToken(payload) {
		return false, r.invalidInvite(allowed)
	}
	switch {
	case len(payload) == inviteTokenSize:
		return false, r.claimInvite(payload, allowed)
	case len(payload) == len(access.Prefix)+inviteTokenSize && strings.HasPrefix(payload, access.Prefix):
		return false, r.redeemAccessInvite(payload, allowed)
	default:
		return false, r.invalidInvite(allowed)
	}
}

func (r request) redeemAccessInvite(payload string, allowed bool) error {
	if allowed && !r.guest {
		return r.home()
	}
	redeemed, err := r.acl.Redeem(r.ctx, domain.Hash(payload), r.u.UserID, r.u.Name, time.Now(), r.adminID)
	if err != nil {
		return r.inviteFailure(err, allowed)
	}
	if !redeemed {
		return r.invalidInvite(allowed)
	}
	r.guest, r.hostRequested, r.scopes = false, false, nil
	return r.home()
}

func (r request) startPayload() string {
	// The Telegram decoder only forwards input from the sender's private chat.
	if r.u.CallbackID != "" || r.u.Data != "" || r.u.PhotoID != "" || r.u.Forward != nil || r.u.Shared != nil {
		return ""
	}
	text := strings.TrimSpace(r.u.Text)
	if !strings.HasPrefix(text, "/start") {
		return ""
	}
	args := strings.Fields(text)
	if len(args) == 2 {
		if cmd, ok := r.commandForBot(args[0]); ok && cmd == "/start" {
			return args[1]
		}
	}
	return ""
}

func (r request) accessRequired() error {
	r.clearAccessState()
	return r.say(fmt.Sprintf(r.m.AccessRequired, r.u.UserID))
}

func (r request) invalidInvite(allowed bool) error {
	if allowed {
		return r.say(r.m.BadInvite, r.homeButton())
	}
	return r.say(r.m.BadInvite)
}

func (r request) inviteFailure(err error, allowed bool) error {
	switch {
	case errors.Is(err, access.ErrFull):
		return r.say(fmt.Sprintf(r.m.AccessFull, access.MaxUsers))
	case errors.Is(err, access.ErrBlocked):
		return r.accessBlocked()
	case errors.Is(err, access.ErrInvalidInvite):
		return r.invalidInvite(allowed)
	default:
		return r.accessError()
	}
}

func (r request) accessBlocked() error {
	r.clearAccessState()
	text := "Your access is blocked. Contact the administrator and provide your Telegram ID: %d."
	if r.m == &i18n.RU {
		text = "Ваш доступ заблокирован. Обратитесь к администратору и сообщите ваш ID в Telegram: %d."
	}
	return r.say(fmt.Sprintf(text, r.u.UserID))
}

func (r request) accessError() error {
	r.clearAccessState()
	return errors.Join(errAccessUnavailable, r.say(r.m.StorageError))
}

func (r request) clearAccessState() {
	r.clear()
	r.Invalidate(r.u.UserID)
}
