package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func openContractStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	store, err := sqlite.Open(path)
	requireContractOK(t, err)
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return store
}

func requireContractOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func contractEvent(t *testing.T, id string, owner int64) *domain.Event {
	t.Helper()
	event, err := domain.NewEvent(id, "Dinner", owner, "Host")
	requireContractOK(t, err)
	return event
}

func requireContractList(t *testing.T, store *sqlite.Store, uid int64, want ...string) {
	t.Helper()
	events, err := store.List(t.Context(), uid)
	requireContractOK(t, err)
	var ids []string
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("list for %d = %v, want %v", uid, ids, want)
	}
}

func requireContractInvite(t *testing.T, store *sqlite.Store, token, want string) {
	t.Helper()
	id, err := store.FindInvite(t.Context(), domain.Hash(token))
	if want == "" {
		if err == nil && id != "" {
			t.Fatalf("inactive invite still resolves to %q", id)
		}
		return
	}
	if err != nil || id != want {
		t.Fatalf("invite lookup = (%q, %v), want %q", id, err, want)
	}
}

func TestStoreContractReopen(t *testing.T) {
	const owner int64 = 10
	path := filepath.Join(t.TempDir(), "events.db")
	if !t.Run("write", func(t *testing.T) {
		ctx := t.Context()
		store := openContractStore(t, path)
		lang, err := store.Language(ctx, owner)
		requireContractOK(t, err)
		if lang != "" {
			t.Fatalf("initial language = %q, want auto", lang)
		}
		requireContractOK(t, store.SetLanguage(ctx, owner, "ru"))
		event := contractEvent(t, "dinner", owner)
		_, err = event.Add(owner, "Guest", 0)
		requireContractOK(t, err)
		requireContractOK(t, store.Create(ctx, event))
		requireContractOK(t, store.Update(ctx, event.ID, func(e *domain.Event) error {
			return e.Record(owner, "receipt", 101, "Food", []domain.Item{{Name: "Soup", Amount: 101}})
		}))
	}) {
		return
	}

	ctx := t.Context()
	store := openContractStore(t, path)
	requireContractList(t, store, owner, "dinner")
	event, err := store.Get(ctx, "dinner")
	requireContractOK(t, err)
	if event.ID != "dinner" || event.Title != "Dinner" || event.Owner != owner || len(event.Expenses) != 1 {
		t.Fatalf("reopened event = %+v, want Dinner with one expense", event)
	}
	expense := event.Expenses[0]
	if expense.Key != "receipt" || expense.Amount != 101 || expense.Payer != 1 || expense.Comment != "Food" {
		t.Fatalf("reopened expense = %+v, want owner's 101-kopeck receipt", expense)
	}
	if len(expense.Shares) != 2 || expense.Shares[1] != 51 || expense.Shares[2] != 50 {
		t.Fatalf("reopened shares = %v, want owner:51 and guest:50", expense.Shares)
	}
	if !slices.Equal(expense.Items, []domain.Item{{Name: "Soup", Amount: 101}}) {
		t.Fatalf("reopened items = %v, want Soup:101", expense.Items)
	}
	lang, err := store.Language(ctx, owner)
	requireContractOK(t, err)
	if lang != "ru" {
		t.Fatalf("reopened language = %q, want ru", lang)
	}
	requireContractOK(t, store.SetLanguage(ctx, owner, ""))
	lang, err = store.Language(ctx, owner)
	requireContractOK(t, err)
	if lang != "" {
		t.Fatalf("reset language = %q, want auto", lang)
	}
}

func TestStoreContractUpdateRollback(t *testing.T) {
	const owner, guest int64 = 10, 20
	ctx := t.Context()
	store := openContractStore(t, filepath.Join(t.TempDir(), "events.db"))
	event := contractEvent(t, "dinner", owner)
	seat, err := event.Add(owner, "Guest", 0)
	requireContractOK(t, err)
	now := time.Now()
	token, err := event.Issue(owner, seat, now)
	requireContractOK(t, err)
	requireContractOK(t, store.Create(ctx, event))
	requireContractInvite(t, store, token, "dinner")

	abort := errors.New("abort update")
	err = store.Update(ctx, "dinner", func(e *domain.Event) error {
		if err := e.Claim(guest, token, now); err != nil {
			return err
		}
		if err := e.Record(guest, "aborted", 100, "Food", nil); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("update returned %v, want callback error %v", err, abort)
	}
	got, err := store.Get(ctx, "dinner")
	requireContractOK(t, err)
	if _, ok := got.MemberFor(guest); ok || len(got.Expenses) != 0 {
		t.Fatalf("aborted claim or expense persisted: %+v", got)
	}
	requireContractList(t, store, guest)
	requireContractInvite(t, store, token, "dinner")
}

func TestStoreContractKeepsEventID(t *testing.T) {
	const owner int64 = 10
	ctx := t.Context()
	store := openContractStore(t, filepath.Join(t.TempDir(), "events.db"))
	requireContractOK(t, store.Create(ctx, contractEvent(t, "original", owner)))

	// The contract requires an immutable ID, not a particular error for the attempt.
	_ = store.Update(ctx, "original", func(e *domain.Event) error {
		e.ID = "renamed"
		return nil
	})
	got, err := store.Get(ctx, "original")
	requireContractOK(t, err)
	if got.ID != "original" {
		t.Fatalf("event ID changed to %q", got.ID)
	}
	if renamed, err := store.Get(ctx, "renamed"); err == nil && renamed != nil {
		t.Fatal("changing the ID created another event")
	}
	requireContractList(t, store, owner, "original")
}

func TestStoreContractInviteVisibility(t *testing.T) {
	const owner, guest, other int64 = 10, 20, 30
	ctx := t.Context()
	store := openContractStore(t, filepath.Join(t.TempDir(), "events.db"))
	requireContractOK(t, store.Create(ctx, contractEvent(t, "z-older", owner)))
	requireContractOK(t, store.Create(ctx, contractEvent(t, "a-newer", owner)))
	requireContractList(t, store, owner, "a-newer", "z-older")

	var guestSeat, pendingSeat int
	var guestToken, pendingToken string
	now := time.Now()
	requireContractOK(t, store.Update(ctx, "a-newer", func(e *domain.Event) error {
		var err error
		if guestSeat, err = e.Add(owner, "Guest", 0); err != nil {
			return err
		}
		if pendingSeat, err = e.Add(owner, "Pending", 0); err != nil {
			return err
		}
		if guestToken, err = e.Issue(owner, guestSeat, now); err != nil {
			return err
		}
		pendingToken, err = e.Issue(owner, pendingSeat, now)
		return err
	}))
	requireContractInvite(t, store, guestToken, "a-newer")
	requireContractInvite(t, store, pendingToken, "a-newer")
	requireContractList(t, store, guest)

	requireContractOK(t, store.Update(ctx, "a-newer", func(e *domain.Event) error {
		return e.Claim(guest, guestToken, now)
	}))
	requireContractList(t, store, guest, "a-newer")
	requireContractInvite(t, store, guestToken, "")
	if err := store.Update(ctx, "a-newer", func(e *domain.Event) error {
		return e.Claim(other, guestToken, now)
	}); err == nil {
		t.Fatal("reusing the already-resolved invite succeeded")
	}
	requireContractList(t, store, other)

	requireContractOK(t, store.Update(ctx, "a-newer", func(e *domain.Event) error {
		if err := e.Kick(owner, guestSeat); err != nil {
			return err
		}
		return e.Kick(owner, pendingSeat)
	}))
	requireContractList(t, store, guest)
	requireContractList(t, store, owner, "a-newer", "z-older")
	requireContractInvite(t, store, pendingToken, "")
}

func TestStoreContractConcurrentRecords(t *testing.T) {
	const owner int64 = 10
	const count = 24
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	store := openContractStore(t, filepath.Join(t.TempDir(), "events.db"))
	requireContractOK(t, store.Create(ctx, contractEvent(t, "dinner", owner)))

	start := make(chan struct{})
	results := make(chan error, count)
	want := make(map[string]int64, count)
	for i := 1; i <= count; i++ {
		key, amount := fmt.Sprintf("receipt-%d", i), int64(i)
		want[key] = amount
		go func() {
			<-start
			results <- store.Update(ctx, "dinner", func(e *domain.Event) error {
				return e.Record(owner, key, amount, "Food", nil)
			})
		}()
	}
	close(start)
	for range count {
		if err := <-results; err != nil {
			t.Errorf("concurrent update: %v", err)
		}
	}

	event, err := store.Get(ctx, "dinner")
	requireContractOK(t, err)
	if len(event.Expenses) != count {
		t.Fatalf("stored %d expenses, want %d", len(event.Expenses), count)
	}
	for _, expense := range event.Expenses {
		amount, ok := want[expense.Key]
		if !ok || expense.Amount != amount {
			t.Fatalf("unexpected, duplicate, or changed expense: %+v", expense)
		}
		delete(want, expense.Key)
	}
}
