package telegram_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReceiptListFilter(t *testing.T) {
	const included = "Included Pear"
	const excluded = "Excluded Dragonfruit"

	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		for i, payer := range []int64{
			permUXGuest, permUXGuest, contractOwner, permUXGuest,
			contractOwner, contractOwner, permUXGuest, contractOwner,
		} {
			number := i + 1
			key := fmt.Sprintf("receipt-list-%d", number)
			if number == 2 || number == 5 {
				if err := e.Record(payer, key, 21000, "Manual fare", nil); err != nil {
					return err
				}
				continue
			}
			draft := domain.ExpenseDraft{
				Comment: fmt.Sprintf("Receipt fixture %d", number),
				Amount:  19500,
				Lines: []domain.ReceiptLine{
					{Item: domain.Item{Name: included, Amount: 19500, Quantity: 1}, Kept: 1},
					{Item: domain.Item{Name: excluded, Amount: 6500, Quantity: 1}, Kept: 0},
				},
			}
			at := now.Add(time.Duration(i) * time.Minute)
			if err := e.RecordDraft(payer, key, draft, at); err != nil {
				return err
			}
			if number == 4 {
				if err := e.SetDeleted(payer, key, 0, true, at.Add(time.Second)); err != nil {
					return err
				}
			}
		}
		return nil
	})

	t.Run("organizer pages receipts", func(t *testing.T) {
		history := h.click(contractOwner, "history:"+id)
		checkReceiptListRows(t, history, "#8 #7 #6 #5 #4")
		first := h.click(contractOwner, savedUXButton(t, history, "All receipts", true))
		checkReceiptListRows(t, first, "#8 #7 #6 #4 #3")
		if !strings.Contains(receiptListVisible(first), "Deleted") {
			t.Fatalf("soft-deleted receipt is not marked Deleted: %q", receiptListVisible(first))
		}

		older := h.click(contractOwner, savedUXButton(t, first, "Next", true))
		checkReceiptListRows(t, older, "#1")
		detail := h.click(contractOwner, savedUXButton(t, older, "#1 ·", true))
		if detail.err != nil || !strings.Contains(receiptListVisible(detail), included) {
			t.Fatalf("could not open the older guest receipt: err=%v, view=%q", detail.err, receiptListVisible(detail))
		}
		back := h.click(contractOwner, savedUXButton(t, detail, "Back to receipts", true))
		checkReceiptListRows(t, back, "#1")

		for _, view := range []struct {
			name  string
			reply contractReply
		}{
			{"first page", first}, {"older page", older}, {"receipt detail", detail}, {"returned page", back},
		} {
			if visible := receiptListVisible(view.reply); strings.Contains(visible, excluded) {
				t.Errorf("%s exposes an excluded product: %q", view.name, visible)
			}
		}
	})

	t.Run("guest can open history but not the receipt filter", func(t *testing.T) {
		denied := h.click(permUXGuest, "receipts:"+id)
		if rows := receiptListRows(denied); rows != "" {
			t.Errorf("direct receipt filter callback exposed receipt rows to the guest: %s", rows)
		}

		history := h.click(permUXGuest, "history:"+id)
		if history.err != nil || receiptListRows(history) == "" {
			t.Fatalf("normal history unavailable to guest: err=%v, view=%q", history.err, receiptListVisible(history))
		}
		for _, button := range history.buttons {
			if button.Text == "All receipts" || button.Text == "Все чеки" {
				t.Errorf("guest history shows organizer-only button %q", button.Text)
			}
		}
	})

	t.Run("Russian receipt filter", func(t *testing.T) {
		if reply := h.click(contractOwner, "lang:ru"); reply.err != nil {
			t.Fatal(reply.err)
		}
		history := h.click(contractOwner, "history:"+id)
		first := h.click(contractOwner, savedUXButton(t, history, "Все чеки", true))
		checkReceiptListRows(t, first, "#8 #7 #6 #4 #3")
	})
}

func checkReceiptListRows(t *testing.T, reply contractReply, want string) {
	t.Helper()
	if reply.err != nil {
		t.Fatal(reply.err)
	}
	if got := receiptListRows(reply); got != want {
		t.Fatalf("expense rows = %q, want %q; view=%q", got, want, receiptListVisible(reply))
	}
}

func receiptListRows(reply contractReply) string {
	var rows []string
	for _, button := range reply.buttons {
		if number, _, ok := strings.Cut(button.Text, " ·"); ok && strings.HasPrefix(number, "#") {
			rows = append(rows, number)
		}
	}
	return strings.Join(rows, " ")
}

func receiptListVisible(reply contractReply) string {
	lines := []string{reply.text}
	for _, button := range reply.buttons {
		lines = append(lines, button.Text)
	}
	return strings.Join(lines, "\n")
}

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
