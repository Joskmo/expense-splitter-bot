package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) manualExpense(id, text string) error {
	end := strings.IndexFunc(text, unicode.IsSpace)
	if end < 0 {
		return r.say(r.m.askSpend, r.backButton(id))
	}
	amount, err := domain.ParseAmount(text[:end])
	comment := strings.TrimSpace(text[end:])
	if err != nil || comment == "" {
		return r.say(r.m.askSpend, r.backButton(id))
	}
	return r.recordExpense(id, r.u.ID, amount, comment, nil)
}

func (r request) recordExpense(id string, updateID, amount int64, comment string, items []domain.Item) error {
	var event *domain.Event
	err := r.updateEvent(id, false, func(e *domain.Event) error {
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
	if err != nil {
		return r.writeFailure(err, id, r.m.badExpense)
	}
	return r.eventView(event, fmt.Sprintf(r.m.savedExpense, rubles(amount)))
}

func (r request) history(e *domain.Event) error {
	var text strings.Builder
	fmt.Fprintln(&text, r.m.history)
	if len(e.Expenses) == 0 {
		fmt.Fprintln(&text, r.m.noExpenses)
	}
	for _, x := range e.Expenses {
		fmt.Fprintf(&text, "%s — %s: %s\n", memberName(e, x.Payer), rubles(x.Amount), line(x.Comment))
	}
	return r.show(nil, text.String(), r.backButton(e.ID))
}

func (r request) balance(e *domain.Event) error {
	var text strings.Builder
	fmt.Fprintln(&text, r.m.balance)
	transfers := e.Transfers()
	if len(transfers) == 0 {
		fmt.Fprintln(&text, r.m.noTransfers)
	}
	for _, t := range transfers {
		fmt.Fprintf(&text, r.m.transfer, memberName(e, t.From), memberName(e, t.To), rubles(t.Amount))
	}
	return r.show(nil, text.String(), r.backButton(e.ID))
}

func rubles(amount int64) string { return domain.FormatAmount(amount) + " ₽" }
