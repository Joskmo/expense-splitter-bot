package app

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) miniSummary(e *domain.Event) MiniSummary {
	viewer, _ := e.MemberFor(r.u.UserID)
	var total, balance int64
	for _, x := range e.Expenses {
		if x.Deleted {
			continue
		}
		total += x.Amount
		if x.Payer == viewer.ID {
			balance += x.Amount
		}
		balance -= x.Shares[viewer.ID]
	}
	return r.miniSummaryTotals(e, total, balance)
}

func (r request) miniSummaryTotals(e *domain.Event, total, balance int64) MiniSummary {
	people := 0
	for _, m := range e.Members {
		if m.Active {
			people++
		}
	}
	code := e.CurrencyCode()
	scale, _ := domain.CurrencyScale(code)
	return MiniSummary{
		ID: e.ID, Title: e.Title, Currency: code, Scale: scale,
		Total: total, Balance: balance, People: people, Owner: r.canAccess(e, true),
	}
}

func (r request) miniEvent(e *domain.Event) *MiniEvent {
	viewer, _ := e.MemberFor(r.u.UserID)
	paid := make(map[int]int64, len(e.Members))
	shares := make(map[int]int64, len(e.Members))
	var total int64
	for _, x := range e.Expenses {
		if x.Deleted {
			continue
		}
		total += x.Amount
		paid[x.Payer] += x.Amount
		for id, share := range x.Shares {
			shares[id] += share
		}
	}
	members := make([]MiniMember, 0, len(e.Members))
	for _, m := range e.Members {
		members = append(members, MiniMember{
			ID: m.ID, Name: m.Name, Sponsor: m.Sponsor, Active: m.Active, Linked: m.UserID != 0,
			Paid: paid[m.ID], Share: shares[m.ID], Balance: paid[m.ID] - shares[m.ID],
		})
	}
	settlement := e.Transfers()
	transfers := make([]MiniTransfer, 0, len(settlement))
	for _, t := range settlement {
		transfers = append(transfers, MiniTransfer{From: t.From, To: t.To, Amount: t.Amount})
	}
	return &MiniEvent{
		MiniSummary: r.miniSummaryTotals(e, total, paid[viewer.ID]-shares[viewer.ID]),
		Me:          viewer.ID, Days: e.Days, Token: miniToken(e),
		Members: members, Expenses: miniExpenses(e, viewer.ID), Transfers: transfers,
	}
}

func miniExpenses(e *domain.Event, viewer int) []MiniExpense {
	numbers := e.ExpenseNumbers()
	order := make([]int, len(e.Expenses))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if t := e.Expenses[b].CreatedAt.Compare(e.Expenses[a].CreatedAt); t != 0 {
			return t
		}
		return cmp.Compare(numbers[b], numbers[a])
	})
	expenses := make([]MiniExpense, 0, len(order))
	for _, i := range order {
		x := &e.Expenses[i]
		var created string
		if !x.CreatedAt.IsZero() {
			created = x.CreatedAt.UTC().Format(time.RFC3339)
		}
		expenses = append(expenses, MiniExpense{
			Number: numbers[i], Version: x.Version(), Amount: x.Amount, Comment: x.Comment,
			Payer: x.Payer, Created: created, Deleted: x.Deleted, Receipt: x.IsReceipt(),
			Mine: x.Payer == viewer, Items: miniExpenseItems(x), Share: x.Shares[viewer],
		})
	}
	return expenses
}

func miniExpenseItems(x *domain.Expense) []MiniLine {
	items := make([]MiniLine, len(x.Items))
	for i, item := range x.Items {
		quantity := item.Units()
		items[i] = MiniLine{
			Name: item.Name, Amount: item.Amount, Quantity: quantity, Kept: quantity, Targets: []int{},
		}
	}
	// The saved items already contain the included portions. Take only the
	// historical seat targets from their matching kept rows, not full amounts.
	i := 0
	for _, row := range x.Lines {
		if i == len(items) {
			break
		}
		if row.Kept == 0 {
			continue
		}
		items[i].Targets = miniTargets(row.For)
		i++
	}
	return items
}

// miniLines projects the full rows for the authorized draft view only.
func miniLines(rows []domain.ReceiptLine) []MiniLine {
	lines := make([]MiniLine, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, MiniLine{
			Name: row.Item.Name, Amount: row.Item.Amount, Quantity: row.Item.Units(),
			Kept: row.Kept, Targets: miniTargets(row.For),
		})
	}
	return lines
}

func miniTargets(targets string) []int {
	ids := []int{}
	if targets == "" {
		return ids
	}
	for token := range strings.SplitSeq(targets, ",") {
		id, err := strconv.Atoi(token)
		if err != nil || id < 1 || strconv.Itoa(id) != token || (len(ids) != 0 && id <= ids[len(ids)-1]) {
			return []int{}
		}
		ids = append(ids, id)
	}
	return ids
}

func miniSeats(e *domain.Event) []int {
	seats := make([]int, 0, len(e.Members))
	for _, m := range e.Members {
		if m.Active {
			seats = append(seats, m.ID)
		}
	}
	return seats
}

// miniToken fingerprints the split inputs in seat order, not user linkage or access.
func miniToken(e *domain.Event) string {
	var roster strings.Builder
	roster.WriteString(e.CurrencyCode())
	for _, m := range e.Members {
		fmt.Fprintf(&roster, ";%d:%t:%d", m.ID, m.Active, m.Sponsor)
	}
	return domain.Hash(roster.String())
}
