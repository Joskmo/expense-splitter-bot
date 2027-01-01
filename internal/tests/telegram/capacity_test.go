package telegram_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	capacityAdmin   int64 = 900001
	capacityFirstID int64 = 1001
	capacityOwner   int64 = 700001
	capacityNewUser int64 = 700002
)

func capacitySet(t *testing.T, db *sqlite.Store, uid int64, blocked bool) {
	t.Helper()
	if err := db.SetUser(context.Background(), uid, blocked, capacityAdmin); err != nil {
		t.Fatalf("set access for %d (blocked=%t): %v", uid, blocked, err)
	}
}

func capacityFill(t *testing.T, db *sqlite.Store) {
	t.Helper()
	for uid := capacityFirstID; uid < capacityFirstID+49; uid++ {
		capacitySet(t, db, uid, false)
	}
}

func capacityEvent(t *testing.T, db *sqlite.Store, id string, now time.Time) string {
	t.Helper()
	e, err := domain.NewEvent(id, "Dinner "+id, capacityOwner, "Owner")
	if err != nil {
		t.Fatal(err)
	}
	seat, err := e.Add(capacityOwner, "Amy", 0)
	if err != nil {
		t.Fatal(err)
	}
	token, err := e.Issue(capacityOwner, seat, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	return token
}

func capacityAccessInvite(t *testing.T, db *sqlite.Store, target int64) string {
	t.Helper()
	payload := "access_" + base64.RawURLEncoding.EncodeToString(make([]byte, 24))
	if _, err := db.AddInvite(context.Background(), domain.Hash(payload), target, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return payload
}

func capacityUser(t *testing.T, db *sqlite.Store, uid int64, wantFound, wantBlocked bool) {
	t.Helper()
	u, found, err := db.User(context.Background(), uid)
	if err != nil || found != wantFound || (found && u.Blocked != wantBlocked) {
		t.Fatalf("access for %d: found=%t, blocked=%t, err=%v; want found=%t, blocked=%t", uid, found, u.Blocked, err, wantFound, wantBlocked)
	}
}

func capacityMember(t *testing.T, e *domain.Event, uid int64, want bool) {
	t.Helper()
	if _, found := e.MemberFor(uid); found != want {
		t.Fatalf("event %s membership for %d: got %t, want %t", e.ID, uid, found, want)
	}
}

func capacityOK(t *testing.T, reply contractReply) {
	t.Helper()
	if reply.err != nil {
		t.Fatalf("unhandled bot error: %v", reply.err)
	}
}

func capacityFull(t *testing.T, reply contractReply, lang string) {
	t.Helper()
	capacityOK(t, reply)
	hasCyrillic := strings.ContainsFunc(reply.text, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) })
	hasLatin := strings.ContainsFunc(reply.text, func(r rune) bool { return unicode.Is(unicode.Latin, r) })
	if !strings.Contains(reply.text, "50") || hasCyrillic != (lang == "ru") || (lang == "en" && !hasLatin) {
		t.Fatalf("expected a %s capacity notice mentioning 50; got %q", lang, reply.text)
	}
}

func capacityPanel(t *testing.T, reply contractReply, want int) {
	t.Helper()
	capacityOK(t, reply)
	if !regexp.MustCompile(fmt.Sprintf(`\b%d/50\b`, want)).MatchString(reply.text) {
		t.Fatalf("admin panel missing %d/50: %q", want, reply.text)
	}
}

func capacityMenu(t *testing.T, reply contractReply, want bool) {
	t.Helper()
	capacityOK(t, reply)
	for _, button := range reply.buttons {
		if strings.Contains(button.Data, "new") {
			if !want {
				t.Fatalf("denied account got new-event button %q", button.Data)
			}
			return
		}
	}
	if want {
		t.Fatalf("admitted account missing new-event button: %q", reply.text)
	}
}

func TestCapacityEventAdmission(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, capacityAdmin, h.db)
	now := time.Now()
	waiting := capacityEvent(t, h.db, "waiting", now)
	active := capacityEvent(t, h.db, "active", now)
	admin := capacityEvent(t, h.db, "admin", now)
	capacityAccessInvite(t, h.db, capacityNewUser)
	capacityPanel(t, h.text(capacityAdmin, "/admin"), 1)
	capacityFill(t, h.db)
	capacityPanel(t, h.text(capacityAdmin, "/admin"), 50)

	capacityOK(t, h.text(capacityFirstID, "/start "+active))
	capacityMember(t, h.event("active"), capacityFirstID, true)
	capacityOK(t, h.text(capacityAdmin, "/start "+admin))
	capacityMember(t, h.event("admin"), capacityAdmin, true)
	capacityUser(t, h.db, capacityAdmin, false, false)

	for _, lang := range []string{"en", "ru"} {
		capacityFull(t, h.step(telegram.Update{UserID: capacityNewUser, Text: "/start " + waiting, Language: lang}), lang)
		capacityUser(t, h.db, capacityNewUser, false, false)
		capacityMember(t, h.event("waiting"), capacityNewUser, false)
	}

	capacitySet(t, h.db, capacityFirstID, true)
	joined := h.text(capacityNewUser, "/start "+waiting)
	capacityOK(t, joined)
	if !strings.Contains(joined.text, "Dinner waiting") {
		t.Fatalf("successful claim did not show the event: %q", joined.text)
	}
	capacityMember(t, h.event("waiting"), capacityNewUser, true)
	capacityUser(t, h.db, capacityNewUser, true, false)
	menu := h.text(capacityNewUser, "/menu")
	adminTestMenu(t, menu, false, false)
	if !accessTestHasButton(menu, "open:waiting") {
		t.Fatalf("guest menu missing joined event %q: %+v", "waiting", menu.buttons)
	}
	capacityMember(t, h.event("active"), capacityFirstID, true)
	capacityUser(t, h.db, capacityFirstID, true, true)
}

func TestCapacityAdminGrantAndRestoreAtLimit(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, capacityAdmin, h.db)
	const restoreID = capacityNewUser + 1
	capacitySet(t, h.db, restoreID, false)
	capacitySet(t, h.db, restoreID, true)
	capacityFill(t, h.db)

	for _, tc := range []struct {
		name    string
		uid     int64
		blocked bool
	}{
		{"grant", capacityNewUser, false},
		{"restore", restoreID, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			panel := h.text(capacityAdmin, "/admin")
			capacityOK(t, panel)
			capacityOK(t, h.click(capacityAdmin, adminTestButton(t, panel, "Add by ID")))
			prompt := h.text(capacityAdmin, strconv.FormatInt(tc.uid, 10))
			capacityOK(t, prompt)
			capacityFull(t, h.click(capacityAdmin, adminTestButton(t, prompt, "Confirm")), "en")
			capacityUser(t, h.db, tc.uid, tc.blocked, tc.blocked)
		})
	}
}

func TestCapacityStandaloneInviteCanBeRetried(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target int64
	}{
		{"general", 0},
		{"targeted", capacityNewUser},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, capacityAdmin, h.db)
			capacityEvent(t, h.db, "unrelated", time.Now())
			payload := capacityAccessInvite(t, h.db, tc.target)
			capacityFill(t, h.db)
			for _, lang := range []string{"en", "ru"} {
				capacityFull(t, h.step(telegram.Update{UserID: capacityNewUser, Text: "/start " + payload, Language: lang}), lang)
				capacityUser(t, h.db, capacityNewUser, false, false)
			}

			capacitySet(t, h.db, capacityFirstID, true)
			capacityOK(t, h.text(capacityNewUser, "/start "+payload))
			capacityUser(t, h.db, capacityNewUser, true, false)
			capacityMenu(t, h.text(capacityNewUser, "/menu"), true)
			capacityMember(t, h.event("unrelated"), capacityNewUser, false)
		})
	}
}

func TestCapacityBlockedAccountCannotJoinWithAnInvite(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, capacityAdmin, h.db)
	capacitySet(t, h.db, capacityNewUser, false)
	capacitySet(t, h.db, capacityNewUser, true)
	token := capacityEvent(t, h.db, "blocked", time.Now())
	payload := capacityAccessInvite(t, h.db, capacityNewUser)

	capacityOK(t, h.text(capacityNewUser, "/start "+token))
	capacityUser(t, h.db, capacityNewUser, true, true)
	capacityMember(t, h.event("blocked"), capacityNewUser, false)
	capacityOK(t, h.text(capacityNewUser, "/start "+payload))
	capacityUser(t, h.db, capacityNewUser, true, true)
	capacityMenu(t, h.text(capacityNewUser, "/menu"), false)

	const other = capacityNewUser + 1
	capacityOK(t, h.text(other, "/start "+token))
	capacityMember(t, h.event("blocked"), other, true)
	capacityUser(t, h.db, other, true, false)
}

func TestCapacityInvalidEventLinksAndOldMembershipDoNotGrantAccess(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, capacityAdmin, h.db)
	expired := capacityEvent(t, h.db, "expired", time.Now().AddDate(-1, 0, 0))
	capacityMember(t, h.event("expired"), capacityOwner, true)
	capacityMenu(t, h.text(capacityOwner, "/menu"), false)
	capacityUser(t, h.db, capacityOwner, false, false)

	for _, token := range []string{"not-an-event-invite", expired} {
		capacityOK(t, h.text(capacityNewUser, "/start "+token))
		capacityUser(t, h.db, capacityNewUser, false, false)
		capacityMember(t, h.event("expired"), capacityNewUser, false)
	}
}
