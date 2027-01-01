package app_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

const (
	accessTestAdmin int64 = 900001
	accessTestGuest int64 = 900002
)

func accessTestHasButton(r contractReply, data string) bool {
	for _, button := range r.buttons {
		if button.Data == data {
			return true
		}
	}
	return false
}

func accessTestRequireClosed(t *testing.T, r contractReply) {
	t.Helper()
	if accessTestHasButton(r, "new") || accessTestHasButton(r, "admin") {
		t.Fatalf("denied user got menu actions: %+v", r.buttons)
	}
}

func accessTestSetUser(t *testing.T, store access.Store, uid int64, blocked bool) {
	t.Helper()
	if err := store.SetUser(t.Context(), uid, blocked); err != nil {
		t.Fatalf("set access for %d: %v", uid, err)
	}
}

func accessTestRequireUser(t *testing.T, store access.Store, uid int64, found, blocked bool) {
	t.Helper()
	u, ok, err := store.User(t.Context(), uid)
	if err != nil || ok != found || (ok && (u.ID != uid || u.Blocked != blocked)) {
		t.Fatalf("User(%d) = %+v, %t, %v; want found=%t, blocked=%t", uid, u, ok, err, found, blocked)
	}
}

func accessTestSeedInvite(t *testing.T, store access.Store) string {
	t.Helper()
	payload := "access_" + base64.RawURLEncoding.EncodeToString(make([]byte, 24))
	if _, err := store.AddInvite(t.Context(), domain.Hash(payload), 0, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("seed access invite: %v", err)
	}
	return payload
}

func TestAccessExistingOwnerNeedsExplicitGrant(t *testing.T) {
	h := newContractHarness(t)
	h.seed()
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, h.db)

	for _, tc := range []struct {
		lang  string
		hints []string
	}{
		{lang: "en", hints: []string{"invit", "access link"}},
		{lang: "ru", hints: []string{"приглаш", "инвайт", "ссылк"}},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			r := h.step(telegram.Update{UserID: contractOwner, Text: "/menu", Language: tc.lang})
			accessTestRequireClosed(t, r)
			if r.err != nil || !strings.Contains(r.text, strconv.FormatInt(contractOwner, 10)) {
				t.Fatalf("denial should include the owner's Telegram ID: text=%q err=%v", r.text, r.err)
			}
			for _, hint := range tc.hints {
				if strings.Contains(strings.ToLower(r.text), hint) {
					return
				}
			}
			t.Fatalf("denial should give invite instructions in %s: %q", tc.lang, r.text)
		})
	}

	accessTestRequireClosed(t, h.click(contractOwner, "new"))
	h.text(contractOwner, "Unauthorized picnic")
	if got := len(h.list(contractOwner)); got != 1 {
		t.Fatalf("denied owner's event count = %d, want the seeded event only", got)
	}

	accessTestSetUser(t, h.db, contractOwner, false)
	r := h.text(contractOwner, "/menu")
	if r.err != nil || !accessTestHasButton(r, "new") || accessTestHasButton(r, "admin") {
		t.Fatalf("granted event owner should get the regular menu: buttons=%+v err=%v", r.buttons, r.err)
	}
}

func TestAccessBlockingStopsAnOpenReceiptPrompt(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, h.db)
	accessTestSetUser(t, h.db, contractOwner, false)

	if r := h.click(contractOwner, "scan:"+id); r.err != nil || r.text == "" {
		t.Fatalf("opening receipt prompt: text=%q err=%v", r.text, r.err)
	}
	accessTestSetUser(t, h.db, contractOwner, true)
	h.step(telegram.Update{UserID: contractOwner, PhotoID: "blocked-receipt"})
	h.click(contractOwner, "scan:"+id)
	h.step(telegram.Update{UserID: contractOwner, PhotoID: "blocked-retry"})
	if got := h.scan.photos; len(got) != 0 {
		t.Fatalf("blocked photos reached the scanner: %v", got)
	}

	accessTestSetUser(t, h.db, contractOwner, false)
	h.click(contractOwner, "scan:"+id)
	h.step(telegram.Update{UserID: contractOwner, PhotoID: "allowed-receipt"})
	if got := h.wire.downloads; len(got) != 1 || got[0] != "allowed-receipt" {
		t.Fatalf("downloads after restoration = %v, want only allowed-receipt", got)
	}
	if got := h.scan.photos; len(got) != 1 || got[0] != "receipt bytes" {
		t.Fatalf("scanner photos after restoration = %q, want one %q", got, "receipt bytes")
	}
}

func TestAccessInviteIsClaimedOnlyOnceByAnUnknownUser(t *testing.T) {
	h := newContractHarness(t)
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, h.db)
	payload := accessTestSeedInvite(t, h.db)
	const (
		blocked int64 = 900003
		active  int64 = 900004
		replay  int64 = 900005
	)
	accessTestSetUser(t, h.db, blocked, true)
	accessTestSetUser(t, h.db, active, false)

	if r := h.text(accessTestAdmin, "/menu"); r.err != nil || !accessTestHasButton(r, "admin") {
		t.Fatalf("numeric admin should be admitted without an allowlist row: buttons=%+v err=%v", r.buttons, r.err)
	}
	for _, uid := range []int64{blocked, active, accessTestAdmin} {
		h.text(uid, "/start "+payload)
	}
	accessTestRequireUser(t, h.db, blocked, true, true)

	h.text(accessTestGuest, "/start "+payload)
	accessTestRequireUser(t, h.db, accessTestGuest, true, false)

	h.reopen()
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, h.db)
	if r := h.text(accessTestGuest, "/menu"); r.err != nil || !accessTestHasButton(r, "new") {
		t.Fatalf("guest should be admitted after claiming and reopening: buttons=%+v err=%v", r.buttons, r.err)
	}
	h.text(replay, "/start "+payload)
	accessTestRequireUser(t, h.db, replay, false, false)
}

func TestAccessGateDoesNotConsumeAnEventInvitation(t *testing.T) {
	h := newContractHarness(t)
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, h.db)
	e, err := domain.NewEvent("a", "Private", contractOwner, "owner")
	if err != nil {
		t.Fatal(err)
	}
	seat, err := e.Add(contractOwner, "Friend", 0)
	if err != nil {
		t.Fatal(err)
	}
	token, err := e.Issue(contractOwner, seat, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.db.Create(t.Context(), e); err != nil {
		t.Fatal(err)
	}

	h.text(accessTestGuest, "/start "+token)
	stored := h.event("a")
	if _, joined := stored.MemberFor(accessTestGuest); joined {
		t.Fatal("an event invitation admitted an unknown user to the event")
	}
	accessTestRequireUser(t, h.db, accessTestGuest, false, false)

	payload := accessTestSeedInvite(t, h.db)
	h.text(accessTestGuest, "/start "+payload)
	accessTestRequireUser(t, h.db, accessTestGuest, true, false)
	stored = h.event("a")
	if _, joined := stored.MemberFor(accessTestGuest); joined {
		t.Fatal("claiming an access invitation joined the user to the event")
	}

	h.text(accessTestGuest, "/start "+token)
	stored = h.event("a")
	if _, joined := stored.MemberFor(accessTestGuest); !joined {
		t.Fatal("the original event invitation no longer works after access was granted")
	}
}

func TestAccessInviteRequiresAValidStartCommandForThisBot(t *testing.T) {
	h := newContractHarness(t)
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, h.db)
	payload := accessTestSeedInvite(t, h.db)
	otherBot := "unrelated_other_bot"
	if strings.EqualFold(otherBot, contractUsername) {
		otherBot = "different_unrelated_bot"
	}
	for _, tc := range []struct{ name, text string }{
		{"bare payload", payload},
		{"wrong command", "/startx " + payload},
		{"empty token", "/start access_"},
		{"extra argument", "/start " + payload + " extra"},
		{"invalid token suffix", "/start " + payload + "!"},
		{"other bot", "/start@" + otherBot + " " + payload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.text(accessTestGuest, tc.text)
			accessTestRequireUser(t, h.db, accessTestGuest, false, false)
		})
	}

	h.text(accessTestGuest, "/start "+payload)
	accessTestRequireUser(t, h.db, accessTestGuest, true, false)
}

type accessTestFailingLookup struct{ access.Store }

func (s accessTestFailingLookup) User(ctx context.Context, uid int64) (access.User, bool, error) {
	u, found, err := s.Store.User(ctx, uid)
	if err != nil {
		return u, found, err
	}
	return u, found, errors.New("access lookup failed")
}

func TestAccessLookupErrorFailsClosed(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	accessTestSetUser(t, h.db, contractOwner, false)
	h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, accessTestAdmin, accessTestFailingLookup{h.db})

	accessTestRequireClosed(t, h.text(contractOwner, "/menu"))
	h.click(contractOwner, "scan:"+id)
	h.step(telegram.Update{UserID: contractOwner, PhotoID: "lookup-error-receipt"})
	if got := h.scan.photos; len(got) != 0 {
		t.Fatalf("photos reached the scanner despite access lookup failure: %v", got)
	}
}

func TestAccessInvalidConfigurationFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		adminID int64
		noStore bool
	}{
		{name: "zero admin"},
		{name: "negative admin", adminID: -1},
		{name: "missing store", adminID: accessTestAdmin, noStore: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			accessTestSetUser(t, h.db, accessTestGuest, false)
			var store access.Store = h.db
			if tc.noStore {
				store = nil
			}
			h.bot = app.New(h.db, &h.wire, &h.scan, contractUsername, tc.adminID, store)
			if h.bot == nil {
				return
			}
			accessTestRequireClosed(t, h.text(accessTestGuest, "/menu"))
			accessTestRequireClosed(t, h.text(accessTestAdmin, "/menu"))
		})
	}
}
