package chat

import (
	"context"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

type keyboardMessenger interface {
	SendScreen(context.Context, int64, string, [][]telegram.Button) (int64, error)
	ClearKeyboard(context.Context, int64, int64) error
}

type keyboardStore interface {
	ActiveKeyboard(context.Context, int64) (int64, error)
	SetActiveKeyboard(context.Context, int64, int64) error
}

func (r request) keyboardPorts() (keyboardStore, keyboardMessenger, bool) {
	store, stored := r.repo.(keyboardStore)
	messenger, supported := r.tg.(keyboardMessenger)
	return store, messenger, stored && supported
}

func (r request) callbackOrigin() int64 {
	if r.u.CallbackID == "" {
		return 0
	}
	if r.u.OriginID > 0 {
		return r.u.OriginID
	}
	return r.u.MessageID
}

func (r request) staleKeyboardCallback() bool {
	origin := r.callbackOrigin()
	if origin <= 0 {
		return false
	}
	store, messenger, ok := r.keyboardPorts()
	if !ok {
		return false
	}
	uid := r.u.UserID
	active, err := store.ActiveKeyboard(r.ctx, uid)
	if err != nil || origin >= active {
		return false
	}
	_ = messenger.ClearKeyboard(r.ctx, uid, origin)
	return true
}

func (r request) recordKeyboard(store keyboardStore, messenger keyboardMessenger, mid int64) {
	if mid <= 0 {
		return
	}
	uid := r.u.UserID
	previous, readErr := store.ActiveKeyboard(r.ctx, uid)
	if readErr == nil && previous == mid {
		return
	}
	// Persist the replacement before retiring markup, even if cleanup fails.
	if err := store.SetActiveKeyboard(r.ctx, uid, mid); err != nil || readErr != nil {
		return
	}
	if previous == 0 {
		previous = r.callbackOrigin()
	}
	if previous > 0 && previous != mid {
		_ = messenger.ClearKeyboard(r.ctx, uid, previous)
	}
}

func (r request) forgetEditedKeyboard(store keyboardStore) {
	uid := r.u.UserID
	if active, err := store.ActiveKeyboard(r.ctx, uid); err == nil && active == r.editMessageID {
		_ = store.SetActiveKeyboard(r.ctx, uid, 0)
	}
}
