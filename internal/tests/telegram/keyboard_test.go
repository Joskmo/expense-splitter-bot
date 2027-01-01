package telegram_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

const keyboardAdmin int64 = 700001

var errKeyboardDelivery = errors.New("keyboard transport failed")

type keyboardCall struct {
	method string
	uid    int64
	mid    int64
}

type keyboardWire struct {
	*contractWire
	lastID   int64
	calls    []keyboardCall
	labels   []string
	sendErr  error
	editErr  error
	clearErr error
}

func (w *keyboardWire) SendScreen(_ context.Context, uid int64, _ string, rows [][]telegram.Button) (int64, error) {
	var mid int64
	if w.sendErr == nil {
		w.lastID++
		mid = w.lastID
	}
	hasButtons := false
	for _, row := range rows {
		for _, button := range row {
			hasButtons = true
			w.labels = append(w.labels, button.Text)
		}
	}
	if hasButtons {
		w.calls = append(w.calls, keyboardCall{"send", uid, mid})
	}
	return mid, w.sendErr
}

func (w *keyboardWire) Edit(_ context.Context, uid, mid int64, _ string, _ [][]telegram.Button) error {
	w.calls = append(w.calls, keyboardCall{"edit", uid, mid})
	return w.editErr
}

func (w *keyboardWire) ClearKeyboard(_ context.Context, uid, mid int64) error {
	w.calls = append(w.calls, keyboardCall{"clear", uid, mid})
	return w.clearErr
}

func (w *keyboardWire) assertCalls(t *testing.T, want ...keyboardCall) {
	t.Helper()
	if !slices.Equal(w.calls, want) {
		t.Fatalf("keyboard calls = %+v, want %+v", w.calls, want)
	}
	w.calls = nil
	w.labels = nil
}

func (w *keyboardWire) screenID(t *testing.T, reply contractReply, previous int64) int64 {
	t.Helper()
	if reply.err != nil {
		t.Fatalf("screen delivery: %v", reply.err)
	}
	if w.lastID <= previous {
		t.Fatalf("no new screen ID: got %d after %d", w.lastID, previous)
	}
	return w.lastID
}

type keyboardStateReader interface {
	ActiveKeyboard(context.Context, int64) (int64, error)
}

func assertActiveKeyboard(t *testing.T, db keyboardStateReader, uid, want int64) {
	t.Helper()
	if got, err := db.ActiveKeyboard(t.Context(), uid); err != nil || got != want {
		t.Fatalf("active keyboard for user %d = (%d, %v), want (%d, nil)", uid, got, err, want)
	}
}

func TestKeyboardActiveCallbackEditsInPlaceThenTitleRetiresIt(t *testing.T) {
	h := newContractHarness(t)
	wire := &keyboardWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

	mid := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, mid})
	assertActiveKeyboard(t, h.db, keyboardAdmin, mid)

	if reply := h.step(telegram.Update{UserID: keyboardAdmin, MessageID: mid, Data: "new"}); reply.err != nil {
		t.Fatalf("active callback: %v", reply.err)
	}
	wire.assertCalls(t, keyboardCall{"edit", keyboardAdmin, mid})
	assertActiveKeyboard(t, h.db, keyboardAdmin, mid)

	next := wire.screenID(t, h.text(keyboardAdmin, "Keyboard lifecycle"), mid)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, next}, keyboardCall{"clear", keyboardAdmin, mid})
	assertActiveKeyboard(t, h.db, keyboardAdmin, next)
}

func TestKeyboardFailedSendKeepsPreviousScreen(t *testing.T) {
	h := newContractHarness(t)
	wire := &keyboardWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

	mid := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, mid})

	wire.sendErr = errKeyboardDelivery
	h.text(keyboardAdmin, "/menu")
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, 0})
	assertActiveKeyboard(t, h.db, keyboardAdmin, mid)

	wire.sendErr = nil
	if reply := h.step(telegram.Update{UserID: keyboardAdmin, MessageID: mid, Data: "new"}); reply.err != nil {
		t.Fatalf("callback on retained screen: %v", reply.err)
	}
	wire.assertCalls(t, keyboardCall{"edit", keyboardAdmin, mid})
}

func TestKeyboardFailedEditReplacesScreen(t *testing.T) {
	h := newContractHarness(t)
	wire := &keyboardWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

	mid := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, mid})

	wire.editErr = errKeyboardDelivery
	next := wire.screenID(t, h.step(telegram.Update{UserID: keyboardAdmin, MessageID: mid, Data: "new"}), mid)
	wire.assertCalls(t,
		keyboardCall{"edit", keyboardAdmin, mid},
		keyboardCall{"send", keyboardAdmin, next},
		keyboardCall{"clear", keyboardAdmin, mid},
	)
	assertActiveKeyboard(t, h.db, keyboardAdmin, next)
}

func TestKeyboardFailedCleanupKeepsNewScreenActive(t *testing.T) {
	h := newContractHarness(t)
	wire := &keyboardWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

	mid := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, mid})

	wire.clearErr = errKeyboardDelivery
	next := wire.screenID(t, h.text(keyboardAdmin, "/menu"), mid)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, next}, keyboardCall{"clear", keyboardAdmin, mid})
	assertActiveKeyboard(t, h.db, keyboardAdmin, next)

	if reply := h.step(telegram.Update{UserID: keyboardAdmin, MessageID: next, Data: "new"}); reply.err != nil {
		t.Fatalf("callback on replacement screen: %v", reply.err)
	}
	wire.assertCalls(t, keyboardCall{"edit", keyboardAdmin, next})
}

func TestKeyboardReplacementDoesNotAffectOtherUser(t *testing.T) {
	h := newContractHarness(t)
	wire := &keyboardWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

	mid := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, mid})

	// Telegram message IDs are scoped to a chat, so both users can have this ID.
	const otherUser int64 = 700002
	if err := h.db.SetActiveKeyboard(t.Context(), otherUser, mid); err != nil {
		t.Fatalf("record other user's keyboard: %v", err)
	}

	next := wire.screenID(t, h.text(keyboardAdmin, "/menu"), mid)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, next}, keyboardCall{"clear", keyboardAdmin, mid})
	assertActiveKeyboard(t, h.db, keyboardAdmin, next)
	assertActiveKeyboard(t, h.db, otherUser, mid)
}

func TestKeyboardRetiresPreviousScreenAfterRestart(t *testing.T) {
	h := newContractHarness(t)
	wire := &keyboardWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

	mid := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, mid})

	h.reopen()
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)
	assertActiveKeyboard(t, h.db, keyboardAdmin, mid)

	next := wire.screenID(t, h.text(keyboardAdmin, "/menu"), mid)
	wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, next}, keyboardCall{"clear", keyboardAdmin, mid})
	assertActiveKeyboard(t, h.db, keyboardAdmin, next)
}

func TestKeyboardStaleNewCallbackDoesNotStartTitleFlow(t *testing.T) {
	type titleOutcome struct {
		calls      []keyboardCall
		labels     []string
		plainReply bool
		active     int64
	}

	run := func(staleClick bool) titleOutcome {
		t.Helper()
		h := newContractHarness(t)
		wire := &keyboardWire{contractWire: &h.wire}
		h.bot = bot.New(h.db, wire, &h.scan, contractUsername, keyboardAdmin, h.db)

		old := wire.screenID(t, h.text(keyboardAdmin, "/menu"), 0)
		wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, old})
		current := wire.screenID(t, h.text(keyboardAdmin, "/menu"), old)
		wire.assertCalls(t, keyboardCall{"send", keyboardAdmin, current}, keyboardCall{"clear", keyboardAdmin, old})

		if staleClick {
			reply := h.step(telegram.Update{UserID: keyboardAdmin, MessageID: old, Data: "new"})
			if reply.err != nil || len(reply.buttons) != 0 {
				t.Fatalf("stale callback: error = %v, buttons = %v", reply.err, reply.buttons)
			}
			wire.assertCalls(t, keyboardCall{"clear", keyboardAdmin, old})
			assertActiveKeyboard(t, h.db, keyboardAdmin, current)
		}

		reply := h.text(keyboardAdmin, "Keyboard lifecycle")
		if reply.err != nil {
			t.Fatalf("typed title: %v", reply.err)
		}
		for _, button := range reply.buttons {
			wire.labels = append(wire.labels, button.Text)
		}
		active, err := h.db.ActiveKeyboard(t.Context(), keyboardAdmin)
		if err != nil {
			t.Fatalf("read active keyboard: %v", err)
		}
		return titleOutcome{wire.calls, wire.labels, reply.text != "", active}
	}

	want := run(false)
	got := run(true)
	if !slices.Equal(got.calls, want.calls) || !slices.Equal(got.labels, want.labels) ||
		got.plainReply != want.plainReply || got.active != want.active {
		t.Fatalf("typed title after stale callback = %+v, want idle behavior %+v", got, want)
	}
}
