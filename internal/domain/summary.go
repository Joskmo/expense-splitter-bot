package domain

import "slices"

// Summary holds totals and per-seat accounting for an event.
type Summary struct {
	Total            int64
	People, Expenses int
	Paid, Shares     map[int]int64
}

// Summary counts active members and aggregates all non-deleted expenses, even
// when the payer or a share holder is no longer active.
func (e *Event) Summary() Summary {
	s := Summary{
		Paid:   make(map[int]int64),
		Shares: make(map[int]int64),
	}
	for _, member := range e.Members {
		if member.Active {
			s.People++
		}
	}
	for _, expense := range e.Expenses {
		if expense.Deleted {
			continue
		}
		s.Expenses++
		s.Total += expense.Amount
		s.Paid[expense.Payer] += expense.Amount
		for id, share := range expense.Shares {
			s.Shares[id] += share
		}
	}
	return s
}

// Balance returns the amount paid minus the shares owed for the given seat.
func (s Summary) Balance(id int) int64 {
	return s.Paid[id] - s.Shares[id]
}

func (s Summary) balances() map[int]int64 {
	balances := make(map[int]int64, len(s.Paid))
	for id, paid := range s.Paid {
		balances[id] = paid
	}
	for id, share := range s.Shares {
		balances[id] -= share
	}
	return balances
}

// Transfers matches debtors and creditors in seat ID order.
func (s Summary) Transfers() []Transfer {
	balances := s.balances()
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
