package telegram_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReviseLongReceiptFromSecondHistoryPageAfterRestart(t *testing.T) {
	const (
		rowCount   = 46
		target     = 43
		targetName = "Вода ЭДЕЛЬВЕЙС"
	)

	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = make([]domain.Item, rowCount)
	for i := range h.scan.items {
		h.scan.items[i] = domain.Item{Name: fmt.Sprintf("Item %02d", i+1), Amount: 100, Quantity: 1}
	}
	h.scan.items[target] = domain.Item{Name: targetName, Amount: 41994, Quantity: 6}

	tap := func(r contractReply, label string) contractReply {
		t.Helper()
		return h.click(contractOwner, savedUXButton(t, r, label, true))
	}

	h.click(contractOwner, "scan:"+id)
	d := h.photo("file")
	tap(d, "Save")
	for i := 0; i < 5; i++ {
		h.click(contractOwner, "spend:"+id)
		h.text(contractOwner, "1.00 food")
	}
	h.reopen()

	before := h.event(id).Expenses
	if len(before) != 6 {
		t.Fatalf("before revision: got %d expenses, want 6", len(before))
	}
	if receipt := before[0]; receipt.Amount != 46494 || len(receipt.Items) != rowCount {
		t.Fatalf("before revision: receipt amount = %d, rows = %d; want 46494 and %d", receipt.Amount, len(receipt.Items), rowCount)
	}
	if item := before[0].Items[target]; item.Name != targetName || item.Amount != 41994 || item.Quantity != 6 {
		t.Fatalf("before revision: receipt row 44 = %+v; want %q, amount 41994, quantity 6", item, targetName)
	}

	history := h.click(contractOwner, "history:"+id+":1")
	editor := tap(tap(history, "#1"), "Edit")
	for i := 0; i < 8; i++ {
		editor = tap(editor, "→")
	}
	if !strings.Contains(editor.text, targetName) {
		t.Fatalf("receipt editor after eight next-page clicks does not show %q: %q", targetName, editor.text)
	}

	preview := tap(tap(editor, "−"), "Save")
	if !strings.Contains(preview.text, "464.94") || !strings.Contains(preview.text, "394.95") {
		t.Errorf("revision preview should show old total 464.94 and new total 394.95: %q", preview.text)
	}
	if !reflect.DeepEqual(h.event(id).Expenses, before) {
		t.Fatal("expenses changed before Confirm")
	}

	tap(preview, "Confirm")
	after := h.event(id).Expenses
	if len(after) != 6 {
		t.Fatalf("after Confirm: got %d expenses, want 6", len(after))
	}
	if got := after[0].Amount; got != 39495 {
		t.Errorf("revised receipt amount = %d, want 39495", got)
	}
	if !reflect.DeepEqual(after[1:], before[1:]) {
		t.Error("newer manual expenses changed after Confirm")
	}
	if len(after[0].Items) != rowCount {
		t.Fatalf("after Confirm: receipt has %d rows, want %d", len(after[0].Items), rowCount)
	}
	for i, got := range after[0].Items {
		want := before[0].Items[i]
		if i == target {
			want.Quantity = 5
			want.Amount = 34995
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("receipt row %d = %+v, want %+v", i+1, got, want)
		}
	}
	if got := len(h.scan.photos); got != 1 {
		t.Errorf("receipt scan count = %d, want 1", got)
	}
}
