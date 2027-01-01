package telegram_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestLedgerMiniAppInterop(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close SQLite: %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const ownerID = 10
	rt := coordination.NewRuntime()
	ledger := application.NewLedger(db, db, ownerID, rt)
	b := bot.NewWithRuntime(db, nil, nil, "splitters_bot", ownerID, db, rt)
	owner := application.Identity{ID: ownerID, Name: "Owner", Language: "en"}
	miniOwner := miniapp.MiniUser{ID: ownerID, Name: "Owner", Language: "en"}

	created, err := ledger.Create(ctx, owner, application.CreateEvent{
		Title:     "Client parity",
		Currency:  "RUB",
		RequestID: "interop-create-01",
	})
	if err != nil {
		t.Fatalf("create event via Ledger: %v", err)
	}
	if created.ID == "" || created.Snapshot == "" || created.Currency != "RUB" {
		t.Fatalf("Ledger create: event ID present=%t, snapshot present=%t, currency=%q; want both present and RUB", created.ID != "", created.Snapshot != "", created.Currency)
	}

	recorded, err := ledger.Record(ctx, owner, application.RecordExpense{
		EventID:   created.ID,
		RequestID: "interop-ledger-01",
		Currency:  "RUB",
		Snapshot:  created.Snapshot,
		Draft:     domain.ExpenseDraft{Amount: 100, Comment: "Ledger expense"},
	})
	if err != nil {
		t.Fatalf("record expense via Ledger: %v", err)
	}
	if recorded.Total != 100 {
		t.Fatalf("Ledger record total = %d, want 100", recorded.Total)
	}

	open := miniapp.MiniInput{Action: "open", EventID: created.ID}
	out, err := b.Mini(ctx, miniOwner, open)
	if err != nil {
		t.Fatalf("open Ledger event via Mini: %v", err)
	}
	if out.Event == nil {
		t.Fatal("Mini open returned no event")
	}
	if got := out.Event; got.ID != created.ID || got.Currency != "RUB" || got.Total != 100 ||
		got.Balance != recorded.Balance || len(got.Expenses) != 1 || got.Token == "" {
		t.Fatalf("Mini after Ledger write: ID=%q currency=%q total=%d balance=%d expenses=%d token present=%t; want ID=%q, RUB, 100, %d, 1, and a token",
			got.ID, got.Currency, got.Total, got.Balance, len(got.Expenses), got.Token != "", created.ID, recorded.Balance)
	}

	if _, err := b.Mini(ctx, miniOwner, miniapp.MiniInput{
		Action:    "manual",
		EventID:   created.ID,
		Amount:    200,
		Comment:   "Mini expense",
		RequestID: "interop-mini-0001",
		Token:     out.Event.Token,
		Currency:  "RUB",
	}); err != nil {
		t.Fatalf("record expense via Mini: %v", err)
	}

	if !t.Run("shared user lane", func(t *testing.T) {
		lease, err := rt.Users.Acquire(ctx, ownerID)
		if err != nil {
			t.Fatalf("acquire owner lane: %v", err)
		}
		defer lease.Release()

		if _, err := b.Mini(ctx, miniOwner, open); !errors.Is(err, miniapp.MiniError("busy")) {
			t.Fatalf("Mini open with owner lane held: got %v, want busy", err)
		}

		waitCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		if _, err := ledger.Open(waitCtx, owner, created.ID); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Ledger open with owner lane held: got %v, want deadline exceeded", err)
		}
	}) {
		return
	}

	updated, err := ledger.Open(ctx, owner, created.ID)
	if err != nil {
		t.Fatalf("open Mini-updated event via Ledger after release: %v", err)
	}
	if updated.ID != created.ID || updated.Currency != "RUB" || updated.Total != 300 {
		t.Fatalf("Ledger after Mini write: ID=%q currency=%q total=%d; want ID=%q, RUB, 300",
			updated.ID, updated.Currency, updated.Total, created.ID)
	}

	out, err = b.Mini(ctx, miniOwner, open)
	if err != nil {
		t.Fatalf("open event via Mini after release: %v", err)
	}
	if out.Event == nil {
		t.Fatal("Mini open after release returned no event")
	}
	if got := out.Event; got.ID != updated.ID || got.Currency != updated.Currency ||
		got.Total != updated.Total || got.Balance != updated.Balance || len(got.Expenses) != 2 {
		t.Fatalf("Mini after release: ID=%q currency=%q total=%d balance=%d expenses=%d; want ID=%q, %s, %d, %d, 2",
			got.ID, got.Currency, got.Total, got.Balance, len(got.Expenses), updated.ID, updated.Currency, updated.Total, updated.Balance)
	}
}
