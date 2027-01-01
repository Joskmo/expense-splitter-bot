package telegram_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

var revUXFirstExpense = regexp.MustCompile(`^#1\b`)

func revUXFind(r contractReply, label string) string {
	for _, b := range r.buttons {
		text := strings.TrimSpace(b.Text)
		if strings.EqualFold(text, label) || (label == "#1" && revUXFirstExpense.MatchString(text)) {
			return b.Data
		}
	}
	return ""
}

func revUXOK(t *testing.T, r contractReply) contractReply {
	t.Helper()
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, b := range r.buttons {
		if len(b.Data) > 64 {
			t.Fatalf("callback for %q exceeds 64 bytes: %q", b.Text, b.Data)
		}
	}
	return r
}

func revUXButton(t *testing.T, r contractReply, label string) string {
	t.Helper()
	if data := revUXFind(revUXOK(t, r), label); data != "" {
		return data
	}
	t.Fatalf("no %q button: %+v", label, r.buttons)
	return ""
}

func revUXContains(t *testing.T, text string, parts ...string) {
	t.Helper()
	text = strings.ToLower(strings.ReplaceAll(text, ",", "."))
	for _, part := range parts {
		if !strings.Contains(text, strings.ToLower(part)) {
			t.Errorf("reply lacks %q: %q", part, text)
		}
	}
}

func revUXExpense(t *testing.T, e *domain.Event) domain.Expense {
	t.Helper()
	if len(e.Expenses) != 1 {
		t.Fatalf("got %d expense records, want 1", len(e.Expenses))
	}
	return e.Expenses[0]
}

func revUXSameExpense(t *testing.T, e *domain.Event, want domain.Expense) {
	t.Helper()
	if got := revUXExpense(t, e); !reflect.DeepEqual(got, want) {
		t.Fatalf("expense changed unexpectedly:\n got %+v\nwant %+v", got, want)
	}
}

func revUXBalances(t *testing.T, e *domain.Event, payer, guest int, amount int64) {
	t.Helper()
	b := e.Balances()
	half := amount / 2
	if p := b[payer]; (p != half && p != -half) || b[guest] != -p {
		t.Fatalf("balances = %v, want opposite balances of magnitude %d for seats %d and %d", b, half, payer, guest)
	}
}

func revUXAuditTime(t *testing.T, text string, at time.Time) {
	t.Helper()
	if at.IsZero() {
		t.Fatal("audit entry has no timestamp")
	}
	utc := at.UTC()
	for _, layout := range []string{"2006-01-02", "02.01.2006", "02/01/2006", "01/02/2006", "2 Jan 2006", "Jan 2, 2006"} {
		if strings.Contains(text, utc.Format(layout)) &&
			(strings.Contains(text, utc.Format("15:04")) || strings.Contains(text, utc.Format("3:04 PM"))) {
			return
		}
	}
	t.Errorf("audit does not show UTC timestamp %s: %q", utc.Format(time.RFC3339), text)
}

func TestRevUXManualEditPersistsAndCanBeReverted(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	guestUID := contractOwner + 1
	var guest int
	h.update(id, func(e *domain.Event) error {
		var err error
		guest, err = e.Add(contractOwner, "Morgan Guest", 0)
		if err != nil {
			return err
		}
		now := time.Now()
		token, err := e.Issue(contractOwner, guest, now)
		if err != nil {
			return err
		}
		return e.Claim(guestUID, token, now)
	})

	revUXOK(t, h.click(contractOwner, "spend:"+id))
	revUXOK(t, h.text(contractOwner, "10.50 orchard snacks"))
	original := revUXExpense(t, h.event(id))
	revUXBalances(t, h.event(id), original.Payer, guest, 1050)

	list := h.click(contractOwner, "history:"+id)
	detail := h.click(contractOwner, revUXButton(t, list, "#1"))
	revUXContains(t, revUXOK(t, detail).text, "10.50", "orchard snacks", "Quinn Owner")
	draft := h.click(contractOwner, revUXButton(t, detail, "Edit"))
	revUXOK(t, h.click(contractOwner, revUXButton(t, draft, "Amount")))
	draft = h.text(contractOwner, "24.86")
	revUXOK(t, h.click(contractOwner, revUXButton(t, draft, "Comment")))
	draft = h.text(contractOwner, "train snacks")
	save := revUXButton(t, draft, "Save")
	revUXSameExpense(t, h.event(id), original)
	preview := h.click(contractOwner, save)
	confirm := revUXButton(t, preview, "Confirm")
	revUXContains(t, preview.text, "10.50", "24.86", "orchard snacks", "train snacks")
	revUXSameExpense(t, h.event(id), original)
	revUXOK(t, h.click(contractOwner, confirm))

	edited := revUXExpense(t, h.event(id))
	if edited.Key != original.Key || edited.Payer != original.Payer || edited.Amount != 2486 || edited.Comment != "train snacks" || edited.Version() != 1 {
		t.Fatalf("unexpected saved revision: %+v", edited)
	}
	change := edited.Changes[0]
	if change.Kind != "edit" || change.Actor != original.Payer || change.Before.Amount != original.Amount || change.Before.Comment != original.Comment || change.AfterAmount != edited.Amount {
		t.Fatalf("unexpected edit audit entry: %+v", change)
	}
	for _, data := range []string{save, confirm} {
		replay := h.click(contractOwner, data)
		if revUXFind(replay, "Save") != "" || revUXFind(replay, "Confirm") != "" {
			t.Errorf("a completed callback reopened a draft: %+v", replay.buttons)
		}
		revUXSameExpense(t, h.event(id), edited)
	}

	h.reopen()
	revUXSameExpense(t, h.event(id), edited)
	revUXBalances(t, h.event(id), original.Payer, guest, 2486)
	guestList := h.click(guestUID, "history:"+id)
	guestDetail := h.click(guestUID, revUXButton(t, guestList, "#1"))
	revUXContains(t, revUXOK(t, guestDetail).text, "24.86", "train snacks", "Quinn Owner")
	for _, label := range []string{"Edit", "Delete", "Restore"} {
		if revUXFind(guestDetail, label) != "" {
			t.Errorf("guest was offered %s for the payer's expense", label)
		}
	}
	guestChanges := h.click(guestUID, revUXButton(t, guestDetail, "Changes"))
	revUXContains(t, revUXOK(t, guestChanges).text, "10.50", "24.86", "Quinn Owner")
	revUXAuditTime(t, guestChanges.text, change.At)

	list = h.click(contractOwner, "history:"+id)
	detail = h.click(contractOwner, revUXButton(t, list, "#1"))
	changes := revUXOK(t, h.click(contractOwner, revUXButton(t, detail, "Changes")))
	var revert string
	for _, b := range changes.buttons {
		if strings.Contains(strings.ToLower(b.Text), "revert") {
			revert = b.Data
			break
		}
	}
	if revert == "" {
		t.Fatalf("no Revert action: %+v", changes.buttons)
	}
	preview = h.click(contractOwner, revert)
	confirm = revUXButton(t, preview, "Confirm")
	revUXSameExpense(t, h.event(id), edited)
	revUXOK(t, h.click(contractOwner, confirm))
	rolledBack := revUXExpense(t, h.event(id))
	if rolledBack.Key != original.Key || rolledBack.Amount != original.Amount || rolledBack.Comment != original.Comment || rolledBack.Version() != 2 || rolledBack.Changes[1].Kind != "revert" || !reflect.DeepEqual(rolledBack.Changes[0], edited.Changes[0]) {
		t.Fatalf("revert did not restore the original or preserve the edit: %+v", rolledBack)
	}
	revUXBalances(t, h.event(id), original.Payer, guest, 1050)
}

func TestRevUXManualEditRejectsInvalidCancelledAndStaleDrafts(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	revUXOK(t, h.click(contractOwner, "spend:"+id))
	revUXOK(t, h.text(contractOwner, "10.50 orchard snacks"))
	original := revUXExpense(t, h.event(id))

	amountField := func() {
		t.Helper()
		list := h.click(contractOwner, "history:"+id)
		detail := h.click(contractOwner, revUXButton(t, list, "#1"))
		draft := h.click(contractOwner, revUXButton(t, detail, "Edit"))
		revUXOK(t, h.click(contractOwner, revUXButton(t, draft, "Amount")))
	}
	amountField()
	invalid := h.text(contractOwner, "not an amount")
	if save := revUXFind(invalid, "Save"); save != "" {
		invalid = h.click(contractOwner, save)
	}
	if confirm := revUXFind(invalid, "Confirm"); confirm != "" {
		h.click(contractOwner, confirm)
	}
	revUXSameExpense(t, h.event(id), original)

	amountField()
	draft := h.text(contractOwner, "29.78")
	save := revUXButton(t, draft, "Save")
	preview := h.click(contractOwner, save)
	confirm := revUXButton(t, preview, "Confirm")
	revUXOK(t, h.click(contractOwner, revUXButton(t, preview, "Cancel")))
	for _, data := range []string{save, confirm} {
		replay := h.click(contractOwner, data)
		if revUXFind(replay, "Save") != "" || revUXFind(replay, "Confirm") != "" {
			t.Errorf("a cancelled callback reopened a draft: %+v", replay.buttons)
		}
		revUXSameExpense(t, h.event(id), original)
	}

	amountField()
	draft = h.text(contractOwner, "36.12")
	preview = h.click(contractOwner, revUXButton(t, draft, "Save"))
	confirm = revUXButton(t, preview, "Confirm")
	h.update(id, func(e *domain.Event) error {
		return e.Revise(contractOwner, original.Key, original.Version(), domain.ExpenseDraft{
			Amount: 1854, Comment: "concurrent edit",
		}, time.Now())
	})
	newer := revUXExpense(t, h.event(id))
	if newer.Amount != 1854 || newer.Version() != 1 {
		t.Fatalf("concurrent edit not persisted: %+v", newer)
	}
	h.click(contractOwner, confirm)
	revUXSameExpense(t, h.event(id), newer)
}

var revUXOneExpense = regexp.MustCompile(`(?i)\b(?:expenses?\s*[:(]\s*1\b|1\s+expenses?\b)`)

func revUXDashboardCountsExpense(r contractReply) bool {
	visible := strings.ReplaceAll(r.text, ",", ".")
	return strings.Contains(visible, "10.50") || revUXOneExpense.MatchString(visible)
}

func TestRevUXManualDeleteIsSoftAndRestoreReturnsToDashboard(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	revUXOK(t, h.click(contractOwner, "spend:"+id))
	revUXOK(t, h.text(contractOwner, "10.50 orchard snacks"))
	original := revUXExpense(t, h.event(id))
	list := revUXOK(t, h.click(contractOwner, "history:"+id))
	dashboard := revUXFind(list, "Dashboard")
	if dashboard == "" {
		for _, b := range list.buttons {
			label := strings.ToLower(b.Text)
			if strings.Contains(label, "back") || strings.Contains(label, "dashboard") {
				dashboard = b.Data
				break
			}
		}
	}
	if dashboard == "" {
		t.Fatalf("no dashboard navigation in history: %+v", list.buttons)
	}
	if r := revUXOK(t, h.click(contractOwner, dashboard)); !revUXDashboardCountsExpense(r) {
		t.Fatalf("dashboard does not count the live expense: %q", r.text)
	}

	list = h.click(contractOwner, "history:"+id)
	detail := h.click(contractOwner, revUXButton(t, list, "#1"))
	preview := h.click(contractOwner, revUXButton(t, detail, "Delete"))
	revUXButton(t, preview, "Confirm")
	revUXSameExpense(t, h.event(id), original)
	revUXOK(t, h.click(contractOwner, revUXButton(t, preview, "Cancel")))
	revUXSameExpense(t, h.event(id), original)

	list = h.click(contractOwner, "history:"+id)
	detail = h.click(contractOwner, revUXButton(t, list, "#1"))
	preview = h.click(contractOwner, revUXButton(t, detail, "Delete"))
	revUXOK(t, h.click(contractOwner, revUXButton(t, preview, "Confirm")))
	deleted := revUXExpense(t, h.event(id))
	if !deleted.Deleted || deleted.Key != original.Key || deleted.Amount != original.Amount || deleted.Comment != original.Comment || deleted.Version() != 1 || deleted.Changes[0].Kind != "delete" {
		t.Fatalf("unexpected soft-deleted expense: %+v", deleted)
	}
	if r := revUXOK(t, h.click(contractOwner, dashboard)); revUXDashboardCountsExpense(r) {
		t.Errorf("dashboard still counts the deleted expense: %q", r.text)
	}
	list = h.click(contractOwner, "history:"+id)
	detail = revUXOK(t, h.click(contractOwner, revUXButton(t, list, "#1")))
	if revUXFind(detail, "Edit") != "" || revUXFind(detail, "Delete") != "" {
		t.Errorf("deleted detail offers Edit or Delete: %+v", detail.buttons)
	}
	preview = h.click(contractOwner, revUXButton(t, detail, "Restore"))
	confirm := revUXButton(t, preview, "Confirm")
	revUXSameExpense(t, h.event(id), deleted)
	revUXOK(t, h.click(contractOwner, confirm))
	restored := revUXExpense(t, h.event(id))
	if restored.Deleted || restored.Key != original.Key || restored.Amount != original.Amount || restored.Comment != original.Comment || restored.Version() != 2 || restored.Changes[1].Kind != "restore" {
		t.Fatalf("unexpected restored expense: %+v", restored)
	}
	if r := revUXOK(t, h.click(contractOwner, dashboard)); !revUXDashboardCountsExpense(r) {
		t.Errorf("dashboard does not count the restored expense: %q", r.text)
	}
}

func TestRevUXManualRevisionInRussian(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	revUXOK(t, h.click(contractOwner, "spend:"+id))
	revUXOK(t, h.text(contractOwner, "10.50 orchard snacks"))
	revUXOK(t, h.click(contractOwner, "lang:ru"))
	list := h.click(contractOwner, "history:"+id)
	detail := h.click(contractOwner, revUXButton(t, list, "#1"))
	revUXButton(t, detail, "Удалить")
	revUXButton(t, detail, "Изменения")
	draft := h.click(contractOwner, revUXButton(t, detail, "Изменить"))
	revUXButton(t, draft, "Сумма")
	revUXOK(t, h.click(contractOwner, revUXButton(t, draft, "Комментарий")))
	draft = h.text(contractOwner, "Перекус в поезде")
	preview := h.click(contractOwner, revUXButton(t, draft, "Сохранить"))
	revUXOK(t, h.click(contractOwner, revUXButton(t, preview, "Подтвердить")))
	if got := revUXExpense(t, h.event(id)); got.Amount != 1050 || got.Comment != "Перекус в поезде" || got.Version() != 1 {
		t.Fatalf("Russian edit was not saved: %+v", got)
	}

	list = h.click(contractOwner, "history:"+id)
	detail = h.click(contractOwner, revUXButton(t, list, "#1"))
	preview = h.click(contractOwner, revUXButton(t, detail, "Удалить"))
	revUXOK(t, h.click(contractOwner, revUXButton(t, preview, "Подтвердить")))
	list = h.click(contractOwner, "history:"+id)
	detail = h.click(contractOwner, revUXButton(t, list, "#1"))
	preview = h.click(contractOwner, revUXButton(t, detail, "Восстановить"))
	revUXOK(t, h.click(contractOwner, revUXButton(t, preview, "Подтвердить")))
	if got := revUXExpense(t, h.event(id)); got.Deleted || got.Version() != 3 {
		t.Fatalf("Russian restore was not saved: %+v", got)
	}
}
