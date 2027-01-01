package sqlite_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

var accessTestNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func openAccessTestStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	s, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func addAccessTestInvite(t *testing.T, s *sqlite.Store, hash string, target int64, expires time.Time) int64 {
	t.Helper()
	id, err := s.AddInvite(t.Context(), hash, target, expires)
	if err != nil || id <= 0 {
		t.Fatalf("AddInvite(target=%d) = (%d, %v), want a positive ID", target, id, err)
	}
	return id
}

func checkAccessRedemption(t *testing.T, s *sqlite.Store, hash string, uid int64, name string, want bool) {
	t.Helper()
	got, err := s.Redeem(t.Context(), hash, uid, name, accessTestNow, 999999)
	if err != nil || got != want {
		t.Fatalf("Redeem(user=%d) = (%t, %v), want (%t, nil)", uid, got, err, want)
	}
}

func checkAccessUser(t *testing.T, s *sqlite.Store, want access.User, found bool) {
	t.Helper()
	got, ok, err := s.User(t.Context(), want.ID)
	if err != nil || ok != found || (found && got != want) {
		t.Fatalf("User(%d) = (%+v, %t, %v), want (user=%+v if found, %t, nil)", want.ID, got, ok, err, want, found)
	}
}

func TestAccessInviteLifecycle(t *testing.T) {
	s := openAccessTestStore(t, filepath.Join(t.TempDir(), "db"))
	ctx := t.Context()
	expires := accessTestNow.Add(time.Hour)
	expired := domain.Hash("expired")
	revoked := domain.Hash("revoked")
	bound := domain.Hash("bound")
	open := domain.Hash("open")

	expiredID := addAccessTestInvite(t, s, expired, 0, accessTestNow)
	revokedID := addAccessTestInvite(t, s, revoked, 0, expires)
	boundID := addAccessTestInvite(t, s, bound, 11, expires)
	if !(expiredID < revokedID && revokedID < boundID) {
		t.Fatalf("invite IDs did not increase: %d, %d, %d", expiredID, revokedID, boundID)
	}
	for _, want := range []bool{true, false} {
		got, err := s.RevokeInvite(ctx, revokedID)
		if err != nil || got != want {
			t.Fatalf("RevokeInvite(%d) = (%t, %v), want (%t, nil)", revokedID, got, err, want)
		}
	}
	for _, hash := range []string{domain.Hash("unknown"), expired, revoked, bound} {
		checkAccessRedemption(t, s, hash, 22, "Not granted", false)
	}
	checkAccessUser(t, s, access.User{ID: 22}, false)
	pending, err := s.Invites(ctx, accessTestNow)
	if err != nil || len(pending) != 1 || pending[0].ID != boundID ||
		pending[0].Target != 11 || !pending[0].Expires.Equal(expires) {
		t.Fatalf("Invites() = (%+v, %v), want only pending bound invite %d", pending, err, boundID)
	}
	checkAccessRedemption(t, s, bound, 11, "Ari", true)
	checkAccessUser(t, s, access.User{ID: 11, Name: "Ari"}, true)

	if err := s.SetUser(ctx, 33, true, 999999); err != nil {
		t.Fatal(err)
	}
	blocked, found, err := s.User(ctx, 33)
	if err != nil || !found || blocked.ID != 33 || !blocked.Blocked {
		t.Fatalf("User(33) = (%+v, %t, %v), want a blocked user", blocked, found, err)
	}
	addAccessTestInvite(t, s, open, 0, expires)
	checkAccessRedemption(t, s, open, 33, "Blocked", false)
	checkAccessRedemption(t, s, open, 11, "Rename attempt", false)
	checkAccessRedemption(t, s, open, 22, "Bo", true)
	checkAccessRedemption(t, s, open, 44, "Replay", false)
	checkAccessUser(t, s, blocked, true)
	checkAccessUser(t, s, access.User{ID: 11, Name: "Ari"}, true)
	checkAccessUser(t, s, access.User{ID: 22, Name: "Bo"}, true)
	checkAccessUser(t, s, access.User{ID: 44}, false)
	if pending, err := s.Invites(ctx, accessTestNow); err != nil || len(pending) != 0 {
		t.Fatalf("Invites() = (%+v, %v), want none", pending, err)
	}
}

func TestAccessListsSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	expires := accessTestNow.Add(time.Hour)
	keep := domain.Hash("keep after reopen")
	var userOrder []access.User
	var inviteOrder []access.Invite
	if !t.Run("before reopen", func(t *testing.T) {
		s := openAccessTestStore(t, path)
		ctx := t.Context()
		seed := domain.Hash("named user")
		addAccessTestInvite(t, s, seed, 0, expires)
		checkAccessRedemption(t, s, seed, 50, "Named", true)
		for _, blocked := range []bool{true, false, true} {
			if err := s.SetUser(ctx, 50, blocked, 999999); err != nil {
				t.Fatal(err)
			}
			checkAccessUser(t, s, access.User{ID: 50, Name: "Named", Blocked: blocked}, true)
		}
		if err := s.SetUser(ctx, 10, false, 999999); err != nil {
			t.Fatal(err)
		}
		users, err := s.Users(ctx)
		if err != nil || len(users) != 2 || !slices.ContainsFunc(users, func(u access.User) bool { return u.ID == 10 && !u.Blocked }) ||
			!slices.Contains(users, access.User{ID: 50, Name: "Named", Blocked: true}) {
			t.Fatalf("Users() = (%+v, %v), want active user 10 and blocked user 50", users, err)
		}
		id1 := addAccessTestInvite(t, s, keep, 70, expires)
		id2 := addAccessTestInvite(t, s, domain.Hash("second pending"), 0, expires)
		invites, err := s.Invites(ctx, accessTestNow)
		if err != nil || len(invites) != 2 ||
			!slices.ContainsFunc(invites, func(i access.Invite) bool { return i.ID == id1 && i.Target == 70 && i.Expires.Equal(expires) }) ||
			!slices.ContainsFunc(invites, func(i access.Invite) bool { return i.ID == id2 && i.Target == 0 && i.Expires.Equal(expires) }) {
			t.Fatalf("Invites() = (%+v, %v), want pending invites %d and %d", invites, err, id1, id2)
		}
		userOrder, inviteOrder = slices.Clone(users), slices.Clone(invites)
	}) {
		return
	}

	s := openAccessTestStore(t, path)
	users, err := s.Users(t.Context())
	if err != nil || !slices.Equal(users, userOrder) {
		t.Fatalf("Users() after reopen = (%+v, %v), want %+v in the same order", users, err, userOrder)
	}
	invites, err := s.Invites(t.Context(), accessTestNow)
	if err != nil || !slices.EqualFunc(invites, inviteOrder, func(a, b access.Invite) bool {
		return a.ID == b.ID && a.Target == b.Target && a.Expires.Equal(b.Expires)
	}) {
		t.Fatalf("Invites() after reopen = (%+v, %v), want %+v in the same order", invites, err, inviteOrder)
	}
	checkAccessRedemption(t, s, keep, 70, "After reopen", true)
}

func TestAccessConcurrentRedemptionGrantsOnlyOneUser(t *testing.T) {
	s := openAccessTestStore(t, filepath.Join(t.TempDir(), "db"))
	hash := domain.Hash("one concurrent claim")
	addAccessTestInvite(t, s, hash, 0, accessTestNow.Add(time.Hour))
	ctx := t.Context()
	start := make(chan struct{})
	type result struct {
		uid int64
		ok  bool
		err error
	}
	results := make(chan result, 2)
	for _, uid := range []int64{101, 202} {
		go func(uid int64) {
			<-start
			ok, err := s.Redeem(ctx, hash, uid, "Claimant", accessTestNow, 999999)
			results <- result{uid, ok, err}
		}(uid)
	}
	close(start)
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.ok == b.ok {
		t.Fatalf("concurrent claims = (%+v, %+v), want one success and one rejection without errors", a, b)
	}
	for _, r := range []result{a, b} {
		checkAccessUser(t, s, access.User{ID: r.uid, Name: "Claimant"}, r.ok)
	}
}

func TestAccessV1MigrationPreservesLanguageWithoutGrantingAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	ctx := t.Context()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, seedErr := db.ExecContext(ctx, `
		CREATE TABLE languages (user_id INTEGER PRIMARY KEY, lang TEXT NOT NULL);
		INSERT INTO languages (user_id, lang) VALUES (123, 'ru');
		PRAGMA user_version = 1;
	`)
	closeErr := db.Close()
	if seedErr != nil || closeErr != nil {
		t.Fatalf("seed v1 database: exec=%v, close=%v", seedErr, closeErr)
	}

	s := openAccessTestStore(t, path)
	if lang, err := s.Language(ctx, 123); err != nil || lang != "ru" {
		t.Fatalf("Language(123) = (%q, %v), want (ru, nil)", lang, err)
	}
	checkAccessUser(t, s, access.User{ID: 123}, false)
	if users, err := s.Users(ctx); err != nil || len(users) != 0 {
		t.Fatalf("Users() after migrating a language preference = (%+v, %v), want none", users, err)
	}
}
