package ledger_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type identityPermissiveACLSpy struct {
	access.Store
	userCalls int
}

func (s *identityPermissiveACLSpy) User(_ context.Context, id int64) (access.User, bool, error) {
	s.userCalls++
	return access.User{ID: id}, true, nil
}

type identityEventListSpy struct {
	application.EventStore
	listCalls int
}

func (s *identityEventListSpy) List(context.Context, int64) ([]domain.Event, error) {
	s.listCalls++
	return nil, nil
}

func TestLedgerListDeniesNonpositiveIdentityBeforeACLLookup(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int64
	}{
		{name: "zero", id: 0},
		{name: "negative", id: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acl := &identityPermissiveACLSpy{}
			events := &identityEventListSpy{}
			ledger := application.NewLedger(events, acl, 10, coordination.NewRuntime())

			_, err := ledger.List(t.Context(), application.Identity{ID: tc.id, Name: "Invalid account"})
			if !errors.Is(err, application.ErrDenied) {
				t.Errorf("List with identity ID %d: error = %v, want ErrDenied", tc.id, err)
			}
			if acl.userCalls != 0 {
				t.Errorf("ACL User calls = %d, want 0", acl.userCalls)
			}
			if events.listCalls != 0 {
				t.Errorf("event store List calls = %d, want 0", events.listCalls)
			}
		})
	}
}

func TestLedgerCreateReplayWithDifferentTitleLeavesOriginalEvent(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	const adminID = 10
	ledger := application.NewLedger(store, store, adminID, coordination.NewRuntime())
	admin := application.Identity{ID: adminID, Name: "Admin", Language: "en"}
	ctx := t.Context()
	cmd := application.CreateEvent{Title: "First", Currency: "USD", RequestID: "create-event-0001"}
	first, err := ledger.Create(ctx, admin, cmd)
	if err != nil {
		t.Fatalf("create first event: %v", err)
	}

	cmd.Title = "Second"
	if _, err := ledger.Create(ctx, admin, cmd); !errors.Is(err, application.ErrInvalid) {
		t.Errorf("replay with changed title: error = %v, want ErrInvalid", err)
	}

	events, err := ledger.List(ctx, admin)
	if err != nil {
		t.Fatalf("list events after replay: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("event count after replay = %d, want 1", len(events))
	}
	if got := events[0]; got.ID != first.ID || got.Title != "First" {
		t.Errorf("remaining event = (%q, %q), want (%q, %q)", got.ID, got.Title, first.ID, "First")
	}
}
