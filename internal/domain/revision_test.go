package domain_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const revisionOwner int64 = 9001

func revisionEvent(t *testing.T) *domain.Event {
	t.Helper()
	e, err := domain.NewEvent("revision-event", "Weekend", revisionOwner, "Owner")
	revisionOK(t, err)
	return e
}

func revisionAdd(t *testing.T, e *domain.Event, name string, sponsor int) int {
	t.Helper()
	id, err := e.Add(revisionOwner, name, sponsor)
	revisionOK(t, err)
	return id
}

func revisionOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func revisionJSON(t *testing.T, e *domain.Event) []byte {
	t.Helper()
	b, err := json.Marshal(e)
	revisionOK(t, err)
	return b
}

func revisionRoundTrip(t *testing.T, e *domain.Event) *domain.Event {
	t.Helper()
	var copy domain.Event
	revisionOK(t, json.Unmarshal(revisionJSON(t, e), &copy))
	return &copy
}

func revisionReject(t *testing.T, e *domain.Event, want error, call func() error) {
	t.Helper()
	before := revisionJSON(t, e)
	if err := call(); err == nil || (want != nil && !errors.Is(err, want)) {
		t.Fatalf("got error %v, want rejection (%v)", err, want)
	}
	if after := revisionJSON(t, e); !bytes.Equal(before, after) {
		t.Fatal("rejected operation changed the event")
	}
}

func revisionShares(t *testing.T, x domain.Expense, want map[int]int64) {
	t.Helper()
	if !maps.Equal(x.Shares, want) {
		t.Fatalf("shares = %v, want %v", x.Shares, want)
	}
}

func TestExpenseRevisionKeepsOriginalSeatOrder(t *testing.T) {
	e := revisionEvent(t)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	const payerUID int64 = 9002
	payer := revisionAdd(t, e, "Payer", 0)
	token, err := e.Issue(revisionOwner, payer, now)
	revisionOK(t, err)
	revisionOK(t, e.Claim(payerUID, token, now))
	oldSeat := revisionAdd(t, e, "Old seat", 0)
	revisionAdd(t, e, "Dependent", payer)

	revisionOK(t, e.Record(payerUID, "manual", 10, "Taxi", nil))
	x := e.Expenses[0]
	if x.Version() != 0 || x.LegacySplit() || x.Payer != payer || len(x.Split) != 4 {
		t.Fatalf("invalid initial expense: %+v", x)
	}
	owner := x.Split[0]
	wantSplit := []int{owner, payer, oldSeat, payer}
	if owner == payer || owner == oldSeat || !slices.Equal(x.Split, wantSplit) {
		t.Fatalf("split = %v, want distinct owner followed by %v", x.Split, wantSplit[1:])
	}
	revisionShares(t, x, map[int]int64{owner: 3, payer: 5, oldSeat: 2})

	revisionOK(t, e.Kick(revisionOwner, oldSeat))
	revisionAdd(t, e, "Late arrival", 0)
	updated := domain.ExpenseDraft{Amount: 15, Comment: "Taxi with tip"}
	revisionReject(t, e, domain.ErrExpenseDenied, func() error {
		return e.Revise(revisionOwner, "manual", 0, updated, now)
	})

	for _, tc := range []struct {
		name string
		e    *domain.Event
	}{{"in memory", e}, {"after JSON round trip", revisionRoundTrip(t, e)}} {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.e
			revisionOK(t, e.Revise(payerUID, "manual", 0, updated, now))
			x := e.Expenses[0]
			if !slices.Equal(x.Split, wantSplit) || x.Version() != 1 || x.Changes[0].Actor != payer {
				t.Fatalf("revision changed the split or did not record the payer's seat: %+v", x)
			}
			revisionShares(t, x, map[int]int64{owner: 4, payer: 7, oldSeat: 4})
			revisionReject(t, e, domain.ErrExpenseUnchanged, func() error {
				return e.Revise(payerUID, "manual", 1, updated, now)
			})
			revisionReject(t, e, domain.ErrExpenseStale, func() error {
				return e.Revise(payerUID, "manual", 0, updated, now)
			})
			revisionReject(t, e, domain.ErrExpenseStale, func() error {
				return e.Revise(payerUID, "missing", 0, updated, now)
			})
			revisionOK(t, e.Kick(revisionOwner, payer))
			revisionReject(t, e, domain.ErrExpenseDenied, func() error {
				return e.SetDeleted(payerUID, "manual", 1, true, now)
			})
		})
	}
}

func TestExpenseReceiptRevisionLifecycle(t *testing.T) {
	e := revisionEvent(t)
	guest := revisionAdd(t, e, "Guest", 0)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("local", 3*60*60))
	first := domain.ExpenseDraft{Amount: 51, Comment: "Lunch", Lines: []domain.ReceiptLine{
		{Item: domain.Item{Name: "Soup", Amount: 101, Quantity: 2}, Kept: 1},
		{Item: domain.Item{Name: "Fruit", Amount: 77, Quantity: 3}, Kept: 0},
	}}
	input := first
	input.Lines = slices.Clone(first.Lines)
	revisionOK(t, e.RecordDraft(revisionOwner, "receipt", input, now))
	input.Lines[0].Item.Name = "changed input"
	x := e.Expenses[0]
	detached := x.Draft()
	detached.Lines[1].Kept = 2
	if !reflect.DeepEqual(x.Draft(), first) || !reflect.DeepEqual(x.Lines, first.Lines) || !x.CreatedAt.Equal(now) {
		t.Fatalf("first save did not preserve the full receipt: %+v", x)
	}
	if len(x.Items) != 1 || x.Items[0].Name != "Soup" || x.Items[0].Amount != 51 || x.Items[0].Units() != 1 {
		t.Fatalf("included portions = %+v, want one unit of Soup at 51", x.Items)
	}
	payer := x.Payer
	all := x.Draft()
	all.Amount, all.Comment, all.Lines[0].Kept, all.Lines[1].Kept = 178, "Full lunch", 2, 3
	fruit := x.Draft()
	fruit.Amount, fruit.Comment, fruit.Lines[0].Kept, fruit.Lines[1].Kept = 77, "Fruit only", 0, 3
	revisionReject(t, e, nil, func() error {
		return e.RecordDraft(revisionOwner, "receipt", all, now)
	})
	input = all
	input.Lines = slices.Clone(all.Lines)
	revisionOK(t, e.Revise(revisionOwner, "receipt", 0, input, now.Add(time.Minute)))
	input.Lines[0].Kept = 0
	revisionOK(t, e.Revise(revisionOwner, "receipt", 1, fruit, now.Add(2*time.Minute)))
	if got := e.Balances()[guest]; got != -38 || len(e.Transfers()) == 0 {
		t.Fatalf("before deletion: guest balance = %d, transfers = %v", got, e.Transfers())
	}

	revisionReject(t, e, domain.ErrExpenseStale, func() error {
		return e.SetDeleted(revisionOwner, "receipt", 1, true, now)
	})
	revisionOK(t, e.SetDeleted(revisionOwner, "receipt", 2, true, now.Add(3*time.Minute)))
	x = e.Expenses[0]
	if !x.Deleted || x.Key != "receipt" || !reflect.DeepEqual(x.Draft(), fruit) || len(x.Items) != 1 || x.Items[0].Name != "Fruit" || x.Items[0].Amount != 77 {
		t.Fatalf("soft delete lost nominal receipt data: %+v", x)
	}
	for id, balance := range e.Balances() {
		if balance != 0 {
			t.Errorf("deleted receipt still contributes balance %d for seat %d", balance, id)
		}
	}
	if got := e.Transfers(); len(got) != 0 {
		t.Errorf("deleted receipt still contributes transfers: %v", got)
	}
	revisionReject(t, e, nil, func() error {
		return e.Revise(revisionOwner, "receipt", 3, all, now)
	})
	revisionReject(t, e, nil, func() error {
		return e.Revert(revisionOwner, "receipt", 3, 0, now)
	})
	revisionReject(t, e, nil, func() error {
		return e.RecordDraft(revisionOwner, "receipt", first, now)
	})

	revisionOK(t, e.SetDeleted(revisionOwner, "receipt", 3, false, now.Add(4*time.Minute)))
	if x := e.Expenses[0]; x.Deleted || !reflect.DeepEqual(x.Draft(), fruit) || e.Balances()[guest] != -38 {
		t.Fatalf("restoration did not reactivate the same receipt: %+v, balances %v", x, e.Balances())
	}
	revisionReject(t, e, domain.ErrExpenseStale, func() error {
		return e.Revert(revisionOwner, "receipt", 3, 0, now)
	})
	revisionReject(t, e, nil, func() error {
		return e.Revert(revisionOwner, "receipt", 4, 3, now)
	})
	revisionReject(t, e, nil, func() error {
		return e.Revert(revisionOwner, "receipt", 4, 4, now)
	})
	revisionOK(t, e.Revert(revisionOwner, "receipt", 4, 0, now.Add(5*time.Minute)))
	x = e.Expenses[0]
	if x.Deleted || !reflect.DeepEqual(x.Draft(), first) || !x.CreatedAt.Equal(now) {
		t.Fatalf("revert did not recover the first saved receipt: %+v", x)
	}
	want := []struct {
		kind   string
		before domain.ExpenseDraft
		after  int64
	}{{"edit", first, 178}, {"edit", all, 77}, {"delete", fruit, 0}, {"restore", fruit, 77}, {"revert", fruit, 51}}
	if x.Version() != len(want) || len(x.Changes) != len(want) {
		t.Fatalf("version = %d, changes = %d, want %d", x.Version(), len(x.Changes), len(want))
	}
	for i, w := range want {
		change := x.Changes[i]
		if change.Kind != w.kind || change.Actor != payer || change.AfterAmount != w.after ||
			!reflect.DeepEqual(change.Before, w.before) || change.At.Location() != time.UTC || !change.At.Equal(now.Add(time.Duration(i+1)*time.Minute)) {
			t.Errorf("change %d = %+v, want %s by seat %d, before %+v, after %d, at the supplied instant in UTC",
				i, change, w.kind, payer, w.before, w.after)
		}
	}
}

func TestExpenseDraftValidationLeavesEventUnchanged(t *testing.T) {
	e := revisionEvent(t)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	manual := domain.ExpenseDraft{Amount: 25, Comment: "Parking"}
	line := domain.ReceiptLine{Item: domain.Item{Name: "Tea", Amount: 25, Quantity: 2}, Kept: 2}
	excluded := domain.ReceiptLine{Item: domain.Item{Name: "Cake", Amount: 50}}
	receipt := domain.ExpenseDraft{Amount: 25, Comment: "Cafe", Lines: []domain.ReceiptLine{line, excluded}}
	revisionOK(t, e.RecordDraft(revisionOwner, "manual", manual, now))
	revisionOK(t, e.RecordDraft(revisionOwner, "receipt", receipt, now))
	for _, tc := range []struct {
		name  string
		key   string
		draft domain.ExpenseDraft
	}{
		{"zero amount", "manual", domain.ExpenseDraft{Amount: 0, Comment: "Parking"}},
		{"negative amount", "manual", domain.ExpenseDraft{Amount: -1, Comment: "Parking"}},
		{"amount over limit", "manual", domain.ExpenseDraft{Amount: 1_000_000_000_001, Comment: "Parking"}},
		{"blank comment", "manual", domain.ExpenseDraft{Amount: 25, Comment: " \t"}},
		{"comment over rune limit", "manual", domain.ExpenseDraft{Amount: 25, Comment: strings.Repeat("é", 161)}},
		{"receipt total mismatch", "receipt", domain.ExpenseDraft{Amount: 24, Comment: "Cafe", Lines: receipt.Lines}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			revisionReject(t, e, nil, func() error { return e.RecordDraft(revisionOwner, "new", tc.draft, now) })
			revisionReject(t, e, nil, func() error { return e.Revise(revisionOwner, tc.key, 0, tc.draft, now) })
		})
	}
	for _, tc := range []struct {
		name   string
		index  int
		mutate func(*domain.ReceiptLine)
	}{
		{"excluded zero price", 1, func(l *domain.ReceiptLine) { l.Item.Amount = 0 }},
		{"excluded negative price", 1, func(l *domain.ReceiptLine) { l.Item.Amount = -1 }},
		{"excluded price over limit", 1, func(l *domain.ReceiptLine) { l.Item.Amount = 1_000_000_000_001 }},
		{"excluded invalid quantity", 1, func(l *domain.ReceiptLine) { l.Item.Quantity = -1 }},
		{"excluded empty name", 1, func(l *domain.ReceiptLine) { l.Item.Name = "" }},
		{"excluded name over limit", 1, func(l *domain.ReceiptLine) { l.Item.Name = strings.Repeat("é", 81) }},
		{"negative kept", 0, func(l *domain.ReceiptLine) { l.Kept = -1 }},
		{"kept above units", 0, func(l *domain.ReceiptLine) { l.Kept = 3 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := receipt
			bad.Lines = slices.Clone(receipt.Lines)
			tc.mutate(&bad.Lines[tc.index])
			revisionReject(t, e, nil, func() error { return e.RecordDraft(revisionOwner, "new", bad, now) })
			revisionReject(t, e, nil, func() error { return e.Revise(revisionOwner, "receipt", 0, bad, now) })
		})
	}
	t.Run("too many rows", func(t *testing.T) {
		bad := domain.ExpenseDraft{Amount: 81, Comment: "Cafe", Lines: make([]domain.ReceiptLine, 81)}
		for i := range bad.Lines {
			bad.Lines[i] = domain.ReceiptLine{Item: domain.Item{Name: "Tea", Amount: 1}, Kept: 1}
		}
		revisionReject(t, e, nil, func() error { return e.RecordDraft(revisionOwner, "new", bad, now) })
	})
	for _, tc := range []struct {
		name  string
		key   string
		draft domain.ExpenseDraft
	}{
		{"manual to receipt", "manual", receipt},
		{"receipt to manual", "receipt", manual},
		{"discard excluded row", "receipt", domain.ExpenseDraft{Amount: 25, Comment: "Cafe", Lines: []domain.ReceiptLine{line}}},
		{"append excluded row", "receipt", domain.ExpenseDraft{Amount: 25, Comment: "Cafe", Lines: []domain.ReceiptLine{line, excluded, excluded}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			revisionReject(t, e, nil, func() error { return e.Revise(revisionOwner, tc.key, 0, tc.draft, now) })
		})
	}
}

func TestExpenseLegacySharesUseHistoricalSeatsAndWeights(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, weighted := range []bool{false, true} {
		name := "equal historical split"
		if weighted {
			name = "weighted split with zero and large products"
		}
		t.Run(name, func(t *testing.T) {
			e := revisionEvent(t)
			a := revisionAdd(t, e, "Alex", 0)
			b := revisionAdd(t, e, "Blair", 0)
			var zero int
			if weighted {
				zero = revisionAdd(t, e, "Casey", 0)
			}
			revisionOK(t, e.Record(revisionOwner, "legacy", 100, "Dinner", nil))
			payer := e.Expenses[0].Payer
			ids := []int{payer, a, b}
			slices.Sort(ids)
			original := domain.Expense{Key: "legacy", Payer: payer, Amount: 100, Comment: "Dinner",
				Shares: map[int]int64{ids[0]: 34, ids[1]: 33, ids[2]: 33}}
			if weighted {
				original.Amount = 1_000_000_000_000
				original.Shares = map[int]int64{payer: 400_000_000_000, a: 400_000_000_000, b: 200_000_000_000, zero: 0}
			}
			e.Expenses[0] = original
			revisionOK(t, e.Kick(revisionOwner, a))
			revisionAdd(t, e, "Late arrival", 0)
			e = revisionRoundTrip(t, e)
			if !e.Expenses[0].LegacySplit() {
				t.Fatal("legacy expense with missing split was not flagged")
			}
			edit := func(version int, amount int64, want map[int]int64) {
				t.Helper()
				revisionOK(t, e.Revise(revisionOwner, "legacy", version, domain.ExpenseDraft{Amount: amount, Comment: "Dinner"}, now))
				revisionShares(t, e.Expenses[0], want)
				if !e.Expenses[0].LegacySplit() {
					t.Fatal("editing erased the legacy-split warning")
				}
			}
			if !weighted {
				edit(0, 200, map[int]int64{ids[0]: 67, ids[1]: 67, ids[2]: 66})
				return
			}

			edit(0, 2, map[int]int64{payer: 1, a: 1, b: 0, zero: 0})
			e = revisionRoundTrip(t, e)
			edit(1, 3, map[int]int64{payer: 1, a: 1, b: 1, zero: 0})
			edit(2, 999_999_999_999, map[int]int64{min(payer, a): 400_000_000_000,
				max(payer, a): 399_999_999_999, b: 200_000_000_000, zero: 0})
			revisionOK(t, e.Revert(revisionOwner, "legacy", 3, 0, now))
			revisionShares(t, e.Expenses[0], original.Shares)
		})
	}
}

func TestExpenseDraftAdaptsLegacyItems(t *testing.T) {
	item := domain.Item{Name: "Tea", Amount: 25, Quantity: 2}
	x := domain.Expense{Amount: 25, Comment: "Cafe", Items: []domain.Item{item}}
	draft := x.Draft()
	want := domain.ExpenseDraft{Amount: 25, Comment: "Cafe", Lines: []domain.ReceiptLine{{Item: item, Kept: 2}}}
	if !reflect.DeepEqual(draft, want) {
		t.Fatalf("legacy draft = %+v, want %+v", draft, want)
	}
	draft.Lines[0].Item.Amount = 1
	if !reflect.DeepEqual(x.Draft(), want) {
		t.Fatal("editing a draft mutated the legacy expense")
	}
}
