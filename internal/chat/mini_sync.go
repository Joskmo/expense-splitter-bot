package chat

import (
	"context"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// miniCard binds a dashboard or expense detail to its Mini App target.
// mid is set on delivery; the Users lease guards stored bindings.
type miniCard struct {
	mid     int64
	eventID string
	expense int
	detail  *dialogue
}

func (r request) rememberMiniCard(mid int64) {
	if mid <= 0 {
		return
	}
	if r.card.eventID != "" {
		r.card.mid = mid
		r.storeCard(r.card)
	} else {
		r.storeCard(miniCard{})
	}
}

func (r request) refreshMiniCard(e *domain.Event, action string, number int) {
	uid := r.u.UserID
	card := r.storedCard()
	if card.mid <= 0 || card.eventID != e.ID || r.miniURL == "" {
		return
	}
	if r.dialog() != card.detail {
		return // Only the dialogue delivered with this card may be replaced.
	}
	if card.detail != nil {
		if number != card.expense {
			return
		}
		// Only these successful writes authorize and use the expense number.
		switch action {
		case "save", "edit", "delete", "restore", "purge":
		default:
			return
		}
	}
	store, stored := r.repo.(keyboardStore)
	editor, editable := r.tg.(messageEditor)
	if !stored || !editable {
		return
	}
	text, rows := r.eventCard(e, "")
	if text == "" {
		return
	}
	keyboard := r.renderedKeyboard(rows)
	ctx, cancel := context.WithTimeout(r.ctx, time.Second)
	defer cancel()
	if active, err := store.ActiveKeyboard(ctx, uid); err != nil || active != card.mid || ctx.Err() != nil {
		return
	}
	if editor.Edit(ctx, uid, card.mid, text, keyboard) != nil {
		return
	}
	r.storeCard(miniCard{mid: card.mid, eventID: e.ID})
	if card.detail != nil {
		r.setDialog(nil)
	}
}
