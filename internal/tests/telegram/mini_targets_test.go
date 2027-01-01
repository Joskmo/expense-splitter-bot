package telegram_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReceiptHistoryEditPreservesItemTarget(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		return e.RecordDraft(contractOwner, "x", domain.ExpenseDraft{
			Amount:  300,
			Comment: "Receipt",
			Lines: []domain.ReceiptLine{{
				Item: domain.Item{Name: "Water", Amount: 300, Quantity: 3},
				Kept: 3,
				For:  "2",
			}},
		}, time.Now())
	})

	reply := h.click(contractOwner, "history:"+id)
	reply = h.click(contractOwner, savedUXButton(t, reply, "#1", true))
	if !strings.Contains(reply.text, "Morgan Guest") {
		t.Fatalf("receipt detail does not show the item target Morgan Guest: %q", reply.text)
	}
	for _, label := range []string{"Edit", "−", "Save", "Confirm"} {
		reply = h.click(contractOwner, savedUXButton(t, reply, label, true))
	}

	expenses := h.event(id).Expenses
	if len(expenses) != 1 || len(expenses[0].Lines) != 1 {
		t.Fatalf("want one expense with one receipt line, got %+v", expenses)
	}
	expense := expenses[0]
	if got := expense.Lines[0].For; got != "2" {
		t.Errorf("edited line target = %q, want %q", got, "2")
	}
	if got := expense.Amount; got != 200 {
		t.Errorf("edited expense amount = %d, want 200", got)
	}
	if got := expense.Shares[2]; got != 200 {
		t.Errorf("edited expense share for seat 2 = %d, want 200", got)
	}
}
