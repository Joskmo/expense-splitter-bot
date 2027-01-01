package chat

import (
	"context"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/chat/widget"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type widgetSender interface {
	Widget(context.Context, int64, string) error
}

// sendMiniWidget handles the dashboard's snapshot action. Keep eventView as
// the plain-message fallback; opening the event itself needn't send a widget.
func (r request) sendMiniWidget(e *domain.Event) error {
	if r.u.UserID <= 0 {
		return application.ErrDenied
	}
	if e == nil || !r.allowsEvent(e.ID) {
		return r.denied()
	}
	viewer, active := e.MemberFor(r.u.UserID)
	if !active {
		return r.denied()
	}
	sender, supported := r.tg.(widgetSender)
	if r.miniURL == "" || !supported {
		return r.eventView(e, "")
	}

	html, err := widget.Render(e, viewer.ID, r.m, time.Now())
	if err == nil {
		if err := sender.Widget(r.ctx, r.u.UserID, html); err == nil {
			r.clear()
			return nil
		}
	}
	return r.eventView(e, "")
}
