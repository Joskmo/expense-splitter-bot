package sqlite

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestOpenMigratesCompleteLegacyEvent(t *testing.T) {
	const (
		id    = "legacy-event"
		title = "Legacy dinner"
		owner = int64(1001)
	)

	e, err := domain.NewEvent(id, title, owner, "owner")
	if err != nil {
		t.Fatal(err)
	}
	seat, err := e.Add(owner, "guest", 0)
	if err != nil {
		t.Fatal(err)
	}
	token, err := e.Issue(owner, seat, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Record(owner, "key", 1200, "food", nil); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	inviteHash := domain.Hash(token)

	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(schemaV1); err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO events(id, data) VALUES (?, ?)`, id, data); err != nil {
		t.Fatalf("insert legacy event: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO memberships(event_id, user_id) VALUES (?, ?)`, id, owner); err != nil {
		t.Fatalf("insert legacy membership: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO invites(hash, event_id) VALUES (?, ?)`, inviteHash, id); err != nil {
		t.Fatalf("insert legacy invite: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("open and migrate legacy database: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := t.Context()

	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatalf("get migrated event: %v", err)
	}
	gotData, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal migrated event: %v", err)
	}
	// Compare the entire event, including its title, expense and amounts.
	if !bytes.Equal(gotData, data) {
		t.Fatalf("migrated event differs from legacy event:\n got %s\nwant %s", gotData, data)
	}
	gotID, err := s.FindInvite(ctx, inviteHash)
	if err != nil {
		t.Fatalf("find migrated invite: %v", err)
	}
	if gotID != id {
		t.Errorf("invite event ID = %q, want %q", gotID, id)
	}
	if _, found, err := s.User(ctx, owner); err != nil {
		t.Fatalf("look up legacy owner: %v", err)
	} else if found {
		t.Error("migration created a user record for the legacy owner")
	}
}
