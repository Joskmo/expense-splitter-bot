package telegram_test

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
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

type contractReply struct {
	text    string
	buttons []telegram.Button
	err     error
}

func (r contractReply) contains(t *testing.T, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(strings.ToLower(r.text), strings.ToLower(part)) {
			t.Errorf("reply %q does not contain %q", r.text, part)
		}
	}
}

func (r contractReply) amounts(t *testing.T, amounts ...string) {
	t.Helper()
	shown := r.text
	for _, b := range r.buttons {
		shown += "\n" + b.Text
	}
	for _, amount := range amounts {
		if !strings.Contains(shown, amount) && !strings.Contains(shown, strings.ReplaceAll(amount, ".", ",")) {
			t.Errorf("amount %q not shown in %q", amount, shown)
		}
	}
}

func (r contractReply) button(t *testing.T, data string) telegram.Button {
	t.Helper()
	for _, b := range r.buttons {
		if b.Data == data {
			return b
		}
	}
	t.Fatalf("callback %q not found in %v (reply %q; error %v)", data, r.buttons, r.text, r.err)
	return telegram.Button{}
}

func (r contractReply) labeled(t *testing.T, cues ...string) telegram.Button {
	t.Helper()
	for _, b := range r.buttons {
		label := strings.ToLower(b.Text)
		if slices.ContainsFunc(cues, func(cue string) bool { return strings.Contains(label, strings.ToLower(cue)) }) {
			return b
		}
	}
	t.Fatalf("no button labeled like %v in %v (reply %q)", cues, r.buttons, r.text)
	return telegram.Button{}
}

func (r contractReply) confirmation(t *testing.T) telegram.Button {
	t.Helper()
	return r.labeled(t, "confirm", "save", "record", "accept", "add", "apply", "submit", "✅", "✔", "✓")
}

type contractMessage struct {
	uid int64
	contractReply
}

type contractWire struct {
	sent      []contractMessage
	answers   []string
	downloads []string
}

func (w *contractWire) Send(_ context.Context, uid int64, text string, rows [][]telegram.Button) error {
	r := contractReply{text: text}
	for _, row := range rows {
		r.buttons = append(r.buttons, row...)
	}
	w.sent = append(w.sent, contractMessage{uid, r})
	return nil
}

func (w *contractWire) Answer(_ context.Context, id string) error {
	w.answers = append(w.answers, id)
	return nil
}

func (w *contractWire) Photo(_ context.Context, id string) ([]byte, error) {
	w.downloads = append(w.downloads, id)
	return []byte("receipt bytes"), nil
}

type contractScanner struct {
	items  []domain.Item
	err    error
	photos []string
}

func (s *contractScanner) Scan(_ context.Context, photo []byte) ([]domain.Item, error) {
	s.photos = append(s.photos, string(photo))
	return slices.Clone(s.items), s.err
}

type contractHarness struct {
	t    *testing.T
	path string
	db   *sqlite.Store
	bot  *bot.Bot
	wire contractWire
	scan contractScanner
	next int64
}

func newContractHarness(t *testing.T) *contractHarness {
	t.Helper()
	h := &contractHarness{t: t, path: filepath.Join(t.TempDir(), "contract.db")}
	h.reopen()
	t.Cleanup(func() {
		if err := h.db.Close(); err != nil {
			t.Error(err)
		}
	})
	return h
}

func (h *contractHarness) reopen() {
	h.t.Helper()
	if h.db != nil {
		if err := h.db.Close(); err != nil {
			h.t.Fatal(err)
		}
	}
	db, err := sqlite.Open(h.path)
	if err != nil {
		h.t.Fatal(err)
	}
	h.db = db
	h.bot = newTestBot(db, &h.wire, &h.scan, contractUsername)
}

func (h *contractHarness) seed() string {
	h.t.Helper()
	e, err := domain.NewEvent("contract-picnic", "Weekend Picnic", contractOwner, "Quinn Owner")
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.db.Create(h.t.Context(), e); err != nil {
		h.t.Fatal(err)
	}
	return e.ID
}

func (h *contractHarness) event(id string) *domain.Event {
	h.t.Helper()
	e, err := h.db.Get(h.t.Context(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return e
}

func (h *contractHarness) list(uid int64) []domain.Event {
	h.t.Helper()
	events, err := h.db.List(h.t.Context(), uid)
	if err != nil {
		h.t.Fatal(err)
	}
	return events
}

func (h *contractHarness) update(id string, mutate func(*domain.Event) error) {
	h.t.Helper()
	if err := h.db.Update(h.t.Context(), id, mutate); err != nil {
		h.t.Fatal(err)
	}
}

func (h *contractHarness) text(uid int64, text string) contractReply {
	h.t.Helper()
	return h.step(telegram.Update{UserID: uid, Text: text})
}

func (h *contractHarness) click(uid int64, data string) contractReply {
	h.t.Helper()
	return h.step(telegram.Update{UserID: uid, Data: data})
}

func (h *contractHarness) photo(fileID string) contractReply {
	h.t.Helper()
	return h.step(telegram.Update{UserID: contractOwner, PhotoID: fileID})
}

func (h *contractHarness) step(u telegram.Update) contractReply {
	h.t.Helper()
	if u.ID == 0 {
		u.ID = h.next + 1
	}
	h.next = max(h.next, u.ID)
	if u.Data != "" {
		u.CallbackID = fmt.Sprintf("callback-%d", u.ID)
	}
	if u.Language == "" {
		u.Language = "en"
	}
	u.Name = "Quinn Owner"
	if u.UserID != contractOwner {
		u.Name = "Lee Guest"
	}
	start, answers := len(h.wire.sent), len(h.wire.answers)
	r := contractReply{err: h.bot.Handle(h.t.Context(), u)}
	if u.CallbackID != "" && !slices.Contains(h.wire.answers[answers:], u.CallbackID) {
		h.t.Errorf("unanswered callback %q", u.Data)
	}
	for _, msg := range h.wire.sent[start:] {
		for _, b := range msg.buttons {
			if len(b.Data) > 64 {
				h.t.Errorf("callback data exceeds 64 bytes: %q", b.Data)
			}
		}
		if msg.uid == u.UserID {
			r.text += "\n" + msg.text
			r.buttons = append(r.buttons, msg.buttons...)
		}
	}
	return r
}
