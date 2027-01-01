package app

import (
	"errors"
	"fmt"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (r request) canPurgeReceipt(e *domain.Event, x *domain.Expense) bool {
	if !x.IsReceipt() || !r.allowsEvent(e.ID) {
		return false
	}
	viewer, active := e.MemberFor(r.u.UserID)
	return active && (viewer.ID == x.Payer || (!r.guest && r.u.UserID == e.Owner))
}

func (r request) purgeButton(d *dialogue) []telegram.Button {
	return d.button(r.revisionText("Delete permanently", "Удалить навсегда"), revPurge, 0)
}

func (r request) reviewPurgeReceipt(e *domain.Event, x *domain.Expense, v revision) error {
	if !r.canPurgeReceipt(e, x) {
		return r.revisionDenied()
	}
	_, number := historyFind(e, x.Key)
	code := e.CurrencyCode()
	d := &dialogue{eventID: e.ID, currency: code, revision: &v}
	labels := r.historyLabels()
	title := r.revisionText("Permanently delete this receipt?", "Удалить этот чек навсегда?")
	warning := r.revisionText("The receipt and all its revisions will be permanently deleted and cannot be restored.",
		"Чек и все его версии будут удалены навсегда. Восстановить их нельзя.")
	impact := r.revisionText("This expense will no longer count in totals or balances.",
		"Расход больше не будет учитываться в итогах и балансах.")
	if x.Deleted {
		impact = r.revisionText("This expense is already excluded from totals and balances. Deleting it permanently will not change balances.",
			"Расход уже не учитывается в итогах и балансах. Удаление навсегда не изменит балансы.")
	}
	text := fmt.Sprintf("%s\n\n%s #%d\n%s: %s\n%s: %s\n\n%s\n%s", title, labels.expense, number,
		labels.payer, historyMemberName(e, x.Payer, labels), r.revisionText("Amount", "Сумма"), money(x.Amount, code), warning, impact)
	cancel := d.button(r.m.cancel, revCancel, 0)
	confirm := d.button(r.revisionText("Yes, delete forever", "Да, удалить навсегда"), revPurgeConfirm, 0)
	confirm[0].Style = "danger"
	return r.show(d, text, cancel, confirm)
}

func (r request) confirmPurgeReceipt(id, code string, v revision) error {
	// Consume the keyboard before trying the write, even on failure.
	r.clear()
	var updated *domain.Event
	err := r.updateEvent(id, v.receiptsOnly, func(e *domain.Event) error {
		if e.CurrencyCode() != code {
			return domain.ErrCurrencyMismatch
		}
		x := revisionExpense(e, v.key)
		if x == nil || x.Version() != v.version {
			return domain.ErrExpenseStale
		}
		if !r.canPurgeReceipt(e, x) {
			return domain.ErrExpenseDenied
		}
		if err := e.PurgeReceipt(r.u.UserID, v.key, v.version); err != nil {
			return err
		}
		updated = e
		return nil
	})

	switch {
	case err == nil:
		notice := r.revisionText("Receipt permanently deleted.", "Чек удалён навсегда.")
		return r.historyList(updated, v.from, v.receiptsOnly, notice)
	case errors.Is(err, errDenied), errors.Is(err, domain.ErrExpenseDenied):
		return r.revisionDenied()
	case errors.Is(err, domain.ErrExpenseStale), errors.Is(err, domain.ErrCurrencyMismatch):
		return r.revisionExpiredAction(id, v.receiptsOnly)
	default:
		return r.storageError()
	}
}
