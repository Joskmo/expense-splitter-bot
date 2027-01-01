package domain_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	purgeOwner int64 = 10
	purgeAmy   int64 = 20
)

type receiptPurger interface {
	PurgeReceipt(actor int64, key string, version int) error
	ExpenseNumbers() []int
}

func TestPurgeReceiptByAuthorErasesHistoryAndKeepsLedgerNumbers(t *testing.T) {
	e, now, _ := newPurgeEvent(t)
	p := requireReceiptPurger(t, e)
	const pat int64 = 30
	joinPurgeEvent(t, e, pat, "Pat", now)
	purgeOK(t, e.Record(purgeOwner, "first", 200, "first manual expense", nil))
	withoutReceipt := roundTripPurgeEvent(t, e)

	const key = "receipt"
	original := purgeDraft("original-private", 120)
	purgeOK(t, e.RecordDraft(purgeAmy, key, original, now))
	stale := e.Expenses[1].Version()
	purgeOK(t, e.Revise(purgeAmy, key, stale, purgeDraft("previous-private", 240), now.Add(time.Minute)))
	purgeOK(t, e.Revise(purgeAmy, key, e.Expenses[1].Version(), purgeDraft("current-private", 360), now.Add(2*time.Minute)))
	version := e.Expenses[1].Version()

	for _, ledger := range []*domain.Event{e, withoutReceipt} {
		purgeOK(t, ledger.Record(purgeOwner, "last", 400, "last manual expense", nil))
	}
	wantExpenses := purgeJSON(t, []domain.Expense{e.Expenses[0], e.Expenses[2]})
	wantBalances, wantTransfers := withoutReceipt.Balances(), withoutReceipt.Transfers()
	if reflect.DeepEqual(e.Balances(), wantBalances) {
		t.Fatal("fixture receipt must affect balances before purge")
	}
	assertExpenseNumbers(t, p, 1, 2, 3)

	for _, tc := range []struct {
		name  string
		actor int64
		key   string
		ver   int
	}{
		{"stale version", purgeAmy, key, stale},
		{"unrelated member", pat, key, version},
		{"manual expense", purgeOwner, "first", e.Expenses[0].Version()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertPurgeDenied(t, e, p, tc.actor, tc.key, tc.ver)
		})
	}

	before := purgeJSON(t, e)
	purgeOK(t, p.PurgeReceipt(purgeAmy, key, version))
	assertPurgeRedacted(t, before, purgeJSON(t, e),
		"original-private-comment", "original-private-item",
		"previous-private-comment", "previous-private-item",
		"current-private-comment", "current-private-item")
	if got := purgeJSON(t, e.Expenses); got != wantExpenses {
		t.Fatalf("remaining expenses changed: got %s, want %s", got, wantExpenses)
	}
	if got := e.Balances(); !reflect.DeepEqual(got, wantBalances) {
		t.Errorf("balances = %v, want %v", got, wantBalances)
	}
	if got := e.Transfers(); !reflect.DeepEqual(got, wantTransfers) {
		t.Errorf("transfers = %v, want %v", got, wantTransfers)
	}
	assertExpenseNumbers(t, p, 1, 3)
	assertPurgeDenied(t, e, p, purgeAmy, key, version)
	assertPurgedKeyDuplicate(t, e, key, original, now)

	reloaded := roundTripPurgeEvent(t, e)
	reloadedPurger := requireReceiptPurger(t, reloaded)
	assertExpenseNumbers(t, reloadedPurger, 1, 3)
	assertPurgedKeyDuplicate(t, reloaded, key, original, now)
	purgeOK(t, reloaded.Record(purgeOwner, "new", 500, "new manual expense", nil))
	assertExpenseNumbers(t, reloadedPurger, 1, 3, 4)
}

func TestPurgeReceiptByOrganizer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		legacy bool
	}{
		{name: "archived after author kicked"},
		{name: "legacy live receipt", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, now, amySeat := newPurgeEvent(t)
			p := requireReceiptPurger(t, e)
			purgeOK(t, e.Record(purgeOwner, "first", 200, "manual expense", nil))
			const key = "other-receipt"
			draft := purgeDraft("other-private", 120)
			if tc.legacy {
				items := []domain.Item{draft.Lines[0].Item}
				purgeOK(t, e.Record(purgeAmy, key, draft.Amount, draft.Comment, items))
				e.Expenses[1].Items = items
				e.Expenses[1].Lines = nil
			} else {
				purgeOK(t, e.RecordDraft(purgeAmy, key, draft, now))
				purgeOK(t, e.SetDeleted(purgeAmy, key, e.Expenses[1].Version(), true, now.Add(time.Minute)))
				if !e.Expenses[1].Deleted {
					t.Fatal("archive fixture is not deleted")
				}
				purgeOK(t, e.Kick(purgeOwner, amySeat))
				assertPurgeDenied(t, e, p, purgeAmy, key, e.Expenses[1].Version())
			}
			before := purgeJSON(t, e)
			wantExpenses := purgeJSON(t, e.Expenses[:1])
			purgeOK(t, p.PurgeReceipt(purgeOwner, key, e.Expenses[1].Version()))
			assertPurgeRedacted(t, before, purgeJSON(t, e), draft.Comment, draft.Lines[0].Item.Name)
			if got := purgeJSON(t, e.Expenses); got != wantExpenses {
				t.Fatalf("remaining expenses changed: got %s, want %s", got, wantExpenses)
			}
			assertExpenseNumbers(t, p, 1)

			reloaded := roundTripPurgeEvent(t, e)
			purgeOK(t, reloaded.Record(purgeOwner, "new", 500, "new manual expense", nil))
			assertExpenseNumbers(t, requireReceiptPurger(t, reloaded), 1, 3)
		})
	}
}

func newPurgeEvent(t *testing.T) (*domain.Event, time.Time, int) {
	t.Helper()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	e, err := domain.NewEvent("purge-test", "Purge test", purgeOwner, "Organizer")
	purgeOK(t, err)
	return e, now, joinPurgeEvent(t, e, purgeAmy, "Amy", now)
}

func joinPurgeEvent(t *testing.T, e *domain.Event, uid int64, name string, now time.Time) int {
	t.Helper()
	seat, err := e.Add(purgeOwner, name, 0)
	purgeOK(t, err)
	token, err := e.Issue(purgeOwner, seat, now)
	purgeOK(t, err)
	purgeOK(t, e.Claim(uid, token, now))
	return seat
}

func purgeDraft(marker string, amount int64) domain.ExpenseDraft {
	return domain.ExpenseDraft{
		Comment: marker + "-comment",
		Amount:  amount,
		Lines: []domain.ReceiptLine{{
			Item: domain.Item{Name: marker + "-item", Amount: amount, Quantity: 1}, Kept: 1,
		}},
	}
}

func requireReceiptPurger(t *testing.T, e *domain.Event) receiptPurger {
	t.Helper()
	p, ok := any(e).(receiptPurger)
	if !ok {
		t.Fatal("*domain.Event must implement PurgeReceipt and ExpenseNumbers")
	}
	return p
}

func assertExpenseNumbers(t *testing.T, p receiptPurger, want ...int) {
	t.Helper()
	if got := p.ExpenseNumbers(); !reflect.DeepEqual(got, want) {
		t.Fatalf("expense numbers = %v, want %v", got, want)
	}
}

func assertPurgeDenied(t *testing.T, e *domain.Event, p receiptPurger, actor int64, key string, version int) {
	t.Helper()
	before := purgeJSON(t, e)
	numbers := append([]int(nil), p.ExpenseNumbers()...)
	if err := p.PurgeReceipt(actor, key, version); err == nil {
		t.Fatalf("PurgeReceipt(%d, %q, %d) succeeded", actor, key, version)
	}
	if purgeJSON(t, e) != before {
		t.Fatal("denied purge changed the event")
	}
	assertExpenseNumbers(t, p, numbers...)
}

func assertPurgedKeyDuplicate(t *testing.T, e *domain.Event, key string, draft domain.ExpenseDraft, now time.Time) {
	t.Helper()
	before := purgeJSON(t, e)
	if err := e.Record(purgeAmy, key, draft.Amount, "duplicate", nil); !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("Record on purged key: got %v, want ErrDuplicate", err)
	}
	if err := e.RecordDraft(purgeAmy, key, draft, now); !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("RecordDraft on purged key: got %v, want ErrDuplicate", err)
	}
	if purgeJSON(t, e) != before {
		t.Fatal("duplicate record changed the event")
	}
}

func assertPurgeRedacted(t *testing.T, before, after string, markers ...string) {
	t.Helper()
	for _, marker := range markers {
		if !strings.Contains(before, marker) {
			t.Errorf("fixture JSON did not contain %q before purge", marker)
		}
		if strings.Contains(after, marker) {
			t.Errorf("purged receipt still contains %q in event JSON", marker)
		}
	}
}

func roundTripPurgeEvent(t *testing.T, e *domain.Event) *domain.Event {
	t.Helper()
	var reloaded domain.Event
	purgeOK(t, json.Unmarshal([]byte(purgeJSON(t, e)), &reloaded))
	return &reloaded
}

func purgeJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	purgeOK(t, err)
	return string(data)
}

func purgeOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
