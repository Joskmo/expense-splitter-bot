package telegram_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
)

type miniSyncEdit struct {
	uid, mid int64
	text     string
	buttons  []telegram.Button
}

type miniSyncWire struct {
	*keyboardWire
	edits    []miniSyncEdit
	failEdit bool
}

func (w *miniSyncWire) SendScreen(ctx context.Context, uid int64, text string, rows [][]telegram.Button) (int64, error) {
	mid, err := w.keyboardWire.SendScreen(ctx, uid, text, rows)
	if err == nil {
		_ = w.contractWire.Send(ctx, uid, text, rows)
	}
	return mid, err
}

func (w *miniSyncWire) Edit(_ context.Context, uid, mid int64, text string, rows [][]telegram.Button) error {
	edit := miniSyncEdit{uid: uid, mid: mid, text: text}
	for _, row := range rows {
		edit.buttons = append(edit.buttons, row...)
	}
	w.edits = append(w.edits, edit)
	if w.failEdit {
		return errors.New("test: Telegram edit failed")
	}
	return nil
}

func TestMiniSyncManualExpense(t *testing.T) {
	for _, tc := range []struct {
		name     string
		navigate string
		failEdit bool
	}{
		{name: "active event"},
		{name: "after menu", navigate: "menu"},
		{name: "after another event", navigate: "event"},
		{name: "while entering an expense", navigate: "spend"},
		{name: "failed edit leaves expense saved", failEdit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			wire := &miniSyncWire{keyboardWire: &keyboardWire{contractWire: &h.wire}}
			h.bot = bot.New(h.db, wire, &h.scan, contractUsername, contractOwner, h.db)
			miniLinksEnable(t, h.bot)

			var otherID string
			if tc.navigate == "event" {
				other := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{
					Action: "create", Title: "Another Picnic", Currency: "RUB", RequestID: "create-event-1212",
				}).Event
				if other == nil || other.ID == "" || other.ID == id {
					t.Fatal("Mini App did not create a distinct event")
				}
				otherID = other.ID
			}

			screen := h.click(contractOwner, "open:"+id)
			mid := wire.lastID
			if mid == 0 {
				t.Fatal("chat event screen did not send a tracked message")
			}
			event := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "open", EventID: id}).Event
			if event == nil || event.Token == "" {
				t.Fatal("Mini App did not return an event token")
			}
			spend := "spend:" + id
			switch tc.navigate {
			case "menu":
				h.text(contractOwner, "/menu")
			case "event":
				h.click(contractOwner, "open:"+otherID)
			case "spend":
				h.step(telegram.Update{UserID: contractOwner, MessageID: mid, Data: spend})
			}

			wire.edits = nil
			wire.calls = nil
			wire.failEdit = tc.failEdit
			miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{
				Action: "manual", EventID: id, Amount: 1234, Comment: "Meal", Currency: "RUB",
				RequestID: "manual-action-1212", Token: event.Token,
			})

			if tc.navigate != "" {
				if len(wire.edits) != 0 {
					t.Fatalf("Mini App write edited chat after navigation: %d edit(s)", len(wire.edits))
				}
				return
			}
			for _, call := range wire.calls {
				if call.method == "send" {
					t.Fatalf("Mini App write sent a new chat message: %v", call)
				}
			}
			if wire.lastID != mid {
				t.Fatalf("last sent message changed from %d to %d", mid, wire.lastID)
			}
			if len(wire.edits) != 1 {
				t.Fatalf("got %d edit attempts, want one", len(wire.edits))
			}
			edit := wire.edits[0]
			if edit.uid != contractOwner || edit.mid != mid {
				t.Fatalf("edited chat/message %d/%d, want %d/%d", edit.uid, edit.mid, contractOwner, mid)
			}
			if tc.failEdit {
				reopened := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "open", EventID: id}).Event
				if reopened == nil {
					t.Fatal("could not reopen the saved event")
				}
				if reopened.Total != 1234 {
					t.Fatalf("saved total = %d, want 1234 despite failed edit", reopened.Total)
				}
				return
			}

			if !strings.Contains(edit.text, "12.34") {
				t.Fatalf("edited screen does not show the updated total 12.34: %q", edit.text)
			}
			screen.button(t, spend)
			var hasSpend, hadMini, hasMini bool
			for _, button := range screen.buttons {
				hadMini = hadMini || button.WebApp != nil
			}
			for _, button := range edit.buttons {
				hasSpend = hasSpend || button.Data == spend
				hasMini = hasMini || button.WebApp != nil
			}
			if !hasSpend || (hadMini && !hasMini) {
				t.Fatalf("edited event screen lost controls: spend=%t, Mini App=%t (previously %t)", hasSpend, hasMini, hadMini)
			}
		})
	}
}
