package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
)

var ErrDuplicate = errors.New("duplicate expense key")

type Expense struct {
	Key       string
	Payer     int
	Amount    int64
	Comment   string
	Shares    map[int]int64
	Items     []Item
	Lines     []ReceiptLine
	Split     []int
	Seats     []int `json:",omitempty"` // Original member IDs, parallel to Split.
	Changes   []ExpenseChange
	Deleted   bool
	CreatedAt time.Time

	// LegacyShares stores the original allocation weights when Split is absent.
	LegacyShares map[int]int64 `json:",omitempty"`
}

// IsReceipt reports whether the expense has legacy items or receipt lines.
func (x Expense) IsReceipt() bool {
	return len(x.Items) != 0 || len(x.Lines) != 0
}

type Item struct {
	Name     string
	Amount   int64
	Quantity int
}

type Transfer struct {
	From, To int
	Amount   int64
}

func (e *Event) Record(actor int64, key string, amount int64, comment string, items []Item) error {
	return e.RecordDraft(actor, key, ExpenseDraft{Amount: amount, Comment: comment, Lines: fullReceiptLines(items)}, time.Now())
}

func (e *Event) RecordDraft(actor int64, key string, d ExpenseDraft, now time.Time) error {
	payer, ok := e.MemberFor(actor)
	if !ok {
		return ErrExpenseDenied
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("expense key is required")
	}
	for _, expense := range e.Expenses {
		if expense.Key == key {
			return ErrDuplicate
		}
	}
	if len(e.PurgedExpenses) != 0 {
		digest := Hash(key)
		for _, purged := range e.PurgedExpenses {
			if purged == digest {
				return ErrDuplicate
			}
		}
	}
	if err := d.validate(); err != nil {
		return err
	}
	items, err := d.includedItems()
	if err != nil {
		return err
	}

	split := make([]int, 0, len(e.Members))
	seats := make([]int, 0, len(e.Members))
	for _, m := range e.Members {
		if !m.Active {
			continue
		}
		responsible := m.ID
		if m.Sponsor != 0 {
			responsible = m.Sponsor
		}
		seats = append(seats, m.ID)
		split = append(split, responsible)
	}
	shares, err := draftExpenseShares(d, items, seats, split)
	if err != nil {
		return err
	}
	e.Expenses = append(e.Expenses, Expense{
		Key: key, Payer: payer.ID, Amount: d.Amount, Comment: d.Comment,
		Shares: shares, Items: items, Lines: slices.Clone(d.Lines),
		Split: split, Seats: seats, CreatedAt: now.UTC(),
	})
	return nil
}

func (e *Event) Balances() map[int]int64 {
	balances := make(map[int]int64)
	for _, expense := range e.Expenses {
		if expense.Deleted {
			continue
		}
		balances[expense.Payer] += expense.Amount
		for id, share := range expense.Shares {
			balances[id] -= share
		}
	}
	return balances
}

func (e *Event) Transfers() []Transfer {
	balances := e.Balances()
	var debtors, creditors []int
	for id, balance := range balances {
		if balance < 0 {
			debtors = append(debtors, id)
		} else if balance > 0 {
			creditors = append(creditors, id)
		}
	}
	slices.Sort(debtors)
	slices.Sort(creditors)

	var transfers []Transfer
	for d, c := 0, 0; d < len(debtors) && c < len(creditors); {
		from, to := debtors[d], creditors[c]
		amount := min(-balances[from], balances[to])
		transfers = append(transfers, Transfer{From: from, To: to, Amount: amount})
		balances[from] += amount
		balances[to] -= amount
		if balances[from] == 0 {
			d++
		}
		if balances[to] == 0 {
			c++
		}
	}
	return transfers
}
