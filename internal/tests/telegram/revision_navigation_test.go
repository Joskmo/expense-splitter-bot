package telegram_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReceiptRevisionBackKeepsDetailPageAndEdits(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	tap := func(r contractReply, label string) contractReply {
		t.Helper()
		return h.click(contractOwner, savedUXButton(t, r, label, true))
	}

	rows := make([]savedUXRow, 11)
	for i := range rows {
		item := domain.Item{Name: fmt.Sprintf("Item %02d", i+1), Amount: 100, Quantity: 1}
		h.scan.items = append(h.scan.items, item)
		rows[i] = savedUXRow{item, 1, 100}
	}
	first, sixth, seventh := rows[0].item.Name, rows[5].item.Name, rows[6].item.Name
	savedUXOK(t, h.click(contractOwner, "scan:"+id))
	savedUXOK(t, tap(tap(h.photo("receipt"), first), "Save"))
	rows[0].kept, rows[0].portion = 0, 0
	before := savedUXExpense(t, h.event(id), 1000, 0, rows...)

	detail := tap(tap(h.click(contractOwner, "history:"+id), "#1"), "→")
	assertSecondPage := func(r contractReply, wantSixth bool) {
		t.Helper()
		savedUXOK(t, r)
		if !strings.Contains(r.text, seventh) || strings.Contains(r.text, sixth) != wantSixth {
			t.Fatalf("expected second page to show %q and %q presence to be %t: %q", seventh, sixth, wantSixth, r.text)
		}
	}
	assertSecondPage(detail, false)
	editor := tap(detail, "Edit")
	assertSecondPage(editor, true)
	review := tap(tap(editor, seventh), "Save")
	editor = tap(review, "Back")
	assertSecondPage(editor, true)
	if !strings.Contains(strings.ReplaceAll(editor.text, ",", "."), "9.00") {
		t.Fatalf("editor after Back should show edited total 9.00: %q", editor.text)
	}
	savedUXExpense(t, h.event(id), 1000, 0, rows...)

	savedUXOK(t, tap(tap(editor, "Save"), "Confirm"))
	rows[6].kept, rows[6].portion = 0, 0
	after := savedUXExpense(t, h.event(id), 900, 1, rows...)
	if after.Key != before.Key {
		t.Fatalf("receipt key changed from %q to %q", before.Key, after.Key)
	}
}

func TestManualExpenseChangesOffersNoRevertToCurrentState(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	tap := func(r contractReply, label string) contractReply {
		t.Helper()
		return h.click(contractOwner, savedUXButton(t, r, label, true))
	}
	detail := func() contractReply {
		t.Helper()
		return tap(h.click(contractOwner, "history:"+id), "#1")
	}
	confirmIfOffered := func(r contractReply) contractReply {
		t.Helper()
		if data := savedUXButton(t, r, "Confirm", false); data != "" {
			return h.click(contractOwner, data)
		}
		return r
	}

	savedUXOK(t, h.click(contractOwner, "spend:"+id))
	savedUXOK(t, h.text(contractOwner, "1.00 food"))
	deleted := confirmIfOffered(tap(detail(), "Delete"))
	if expenses := h.event(id).Expenses; len(expenses) != 1 || !expenses[0].Deleted {
		t.Fatalf("expected one deleted expense, got %+v", expenses)
	}
	if savedUXButton(t, deleted, "Restore", false) == "" {
		deleted = detail()
	}
	savedUXOK(t, confirmIfOffered(tap(deleted, "Restore")))
	if expenses := h.event(id).Expenses; len(expenses) != 1 || expenses[0].Deleted || expenses[0].Amount != 100 {
		t.Fatalf("expected the restored 1.00 expense, got %+v", expenses)
	}

	changes := tap(detail(), "Changes")
	savedUXOK(t, changes)
	for _, button := range changes.buttons {
		if strings.Contains(strings.ToLower(button.Text), "revert") {
			t.Errorf("Changes offers %q even though the only revert target matches the current state", button.Text)
		}
	}
}
