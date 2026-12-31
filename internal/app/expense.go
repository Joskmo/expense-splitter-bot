package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) spendPrompt(code string) string {
	return fmt.Sprintf(r.m.askSpend, code, domain.FormatMoney(1234, code))
}

func (r request) manualExpense(d *dialogue, text string) error {
	end := strings.IndexFunc(text, unicode.IsSpace)
	if end < 0 {
		return r.say(r.spendPrompt(d.currency), r.backButton(d.eventID))
	}
	amount, err := domain.ParseMoney(strings.ReplaceAll(text[:end], ",", "."), d.currency)
	comment := strings.TrimSpace(text[end:])
	if err != nil || comment == "" {
		return r.say(r.spendPrompt(d.currency), r.backButton(d.eventID))
	}
	return r.recordExpense(d, r.u.ID, amount, comment, nil)
}

func (r request) recordExpense(d *dialogue, updateID, amount int64, comment string, items []domain.Item) error {
	var event *domain.Event
	err := r.updateEvent(d.eventID, false, func(e *domain.Event) error {
		if e.CurrencyCode() != d.currency {
			return domain.ErrCurrencyMismatch
		}
		event = e
		err := e.Record(r.u.UserID, strconv.FormatInt(updateID, 10), amount, comment, items)
		if err != nil && !errors.Is(err, domain.ErrDuplicate) {
			return errInput
		}
		return err
	})
	if errors.Is(err, domain.ErrDuplicate) {
		return r.eventView(event, r.m.alreadySaved)
	}
	if errors.Is(err, domain.ErrCurrencyMismatch) {
		return r.currencyChanged(d.eventID)
	}
	if err != nil {
		return r.writeFailure(err, d.eventID, r.m.badExpense)
	}
	return r.eventView(event, fmt.Sprintf(r.m.savedExpense, money(amount, d.currency)))
}

func (r request) history(e *domain.Event) error {
	var text strings.Builder
	code := e.CurrencyCode()
	fmt.Fprintf(&text, "%s (%s)\n", r.m.history, code)
	if len(e.Expenses) == 0 {
		fmt.Fprintln(&text, r.m.noExpenses)
	}
	for _, x := range e.Expenses {
		fmt.Fprintf(&text, "%s — %s: %s\n", memberName(e, x.Payer), money(x.Amount, code), line(x.Comment))
	}
	return r.show(nil, text.String(), r.backButton(e.ID))
}

func (r request) balance(e *domain.Event) error {
	var text strings.Builder
	code := e.CurrencyCode()
	fmt.Fprintf(&text, "%s (%s)\n", r.m.balance, code)
	transfers := e.Transfers()
	if len(transfers) == 0 {
		fmt.Fprintln(&text, r.m.noTransfers)
	}
	for _, t := range transfers {
		fmt.Fprintf(&text, r.m.transfer, memberName(e, t.From), memberName(e, t.To), money(t.Amount, code))
	}
	return r.show(nil, text.String(), r.backButton(e.ID))
}
