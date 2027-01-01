package telegram_test

import (
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
)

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
