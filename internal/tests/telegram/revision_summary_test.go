package telegram_test

import (
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestSavedReceiptRevisionSummaryRespectsPrivateItems(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	tap := func(r contractReply, label string) contractReply {
		t.Helper()
		return h.click(contractOwner, savedUXButton(t, r, label, true))
	}
	edit := func() contractReply {
		t.Helper()
		return tap(tap(h.click(contractOwner, "history:"+id), "#1"), "Edit")
	}

	water := domain.Item{Name: "Water", Amount: 41994, Quantity: 6}
	gift := domain.Item{Name: "Gift", Amount: 100, Quantity: 1}
	food := domain.Item{Name: "Food", Amount: 200, Quantity: 1}
	h.scan.items = []domain.Item{water, gift, food}
	savedUXOK(t, h.click(contractOwner, "scan:"+id))
	draft := tap(h.photo("receipt"), "Gift")
	savedUXOK(t, tap(draft, "Save"))
	savedUXExpense(t, h.event(id), 42194, 0,
		savedUXRow{water, 6, 41994}, savedUXRow{gift, 0, 0}, savedUXRow{food, 1, 200})

	savedUXOK(t, edit())
	draft = h.text(contractOwner, "3")
	review := tap(tap(draft, "−"), "Save")
	savedUXOK(t, review)
	for _, want := range []string{"Water", "6/6", "5/6", "Food", "349.95"} {
		if !strings.Contains(review.text, want) {
			t.Errorf("revision preview missing %q: %q", want, review.text)
		}
	}
	if strings.Contains(review.text, "Gift") {
		t.Errorf("revision preview exposes unchanged private item: %q", review.text)
	}
	savedUXOK(t, tap(review, "Confirm"))
	savedUXExpense(t, h.event(id), 34995, 1,
		savedUXRow{water, 5, 34995}, savedUXRow{gift, 0, 0}, savedUXRow{food, 0, 0})

	draft = tap(edit(), "Gift")
	review = tap(draft, "Save")
	savedUXOK(t, review)
	if !strings.Contains(review.text, "Gift") || !strings.Contains(strings.ToLower(review.text), "visible") {
		t.Errorf("revision preview must say Gift becomes visible: %q", review.text)
	}
}
