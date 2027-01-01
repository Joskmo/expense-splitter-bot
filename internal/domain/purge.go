package domain

import "slices"

// ExpenseNumbers returns the original one-based numbers in Expenses order.
func (e *Event) ExpenseNumbers() []int {
	if len(e.Expenses) == 0 {
		return nil
	}
	numbers := make([]int, len(e.Expenses))
	number := 0
	for i := range numbers {
		number = e.nextExpenseNumber(number)
		numbers[i] = number
	}
	return numbers
}

// PurgeReceipt removes a live or archived receipt, keeping only its number and replay digest.
func (e *Event) PurgeReceipt(actor int64, key string, version int) error {
	number := 0
	for i := range e.Expenses {
		number = e.nextExpenseNumber(number)
		x := &e.Expenses[i]
		if x.Key != key {
			continue
		}
		if x.Version() != version {
			return ErrExpenseStale
		}
		member, ok := e.MemberFor(actor)
		if !ok || (member.ID != x.Payer && !e.isOwner(actor)) || !x.IsReceipt() {
			return ErrExpenseDenied
		}
		if e.PurgedExpenses == nil {
			e.PurgedExpenses = make(map[int]string)
		}
		e.PurgedExpenses[number] = Hash(key)
		e.Expenses = slices.Delete(e.Expenses, i, i+1)
		return nil
	}
	return ErrExpenseStale
}

func (e *Event) nextExpenseNumber(previous int) int {
	for number := previous + 1; ; number++ {
		if _, purged := e.PurgedExpenses[number]; !purged {
			return number
		}
	}
}
