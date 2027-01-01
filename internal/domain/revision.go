package domain

import (
	"errors"
	"slices"
	"time"
)

var (
	ErrExpenseStale     = errors.New("expense not found or version is stale")
	ErrExpenseDenied    = errors.New("only the active original payer may change the expense")
	ErrExpenseUnchanged = errors.New("expense is unchanged")
	errExpenseDeleted   = errors.New("restore the expense before revising it")
)

type ReceiptLine struct {
	Item Item
	Kept int
	For  string `json:",omitempty"` // Increasing original seat IDs separated by commas; empty means all.
}

type ExpenseDraft struct {
	Amount  int64
	Comment string
	Lines   []ReceiptLine
}

type ExpenseChange struct {
	At          time.Time
	Actor       int
	Before      ExpenseDraft
	AfterAmount int64
	Kind        string
}

func (x Expense) Draft() ExpenseDraft {
	lines := slices.Clone(x.Lines)
	if len(lines) == 0 && len(x.Items) != 0 {
		lines = fullReceiptLines(x.Items)
	}
	return ExpenseDraft{Amount: x.Amount, Comment: x.Comment, Lines: lines}
}

func (x Expense) Version() int {
	return len(x.Changes)
}

func (x Expense) LegacySplit() bool {
	return len(x.Split) == 0
}

func (e *Event) Revise(actor int64, key string, version int, d ExpenseDraft, now time.Time) error {
	x, err := e.expenseForRevision(actor, key, version)
	if err != nil {
		return err
	}
	if x.Deleted {
		return errExpenseDeleted
	}
	before := x.Draft()
	if len(d.Lines) != len(before.Lines) {
		return errors.New("revision must preserve the number of receipt rows")
	}
	if d.Amount == before.Amount && d.Comment == before.Comment && slices.Equal(d.Lines, before.Lines) {
		return ErrExpenseUnchanged
	}
	if err := d.validate(); err != nil {
		return err
	}
	return e.applyExpenseDraft(x, before, d, "edit", now)
}

func (e *Event) SetDeleted(actor int64, key string, version int, deleted bool, now time.Time) error {
	x, err := e.expenseForRevision(actor, key, version)
	if err != nil {
		return err
	}
	if x.Deleted == deleted {
		return ErrExpenseUnchanged
	}
	if x.LegacySplit() {
		x.LegacyShares = e.legacyExpenseWeights(x)
	}
	before := x.Draft()
	x.Deleted = deleted
	if deleted {
		x.appendChange("delete", before, 0, now)
	} else {
		x.appendChange("restore", before, x.Amount, now)
	}
	return nil
}

func (e *Event) Revert(actor int64, key string, version int, changeIndex int, now time.Time) error {
	x, err := e.expenseForRevision(actor, key, version)
	if err != nil {
		return err
	}
	if x.Deleted {
		return errExpenseDeleted
	}
	if changeIndex < 0 || changeIndex >= len(x.Changes) {
		return errors.New("expense change not found")
	}
	change := x.Changes[changeIndex]
	if change.Kind == "restore" {
		return errors.New("cannot revert to a deleted expense")
	}
	return e.applyExpenseDraft(x, x.Draft(), change.Before, "revert", now)
}

func (e *Event) expenseForRevision(actor int64, key string, version int) (*Expense, error) {
	for i := range e.Expenses {
		x := &e.Expenses[i]
		if x.Key != key {
			continue
		}
		if x.Version() != version {
			return nil, ErrExpenseStale
		}
		payer, ok := e.MemberFor(actor)
		if !ok || payer.ID != x.Payer {
			return nil, ErrExpenseDenied
		}
		return x, nil
	}
	return nil, ErrExpenseStale
}

func (e *Event) applyExpenseDraft(x *Expense, before, d ExpenseDraft, kind string, now time.Time) error {
	items, err := d.includedItems()
	if err != nil {
		return err
	}
	shares, err := draftExpenseShares(d, items, x.Seats, x.Split)
	if err != nil {
		return err
	}
	var weights map[int]int64
	if x.LegacySplit() {
		weights = e.legacyExpenseWeights(x)
		shares, err = weightedExpenseShares(d.Amount, weights)
		if err != nil {
			return err
		}
	}
	x.Amount, x.Comment, x.Lines = d.Amount, d.Comment, slices.Clone(d.Lines)
	x.Items, x.Shares, x.LegacyShares = items, shares, weights
	x.appendChange(kind, before, x.Amount, now)
	return nil
}

func (x *Expense) appendChange(kind string, before ExpenseDraft, afterAmount int64, now time.Time) {
	x.Changes = append(x.Changes, ExpenseChange{
		At: now.UTC(), Actor: x.Payer, Before: before, AfterAmount: afterAmount, Kind: kind,
	})
}
