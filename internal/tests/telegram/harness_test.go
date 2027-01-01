package telegram_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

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
