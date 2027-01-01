package telegram_test

import (
	"fmt"
	"reflect"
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

func TestSavedReceiptRevisionUsesOriginalRowsAfterReopen(t *testing.T) {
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
	unchanged := func(want domain.Expense) {
		t.Helper()
		e := h.event(id)
		if len(e.Expenses) != 1 || !reflect.DeepEqual(e.Expenses[0], want) {
			t.Fatalf("expense changed without confirmation: %+v", e.Expenses)
		}
	}

	coffee := domain.Item{Name: "Coffee", Amount: 6006, Quantity: 6}
	gift := domain.Item{Name: "Gift", Amount: 2533, Quantity: 1}
	h.scan.items = []domain.Item{coffee, gift}
	savedUXOK(t, h.click(contractOwner, "scan:"+id))
	draft := tap(tap(h.photo("receipt"), "Gift"), "−")
	savedUXOK(t, tap(draft, "Save"))
	initial := savedUXExpense(t, h.event(id), 5005, 0,
		savedUXRow{coffee, 5, 5005}, savedUXRow{gift, 0, 0})
	if !reflect.DeepEqual(h.wire.downloads, []string{"receipt"}) {
		t.Fatalf("initial downloads = %q; want [\"receipt\"]", h.wire.downloads)
	}
	if !reflect.DeepEqual(h.scan.photos, []string{"receipt bytes"}) {
		t.Fatalf("initial recognition calls = %q; want [\"receipt bytes\"]", h.scan.photos)
	}

	h.reopen()
	photosBeforeEdit := len(h.scan.photos)
	draft = tap(tap(edit(), "Gift"), "+")
	savedUXOK(t, tap(tap(tap(draft, "Edit"), "Coffee"), "Name"))
	draft = h.text(contractOwner, "Dark roast")
	savedUXOK(t, tap(tap(tap(draft, "Edit"), "Dark roast"), "Line total"))
	review := tap(h.text(contractOwner, "72.61"), "Save")
	amounts := strings.ReplaceAll(review.text, ",", ".")
	if !strings.Contains(amounts, "50.05") || !strings.Contains(amounts, "97.94") {
		t.Fatalf("review must show old and new totals: %q", review.text)
	}
	unchanged(initial)
	savedUXOK(t, tap(review, "Confirm"))

	roast := domain.Item{Name: "Dark roast", Amount: 7261, Quantity: 6}
	revised := savedUXExpense(t, h.event(id), 9794, 1,
		savedUXRow{roast, 6, 7261}, savedUXRow{gift, 1, 2533})
	if revised.Key != initial.Key {
		t.Fatalf("revision changed expense key from %q to %q", initial.Key, revised.Key)
	}

	review = tap(tap(edit(), "Gift"), "Save")
	savedUXOK(t, tap(review, "Cancel"))
	unchanged(revised)

	draft = edit()
	for range roast.Quantity {
		draft = tap(draft, "−")
	}
	savedUXOK(t, tap(tap(draft, "Save"), "Confirm"))
	excluded := savedUXExpense(t, h.event(id), 2533, 2,
		savedUXRow{roast, 0, 0}, savedUXRow{gift, 1, 2533})

	// Removing the last included row must not persist, even if a save action is offered.
	draft = tap(edit(), "Gift")
	if draft.err == nil {
		if data := savedUXButton(t, draft, "Save", false); data != "" {
			review = h.click(contractOwner, data)
			if review.err == nil {
				if data := savedUXButton(t, review, "Confirm", false); data != "" {
					h.click(contractOwner, data)
				}
			}
		}
	}
	unchanged(excluded)
	if got := len(h.scan.photos); got != photosBeforeEdit {
		t.Fatalf("editing called recognition: photo count changed from %d to %d", photosBeforeEdit, got)
	}
}

type savedUXRow struct {
	item    domain.Item
	kept    int
	portion int64
}

func savedUXExpense(t *testing.T, e *domain.Event, total int64, version int, rows ...savedUXRow) domain.Expense {
	t.Helper()
	if len(e.Expenses) != 1 {
		t.Fatalf("expense count = %d; want 1", len(e.Expenses))
	}
	x := e.Expenses[0]
	if x.Deleted || x.Amount != total || x.Version() != version || len(x.Lines) != len(rows) {
		t.Fatalf("expense = %+v; want live total %d, version %d and %d full rows", x, total, version, len(rows))
	}
	included := 0
	for i, want := range rows {
		line := x.Lines[i]
		if line.Item.Name != want.item.Name || line.Item.Amount != want.item.Amount ||
			line.Item.Units() != want.item.Units() || line.Kept != want.kept {
			t.Fatalf("saved line %d = %+v; want %+v kept=%d", i, line, want.item, want.kept)
		}
		if want.kept == 0 {
			continue
		}
		if included >= len(x.Items) {
			t.Fatalf("missing included item %q in %+v", want.item.Name, x.Items)
		}
		item := x.Items[included]
		if item.Name != want.item.Name || item.Amount != want.portion || item.Units() != want.kept {
			t.Fatalf("included item = %+v; want %q, total %d and %d units", item, want.item.Name, want.portion, want.kept)
		}
		included++
	}
	if len(x.Items) != included {
		t.Fatalf("unexpected included items: %+v", x.Items[included:])
	}
	return x
}

func savedUXOK(t *testing.T, r contractReply) {
	t.Helper()
	if r.err != nil {
		t.Fatalf("unexpected reply error: %v", r.err)
	}
	for _, b := range r.buttons {
		if len(b.Data) > 64 {
			t.Fatalf("callback for %q is %d bytes; want at most 64", b.Text, len(b.Data))
		}
	}
}

func savedUXButton(t *testing.T, r contractReply, label string, required bool) string {
	t.Helper()
	savedUXOK(t, r)
	var matches []string
	for _, b := range r.buttons {
		text := strings.TrimSpace(b.Text)
		if strings.EqualFold(text, label) {
			return b.Data
		}
		if label == "#1" {
			if revUXFirstExpense.MatchString(text) {
				matches = append(matches, b.Data)
			}
		} else if strings.Contains(strings.ToLower(b.Text), strings.ToLower(label)) {
			matches = append(matches, b.Data)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	if required || len(matches) > 1 {
		t.Fatalf("need one button matching %q; got %d partial matches in %+v", label, len(matches), r.buttons)
	}
	return ""
}
