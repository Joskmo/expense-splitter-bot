package app

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	maxAccessAdminID = 4503599627370495
	inviteTokenSize  = 32 // Raw URL base64 encoding of 24 bytes.
)

var errAccessUnavailable = errors.New("bot access check unavailable")

func hasAccessStore(store access.Store) bool {
	if store == nil {
		return false
	}
	v := reflect.ValueOf(store)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return !v.IsNil()
	default:
		return true
	}
}

func (r request) isAdmin() bool { return r.u.UserID > 0 && r.u.UserID == r.adminID }

func (r request) allowsEvent(id string) bool { return !r.guest || r.scopes[id] }

// admit sets the request's role and handles both kinds of invitation before
// normal routing. Only admitted users may continue to that routing.
func (r *request) admit() (bool, error) {
	allowed := r.isAdmin()
	if !allowed {
		user, found, err := r.acl.User(r.ctx, r.u.UserID)
		if err != nil {
			return false, r.accessError()
		}
		if found && user.Blocked {
			r.clear()
			return false, r.accessBlocked()
		}
		allowed = found
		if found && user.Guest {
			ids, err := r.acl.GuestEvents(r.ctx, r.u.UserID)
			if err != nil {
				return false, r.accessError()
			}
			r.guest, r.hostRequested = true, user.Requested
			r.scopes = make(map[string]bool, len(ids))
			for _, id := range ids {
				r.scopes[id] = true
			}
			if d := r.steps[r.u.UserID]; d != nil && d.eventID != "" && !r.allowsEvent(d.eventID) {
				r.clear()
			}
		}
	}

	payload := r.startPayload()
	if payload == "" {
		if allowed {
			return true, nil
		}
		r.clear()
		return false, r.accessRequired()
	}

	r.clear()
	if !validToken(payload) {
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
	return r.say(fmt.Sprintf(r.m.accessRequired, r.u.UserID))
}

func (r request) invalidInvite(allowed bool) error {
	if allowed {
		return r.say(r.m.badInvite, r.homeButton())
	}
	return r.say(r.m.badInvite)
}

func (r request) inviteFailure(err error, allowed bool) error {
	switch {
	case errors.Is(err, access.ErrFull):
		return r.say(fmt.Sprintf(r.m.accessFull, access.MaxUsers))
	case errors.Is(err, access.ErrBlocked):
		return r.accessBlocked()
	case errors.Is(err, access.ErrInvalidInvite):
		return r.invalidInvite(allowed)
	default:
		return r.accessError()
	}
}

func (r request) accessBlocked() error {
	text := "Your access is blocked. Contact the administrator and provide your Telegram ID: %d."
	if r.m == &ru {
		text = "Ваш доступ заблокирован. Обратитесь к администратору и сообщите ваш ID в Telegram: %d."
	}
	return r.say(fmt.Sprintf(text, r.u.UserID))
}

func (r request) accessError() error {
	r.clear()
	return errors.Join(errAccessUnavailable, r.say(r.m.storageError))
}
