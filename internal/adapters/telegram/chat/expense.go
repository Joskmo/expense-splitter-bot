package chat

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) manualExpense(d *dialogue, text string) error {
	if d.amount > 0 {
		// A repeated amount message is not a comment.
		if _, err := parseSpendAmount(text, d.currency); err == nil || !validExpenseComment(text) {
			return r.askExpenseComment(d)
		}
		return r.recordExpense(d, r.u.ID, domain.ExpenseDraft{Amount: d.amount, Comment: text})
	}

	input, comment := text, ""
	if end := strings.IndexFunc(text, unicode.IsSpace); end >= 0 {
		input, comment = text[:end], strings.TrimSpace(text[end:])
	}
	amount, err := parseSpendAmount(input, d.currency)
	if err != nil || (comment != "" && !validExpenseComment(comment)) {
		return r.say(r.spendPrompt(d.currency), r.backButton(d.eventID))
	}
	if comment != "" {
		return r.recordExpense(d, r.u.ID, domain.ExpenseDraft{Amount: amount, Comment: comment})
	}

	e, err := r.openEvent(d.eventID, false)
	if err != nil {
		r.clear()
		return r.openFailure(err)
	}
	if e.CurrencyCode() != d.currency {
		return r.currencyChanged(d.eventID)
	}
	return r.askExpenseComment(&dialogue{step: spendStep, eventID: d.eventID, currency: d.currency, amount: amount})
}

func parseSpendAmount(text, code string) (int64, error) {
	return domain.ParseMoney(strings.ReplaceAll(text, ",", "."), code)
}

func validExpenseComment(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= 160
}

func (r request) recordExpense(d *dialogue, updateID int64, draft domain.ExpenseDraft) error {
	var snapshot string
	if x := d.receipt; x != nil {
		if x.snapshot == "" {
			return r.staleReceipt(d.eventID)
		}
		snapshot = x.snapshot
	}
	event, err := r.actor().Record(r.ctx, r.repo, d.eventID, application.Entry{
		Key:                strconv.FormatInt(updateID, 10),
		Currency:           d.currency,
		Snapshot:           snapshot,
		Draft:              draft,
		At:                 time.Now().UTC(),
		AllowCurrentRoster: d.step == spendStep && d.receipt == nil,
	})
	if errors.Is(err, domain.ErrDuplicate) {
		return r.eventView(event, r.m.AlreadySaved)
	}
	if errors.Is(err, domain.ErrCurrencyMismatch) {
		return r.currencyChanged(d.eventID)
	}
	if errors.Is(err, domain.ErrExpenseStale) {
		return r.staleReceipt(d.eventID)
	}
	if errors.Is(err, application.ErrInvalid) {
		err = errInput
	}
	if err != nil {
		return r.writeFailure(err, d.eventID, r.m.BadExpense)
	}
	if d.step == spendStep {
		saved := event.Expenses[len(event.Expenses)-1]
		return r.eventView(event, r.expenseSaved(saved, d.currency))
	}
	return r.eventView(event, fmt.Sprintf(r.m.SavedExpense, money(draft.Amount, d.currency)))
}
