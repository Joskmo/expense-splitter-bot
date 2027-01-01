package telegram_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	purgeLabel        = "Delete permanently"
	purgeConfirmLabel = "Yes, delete forever"
	purgeLabelRU      = "Удалить навсегда"
	purgeConfirmRU    = "Да, удалить навсегда"
)

func TestReceiptPurgeOrganizerCancelsThenDeletes(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const key = "guest-receipt"
	now := time.Now()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		if err := e.RecordDraft(permUXGuest, key, purgeDraft("Original receipt"), now); err != nil {
			return err
		}
		return e.Revise(permUXGuest, key, 0, purgeDraft("Revised receipt"), now.Add(time.Second))
	})
	before := purgeOnlyExpense(t, h.event(id), key)
	if before.Version() == 0 {
		t.Fatal("fixture did not create a receipt revision")
	}

	guestDetail := purgeButton(t, h.click(permUXGuest, "history:"+id), "#1 ·")
	ownerDetail := purgeButton(t, h.click(contractOwner, "history:"+id), "#1 ·")
	detail := h.click(contractOwner, ownerDetail)
	start := purgeButton(t, detail, purgeLabel)
	purgeNoButtons(t, detail, "Edit", "Delete", "Restore")

	warning := h.click(contractOwner, start)
	purgeButton(t, warning, purgeConfirmLabel)
	for _, want := range []string{"cannot", "morgan guest", "#1", "123"} {
		if !strings.Contains(strings.ToLower(warning.text), want) {
			t.Errorf("confirmation missing %q: %q", want, warning.text)
		}
	}
	purgeNoGift(t, detail, warning)
	if reply := h.click(contractOwner, purgeButton(t, warning, "Cancel")); reply.err != nil {
		t.Fatalf("cancel purge: %v", reply.err)
	}
	afterCancel := purgeOnlyExpense(t, h.event(id), key)
	if afterCancel.Deleted || afterCancel.Version() != before.Version() || afterCancel.Amount != before.Amount {
		t.Fatalf("cancel changed the receipt: %+v", afterCancel)
	}

	ownerDetail = purgeButton(t, h.click(contractOwner, "history:"+id), "#1 ·")
	start = purgeButton(t, h.click(contractOwner, ownerDetail), purgeLabel)
	confirm := purgeButton(t, h.click(contractOwner, start), purgeConfirmLabel)
	deleted := h.click(contractOwner, confirm)
	if deleted.err != nil {
		t.Fatalf("confirm purge: %v", deleted.err)
	}
	purgeNoGift(t, deleted)
	purgeNoExpenses(t, h.event(id))

	purgeNoButtons(t, h.click(permUXGuest, guestDetail), "Edit", "Restore", purgeLabel)
	h.click(contractOwner, confirm)
	purgeNoExpenses(t, h.event(id))

	h.reopen()
	purgeNoExpenses(t, h.event(id))
	h.update(id, func(e *domain.Event) error {
		if err := e.Revert(permUXGuest, key, before.Version(), 0, time.Now()); err == nil {
			t.Error("payer could revert a purged receipt after reopening SQLite")
		}
		return nil
	})
	purgeNoExpenses(t, h.event(id))
}

func TestReceiptPurgeAuthorInRussianAfterSoftDelete(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const key = "soft-deleted-receipt"
	now := time.Now()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		if err := e.RecordDraft(permUXGuest, key, purgeDraft("Paid by guest"), now); err != nil {
			return err
		}
		return e.SetDeleted(permUXGuest, key, 0, true, now.Add(time.Second))
	})
	if !purgeOnlyExpense(t, h.event(id), key).Deleted {
		t.Fatal("expected soft-deleted receipt to remain stored")
	}
	detail := purgeButton(t, h.click(permUXGuest, "history:"+id), "#1 ·")
	restore := purgeButton(t, h.click(permUXGuest, detail), "Restore")
	if reply := h.click(permUXGuest, "lang:ru"); reply.err != nil {
		t.Fatalf("switch to Russian: %v", reply.err)
	}
	detail = purgeButton(t, h.click(permUXGuest, "history:"+id), "#1 ·")
	start := purgeButton(t, h.click(permUXGuest, detail), purgeLabelRU)
	confirm := purgeButton(t, h.click(permUXGuest, start), purgeConfirmRU)
	if reply := h.click(permUXGuest, confirm); reply.err != nil {
		t.Fatalf("author confirms purge in Russian: %v", reply.err)
	}
	purgeNoExpenses(t, h.event(id))
	h.click(permUXGuest, restore)
	purgeNoExpenses(t, h.event(id))
}

func TestReceiptPurgeRejectsUnrelatedGuestAndHidesActionForManualExpense(t *testing.T) {
	t.Run("unrelated guest", func(t *testing.T) {
		h := newContractHarness(t)
		id := h.seed()
		const key = "owner-receipt"
		h.update(id, func(e *domain.Event) error {
			if _, err := permUXLinkGuest(e); err != nil {
				return err
			}
			return e.RecordDraft(contractOwner, key, purgeDraft("Paid by owner"), time.Now())
		})
		guestDetail := purgeButton(t, h.click(permUXGuest, "history:"+id), "#1 ·")
		guest := h.click(permUXGuest, guestDetail)
		if guest.err != nil {
			t.Fatalf("guest opens receipt: %v", guest.err)
		}
		purgeNoButtons(t, guest, purgeLabel, "Delete", "Restore")

		ownerDetail := purgeButton(t, h.click(contractOwner, "history:"+id), "#1 ·")
		start := purgeButton(t, h.click(contractOwner, ownerDetail), purgeLabel)
		confirm := purgeButton(t, h.click(contractOwner, start), purgeConfirmLabel)
		h.click(permUXGuest, confirm)
		if exp := purgeOnlyExpense(t, h.event(id), key); exp.Deleted || exp.Version() != 0 {
			t.Fatalf("guest's use of the owner's confirmation changed the receipt: %+v", exp)
		}
	})

	t.Run("manual expense", func(t *testing.T) {
		h := newContractHarness(t)
		id := h.seed()
		h.update(id, func(e *domain.Event) error {
			return e.Record(contractOwner, "manual-expense", 12300, "Manual entry", nil)
		})
		detail := purgeButton(t, h.click(contractOwner, "history:"+id), "#1 ·")
		reply := h.click(contractOwner, detail)
		purgeButton(t, reply, "Delete")
		purgeNoButtons(t, reply, purgeLabel)
	})
}

func TestReceiptPurgeRejectsConfirmationAfterPayerRevision(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const key = "edited-receipt"
	now := time.Now()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		return e.RecordDraft(permUXGuest, key, purgeDraft("Before revision"), now)
	})
	detail := purgeButton(t, h.click(contractOwner, "history:"+id), "#1 ·")
	start := purgeButton(t, h.click(contractOwner, detail), purgeLabel)
	confirm := purgeButton(t, h.click(contractOwner, start), purgeConfirmLabel)

	const revised = "Payer revised the receipt"
	h.update(id, func(e *domain.Event) error {
		return e.Revise(permUXGuest, key, 0, purgeDraft(revised), now.Add(time.Second))
	})
	h.click(contractOwner, confirm)
	exp := purgeOnlyExpense(t, h.event(id), key)
	if exp.Deleted || exp.Version() != 1 || exp.Draft().Comment != revised {
		t.Fatalf("stale confirmation changed the revised receipt: %+v", exp)
	}
}

func TestReceiptPurgeOldHistoryButtonCannotOpenShiftedReceipt(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	now := time.Now()
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		if err := e.RecordDraft(permUXGuest, "first", purgeDraft("First receipt"), now.Add(-time.Second)); err != nil {
			return err
		}
		return e.RecordDraft(permUXGuest, "second", purgeDraft("Second receipt"), now)
	})
	ownerHistory := h.click(contractOwner, "history:"+id)
	stale := purgeButton(t, ownerHistory, "#1 ·")
	purgeButton(t, ownerHistory, "#2 ·")

	guestDetail := purgeButton(t, h.click(permUXGuest, "history:"+id), "#1 ·")
	start := purgeButton(t, h.click(permUXGuest, guestDetail), purgeLabel)
	confirm := purgeButton(t, h.click(permUXGuest, start), purgeConfirmLabel)
	if reply := h.click(permUXGuest, confirm); reply.err != nil {
		t.Fatalf("guest confirms purge: %v", reply.err)
	}
	remaining := h.event(id).Expenses
	if len(remaining) != 1 {
		t.Fatalf("want one receipt after guest purge, got %d", len(remaining))
	}

	staleReply := h.click(contractOwner, stale)
	purgeNoButtons(t, staleReply, purgeLabel, purgeConfirmLabel)
	if exp := purgeOnlyExpense(t, h.event(id), remaining[0].Key); exp.Deleted || exp.Version() != remaining[0].Version() {
		t.Fatalf("old #1 button changed the surviving receipt: %+v", exp)
	}
}

func purgeDraft(comment string) domain.ExpenseDraft {
	return domain.ExpenseDraft{
		Comment: comment,
		Amount:  12300,
		Lines: []domain.ReceiptLine{
			{Item: domain.Item{Name: "Lunch", Amount: 12300, Quantity: 1}, Kept: 1},
			{Item: domain.Item{Name: "Gift", Amount: 7700, Quantity: 1}, Kept: 0},
		},
	}
}

func purgeButton(t *testing.T, reply contractReply, label string) string {
	t.Helper()
	if reply.err != nil {
		t.Fatalf("get %q button: %v", label, reply.err)
	}
	return savedUXButton(t, reply, label, true)
}

func purgeNoButtons(t *testing.T, reply contractReply, labels ...string) {
	t.Helper()
	for _, button := range reply.buttons {
		for _, label := range labels {
			if button.Text == label {
				t.Errorf("unexpected %q button in %q", label, reply.text)
			}
		}
	}
}

func purgeNoGift(t *testing.T, replies ...contractReply) {
	t.Helper()
	for _, reply := range replies {
		if strings.Contains(strings.ToLower(reply.text), "gift") {
			t.Errorf("excluded receipt line disclosed: %q", reply.text)
		}
	}
}

func purgeOnlyExpense(t *testing.T, e *domain.Event, key string) domain.Expense {
	t.Helper()
	if len(e.Expenses) != 1 || e.Expenses[0].Key != key {
		t.Fatalf("want exactly one expense with key %q, got %+v", key, e.Expenses)
	}
	return e.Expenses[0]
}

func purgeNoExpenses(t *testing.T, e *domain.Event) {
	t.Helper()
	if len(e.Expenses) != 0 {
		t.Fatalf("purged receipt is still stored: %+v", e.Expenses)
	}
}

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

func TestPurgeConfirmationButtonStyles(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{{Name: "Jam", Amount: 1099, Quantity: 1}}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("sample")
	h.click(contractOwner, savedUXButton(t, d, "Save", true))
	list := h.click(contractOwner, "history:"+id)
	detail := h.click(contractOwner, savedUXButton(t, list, "#1", false))
	confirm := h.click(contractOwner, savedUXButton(t, detail, "Delete permanently", true))

	const yesText = "Yes, delete forever"
	const cancelText = "Cancel"
	buttons := make(map[string]map[string]string)
	for _, button := range confirm.buttons {
		if button.Text != yesText && button.Text != cancelText {
			continue
		}
		data, err := json.Marshal(button)
		if err != nil {
			t.Fatalf("marshal %q button: %v", button.Text, err)
		}
		var fields map[string]string
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatalf("unmarshal %q button: %v", button.Text, err)
		}
		buttons[button.Text] = fields
	}

	yes, ok := buttons[yesText]
	if !ok {
		t.Fatalf("missing %q button", yesText)
	}
	if yes["style"] != "danger" || yes["callback_data"] == "" {
		t.Errorf("%q button must serialize with style danger and nonempty callback_data; got %v", yesText, yes)
	}
	cancel, ok := buttons[cancelText]
	if !ok {
		t.Fatalf("missing %q button", cancelText)
	}
	if style, present := cancel["style"]; present {
		t.Errorf("%q button must omit style; got %q", cancelText, style)
	}
}
