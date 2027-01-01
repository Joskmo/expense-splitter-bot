package chat

import (
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
)

func (r request) guestHome() (string, []telegram.Button) {
	scope := "Guest access: you can only open events you joined by invitation."
	pending := "Your request to host is pending administrator approval."
	label := "I want to host"
	if r.m == &i18n.RU {
		scope = "Гостевой доступ: вам доступны только события, к которым вы присоединились по приглашению."
		pending = "Ваш запрос на создание событий ожидает одобрения администратора."
		label = "Хочу создать своё событие"
	}
	if r.hostRequested {
		return scope + "\n" + pending, nil
	}
	return scope, button(label, "host_request")
}

func (r request) requestHosting() error {
	if !r.guest {
		return r.denied()
	}
	if r.hostRequested {
		return r.home()
	}
	changed, err := r.acl.RequestHost(r.ctx, r.u.UserID)
	if err != nil {
		return r.accessError()
	}
	if !changed {
		return r.stale()
	}
	r.hostRequested = true
	return r.home()
}
