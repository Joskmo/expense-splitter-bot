package ledger_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const adminID int64 = 10

type fixture struct {
	ctx          context.Context
	store        *sqlite.Store
	ledger       *application.Ledger
	owner, guest application.Identity
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return fixture{
		ctx:    ctx,
		store:  store,
		ledger: application.NewLedger(store, store, adminID, coordination.NewRuntime()),
		owner:  application.Identity{ID: adminID, Name: "Owner", Language: "en"},
		guest:  application.Identity{ID: 20, Name: "Guest", Language: "en"},
	}
}

func (f fixture) create(t *testing.T, cmd application.CreateEvent) application.Overview {
	t.Helper()
	overview, err := f.ledger.Create(f.ctx, f.owner, cmd)
	if err != nil {
		t.Fatalf("create %q: %v", cmd.Title, err)
	}
	return overview
}

func (f fixture) open(t *testing.T, actor application.Identity, id string) application.Overview {
	t.Helper()
	overview, err := f.ledger.Open(f.ctx, actor, id)
	if err != nil {
		t.Fatalf("open as %d: %v", actor.ID, err)
	}
	return overview
}

func (f fixture) joinGuest(t *testing.T, id string) {
	t.Helper()
	now := time.Now()
	var token string
	if err := f.store.Update(f.ctx, id, func(e *domain.Event) error {
		seat, err := e.Add(adminID, f.guest.Name, 0)
		if err != nil {
			return err
		}
		token, err = e.Issue(adminID, seat, now)
		return err
	}); err != nil {
		t.Fatalf("issue guest invite: %v", err)
	}
	if _, err := f.store.ClaimEvent(f.ctx, token, f.guest.ID, f.guest.Name, now, adminID); err != nil {
		t.Fatalf("join guest: %v", err)
	}
}

func wantError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want errors.Is(_, %v)", got, want)
	}
}

func TestCreateRetryAndInvalidInput(t *testing.T) {
	f := newFixture(t)
	cmd := application.CreateEvent{Title: "Dinner", Currency: "RUB", RequestID: "dinner_create-01"}
	first := f.create(t, cmd)
	retry := f.create(t, cmd)
	if first.ID == "" || first.ID != retry.ID || first.Title != cmd.Title || first.Currency != cmd.Currency || !first.Owner {
		t.Fatalf("create/retry: first=%+v retry=%+v", first, retry)
	}

	for _, tc := range []struct {
		name, title, key string
	}{
		{"blank title", "", "blank_title_0001"},
		{"short key", "Invalid", strings.Repeat("a", 15)},
		{"long key", "Invalid", strings.Repeat("a", 65)},
		{"punctuation in key", "Invalid", "invalid.key-0001"},
		{"non-ASCII key", "Invalid", "invalid_key-000é"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.ledger.Create(f.ctx, f.owner, application.CreateEvent{
				Title: tc.title, Currency: "RUB", RequestID: tc.key,
			})
			wantError(t, err, application.ErrInvalid)
		})
	}

	listed, err := f.ledger.List(f.ctx, f.owner)
	if err != nil || len(listed) != 1 || listed[0].ID != first.ID {
		t.Fatalf("list after retry and rejected creates: %+v, %v", listed, err)
	}
}

func TestLedgerPermissionsUseCurrentAccess(t *testing.T) {
	f := newFixture(t)
	shared := f.create(t, application.CreateEvent{Title: "Dinner", Currency: "RUB", RequestID: "create_shared_001"})
	private := f.create(t, application.CreateEvent{Title: "Private", Currency: "RUB", RequestID: strings.Repeat("p", 64)})
	f.joinGuest(t, shared.ID)
	guestView := f.open(t, f.guest, shared.ID)
	if guestView.Owner {
		t.Fatal("guest overview marks guest as owner")
	}
	listed, err := f.ledger.List(f.ctx, f.guest)
	if err != nil || len(listed) != 1 || listed[0].ID != shared.ID {
		t.Fatalf("guest list: %+v, %v", listed, err)
	}

	_, err = f.ledger.Create(f.ctx, f.guest, application.CreateEvent{
		Title: "Guest event", Currency: "RUB", RequestID: "create_guest_0001",
	})
	wantError(t, err, application.ErrDenied)
	_, err = f.ledger.Open(f.ctx, f.guest, private.ID)
	wantError(t, err, application.ErrDenied)
	_, err = f.ledger.Record(f.ctx, f.guest, application.RecordExpense{
		EventID: private.ID, RequestID: "private_expense_01", Currency: "RUB",
		Snapshot: private.Snapshot, Draft: domain.ExpenseDraft{Amount: 100, Comment: "Private"},
	})
	wantError(t, err, application.ErrDenied)
	_, err = f.ledger.Open(f.ctx, application.Identity{ID: 30, Name: "Unknown", Language: "en"}, shared.ID)
	wantError(t, err, application.ErrDenied)

	if err := f.store.SetUser(f.ctx, f.guest.ID, true, adminID); err != nil {
		t.Fatal(err)
	}
	_, err = f.ledger.Open(f.ctx, f.guest, shared.ID)
	wantError(t, err, application.ErrDenied)
	_, err = f.ledger.List(f.ctx, f.guest)
	wantError(t, err, application.ErrDenied)
	_, err = f.ledger.Record(f.ctx, f.guest, application.RecordExpense{
		EventID: shared.ID, RequestID: "blocked_expense_01", Currency: "RUB",
		Snapshot: guestView.Snapshot, Draft: domain.ExpenseDraft{Amount: 100, Comment: "Blocked"},
	})
	wantError(t, err, application.ErrDenied)
	for _, id := range []string{shared.ID, private.ID} {
		if got := f.open(t, f.owner, id); got.Total != 0 {
			t.Fatalf("denied attempts changed event %q total to %d", id, got.Total)
		}
	}
}

func TestRecordSnapshotAndActorScopedRequests(t *testing.T) {
	f := newFixture(t)
	event := f.create(t, application.CreateEvent{Title: "Dinner", Currency: "RUB", RequestID: "create_dinner_001"})
	beforeJoin := f.open(t, f.owner, event.ID)
	f.joinGuest(t, event.ID)
	current := f.open(t, f.owner, event.ID)
	if beforeJoin.Snapshot == "" || current.Snapshot == "" || beforeJoin.Snapshot == current.Snapshot {
		t.Fatal("adding a member did not refresh the expense snapshot")
	}
	ownerExpense := application.RecordExpense{
		EventID: event.ID, RequestID: "shared_expense-01", Currency: "RUB",
		Snapshot: current.Snapshot, Draft: domain.ExpenseDraft{Amount: 600, Comment: "Food"},
	}

	for _, tc := range []struct {
		name   string
		change func(*application.RecordExpense)
		want   error
	}{
		{"old roster", func(c *application.RecordExpense) { c.Snapshot = beforeJoin.Snapshot }, domain.ErrExpenseStale},
		{"missing snapshot", func(c *application.RecordExpense) { c.Snapshot = "" }, domain.ErrExpenseStale},
		{"wrong currency", func(c *application.RecordExpense) { c.Currency = "USD" }, domain.ErrCurrencyMismatch},
		{"zero amount", func(c *application.RecordExpense) { c.Draft.Amount = 0 }, application.ErrInvalid},
		{"invalid request", func(c *application.RecordExpense) { c.RequestID = "short" }, application.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := ownerExpense
			tc.change(&invalid)
			_, err := f.ledger.Record(f.ctx, f.owner, invalid)
			wantError(t, err, tc.want)
		})
	}
	if got := f.open(t, f.owner, event.ID); got.Total != 0 {
		t.Fatalf("rejected attempts changed total to %d", got.Total)
	}

	if _, err := f.ledger.Record(f.ctx, f.owner, ownerExpense); err != nil {
		t.Fatalf("record owner expense: %v", err)
	}
	guestView := f.open(t, f.guest, event.ID)
	guestExpense := ownerExpense
	guestExpense.Snapshot = guestView.Snapshot
	guestExpense.Draft = domain.ExpenseDraft{Amount: 200, Comment: "Drinks"}
	if _, err := f.ledger.Record(f.ctx, f.guest, guestExpense); err != nil {
		t.Fatalf("record guest expense with same request ID: %v", err)
	}
	ownerExpense.Snapshot = f.open(t, f.owner, event.ID).Snapshot
	_, err := f.ledger.Record(f.ctx, f.owner, ownerExpense)
	wantError(t, err, domain.ErrDuplicate)

	for _, tc := range []struct {
		actor         application.Identity
		paid, balance int64
		owner         bool
	}{
		{f.owner, 600, 200, true},
		{f.guest, 200, -200, false},
	} {
		got := f.open(t, tc.actor, event.ID)
		if got.Total != 800 || got.Paid != tc.paid || got.Share != 400 || got.Balance != tc.balance || got.People != 2 || got.Owner != tc.owner {
			t.Fatalf("unexpected financial overview for %d: %+v", tc.actor.ID, got)
		}
		if len(got.Transfers) != 1 || got.Transfers[0].From != 2 || got.Transfers[0].To != 1 || got.Transfers[0].Amount != 200 {
			t.Fatalf("transfers for %d = %+v, want seat 2 paying seat 1 amount 200", tc.actor.ID, got.Transfers)
		}
	}
}
