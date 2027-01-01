package chat

import (
	"context"
	"fmt"

	tg "github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Draft copies the current chat preview while the caller holds the user's lease.
func (b *Bot) Draft(uid int64, eventID, nonce string) (tg.Draft, bool) {
	r := request{Bot: b, u: telegram.Update{UserID: uid}}
	d := r.dialog()
	if nonce == "" || d == nil || d.nonce != nonce || d.eventID != eventID ||
		d.step != receiptStep || d.receipt == nil || d.receipt.revision != nil {
		return tg.Draft{}, false
	}
	x := d.receipt
	if len(x.items) == 0 || len(x.kept) != len(x.items) || len(x.excluded) != len(x.items) {
		return tg.Draft{}, false
	}
	rows := make([]domain.ReceiptLine, len(x.items))
	for i, item := range x.items {
		rows[i].Item = item
		if !x.excluded[i] {
			rows[i].Kept = x.kept[i]
		}
	}
	return tg.Draft{Currency: d.currency, Snapshot: x.snapshot, UpdateID: x.updateID, Lines: rows}, true
}

// Saved clears the committed chat draft and best-effort confirms it in chat.
// The caller holds the user's lease from reading the draft through this call.
func (b *Bot) Saved(ctx context.Context, a application.Actor, lang, eventID, currency string, amount int64) {
	r := b.bridgeRequest(ctx, a, lang)
	r.clear()
	if b.tg != nil {
		_ = r.sayNew(fmt.Sprintf(r.m.SavedExpense, money(amount, currency)), r.backButton(eventID))
	}
}

// Refresh updates a matching chat card while the caller holds the user's lease.
func (b *Bot) Refresh(ctx context.Context, a application.Actor, lang string, e *domain.Event, action string, number int) {
	r := b.bridgeRequest(ctx, a, lang)
	r.refreshMiniCard(e, action, number)
}

func (b *Bot) bridgeRequest(ctx context.Context, a application.Actor, lang string) request {
	return request{Bot: b, ctx: ctx, u: telegram.Update{UserID: a.ID, Name: a.Name, Language: a.Language},
		miniURL: b.miniOrigin(), m: i18n.Localized(lang, a.Language),
		guest: a.Guest, hostRequested: a.HostRequested, scopes: a.Scopes}
}
