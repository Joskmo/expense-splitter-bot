package telegram_test

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const permUXGuest int64 = 20

func permUXLinkGuest(e *domain.Event) (int, error) {
	seat, err := e.Add(contractOwner, "Morgan Guest", 0)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	token, err := e.Issue(contractOwner, seat, now)
	if err != nil {
		return 0, err
	}
	return seat, e.Claim(permUXGuest, token, now)
}

func permUXMatches(label, want string) bool {
	if want == "Revert" {
		return strings.Contains(strings.ToLower(label), "revert")
	}
	if want == "#1" {
		return revUXFirstExpense.MatchString(strings.TrimSpace(label))
	}
	return strings.EqualFold(strings.TrimSpace(label), want)
}

func permUXButton(t *testing.T, reply contractReply, label string) string {
	t.Helper()
	if reply.err != nil {
		t.Fatalf("looking for %q: %v", label, reply.err)
	}
	for _, button := range reply.buttons {
		if permUXMatches(button.Text, label) {
			if n := len(button.Data); n == 0 || n > 64 {
				t.Fatalf("button %q has invalid callback length %d", button.Text, n)
			}
			return button.Data
		}
	}
	t.Fatalf("missing button %q in %v", label, reply.buttons)
	return ""
}

func permUXNoButtons(t *testing.T, reply contractReply, labels ...string) {
	t.Helper()
	for _, button := range reply.buttons {
		for _, label := range labels {
			if permUXMatches(button.Text, label) {
				t.Errorf("unexpected button %q", button.Text)
			}
		}
	}
}

func permUXUnchanged(t *testing.T, before, after []domain.Expense) {
	t.Helper()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("rejected callback changed stored expenses: before=%+v after=%+v", before, after)
	}
}

func permUXNoGift(t *testing.T, reply contractReply) {
	t.Helper()
	if strings.Contains(strings.ToLower(reply.text), "gift") {
		t.Error("excluded Gift leaked in the response")
	}
	for _, button := range reply.buttons {
		if strings.Contains(strings.ToLower(button.Text), "gift") {
			t.Error("excluded Gift leaked in a button label")
		}
	}
}

func TestExpenseRevisionParticipantCannotAccessReceiptDraftOrUsePayerCallbacks(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const key = "permission-receipt"
	h.update(id, func(e *domain.Event) error {
		if _, err := permUXLinkGuest(e); err != nil {
			return err
		}
		now := time.Date(2026, 8, 12, 9, 10, 11, 0, time.UTC)
		draft := domain.ExpenseDraft{Amount: 300, Comment: "Market", Lines: []domain.ReceiptLine{
			{Item: domain.Item{Name: "Oolong", Amount: 3700, Quantity: 37}, Kept: 3},
			{Item: domain.Item{Name: "Gift", Amount: 999, Quantity: 1}, Kept: 0},
		}}
		if err := e.RecordDraft(contractOwner, key, draft, now); err != nil {
			return err
		}
		draft = e.Expenses[0].Draft()
		draft.Amount, draft.Lines[0].Kept = 200, 2
		return e.Revise(contractOwner, key, 0, draft, now.Add(time.Second))
	})

	guestDetailData := permUXButton(t, h.click(permUXGuest, "history:"+id), "#1")
	guestDetail := h.click(permUXGuest, guestDetailData)
	guestChangesData := permUXButton(t, guestDetail, "Changes")
	if !strings.Contains(strings.ToLower(guestDetail.text), "oolong") {
		t.Fatal("participant cannot see the included receipt item")
	}
	for _, number := range strings.FieldsFunc(guestDetail.text, func(r rune) bool { return !unicode.IsDigit(r) }) {
		if number == "37" {
			t.Error("receipt detail leaked the original quantity or full line total")
		}
	}
	permUXNoGift(t, guestDetail)
	permUXNoButtons(t, guestDetail, "Edit", "Delete", "Restore", "Revert")
	guestChanges := h.click(permUXGuest, guestChangesData)
	if guestChanges.err != nil {
		t.Fatalf("participant could not open changes: %v", guestChanges.err)
	}
	permUXNoGift(t, guestChanges)
	permUXNoButtons(t, guestChanges, "Edit", "Delete", "Restore", "Revert")

	ownerAction := func(label string) string {
		t.Helper()
		list := h.click(contractOwner, "history:"+id)
		reply := h.click(contractOwner, permUXButton(t, list, "#1"))
		if label == "Revert" {
			reply = h.click(contractOwner, permUXButton(t, reply, "Changes"))
		}
		return permUXButton(t, reply, label)
	}
	before := h.event(id).Expenses
	for _, label := range []string{"Edit", "Delete", "Revert"} {
		reply := h.click(permUXGuest, ownerAction(label))
		permUXNoGift(t, reply)
		permUXNoButtons(t, reply, "Edit", "Delete", "Restore", "Revert", "Save", "Confirm")
		permUXUnchanged(t, before, h.event(id).Expenses)
		if label != "Edit" {
			confirm := permUXButton(t, h.click(contractOwner, ownerAction(label)), "Confirm")
			permUXUnchanged(t, before, h.event(id).Expenses)
			h.click(permUXGuest, confirm)
			permUXUnchanged(t, before, h.event(id).Expenses)
		}
	}

	h.update(id, func(e *domain.Event) error {
		return e.SetDeleted(contractOwner, key, e.Expenses[0].Version(), true, time.Now().UTC())
	})
	guestDetail = h.click(permUXGuest, permUXButton(t, h.click(permUXGuest, "history:"+id), "#1"))
	guestChanges = h.click(permUXGuest, permUXButton(t, guestDetail, "Changes"))
	permUXNoGift(t, guestDetail)
	permUXNoGift(t, guestChanges)
	permUXNoButtons(t, guestDetail, "Edit", "Delete", "Restore", "Revert")
	permUXNoButtons(t, guestChanges, "Edit", "Delete", "Restore", "Revert")
	before = h.event(id).Expenses
	reply := h.click(permUXGuest, ownerAction("Restore"))
	permUXNoGift(t, reply)
	permUXNoButtons(t, reply, "Restore", "Save", "Confirm")
	permUXUnchanged(t, before, h.event(id).Expenses)
	confirm := permUXButton(t, h.click(contractOwner, ownerAction("Restore")), "Confirm")
	permUXUnchanged(t, before, h.event(id).Expenses)
	h.click(permUXGuest, confirm)
	permUXUnchanged(t, before, h.event(id).Expenses)

	confirm = permUXButton(t, h.click(contractOwner, ownerAction("Restore")), "Confirm")
	if reply := h.click(contractOwner, confirm); reply.err != nil {
		t.Fatalf("payer could not confirm restore: %v", reply.err)
	}
	if got := revUXExpense(t, h.event(id)); got.Key != key || got.Deleted || got.Version() != before[0].Version()+1 {
		t.Fatalf("payer confirmation did not restore the expense: %+v", got)
	}
}

func TestExpenseRevisionEventOwnerCannotEditParticipantsExpense(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.update(id, func(e *domain.Event) error {
		_, err := permUXLinkGuest(e)
		return err
	})
	h.click(permUXGuest, "spend:"+id)
	if reply := h.text(permUXGuest, "10.50 guest lunch"); reply.err != nil {
		t.Fatalf("recording participant expense: %v", reply.err)
	}
	guestDetail := h.click(permUXGuest, permUXButton(t, h.click(permUXGuest, "history:"+id), "#1"))
	edit := permUXButton(t, guestDetail, "Edit")
	ownerDetail := h.click(contractOwner, permUXButton(t, h.click(contractOwner, "history:"+id), "#1"))
	if ownerDetail.err != nil || !strings.Contains(strings.ToLower(ownerDetail.text), "guest lunch") {
		t.Fatalf("owner did not see the participant's expense: %v", ownerDetail.err)
	}
	permUXNoButtons(t, ownerDetail, "Edit", "Delete", "Restore", "Revert")
	before := h.event(id).Expenses
	reply := h.click(contractOwner, edit)
	permUXNoButtons(t, reply, "Amount", "Comment", "Save", "Confirm")
	permUXUnchanged(t, before, h.event(id).Expenses)
}

func TestExpenseRevisionConfirmationRejectsStaleVersionAndInactivePayer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*domain.Event, int) error
	}{
		{"version changed in another transaction", func(e *domain.Event, _ int) error {
			x := e.Expenses[0]
			draft := x.Draft()
			draft.Comment = "External revision"
			return e.Revise(permUXGuest, x.Key, x.Version(), draft, time.Now().UTC())
		}},
		{"payer kicked after preview", func(e *domain.Event, seat int) error {
			return e.Kick(contractOwner, seat)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			var guestSeat int
			h.update(id, func(e *domain.Event) error {
				var err error
				guestSeat, err = permUXLinkGuest(e)
				return err
			})
			h.click(permUXGuest, "spend:"+id)
			if reply := h.text(permUXGuest, "10.50 guest lunch"); reply.err != nil {
				t.Fatalf("recording participant expense: %v", reply.err)
			}
			beforePreview := h.event(id).Expenses
			detail := h.click(permUXGuest, permUXButton(t, h.click(permUXGuest, "history:"+id), "#1"))
			edit := h.click(permUXGuest, permUXButton(t, detail, "Edit"))
			h.click(permUXGuest, permUXButton(t, edit, "Comment"))
			draft := h.text(permUXGuest, "Uncommitted proposal")
			save := permUXButton(t, draft, "Save")
			preview := h.click(permUXGuest, save)
			confirm := permUXButton(t, preview, "Confirm")
			permUXUnchanged(t, beforePreview, h.event(id).Expenses)

			h.update(id, func(e *domain.Event) error { return tc.change(e, guestSeat) })
			beforeConfirm := h.event(id).Expenses
			for _, data := range []string{confirm, save, confirm} {
				reply := h.click(permUXGuest, data)
				permUXNoButtons(t, reply, "Save", "Confirm")
				permUXUnchanged(t, beforeConfirm, h.event(id).Expenses)
			}
		})
	}
}
