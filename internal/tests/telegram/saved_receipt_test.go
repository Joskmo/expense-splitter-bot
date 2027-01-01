package telegram_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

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
