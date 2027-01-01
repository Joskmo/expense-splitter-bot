package chat

import (
	"errors"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

var errCurrencyLocked = errors.New("event currency locked by an expense")

func (r request) setCurrency(id, code string) error {
	var updated *domain.Event
	err := r.updateEvent(id, true, func(e *domain.Event) error {
		if len(e.Expenses) != 0 {
			return errCurrencyLocked
		}
		if err := e.SetCurrency(r.u.UserID, code); err != nil {
			return errInput
		}
		updated = e
		return nil
	})
	if errors.Is(err, errCurrencyLocked) {
		return r.show(nil, r.m.CurrencyLocked, r.backButton(id))
	}
	if err != nil {
		return r.writeFailure(err, id, r.m.BadCurrency)
	}
	return r.eventView(updated, "")
}

func (r request) currencyChanged(id string) error {
	return r.show(nil, r.m.CurrencyChanged, eventButton(r.m.Spend, "spend", id), r.backButton(id))
}

func money(amount int64, code string) string {
	text := domain.FormatMoney(amount, code) + " " + code
	if code == "RUB" {
		text += " (₽)"
	}
	return text
}
