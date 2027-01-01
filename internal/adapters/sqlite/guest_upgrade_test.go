package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestGuestUpgradePreservesLegacyAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(schemaV1); err != nil {
		t.Fatalf("apply schema V1: %v", err)
	}
	if _, err := db.Exec(schemaV2); err != nil {
		t.Fatalf("apply schema V2: %v", err)
	}

	const allowed, blocked int64 = 101, 102
	if _, err := db.Exec(`INSERT INTO access_users (user_id, name, blocked) VALUES (?, ?, ?), (?, ?, ?)`,
		allowed, "Alice", false, blocked, "Bob", true); err != nil {
		t.Fatalf("insert legacy users: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade legacy database: %v", err)
	}
	defer s.Close()

	for _, want := range []struct {
		uid     int64
		name    string
		blocked bool
	}{
		{allowed, "Alice", false},
		{blocked, "Bob", true},
	} {
		u, found, err := s.User(t.Context(), want.uid)
		if err != nil || !found {
			t.Fatalf("read legacy user %d: found=%t, err=%v", want.uid, found, err)
		}
		if u.Name != want.name || u.Blocked != want.blocked || u.Guest || u.Requested {
			t.Errorf("legacy user %d: got %+v; want name=%q, blocked=%t, no guest or request", want.uid, u, want.name, want.blocked)
		}
		if eventIDs, err := s.GuestEvents(t.Context(), want.uid); err != nil || len(eventIDs) != 0 {
			t.Errorf("legacy user %d: want no guest events and no error; got event IDs=%v, err=%v", want.uid, eventIDs, err)
		}
	}
}

func TestGuestRestoreAfterFinalSeatRemovalDoesNotGrantAccess(t *testing.T) {
	ctx := t.Context()
	s, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	const admin, uid int64 = 201, 202
	now := time.Unix(1_750_000_000, 0).UTC()
	e, err := domain.NewEvent("a", "Dinner", admin, "Owner")
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	seat, err := e.Add(admin, "Amy", 0)
	if err != nil {
		t.Fatalf("add seat: %v", err)
	}
	token, err := e.Issue(admin, seat, now)
	if err != nil {
		t.Fatalf("issue invitation: %v", err)
	}
	if err := s.Create(ctx, e); err != nil {
		t.Fatalf("save event: %v", err)
	}
	if _, err := s.ClaimEvent(ctx, token, uid, "Amy", now, admin); err != nil {
		t.Fatalf("claim seat: %v", err)
	}
	if err := s.SetUser(ctx, uid, true, admin); err != nil {
		t.Fatalf("block guest: %v", err)
	}
	if err := s.Update(ctx, "a", func(e *domain.Event) error { return e.Kick(admin, seat) }); err != nil {
		t.Fatalf("remove final seat: %v", err)
	}

	u, found, err := s.User(ctx, uid)
	if err != nil || !found || !u.Blocked {
		t.Fatalf("guest must stay blocked after losing the final seat: found=%t, user=%+v, err=%v", found, u, err)
	}
	if err := s.SetUser(ctx, uid, false, admin); err != nil {
		t.Fatalf("restore guest: %v", err)
	}
	u, found, err = s.User(ctx, uid)
	if err != nil || found {
		t.Fatalf("restoring a guest without a seat must remove the access row: found=%t, user=%+v, err=%v", found, u, err)
	}
}
