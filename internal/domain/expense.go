package domain

import (
	"errors"
	"slices"
	"strings"
)

var ErrDuplicate = errors.New("duplicate expense key")

type Expense struct {
	Key     string
	Payer   int
	Amount  int64
	Comment string
	Shares  map[int]int64
	Items   []Item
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
	payer, ok := e.MemberFor(actor)
	if !ok {
		return errors.New("payer must be an active linked member")
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("expense key is required")
	}
	for _, expense := range e.Expenses {
		if expense.Key == key {
			return ErrDuplicate
		}
	}
	if amount < 1 || amount > maxAmount {
		return errInvalidAmount
	}
	if strings.TrimSpace(comment) == "" || !validText(comment, 160) {
		return errors.New("comment must have 1–160 characters")
	}
	if len(items) > 0 {
		remaining := amount
		for _, item := range items {
			if strings.TrimSpace(item.Name) == "" || item.Amount <= 0 || item.Amount > remaining || !item.validQuantity() {
				return errors.New("invalid expense item")
			}
			remaining -= item.Amount
		}
		if remaining != 0 {
			return errors.New("items must sum to the expense amount")
		}
	}

	var seats int64
	for _, m := range e.Members {
		if m.Active {
			seats++
		}
	}
	base, extra := amount/seats, amount%seats
	shares := make(map[int]int64)
	for _, m := range e.Members {
		if !m.Active {
			continue
		}
		share := base
		if extra > 0 {
			share++
			extra--
		}
		responsible := m.ID
		if m.Sponsor != 0 {
			responsible = m.Sponsor
		}
		shares[responsible] += share
	}
	e.Expenses = append(e.Expenses, Expense{
		Key: key, Payer: payer.ID, Amount: amount, Comment: comment,
		Shares: shares, Items: slices.Clone(items),
	})
	return nil
}

func (e *Event) Balances() map[int]int64 {
	balances := make(map[int]int64)
	for _, expense := range e.Expenses {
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
