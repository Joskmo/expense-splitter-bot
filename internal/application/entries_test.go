package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestActorPostRequiresSnapshotByDefault(t *testing.T) {
	e, err := domain.NewEvent("legacy.event.1", "Dinner", 10, "Host")
	if err != nil {
		t.Fatal(err)
	}
	e.SetCurrency(10, "RUB")
	a := application.Actor{ID: 10}
	entry := application.Entry{
		Key:      "key",
		Currency: "RUB",
		At:       time.Now(),
		Draft:    domain.ExpenseDraft{Amount: 150, Comment: "Test"},
	}

	if err := a.Post(e, entry); !errors.Is(err, domain.ErrExpenseStale) {
		t.Fatalf("Post without snapshot: got %v, want %v", err, domain.ErrExpenseStale)
	}
	if got := len(e.Expenses); got != 0 {
		t.Fatalf("expense count after rejected post = %d, want 0", got)
	}

	entry.Snapshot = application.Snapshot(e)
	if err := a.Post(e, entry); err != nil {
		t.Fatalf("Post with snapshot: %v", err)
	}
	if got := len(e.Expenses); got != 1 {
		t.Fatalf("expense count after accepted post = %d, want 1", got)
	}
}

func TestActorOpenAcceptsLegacyDottedID(t *testing.T) {
	e, err := domain.NewEvent("legacy.event.1", "Dinner", 10, "Host")
	if err != nil {
		t.Fatal(err)
	}
	a := application.Actor{ID: 10}
	got, err := a.Open(t.Context(), legacyEntryEventStore{event: e}, e.ID)
	if err != nil {
		t.Fatalf("Open(%q): %v", e.ID, err)
	}
	if got == nil || got.ID != "legacy.event.1" {
		t.Fatalf("Open(%q) did not return the stored event", e.ID)
	}
}

type legacyEntryEventStore struct {
	application.EventStore
	event *domain.Event
}

func (s legacyEntryEventStore) Get(_ context.Context, id string) (*domain.Event, error) {
	if id == s.event.ID {
		return s.event, nil
	}
	return nil, nil
}
