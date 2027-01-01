package telegram_test

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/chat"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const contractOwner int64 = 10
const contractGuest int64 = 20
const contractUsername = "expenses_contract_bot"

func TestContractLanguageSurvivesRestart(t *testing.T) {
	h := newContractHarness(t)
	russian := func(language, command string) bool {
		t.Helper()
		home := h.step(telegram.Update{UserID: contractOwner, Language: language, Text: command})
		home.button(t, "events")
		home.button(t, "settings")
		return strings.ContainsFunc(home.button(t, "new").Text, func(r rune) bool {
			return unicode.Is(unicode.Cyrillic, r)
		})
	}
	if !russian("ru-RU", "/start") {
		t.Fatal("ru-RU did not select Russian automatically")
	}
	h.text(contractOwner, "/settings").button(t, "lang:en")
	h.click(contractOwner, "lang:en")
	h.reopen()
	if russian("ru-RU", "/start") {
		t.Fatal("English override did not survive reopening SQLite")
	}
	h.click(contractOwner, "settings").button(t, "lang:ru")
	h.click(contractOwner, "lang:ru")
	if !russian("en", "/cancel") {
		t.Fatal("Russian override did not take precedence over Telegram language")
	}
	h.click(contractOwner, "settings").button(t, "lang:auto")
	h.click(contractOwner, "lang:auto")
	h.reopen()
	if russian("en", "/start") || !russian("ru-RU", "/start") {
		t.Fatal("auto did not restore Telegram language selection")
	}
}

func TestContractManualExpenseReplayAndRemovedMemberBalance(t *testing.T) {
	h := newContractHarness(t)
	h.text(contractOwner, "/start").button(t, "new")
	h.click(contractOwner, "new")
	created := h.text(contractOwner, "Weekend Picnic")
	listed := h.list(contractOwner)
	if len(listed) != 1 || listed[0].Title != "Weekend Picnic" {
		t.Fatalf("events after creation = %+v", listed)
	}
	id := listed[0].ID
	created.button(t, "spend:"+id)
	h.click(contractOwner, "currency:"+id)
	h.text(contractOwner, "RUB")
	h.click(contractOwner, "events").button(t, "open:"+id)
	view := h.click(contractOwner, "open:"+id)
	for _, action := range []string{"spend:", "balance:", "history:"} {
		view.button(t, action+id)
	}
	h.update(id, func(e *domain.Event) error {
		member, err := e.Add(contractOwner, "Lee Guest", 0)
		if err != nil {
			return err
		}
		now := time.Now()
		token, err := e.Issue(contractOwner, member, now)
		if err != nil {
			return err
		}
		return e.Claim(contractGuest, token, now)
	})

	h.click(contractOwner, "spend:"+id)
	h.text(contractOwner, "12,35   ")
	if got := h.event(id).Expenses; len(got) != 0 {
		t.Fatalf("blank comment recorded an expense: %+v", got)
	}
	h.click(contractOwner, "spend:"+id)
	expense := telegram.Update{ID: 100, UserID: contractOwner, Text: "12,35 picnic supplies"}
	h.step(expense)
	h.click(contractOwner, "spend:"+id)
	h.step(expense)
	got := h.event(id).Expenses
	if len(got) != 1 || got[0].Payer != 1 || got[0].Amount != 1235 || got[0].Comment != "picnic supplies" ||
		!maps.Equal(got[0].Shares, map[int]int64{1: 618, 2: 617}) {
		t.Fatalf("expenses after manual entry and replay = %+v", got)
	}

	h.click(contractGuest, "spend:"+id)
	h.update(id, func(e *domain.Event) error { return e.Kick(contractOwner, 2) })
	h.text(contractGuest, "4.50 after removal")
	if len(h.event(id).Expenses) != 1 || len(h.list(contractGuest)) != 0 {
		t.Fatal("removed member retained write access or event visibility")
	}
	if rejected := h.click(contractGuest, "history:"+id); strings.Contains(rejected.text, "picnic supplies") {
		t.Fatal("removed member could read private expense history")
	}
	h.click(contractOwner, "history:"+id).contains(t, "Quinn Owner", "picnic supplies", "12.35", "₽")
	h.click(contractOwner, "balance:"+id).contains(t, "Lee Guest", "Quinn Owner", "6.17", "₽")
}

func TestContractInviteExpiryClaimAndSponsor(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.click(contractOwner, "ttl:"+id)
	h.text(contractOwner, "366")
	if days := h.event(id).Days; days != 7 {
		t.Fatalf("invalid TTL changed default to %d days", days)
	}
	h.click(contractOwner, "ttl:"+id)
	h.text(contractOwner, "2")
	h.click(contractOwner, "invite:"+id)
	before := time.Now()
	invited := h.text(contractOwner, "Lee Guest")
	after := time.Now()
	link := regexp.MustCompile(`https://t\.me/` + contractUsername + `\?start=([A-Za-z0-9_-]+)`).FindStringSubmatch(invited.text)
	if len(link) != 2 {
		t.Fatalf("missing start link in %q", invited.text)
	}
	e := h.event(id)
	if e.Days != 2 || len(e.Members) != 2 {
		t.Fatalf("invite did not persist TTL and pending member: %+v", e)
	}
	expires := e.Members[1].Expires
	const ttl = 48 * time.Hour
	if expires.Before(before.Add(ttl-time.Minute)) || expires.After(after.Add(ttl+time.Minute)) {
		t.Fatalf("two-day invite expires at %v (issued between %v and %v)", expires, before, after)
	}
	h.click(contractOwner, "ttl:"+id)
	h.text(contractOwner, "5")
	if e := h.event(id); e.Days != 5 || !e.Members[1].Expires.Equal(expires) {
		t.Fatal("TTL setting did not apply only to new links")
	}

	h.text(contractGuest, "/start "+link[1])
	if events := h.list(contractGuest); len(events) != 1 || events[0].ID != id {
		t.Fatalf("claim did not link the guest to the event: %+v", events)
	}
	h.text(30, "/start "+link[1])
	if len(h.list(30)) != 0 {
		t.Fatal("invite linked another user on replay")
	}
	for action, input := range map[string]string{"invite:": "Intruding Invite", "ttl:": "31"} {
		h.click(contractGuest, action+id)
		h.text(contractGuest, input)
	}
	if e := h.event(id); e.Days != 5 || len(e.Members) != 2 {
		t.Fatal("nonowner changed invite settings or membership")
	}
	h.click(contractOwner, "people:"+id).contains(t, "Lee Guest")
	sponsors := h.click(contractOwner, "manual:"+id)
	h.click(contractOwner, sponsors.labeled(t, "Lee Guest").Data)
	h.text(contractOwner, "Pip Dependent")
	e = h.event(id)
	guest, ok := e.MemberFor(contractGuest)
	if !ok || !slices.ContainsFunc(e.Members, func(m domain.Member) bool {
		return m.Name == "Pip Dependent" && m.Active && m.UserID == 0 && m.Sponsor == guest.ID
	}) {
		t.Fatalf("manual participant not linked to the selected sponsor: %+v", e.Members)
	}
}

func TestContractReceiptDraftReplacementAndReplay(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{{Name: "Bread", Amount: 125}, {Name: "Fruit", Amount: 275}, {Name: "Tea", Amount: 410}}
	h.click(contractOwner, "scan:"+id).contains(t, "OpenAI")
	old := h.photo("first-photo").confirmation(t)
	h.text(contractOwner, "1, 2, 3")
	h.click(contractOwner, old.Data)
	if len(h.event(id).Expenses) != 0 {
		t.Fatal("an earlier confirmation saved a receipt with every item excluded")
	}
	h.text(contractOwner, "/cancel").button(t, "new")
	h.click(contractOwner, "scan:"+id)
	preview := h.photo("second-photo")
	preview.contains(t, "Bread", "Fruit", "Tea")
	preview.amounts(t, "1.25", "2.75", "4.10", "8.10")
	if current := preview.confirmation(t); current.Data == old.Data {
		t.Fatal("different drafts share the same confirmation callback")
	}
	h.click(contractOwner, old.Data)
	if len(h.event(id).Expenses) != 0 {
		t.Fatal("a canceled draft's button saved the current draft")
	}

	h.text(contractOwner, "2, 3").amounts(t, "1.25")
	remaining := h.text(contractOwner, "1")
	remaining.amounts(t, "6.85")
	confirm := remaining.confirmation(t)
	h.click(contractOwner, confirm.Data)
	h.click(contractOwner, confirm.Data)
	got := h.event(id).Expenses
	wantItems := []domain.Item{{Name: "Fruit", Amount: 275}, {Name: "Tea", Amount: 410}}
	if len(got) != 1 || got[0].Amount != 685 || len(got[0].Items) != len(wantItems) ||
		!slices.Contains(got[0].Items, wantItems[0]) || !slices.Contains(got[0].Items, wantItems[1]) {
		t.Fatalf("saved expenses after replacement exclusions and replay = %+v", got)
	}
	if !slices.Equal(h.wire.downloads, []string{"first-photo", "second-photo"}) ||
		!slices.Equal(h.scan.photos, []string{"receipt bytes", "receipt bytes"}) {
		t.Fatal("photo prompts did not download and forward the submitted photos exactly once")
	}
}

func TestContractReceiptFailureGuidance(t *testing.T) {
	const detail = "contract-private-infrastructure-detail"
	for _, tc := range []struct {
		name string
		err  error
		cues []string
	}{
		{"quota", vision.ErrQuota, []string{"quota", "budget", "billing", "limit", "credits"}},
		{"unreadable", vision.ErrUnreadable, []string{"clear", "read", "quality", "blur", "focus", "light", "retake", "another photo"}},
		{"unavailable", vision.ErrUnavailable, []string{"unavailable", "temporary", "later", "try again", "service"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			h.scan.err = fmt.Errorf("%s: %w", detail, tc.err)
			h.click(contractOwner, "scan:"+id)
			failure := h.photo("receipt")
			if tc.err != vision.ErrUnavailable {
				failure.button(t, "spend:"+id)
			}
			lower := strings.ToLower(failure.text)
			if !slices.ContainsFunc(tc.cues, func(cue string) bool { return strings.Contains(lower, cue) }) {
				t.Fatalf("no %s guidance in %q", tc.name, failure.text)
			}
			if strings.Contains(failure.text, detail) || (failure.err != nil && strings.Contains(failure.err.Error(), detail)) {
				t.Fatal("scanner infrastructure detail escaped")
			}
			if len(h.event(id).Expenses) != 0 {
				t.Fatal("scanner failure recorded an expense")
			}
		})
	}
}

func TestContractIgnoredUpdatesDoNotDownloadPhotos(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.step(telegram.Update{Text: "/start", PhotoID: "unsupported-chat"})
	if len(h.wire.sent) != 0 || len(h.wire.answers) != 0 {
		t.Fatal("controller processed an update without a private user")
	}
	h.photo("unsolicited")
	h.click(contractGuest, "scan:"+id)
	h.step(telegram.Update{UserID: contractGuest, PhotoID: "forged-scan"})
	if len(h.wire.downloads) != 0 || len(h.scan.photos) != 0 {
		t.Fatal("controller downloaded or scanned a photo without an authorized prompt")
	}
}

type testAccessStore struct {
	access.Store
}

func (testAccessStore) User(_ context.Context, uid int64) (access.User, bool, error) {
	return access.User{ID: uid}, true, nil
}

func newTestBot(repo application.Repository, tg chat.Messenger, scanner application.Scanner, username string) *bot.Bot {
	return bot.New(repo, tg, scanner, username, 899999999, testAccessStore{})
}
