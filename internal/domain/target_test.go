package domain_test

import (
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const targetOwner int64 = 10

func newTargetEvent(t *testing.T) (*domain.Event, time.Time) {
	t.Helper()
	now := time.Date(2026, time.January, 2, 12, 0, 0, 0, time.UTC)
	e, err := domain.NewEvent("target-event", "Item allocation", targetOwner, "Host")
	if err != nil {
		t.Fatal(err)
	}
	amy, err := e.Add(targetOwner, "Amy", 0)
	if err != nil || amy != 2 {
		t.Fatalf("add Amy: seat = %d, err = %v; want seat 2", amy, err)
	}
	token, err := e.Issue(targetOwner, amy, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Claim(20, token, now); err != nil {
		t.Fatal(err)
	}
	guest, err := e.Add(targetOwner, "Guest", amy)
	if err != nil || guest != 3 {
		t.Fatalf("add sponsored guest: seat = %d, err = %v; want seat 3", guest, err)
	}
	return e, now
}

func targetLine(name string, amount int64, quantity, kept int, forSeats string) domain.ReceiptLine {
	return domain.ReceiptLine{
		Item: domain.Item{Name: name, Amount: amount, Quantity: quantity},
		Kept: kept,
		For:  forSeats,
	}
}

func assertTargetBalances(t *testing.T, e *domain.Event, host, amy int64) {
	t.Helper()
	got := e.Balances()
	if got[1] != host || got[2] != amy {
		t.Fatalf("balances = %v; want host %d, Amy %d", got, host, amy)
	}
	for seat, balance := range got {
		if seat != 1 && seat != 2 && balance != 0 {
			t.Errorf("unexpected nonzero balance on seat %d: %d", seat, balance)
		}
	}
}

func assertTargetExpense(t *testing.T, e *domain.Event, version int, draft domain.ExpenseDraft) {
	t.Helper()
	if len(e.Expenses) != 1 {
		t.Fatalf("expense count = %d; want 1", len(e.Expenses))
	}
	expense := e.Expenses[0]
	if expense.Key != "receipt" || expense.Amount != draft.Amount || expense.Deleted || expense.Version() != version {
		t.Fatalf("expense key = %q, amount = %d, deleted = %t, version = %d; want receipt, %d, false, %d",
			expense.Key, expense.Amount, expense.Deleted, expense.Version(), draft.Amount, version)
	}
	if got := expense.Draft(); !reflect.DeepEqual(got, draft) {
		t.Errorf("draft = %+v; want %+v", got, draft)
	}
	if !reflect.DeepEqual(expense.Lines, draft.Lines) {
		t.Errorf("stored lines = %+v; want %+v", expense.Lines, draft.Lines)
	}
}

func assertTargetRoster(t *testing.T, e *domain.Event) {
	t.Helper()
	expense := e.Expenses[0]
	if !slices.Equal(expense.Seats, []int{1, 2, 3}) || !slices.Equal(expense.Split, []int{1, 2, 2}) {
		t.Errorf("seats = %v, split = %v; want [1 2 3], [1 2 2]", expense.Seats, expense.Split)
	}
}

func TestReceiptTargetAllocationCombinesUnassignedRows(t *testing.T) {
	e, now := newTargetEvent(t)
	draft := domain.ExpenseDraft{
		Comment: "Meal",
		Amount:  401,
		Lines: []domain.ReceiptLine{
			targetLine("Shared starter", 101, 1, 1, ""),
			targetLine("Dessert", 101, 1, 1, "1,3"),
			targetLine("Shared main", 199, 1, 1, ""),
		},
	}
	if err := e.RecordDraft(targetOwner, "receipt", draft, now); err != nil {
		t.Fatal(err)
	}
	assertTargetExpense(t, e, 0, draft)
	assertTargetRoster(t, e)
	// Host owes 100 + 51; Amy owes 200 + 50, including seat 3's shares.
	assertTargetBalances(t, e, 250, -250)
}

func TestReceiptTargetAllocationRoundsEachPartialLineSeparately(t *testing.T) {
	e, now := newTargetEvent(t)
	draft := domain.ExpenseDraft{
		Comment: "Selected units",
		Amount:  202,
		Lines: []domain.ReceiptLine{
			targetLine("Tea", 303, 3, 1, "1,3"),
			targetLine("Cake", 202, 2, 1, "1,3"),
		},
	}
	if err := e.RecordDraft(targetOwner, "receipt", draft, now); err != nil {
		t.Fatal(err)
	}
	assertTargetExpense(t, e, 0, draft)
	// Each included portion is 101: the host owes 51 twice, not half of 202.
	assertTargetBalances(t, e, 100, -100)
}

func TestReceiptTargetRevisionsUseOriginalRoster(t *testing.T) {
	e, now := newTargetEvent(t)
	original := domain.ExpenseDraft{
		Comment: "Original",
		Amount:  101,
		Lines:   []domain.ReceiptLine{targetLine("Dessert", 101, 1, 1, "1,3")},
	}
	if err := e.RecordDraft(targetOwner, "receipt", original, now); err != nil {
		t.Fatal(err)
	}
	if err := e.Kick(targetOwner, 3); err != nil {
		t.Fatal(err)
	}
	newSeat, err := e.Add(targetOwner, "New guest", 2)
	if err != nil {
		t.Fatal(err)
	}
	if newSeat <= 3 {
		t.Fatalf("new guest got original seat ID %d", newSeat)
	}
	assertTargetBalances(t, e, 50, -50)

	revised := domain.ExpenseDraft{
		Comment: "Only the original guest ate dessert",
		Amount:  101,
		Lines:   []domain.ReceiptLine{targetLine("Dessert", 101, 1, 1, "3")},
	}
	if err := e.Revise(targetOwner, "receipt", 0, revised, now.Add(time.Second)); err != nil {
		t.Fatalf("revise targeting a kicked original seat: %v", err)
	}
	assertTargetExpense(t, e, 1, revised)
	assertTargetRoster(t, e)
	assertTargetBalances(t, e, 101, -101)

	newTarget := domain.ExpenseDraft{
		Comment: "New seat was not present",
		Amount:  101,
		Lines:   []domain.ReceiptLine{targetLine("Dessert", 101, 1, 1, strconv.Itoa(newSeat))},
	}
	if err := e.Revise(targetOwner, "receipt", 1, newTarget, now.Add(2*time.Second)); err == nil {
		t.Fatal("revise accepted a seat added after the receipt was recorded")
	}
	assertTargetExpense(t, e, 1, revised)
	assertTargetRoster(t, e)
	assertTargetBalances(t, e, 101, -101)

	if err := e.Revert(targetOwner, "receipt", 1, 0, now.Add(3*time.Second)); err != nil {
		t.Fatalf("revert to original targeting: %v", err)
	}
	assertTargetExpense(t, e, 2, original)
	assertTargetRoster(t, e)
	assertTargetBalances(t, e, 50, -50)
}

func TestReceiptTargetRejectsInvalidIDsAtomically(t *testing.T) {
	for _, forSeats := range []string{"1,0", "1,4", "1,1", "1,no-seat"} {
		t.Run(forSeats, func(t *testing.T) {
			e, now := newTargetEvent(t)
			original := domain.ExpenseDraft{
				Comment: "Original",
				Amount:  101,
				Lines:   []domain.ReceiptLine{targetLine("Dessert", 101, 1, 1, "1,3")},
			}
			if err := e.RecordDraft(targetOwner, "receipt", original, now); err != nil {
				t.Fatal(err)
			}
			invalid := domain.ExpenseDraft{
				Comment: "Invalid target on second line",
				Amount:  200,
				Lines: []domain.ReceiptLine{
					targetLine("Starter", 100, 1, 1, "1,3"),
					targetLine("Main", 100, 1, 1, forSeats),
				},
			}
			if err := e.RecordDraft(targetOwner, "invalid", invalid, now.Add(time.Second)); err == nil {
				t.Fatal("record accepted an invalid target")
			}
			assertTargetExpense(t, e, 0, original)
			assertTargetRoster(t, e)
			assertTargetBalances(t, e, 50, -50)
			if err := e.Revise(targetOwner, "receipt", 0, invalid, now.Add(2*time.Second)); err == nil {
				t.Fatal("revise accepted an invalid target")
			}
			assertTargetExpense(t, e, 0, original)
			assertTargetRoster(t, e)
			assertTargetBalances(t, e, 50, -50)
		})
	}
}

func TestReceiptTargetRejectsTargetingLegacyReceiptWithoutSeats(t *testing.T) {
	e, now := newTargetEvent(t)
	original := domain.ExpenseDraft{
		Comment: "Legacy receipt",
		Amount:  300,
		Lines:   []domain.ReceiptLine{targetLine("Meal", 300, 1, 1, "")},
	}
	if err := e.RecordDraft(targetOwner, "receipt", original, now); err != nil {
		t.Fatal(err)
	}
	// Legacy receipts kept the sponsor split but did not store original seat IDs.
	e.Expenses[0].Seats = nil
	targeted := domain.ExpenseDraft{
		Comment: "Legacy edit",
		Amount:  300,
		Lines:   []domain.ReceiptLine{targetLine("Meal", 300, 1, 1, "1,3")},
	}
	if err := e.Revise(targetOwner, "receipt", 0, targeted, now.Add(time.Second)); err == nil {
		t.Fatal("revise accepted targeting without a historical seat roster")
	}
	assertTargetExpense(t, e, 0, original)
	assertTargetBalances(t, e, 200, -200)
	if len(e.Expenses[0].Seats) != 0 {
		t.Fatalf("failed revise populated legacy seats: %v", e.Expenses[0].Seats)
	}

	untargeted := domain.ExpenseDraft{Comment: "Legacy edit", Amount: original.Amount, Lines: original.Lines}
	if err := e.Revise(targetOwner, "receipt", 0, untargeted, now.Add(2*time.Second)); err != nil {
		t.Fatalf("untargeted legacy revision: %v", err)
	}
	assertTargetExpense(t, e, 1, untargeted)
	assertTargetBalances(t, e, 200, -200)
}
