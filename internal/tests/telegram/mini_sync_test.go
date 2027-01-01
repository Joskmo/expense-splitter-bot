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

func TestMiniSyncReceipt(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	wire := &miniSyncWire{keyboardWire: &keyboardWire{contractWire: &h.wire}}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, contractOwner, h.db)
	miniLinksEnable(t, h.bot)
	h.click(contractOwner, "open:"+id)
	mid := wire.lastID
	if mid <= 0 {
		t.Fatal("opening the event did not send a tracked screen")
	}

	before := len(wire.edits)
	event := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "open", EventID: id}).Event
	if event == nil {
		t.Fatal("opening the Mini App did not return the event")
	}
	if len(wire.edits) != before {
		t.Fatal("reading the Mini App event edited the chat")
	}

	miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{
		Action: "save", EventID: id, Lines: miniSyncTestLines(), Currency: "RUB",
		RequestID: "receipt-action-1212", Token: event.Token,
	})
	assertMiniSyncTestDashboard(t, wire, before, mid, id, "60.00", "")
}

func TestMiniSyncSavedReceiptDetail(t *testing.T) {
	for _, tc := range []struct {
		name       string
		returnHome bool
	}{
		{name: "detail still visible"},
		{name: "newer manual menu", returnHome: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			wire := &miniSyncWire{keyboardWire: &keyboardWire{contractWire: &h.wire}}
			h.bot = bot.New(h.db, wire, &h.scan, contractUsername, contractOwner, h.db)
			miniLinksEnable(t, h.bot)
			h.click(contractOwner, "open:"+id)
			mid := wire.lastID
			if mid <= 0 {
				t.Fatal("opening the event did not send a tracked screen")
			}

			event := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "open", EventID: id}).Event
			if event == nil {
				t.Fatal("opening the Mini App did not return the event")
			}
			miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{
				Action: "save", EventID: id, Lines: miniSyncTestLines(), Currency: "RUB",
				RequestID: "receipt-action-1212", Token: event.Token,
			})

			before := len(wire.edits)
			h.step(telegram.Update{UserID: contractOwner, MessageID: mid, Data: "history:" + id})
			if len(wire.edits) <= before {
				t.Fatal("receipt history did not edit the event screen")
			}
			var detailCallback string
			for _, button := range wire.edits[len(wire.edits)-1].buttons {
				if strings.Contains(button.Text, "#1") {
					detailCallback = button.Data
					break
				}
			}
			if detailCallback == "" {
				t.Fatal("receipt history did not offer a callback for #1")
			}
			before = len(wire.edits)
			h.step(telegram.Update{UserID: contractOwner, MessageID: mid, Data: detailCallback})
			if len(wire.edits) <= before || wire.edits[len(wire.edits)-1].mid != mid {
				t.Fatal("opening receipt #1 did not edit the tracked screen")
			}

			before = len(wire.edits)
			draft := miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{Action: "draft", EventID: id, Number: 1}).Draft
			if draft == nil || len(draft.Lines) == 0 || draft.Lines[0].Name != "Tea" {
				t.Fatal("receipt draft did not return Tea as its first line")
			}
			if len(wire.edits) != before {
				t.Fatal("reading the saved receipt draft edited the chat")
			}
			draft.Lines[0].Kept = 1
			if tc.returnHome {
				h.text(contractOwner, "/menu")
				before = len(wire.edits)
			}
			miniContractOK(t, h.bot, contractOwner, miniapp.MiniInput{
				Action: "save", EventID: id, Number: 1, Version: draft.Version, Token: draft.Token,
				Lines: draft.Lines, Currency: "RUB", Comment: "Tea", RequestID: "receipt-action-3434",
			})
			if tc.returnHome {
				if len(wire.edits) != before {
					t.Fatal("saving the old receipt overwrote the newer manual menu")
				}
				return
			}
			assertMiniSyncTestDashboard(t, wire, before, mid, id, "30.00", "60.00")
		})
	}
}

func miniSyncTestLines() []miniapp.MiniLine {
	return []miniapp.MiniLine{
		{Name: "Tea", Amount: 9000, Quantity: 3, Kept: 2},
		{Name: "Private", Amount: 5000, Quantity: 1, Kept: 0},
	}
}

func assertMiniSyncTestDashboard(t *testing.T, wire *miniSyncWire, before int, mid int64, id, total, stale string) {
	t.Helper()
	if got := len(wire.edits) - before; got != 1 {
		t.Fatalf("save made %d chat edits, want one", got)
	}
	edit := wire.edits[before]
	if edit.uid != contractOwner || edit.mid != mid {
		t.Fatalf("save edited user %d message %d, want user %d message %d", edit.uid, edit.mid, contractOwner, mid)
	}
	if !strings.Contains(edit.text, total) || (stale != "" && strings.Contains(edit.text, stale)) {
		t.Fatalf("dashboard did not show the updated total %s: %q", total, edit.text)
	}
	assertMiniSyncTestNoItemNames(t, edit.text)
	hasHistory := false
	for _, button := range edit.buttons {
		assertMiniSyncTestNoItemNames(t, button.Text)
		assertMiniSyncTestNoItemNames(t, button.Data)
		hasHistory = hasHistory || button.Data == "history:"+id
	}
	if !hasHistory {
		t.Fatal("refreshed dashboard does not offer receipt history")
	}
}

func assertMiniSyncTestNoItemNames(t *testing.T, text string) {
	t.Helper()
	lower := strings.ToLower(text)
	if strings.Contains(lower, "tea") || strings.Contains(lower, "private") {
		t.Fatalf("refreshed dashboard disclosed a receipt item: %q", text)
	}
}
