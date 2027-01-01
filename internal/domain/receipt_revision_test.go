package domain_test

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	receiptRevisionOwner int64 = 1234567
	receiptRevisionKey         = "receipt-revision"
)

func receiptRevisionFixture() domain.ExpenseDraft {
	return domain.ExpenseDraft{
		Amount:  7299,
		Comment: "Groceries",
		Lines: []domain.ReceiptLine{
			{Item: domain.Item{Name: "Yogurt", Amount: 6999, Quantity: 6}, Kept: 6},
			{Item: domain.Item{Name: "Bread", Amount: 600, Quantity: 2}, Kept: 1},
			{Item: domain.Item{Name: "Private purchase", Amount: 900}, Kept: 0},
		},
	}
}

func newReceiptRevisionEvent(t *testing.T) (*domain.Event, time.Time) {
	t.Helper()
	e, err := domain.NewEvent("receipt-event", "Groceries", receiptRevisionOwner, "Payer")
	if err != nil {
		t.Fatal(err)
	}
	return e, time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
}

func saveReceiptRevision(t *testing.T, e *domain.Event, draft domain.ExpenseDraft, at time.Time) {
	t.Helper()
	if err := e.RecordDraft(receiptRevisionOwner, receiptRevisionKey, draft, at); err != nil {
		t.Fatalf("record draft: %v", err)
	}
}

func receiptRevisionExpense(t *testing.T, e *domain.Event) domain.Expense {
	t.Helper()
	if len(e.Expenses) != 1 {
		t.Fatalf("expense count = %d, want 1", len(e.Expenses))
	}
	return e.Expenses[0]
}

func assertReceiptRevisionDraft(t *testing.T, got, want domain.ExpenseDraft) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("draft = %#v, want %#v", got, want)
	}
}

func assertReceiptRevisionItems(t *testing.T, x domain.Expense, want ...domain.Item) {
	t.Helper()
	if !reflect.DeepEqual(x.Items, want) {
		t.Fatalf("included items = %#v, want %#v", x.Items, want)
	}
}

func assertReceiptRevisionChange(t *testing.T, x domain.Expense, index int, kind string, at time.Time, before domain.ExpenseDraft, after int64) {
	t.Helper()
	if index >= len(x.Changes) {
		t.Fatalf("missing change %d (have %d)", index, len(x.Changes))
	}
	c := x.Changes[index]
	if c.Kind != kind || c.Actor != x.Payer || !c.At.Equal(at) || c.AfterAmount != after {
		t.Fatalf("change %d = %#v, want kind %q, payer %d, time %s, after amount %d", index, c, kind, x.Payer, at, after)
	}
	assertReceiptRevisionDraft(t, c.Before, before)
}

func snapshotReceiptRevisionExpenses(e *domain.Event) []domain.Expense {
	expenses := slices.Clone(e.Expenses)
	for i := range expenses {
		x := &expenses[i]
		x.Shares = maps.Clone(x.Shares)
		x.Split = slices.Clone(x.Split)
		x.Items = slices.Clone(x.Items)
		x.Lines = slices.Clone(x.Lines)
		x.Changes = slices.Clone(x.Changes)
		for j := range x.Changes {
			x.Changes[j].Before.Lines = slices.Clone(x.Changes[j].Before.Lines)
		}
	}
	return expenses
}

func rejectReceiptRevision(t *testing.T, e *domain.Event, want error, act func() error) {
	t.Helper()
	before := snapshotReceiptRevisionExpenses(e)
	if err := act(); err == nil || (want != nil && !errors.Is(err, want)) {
		t.Fatalf("expected rejection (sentinel %v), got %v", want, err)
	}
	if !reflect.DeepEqual(e.Expenses, before) {
		t.Fatalf("rejected operation changed expenses or audit: got %#v, want %#v", e.Expenses, before)
	}
}

func TestReceiptRevisionRevertRestoresSavedPortions(t *testing.T) {
	e, created := newReceiptRevisionEvent(t)
	input := receiptRevisionFixture()
	original := receiptRevisionFixture()
	saveReceiptRevision(t, e, input, created)
	input.Lines[0].Item.Name = "changed by caller"
	input.Lines[2].Kept = 1

	x := receiptRevisionExpense(t, e)
	if x.Version() != 0 || !x.CreatedAt.Equal(created) {
		t.Fatalf("initial version = %d, creation time = %s", x.Version(), x.CreatedAt)
	}
	if !slices.Equal(x.Lines, original.Lines) {
		t.Fatalf("stored receipt lines = %#v, want %#v", x.Lines, original.Lines)
	}
	assertReceiptRevisionDraft(t, x.Draft(), original)
	yogurt := domain.Item{Name: "Yogurt", Amount: 6999, Quantity: 6}
	bread := domain.Item{Name: "Bread", Amount: 300, Quantity: 1}
	assertReceiptRevisionItems(t, x, yogurt, bread)

	// Five of six units cost 5832.5 before half-up rounding.
	edit := x.Draft()
	edit.Lines[0].Kept = 5
	edit.Amount = 6133
	edit.Comment = "One yogurt excluded"
	assertReceiptRevisionDraft(t, receiptRevisionExpense(t, e).Draft(), original)
	wantEdited := receiptRevisionFixture()
	wantEdited.Lines[0].Kept = 5
	wantEdited.Amount, wantEdited.Comment = 6133, "One yogurt excluded"

	editedAt := created.Add(time.Minute)
	if err := e.Revise(receiptRevisionOwner, receiptRevisionKey, 0, edit, editedAt); err != nil {
		t.Fatal(err)
	}
	edit.Lines[0].Item.Amount = 1
	edit.Lines[2].Item.Name = "changed after revision"
	x = receiptRevisionExpense(t, e)
	if x.Version() != 1 || x.Amount != 6133 {
		t.Fatalf("edited version = %d, amount = %d", x.Version(), x.Amount)
	}
	assertReceiptRevisionDraft(t, x.Draft(), wantEdited)
	assertReceiptRevisionItems(t, x, domain.Item{Name: "Yogurt", Amount: 5833, Quantity: 5}, bread)
	assertReceiptRevisionChange(t, x, 0, "edit", editedAt, original, 6133)

	revertedAt := editedAt.Add(time.Minute)
	if err := e.Revert(receiptRevisionOwner, receiptRevisionKey, 1, 0, revertedAt); err != nil {
		t.Fatal(err)
	}
	x = receiptRevisionExpense(t, e)
	if x.Version() != 2 || x.Amount != original.Amount || !x.CreatedAt.Equal(created) {
		t.Fatalf("reverted version = %d, amount = %d, creation time = %s", x.Version(), x.Amount, x.CreatedAt)
	}
	assertReceiptRevisionDraft(t, x.Draft(), original)
	assertReceiptRevisionItems(t, x, yogurt, bread)
	assertReceiptRevisionChange(t, x, 0, "edit", editedAt, original, 6133)
	assertReceiptRevisionChange(t, x, 1, "revert", revertedAt, wantEdited, original.Amount)
}

func TestReceiptRevisionNoOpAfterCommentEdit(t *testing.T) {
	e, at := newReceiptRevisionEvent(t)
	original := receiptRevisionFixture()
	saveReceiptRevision(t, e, original, at)
	rejectReceiptRevision(t, e, domain.ErrExpenseUnchanged, func() error {
		return e.Revise(receiptRevisionOwner, receiptRevisionKey, 0, receiptRevisionFixture(), at.Add(time.Minute))
	})

	edited := receiptRevisionFixture()
	edited.Comment = "Groceries for dinner"
	editedAt := at.Add(2 * time.Minute)
	if err := e.Revise(receiptRevisionOwner, receiptRevisionKey, 0, edited, editedAt); err != nil {
		t.Fatalf("comment-only edit: %v", err)
	}
	x := receiptRevisionExpense(t, e)
	assertReceiptRevisionDraft(t, x.Draft(), edited)
	assertReceiptRevisionChange(t, x, 0, "edit", editedAt, original, original.Amount)
	rejectReceiptRevision(t, e, domain.ErrExpenseUnchanged, func() error {
		return e.Revise(receiptRevisionOwner, receiptRevisionKey, 1, edited, editedAt.Add(time.Minute))
	})
}

func TestReceiptRevisionRejectsInvalidDraftsAtomically(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*domain.ExpenseDraft)
	}{
		{"negative amount", func(d *domain.ExpenseDraft) { d.Amount = -1 }},
		{"declared amount over limit", func(d *domain.ExpenseDraft) { d.Amount = 1_000_000_000_001 }},
		{"included sum mismatch", func(d *domain.ExpenseDraft) { d.Amount++ }},
		{"all excluded", func(d *domain.ExpenseDraft) {
			for i := range d.Lines {
				d.Lines[i].Kept = 0
			}
			d.Amount = 0
		}},
		{"kept below zero", func(d *domain.ExpenseDraft) { d.Lines[0].Kept = -1 }},
		{"kept above units", func(d *domain.ExpenseDraft) { d.Lines[0].Kept = 7 }},
		{"hidden row kept above implicit unit", func(d *domain.ExpenseDraft) {
			d.Lines[2].Kept = 2
			d.Amount = 9099
		}},
		{"hidden row negative quantity", func(d *domain.ExpenseDraft) { d.Lines[2].Item.Quantity = -1 }},
		{"hidden row zero amount", func(d *domain.ExpenseDraft) { d.Lines[2].Item.Amount = 0 }},
		{"hidden row amount over limit", func(d *domain.ExpenseDraft) { d.Lines[2].Item.Amount = 1_000_000_000_001 }},
		{"hidden row empty name", func(d *domain.ExpenseDraft) { d.Lines[2].Item.Name = "" }},
		{"hidden row name over rune limit", func(d *domain.ExpenseDraft) { d.Lines[2].Item.Name = strings.Repeat("界", 81) }},
		{"blank comment", func(d *domain.ExpenseDraft) { d.Comment = " \t " }},
		{"comment over rune limit", func(d *domain.ExpenseDraft) { d.Comment = strings.Repeat("界", 161) }},
		{"over 80 receipt rows", func(d *domain.ExpenseDraft) {
			for len(d.Lines) < 81 {
				d.Lines = append(d.Lines, d.Lines[2])
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, at := newReceiptRevisionEvent(t)
			invalid := receiptRevisionFixture()
			tc.mutate(&invalid)
			rejectReceiptRevision(t, e, nil, func() error {
				return e.RecordDraft(receiptRevisionOwner, receiptRevisionKey, invalid, at)
			})
			saveReceiptRevision(t, e, receiptRevisionFixture(), at)
			rejectReceiptRevision(t, e, nil, func() error {
				return e.Revise(receiptRevisionOwner, receiptRevisionKey, 0, invalid, at.Add(time.Minute))
			})
		})
	}
}

func TestReceiptRevisionCannotChangePhysicalRowsOrExpenseType(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*domain.ExpenseDraft)
	}{
		{"drop excluded row", func(d *domain.ExpenseDraft) { d.Lines = d.Lines[:2] }},
		{"add excluded row", func(d *domain.ExpenseDraft) {
			d.Lines = append(d.Lines, domain.ReceiptLine{Item: domain.Item{Name: "Extra", Amount: 100}})
		}},
		{"receipt to manual", func(d *domain.ExpenseDraft) { d.Lines = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, at := newReceiptRevisionEvent(t)
			saveReceiptRevision(t, e, receiptRevisionFixture(), at)
			edit := receiptRevisionFixture()
			tc.mutate(&edit)
			rejectReceiptRevision(t, e, nil, func() error {
				return e.Revise(receiptRevisionOwner, receiptRevisionKey, 0, edit, at.Add(time.Minute))
			})
		})
	}

	t.Run("manual to receipt", func(t *testing.T) {
		e, at := newReceiptRevisionEvent(t)
		receipt := receiptRevisionFixture()
		saveReceiptRevision(t, e, domain.ExpenseDraft{Amount: receipt.Amount, Comment: receipt.Comment}, at)
		rejectReceiptRevision(t, e, nil, func() error {
			return e.Revise(receiptRevisionOwner, receiptRevisionKey, 0, receipt, at.Add(time.Minute))
		})
	})
}

func TestReceiptRevisionRestoreKeepsFullSourceAndPartialItems(t *testing.T) {
	e, at := newReceiptRevisionEvent(t)
	original := receiptRevisionFixture()
	original.Lines[0].Kept = 5
	original.Amount = 6133
	saveReceiptRevision(t, e, original, at)
	if err := e.SetDeleted(receiptRevisionOwner, receiptRevisionKey, 0, true, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := e.SetDeleted(receiptRevisionOwner, receiptRevisionKey, 1, false, at.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	x := receiptRevisionExpense(t, e)
	if x.Deleted || x.Version() != 2 || x.Amount != original.Amount || !slices.Equal(x.Lines, original.Lines) {
		t.Fatalf("restored receipt did not preserve the saved source: %#v", x)
	}
	assertReceiptRevisionDraft(t, x.Draft(), original)
	assertReceiptRevisionItems(t, x,
		domain.Item{Name: "Yogurt", Amount: 5833, Quantity: 5},
		domain.Item{Name: "Bread", Amount: 300, Quantity: 1},
	)
}

func TestReceiptRevisionDeleteRestorePreservesLegacyItems(t *testing.T) {
	e, at := newReceiptRevisionEvent(t)
	items := []domain.Item{
		{Name: "Yogurt", Amount: 6999, Quantity: 6},
		{Name: "Bread", Amount: 300, Quantity: 1},
	}
	if err := e.Record(receiptRevisionOwner, receiptRevisionKey, 7299, "Legacy groceries", items); err != nil {
		t.Fatal(err)
	}
	// Model a stored receipt from before Lines and Split were saved.
	receiptRevisionExpense(t, e)
	e.Expenses[0].Lines = nil
	e.Expenses[0].Split = nil
	original := domain.ExpenseDraft{
		Amount: 7299, Comment: "Legacy groceries",
		Lines: []domain.ReceiptLine{{Item: items[0], Kept: 6}, {Item: items[1], Kept: 1}},
	}
	legacy := receiptRevisionExpense(t, e)
	detached := legacy.Draft()
	assertReceiptRevisionDraft(t, detached, original)
	detached.Lines[0].Item.Name = "changed legacy draft"
	assertReceiptRevisionItems(t, receiptRevisionExpense(t, e), items...)

	deletedAt := at.Add(time.Minute)
	if err := e.SetDeleted(receiptRevisionOwner, receiptRevisionKey, 0, true, deletedAt); err != nil {
		t.Fatal(err)
	}
	x := receiptRevisionExpense(t, e)
	if !x.Deleted || x.Version() != 1 || x.Amount != original.Amount || x.Key != receiptRevisionKey {
		t.Fatalf("deleted receipt lost its identity or nominal amount: %#v", x)
	}
	assertReceiptRevisionDraft(t, x.Draft(), original)
	assertReceiptRevisionItems(t, x, items...)
	assertReceiptRevisionChange(t, x, 0, "delete", deletedAt, original, 0)

	restoredAt := deletedAt.Add(time.Minute)
	rejectReceiptRevision(t, e, nil, func() error {
		edit := x.Draft()
		edit.Comment = "attempted edit while deleted"
		return e.Revise(receiptRevisionOwner, receiptRevisionKey, 1, edit, restoredAt)
	})
	if err := e.SetDeleted(receiptRevisionOwner, receiptRevisionKey, 1, false, restoredAt); err != nil {
		t.Fatal(err)
	}
	x = receiptRevisionExpense(t, e)
	if x.Deleted || x.Version() != 2 || x.Amount != original.Amount {
		t.Fatalf("restored receipt has wrong state: %#v", x)
	}
	assertReceiptRevisionDraft(t, x.Draft(), original)
	assertReceiptRevisionItems(t, x, items...)
	assertReceiptRevisionChange(t, x, 0, "delete", deletedAt, original, 0)
	assertReceiptRevisionChange(t, x, 1, "restore", restoredAt, original, original.Amount)
	rejectReceiptRevision(t, e, nil, func() error {
		return e.Revert(receiptRevisionOwner, receiptRevisionKey, 2, 1, restoredAt.Add(time.Minute))
	})
}
