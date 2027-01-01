package domain_test

import (
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestEventSummaryKeepsSeatAccounting(t *testing.T) {
	event := domain.Event{
		Members: []domain.Member{
			{ID: 101, Active: true},
			{ID: 205, Active: true, Sponsor: 101},
			{ID: 410, Active: false},
			{ID: 615, Active: true},
		},
		Expenses: []domain.Expense{
			{Payer: 101, Amount: 90, Shares: map[int]int64{101: 30, 205: 30, 410: 30}},
			{Payer: 205, Amount: 20, Shares: map[int]int64{101: 10, 205: 10}},
			{Payer: 410, Amount: 40, Shares: map[int]int64{101: 5, 205: 15, 410: 20}},
			{Payer: 101, Amount: 12, Shares: map[int]int64{101: 4, 205: 4, 410: 4}},
		},
	}

	got := event.Summary()
	if got.Total != 162 || got.People != 3 || got.Expenses != 4 {
		t.Errorf("(Total, People, Expenses) = (%d, %d, %d), want (162, 3, 4)", got.Total, got.People, got.Expenses)
	}
	for _, want := range []struct {
		id                   int
		paid, share, balance int64
	}{
		{101, 102, 49, 53},
		{205, 20, 59, -39},
		{410, 40, 54, -14},
	} {
		if paid := got.Paid[want.id]; paid != want.paid {
			t.Errorf("Paid[%d] = %d, want %d", want.id, paid, want.paid)
		}
		if share := got.Shares[want.id]; share != want.share {
			t.Errorf("Shares[%d] = %d, want %d", want.id, share, want.share)
		}
		if balance := got.Balance(want.id); balance != want.balance {
			t.Errorf("Balance(%d) = %d, want %d", want.id, balance, want.balance)
		}
	}
}

func TestEventSummaryExcludesDeletedExpenses(t *testing.T) {
	event := domain.Event{
		Members: []domain.Member{{ID: 9, Active: true}, {ID: 11, Active: true}},
		Expenses: []domain.Expense{
			{Payer: 9, Amount: 14, Shares: map[int]int64{11: 14}},
			{Payer: 11, Amount: 31, Shares: map[int]int64{9: 31}, Deleted: true},
		},
	}

	got := event.Summary()
	if got.Total != 14 || got.People != 2 || got.Expenses != 1 {
		t.Errorf("(Total, People, Expenses) = (%d, %d, %d), want (14, 2, 1)", got.Total, got.People, got.Expenses)
	}
	if got.Paid[9] != 14 || got.Paid[11] != 0 || got.Shares[9] != 0 || got.Shares[11] != 14 {
		t.Errorf("Paid = %v, Shares = %v; want only 14 paid by seat 9 and shared to seat 11", got.Paid, got.Shares)
	}
}

func TestEventSummaryEmpty(t *testing.T) {
	var event domain.Event
	got := event.Summary()
	if got.Total != 0 || got.People != 0 || got.Expenses != 0 || len(got.Paid) != 0 || len(got.Shares) != 0 {
		t.Errorf("empty event summary = %+v, want zero totals and empty maps", got)
	}
	if balance := got.Balance(101); balance != 0 {
		t.Errorf("Balance(101) = %d, want 0 for an absent seat", balance)
	}
}
