package telegram_test

import (
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestPurgeLastReceiptAllowsCurrencyChangeWithoutReusingExpenseNumber(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{{Name: "Tea", Amount: 1234, Quantity: 1}}

	h.click(contractOwner, "scan:"+id)
	draft := h.photo("pic")
	h.click(contractOwner, savedUXButton(t, draft, "Save", true))

	history := h.click(contractOwner, "history:"+id)
	receipt := h.click(contractOwner, savedUXButton(t, history, "#1", true))
	confirmation := h.click(contractOwner, savedUXButton(t, receipt, "Delete permanently", true))
	h.click(contractOwner, savedUXButton(t, confirmation, "Yes, delete forever", true))
	if got := len(h.event(id).Expenses); got != 0 {
		t.Fatalf("expenses after permanent deletion = %d, want 0", got)
	}

	h.click(contractOwner, "manage:"+id).button(t, "currency:"+id)
	h.click(contractOwner, "currency:"+id)
	h.text(contractOwner, "EUR")
	if got := h.event(id).CurrencyCode(); got != "EUR" {
		t.Fatalf("currency after owner update = %q, want EUR", got)
	}

	h.click(contractOwner, "spend:"+id)
	h.text(contractOwner, "5.00 taxi")
	history = h.click(contractOwner, "history:"+id)
	savedUXButton(t, history, "#2", true)
}
