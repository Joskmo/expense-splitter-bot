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

// admit returns true only when normal routing may continue. An access start
// is handled here, never by event invitation routing.
func (r request) admit() (bool, error) {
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
	}

	payload := r.startPayload()
	prefixed := strings.HasPrefix(payload, access.Prefix)
	if !prefixed || len(payload) != len(access.Prefix)+inviteTokenSize {
		if allowed {
			return true, nil
		}
		r.clear()
		return false, r.accessRequired(prefixed && len(payload) != inviteTokenSize)
	}

	r.clear()
	if !validToken(payload) {
		return false, r.accessRequired(true)
	}
	if !allowed {
		redeemed, err := r.acl.Redeem(r.ctx, domain.Hash(payload), r.u.UserID, r.u.Name, time.Now())
		if err != nil {
			return false, r.accessError()
		}
		if !redeemed {
			return false, r.accessRequired(true)
		}
	}
	return false, r.home()
}

func (r request) startPayload() string {
	// The Telegram decoder only forwards input from the sender's private chat.
	if r.u.CallbackID != "" || r.u.Data != "" || r.u.PhotoID != "" {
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

func (r request) accessRequired(invalid bool) error {
	text := "You need an invitation to use this bot. Your Telegram ID: %d. Ask the administrator for an access invite, then open it in this private chat."
	if localized("", r.u.Language) == &ru {
		text = "Для доступа к боту нужно приглашение. Ваш ID в Telegram: %d. Попросите администратора прислать ссылку-приглашение и откройте её в этом личном чате."
		if invalid {
			text = "Эта ссылка-приглашение недействительна или недоступна для вас. " + text
		}
	} else if invalid {
		text = "This invite is invalid or unavailable to you. " + text
	}
	return r.say(fmt.Sprintf(text, r.u.UserID))
}

func (r request) accessBlocked() error {
	text := "Your access is blocked. Contact the administrator and provide your Telegram ID: %d."
	if localized("", r.u.Language) == &ru {
		text = "Ваш доступ заблокирован. Обратитесь к администратору и сообщите ваш ID в Telegram: %d."
	}
	return r.say(fmt.Sprintf(text, r.u.UserID))
}

func (r request) accessError() error {
	r.clear()
	return errors.Join(errAccessUnavailable, r.say(r.m.storageError))
}
