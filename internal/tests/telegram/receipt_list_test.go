package telegram_test

import (
	"fmt"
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
