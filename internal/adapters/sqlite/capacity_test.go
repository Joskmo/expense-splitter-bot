package sqlite_test

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	capacityAdmin int64 = 1000
	capacityOwner int64 = 900
	capacityNew   int64 = 501
)

var capacityNow = time.Date(2027, time.January, 1, 12, 0, 0, 0, time.UTC)

func capacityOpen(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	s, err := sqlite.Open(path)
	capacityErr(t, err, nil)
	t.Cleanup(func() { capacityErr(t, s.Close(), nil) })
	return s
}

func capacityErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

func capacitySeed(t *testing.T, s *sqlite.Store, n int64) {
	t.Helper()
	for uid := int64(1); uid <= n; uid++ {
		if err := s.SetUser(t.Context(), uid, false, capacityAdmin); err != nil {
			t.Fatalf("seed Telegram ID %d: %v", uid, err)
		}
	}
}

func capacityUser(t *testing.T, s *sqlite.Store, uid int64, wantFound, wantBlocked bool) {
	t.Helper()
	u, found, err := s.User(t.Context(), uid)
	capacityErr(t, err, nil)
	if found != wantFound || (found && (u.ID != uid || u.Blocked != wantBlocked)) {
		t.Fatalf("user %d = %+v, found %t; want found %t, blocked %t", uid, u, found, wantFound, wantBlocked)
	}
}

func capacityInvite(t *testing.T, s *sqlite.Store, target int64, variant byte) string {
	t.Helper()
	raw := make([]byte, 24)
	raw[0] = variant
	hash := domain.Hash("access_" + base64.RawURLEncoding.EncodeToString(raw))
	_, err := s.AddInvite(t.Context(), hash, target, capacityNow.Add(time.Hour))
	capacityErr(t, err, nil)
	return hash
}

func capacityEvent(t *testing.T, s *sqlite.Store, id string) string {
	t.Helper()
	e, err := domain.NewEvent(id, "Dinner", capacityOwner, "Owner")
	capacityErr(t, err, nil)
	seat, err := e.Add(capacityOwner, "Amy", 0)
	capacityErr(t, err, nil)
	token, err := e.Issue(capacityOwner, seat, capacityNow)
	capacityErr(t, err, nil)
	capacityErr(t, s.Create(t.Context(), e), nil)
	return token
}

func capacityMember(t *testing.T, s *sqlite.Store, id string, uid int64, want bool) {
	t.Helper()
	e, err := s.Get(t.Context(), id)
	capacityErr(t, err, nil)
	if e == nil {
		t.Fatalf("event %q missing", id)
	}
	if _, found := e.MemberFor(uid); found != want {
		t.Fatalf("event %q has member %d: %t, want %t", id, uid, found, want)
	}
}

func capacityClaim(t *testing.T, s *sqlite.Store, id, token string, uid int64) {
	t.Helper()
	e, err := s.ClaimEvent(t.Context(), token, uid, "Amy", capacityNow, capacityAdmin)
	capacityErr(t, err, nil)
	if e == nil || e.ID != id {
		t.Fatalf("ClaimEvent returned %v, want event %q", e, id)
	}
	if _, found := e.MemberFor(uid); !found {
		t.Fatalf("ClaimEvent returned event without member %d", uid)
	}
	capacityMember(t, s, id, uid, true)
}

func TestCapacitySetUser(t *testing.T) {
	if access.MaxUsers != 50 {
		t.Fatalf("MaxUsers = %d, want 50", access.MaxUsers)
	}
	for _, tc := range []struct {
		name        string
		oldAdminRow bool
	}{
		{"admin absent", false},
		{"admin already stored", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := capacityOpen(t, filepath.Join(t.TempDir(), "capacity.db"))
			ctx := t.Context()
			if tc.oldAdminRow {
				capacityErr(t, s.SetUser(ctx, capacityAdmin, false, capacityAdmin+1), nil)
				capacityUser(t, s, capacityAdmin, true, false)
			}
			capacitySeed(t, s, 49)
			capacityErr(t, s.SetUser(ctx, capacityNew, false, capacityAdmin), access.ErrFull)
			capacityUser(t, s, capacityNew, false, false)
			capacityErr(t, s.SetUser(ctx, 1, false, capacityAdmin), nil)
			capacityErr(t, s.SetUser(ctx, 1, true, capacityAdmin), nil)
			capacityUser(t, s, 1, true, true)
			capacityErr(t, s.SetUser(ctx, capacityNew, false, capacityAdmin), nil)
			capacityUser(t, s, capacityNew, true, false)
			capacityErr(t, s.SetUser(ctx, 1, false, capacityAdmin), access.ErrFull)
			capacityUser(t, s, 1, true, true)
			capacityErr(t, s.SetUser(ctx, capacityNew, true, capacityAdmin), nil)
			capacityErr(t, s.SetUser(ctx, 1, false, capacityAdmin), nil)
			capacityUser(t, s, 1, true, false)
		})
	}
}

func TestCapacityRedeem(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target int64
	}{
		{"general", 0},
		{"targeted", capacityNew},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := capacityOpen(t, filepath.Join(t.TempDir(), "capacity.db"))
			ctx := t.Context()
			hash := capacityInvite(t, s, tc.target, 0)
			capacitySeed(t, s, 49)
			ok, err := s.Redeem(ctx, hash, capacityNew, "Amy", capacityNow, capacityAdmin)
			capacityErr(t, err, access.ErrFull)
			if ok {
				t.Fatal("redemption succeeded while full")
			}
			capacityUser(t, s, capacityNew, false, false)
			capacityErr(t, s.SetUser(ctx, 1, true, capacityAdmin), nil)
			blockedHash := hash
			if tc.target != 0 {
				blockedHash = capacityInvite(t, s, 1, 1)
			}
			if ok, _ := s.Redeem(ctx, blockedHash, 1, "Blocked", capacityNow, capacityAdmin); ok {
				t.Fatal("invite restored a blocked account")
			}
			capacityUser(t, s, 1, true, true)
			ok, err = s.Redeem(ctx, hash, capacityNew, "Amy", capacityNow, capacityAdmin)
			capacityErr(t, err, nil)
			if !ok {
				t.Fatal("invite was not usable after a slot opened")
			}
			capacityUser(t, s, capacityNew, true, false)
		})
	}
}

func TestCapacityClaimEventAtLimit(t *testing.T) {
	s := capacityOpen(t, filepath.Join(t.TempDir(), "capacity.db"))
	newToken := capacityEvent(t, s, "new")
	activeToken := capacityEvent(t, s, "active")
	adminToken := capacityEvent(t, s, "admin")
	capacitySeed(t, s, 49)

	_, err := s.ClaimEvent(t.Context(), newToken, capacityNew, "Amy", capacityNow, capacityAdmin)
	capacityErr(t, err, access.ErrFull)
	capacityUser(t, s, capacityNew, false, false)
	capacityMember(t, s, "new", capacityNew, false)

	capacityClaim(t, s, "active", activeToken, 2)
	capacityClaim(t, s, "admin", adminToken, capacityAdmin)
	capacityUser(t, s, capacityAdmin, false, false)
	capacityUser(t, s, capacityOwner, false, false)

	capacityErr(t, s.SetUser(t.Context(), 1, true, capacityAdmin), nil)
	capacityClaim(t, s, "new", newToken, capacityNew)
	capacityUser(t, s, capacityNew, true, false)
}

func TestCapacityClaimEventRejections(t *testing.T) {
	s := capacityOpen(t, filepath.Join(t.TempDir(), "capacity.db"))
	capacitySeed(t, s, 49)
	capacityErr(t, s.SetUser(t.Context(), 1, true, capacityAdmin), nil)
	capacityErr(t, s.SetUser(t.Context(), 50, false, capacityAdmin), nil)

	for _, tc := range []struct {
		name string
		uid  int64
		now  time.Time
		want error
	}{
		{"missing", capacityNew, capacityNow, access.ErrInvalidInvite},
		{"expired", capacityNew, capacityNow.AddDate(1, 0, 0), access.ErrInvalidInvite},
		{"used", capacityNew, capacityNow, access.ErrInvalidInvite},
		{"already-member", capacityOwner, capacityNow, access.ErrInvalidInvite},
		{"blocked", 1, capacityNow, access.ErrBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := capacityEvent(t, s, tc.name)
			switch tc.name {
			case "missing":
				token = "not-an-issued-token"
			case "used":
				capacityClaim(t, s, tc.name, token, 2)
			}
			_, err := s.ClaimEvent(t.Context(), token, tc.uid, "Amy", tc.now, capacityAdmin)
			capacityErr(t, err, tc.want)
			capacityUser(t, s, tc.uid, tc.uid == 1, tc.uid == 1)
			capacityMember(t, s, tc.name, tc.uid, tc.uid == capacityOwner)
			if tc.name == "used" {
				capacityMember(t, s, tc.name, 2, true)
			}
			if tc.name == "blocked" || tc.name == "already-member" {
				capacityClaim(t, s, tc.name, token, 3)
			}
		})
	}
}

func TestCapacityLastSlotAcrossClaimAndRedeem(t *testing.T) {
	const inviteUID int64 = capacityNew + 1
	path := filepath.Join(t.TempDir(), "capacity.db")
	events := capacityOpen(t, path)
	invites := capacityOpen(t, path)
	token := capacityEvent(t, events, "race")
	hash := capacityInvite(t, invites, inviteUID, 0)
	capacitySeed(t, events, 48)
	ctx := t.Context()

	claim := func() error {
		_, err := events.ClaimEvent(ctx, token, capacityNew, "Amy", capacityNow, capacityAdmin)
		return err
	}
	redeem := func() error {
		ok, err := invites.Redeem(ctx, hash, inviteUID, "Invitee", capacityNow, capacityAdmin)
		if err == nil && !ok {
			return errors.New("redemption returned false without an error")
		}
		return err
	}
	ready := make(chan struct{}, 2)
	start := make(chan struct{})
	race := func(attempt func() error) <-chan error {
		result := make(chan error, 1)
		go func() {
			ready <- struct{}{}
			<-start
			result <- attempt()
		}()
		return result
	}
	claimResult, redeemResult := race(claim), race(redeem)
	<-ready
	<-ready
	close(start)
	claimErr, redeemErr := <-claimResult, <-redeemResult
	claimWon := claimErr == nil
	if !(claimWon && errors.Is(redeemErr, access.ErrFull) || redeemErr == nil && errors.Is(claimErr, access.ErrFull)) {
		t.Fatalf("claim = %v, redeem = %v; want one success and one ErrFull", claimErr, redeemErr)
	}
	capacityUser(t, invites, capacityNew, claimWon, false)
	capacityUser(t, events, inviteUID, !claimWon, false)
	capacityMember(t, invites, "race", capacityNew, claimWon)

	capacityErr(t, events.SetUser(ctx, 1, true, capacityAdmin), nil)
	if claimWon {
		capacityErr(t, redeem(), nil)
	} else {
		capacityClaim(t, events, "race", token, capacityNew)
	}
	capacityUser(t, invites, capacityNew, true, false)
	capacityUser(t, events, inviteUID, true, false)
}
