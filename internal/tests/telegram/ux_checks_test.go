package telegram_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

var receiptUXItems = []domain.Item{
	{Name: "Olives", Amount: 1000},
	{Name: "Crackers", Amount: 1100},
	{Name: "Lemonade", Amount: 1200},
	{Name: "Apples", Amount: 1300},
	{Name: "Hummus", Amount: 1400},
	{Name: "Focaccia", Amount: 1500},
	{Name: "Cherries", Amount: 1600},
	{Name: "Sorbet", Amount: 1700},
}

func TestReceiptSelectionPaginatesAndRestoresItems(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = append([]domain.Item(nil), receiptUXItems...)
	h.click(contractOwner, "scan:"+id)
	first := h.photo("file")
	receiptUXCheckPage(t, first, 1, 1, 5)
	receiptUXCheckAmounts(t, first, "108.00")
	receiptUXCheckRestore(t, first, false)

	first = h.click(contractOwner, receiptUXItem(t, first, 2, true))
	receiptUXItem(t, first, 2, false)
	receiptUXCheckAmounts(t, first, "108.00", "97.00")
	receiptUXCheckNumber(t, first.text, 7)

	second := h.click(contractOwner, receiptUXRequireButton(t, first, "→"))
	receiptUXCheckPage(t, second, 2, 6, 8)
	receiptUXCheckAmounts(t, second, "108.00", "97.00")
	second = h.click(contractOwner, receiptUXItem(t, second, 7, true))
	receiptUXCheckAmounts(t, second, "108.00", "81.00")
	second = h.click(contractOwner, receiptUXItem(t, second, 7, false))
	receiptUXCheckAmounts(t, second, "108.00", "97.00")
	second = h.click(contractOwner, receiptUXItem(t, second, 7, true))
	receiptUXItem(t, second, 7, false)

	first = h.click(contractOwner, receiptUXRequireButton(t, second, "←"))
	receiptUXCheckPage(t, first, 1, 1, 5)
	receiptUXItem(t, first, 2, false)
	receiptUXCheckAmounts(t, first, "108.00", "81.00")
	receiptUXCheckNumber(t, first.text, 6)

	restored := h.click(contractOwner, receiptUXCheckRestore(t, first, true))
	receiptUXCheckAmounts(t, restored, "108.00")
	receiptUXItem(t, restored, 2, true)
	receiptUXCheckRestore(t, restored, false)
	second = h.click(contractOwner, receiptUXRequireButton(t, restored, "→"))
	receiptUXItem(t, second, 7, true)
}

func TestReceiptSelectionSavesOnlyCurrentDraftOnce(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = append([]domain.Item(nil), receiptUXItems...)
	h.click(contractOwner, "scan:"+id)
	draft := h.photo("file")
	staleSave := draft.button(t, receiptUXRequireButton(t, draft, "Save", "Confirm", "Сохранить"))
	if got := len(h.event(id).Expenses); got != 0 {
		t.Fatalf("expenses after scan: got %d, want 0", got)
	}

	selected := h.click(contractOwner, receiptUXItem(t, draft, 2, true))
	currentSave := selected.button(t, receiptUXRequireButton(t, selected, "Save", "Confirm", "Сохранить"))
	if staleSave.Data == currentSave.Data {
		t.Fatal("changing the selection did not invalidate the previous Save button")
	}
	receiptUXCheckAmounts(t, selected, "108.00", "97.00")
	if got := len(h.event(id).Expenses); got != 0 {
		t.Fatalf("expenses after changing selection: got %d, want 0", got)
	}

	h.click(contractOwner, staleSave.Data)
	if got := len(h.event(id).Expenses); got != 0 {
		t.Fatalf("expenses after stale Save: got %d, want 0", got)
	}
	h.click(contractOwner, currentSave.Data)
	if got := len(h.event(id).Expenses); got != 1 {
		t.Fatalf("expenses after current Save: got %d, want 1", got)
	}
	saved := h.event(id).Expenses[0]
	if saved.Amount != 9700 {
		t.Errorf("saved amount: got %d, want 9700", saved.Amount)
	}
	wantItems := append([]domain.Item{receiptUXItems[0]}, receiptUXItems[2:]...)
	if !slices.Equal(saved.Items, wantItems) {
		t.Errorf("saved items: got %v, want %v", saved.Items, wantItems)
	}
	h.click(contractOwner, currentSave.Data)
	if got := len(h.event(id).Expenses); got != 1 {
		t.Fatalf("expenses after replaying Save: got %d, want 1", got)
	}
}

func TestReceiptSelectionTextReplacesGlobalExclusions(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = append([]domain.Item(nil), receiptUXItems...)
	h.click(contractOwner, "scan:"+id)
	draft := h.photo("file")
	toggled := h.click(contractOwner, receiptUXItem(t, draft, 2, true))
	receiptUXCheckAmounts(t, toggled, "108.00", "97.00")

	// #7 is on the other page. Text input must replace, not add to, #2.
	replaced := h.text(contractOwner, "7")
	receiptUXCheckAmounts(t, replaced, "108.00", "92.00")
	if next := receiptUXButtonData(replaced, "→"); next != "" {
		replaced = h.click(contractOwner, next)
	}
	receiptUXItem(t, replaced, 7, false)

	reset := h.text(contractOwner, "0")
	receiptUXCheckAmounts(t, reset, "108.00")
	receiptUXCheckRestore(t, reset, false)
	if next := receiptUXButtonData(reset, "→"); next != "" {
		reset = h.click(contractOwner, next)
	}
	receiptUXItem(t, reset, 7, true)
	receiptUXRequireButton(t, reset, "Cancel", "Отмен")
}

func receiptUXItem(t *testing.T, reply contractReply, n int, kept bool) string {
	t.Helper()
	b := reply.button(t, receiptUXRequireButton(t, reply, receiptUXItems[n-1].Name))
	receiptUXCheckNumber(t, b.Text, n)
	on := strings.ContainsAny(b.Text, "🟢☑")
	off := strings.ContainsAny(b.Text, "⚪☐")
	if on == off || on != kept || strings.ContainsAny(b.Text, "✓✅✔") {
		t.Fatalf("item %d: unexpected selection label %q (included: %t)", n, b.Text, kept)
	}
	return b.Data
}

func receiptUXCheckPage(t *testing.T, reply contractReply, page, start, end int) {
	t.Helper()
	for i, item := range receiptUXItems {
		visible := receiptUXButtonData(reply, item.Name) != ""
		want := i+1 >= start && i+1 <= end
		if visible != want {
			t.Errorf("item %d (%s): button visible = %t, want %t on page %d", i+1, item.Name, visible, want, page)
		}
		if !want && strings.Contains(reply.text, item.Name) {
			t.Errorf("off-page item %d (%s) shown in page %d text", i+1, item.Name, page)
		}
	}
	summary := reply.text
	for _, b := range reply.buttons {
		summary += "\n" + b.Text
	}
	indicator := regexp.MustCompile(fmt.Sprintf(`(?i)(?:\bpage\s*[:#]?\s*%d\b|\b%d\s*(?:/|of|из)\s*2\b)`, page, page))
	if !indicator.MatchString(summary) {
		t.Errorf("missing page %d indicator in %q", page, summary)
	}
}

func receiptUXCheckNumber(t *testing.T, text string, n int) {
	t.Helper()
	pattern := regexp.MustCompile(fmt.Sprintf(`(?:^|[^0-9])%d(?:[^0-9]|$)`, n))
	if !pattern.MatchString(text) {
		t.Errorf("missing number %d in %q", n, text)
	}
}

func receiptUXCheckAmounts(t *testing.T, reply contractReply, amounts ...string) {
	t.Helper()
	text := strings.ReplaceAll(reply.text, ",", ".")
	for _, amount := range amounts {
		if !strings.Contains(text, amount) {
			t.Errorf("missing amount %s in %q", amount, reply.text)
		}
	}
}

func receiptUXCheckRestore(t *testing.T, reply contractReply, want bool) string {
	t.Helper()
	data := receiptUXButtonData(reply, "Restore", "Вернуть")
	if (data != "") != want {
		t.Fatalf("Restore button present = %t, want %t", data != "", want)
	}
	return data
}

func receiptUXRequireButton(t *testing.T, reply contractReply, cues ...string) string {
	t.Helper()
	if data := receiptUXButtonData(reply, cues...); data != "" {
		return data
	}
	t.Fatalf("no button matching %q in %v", cues, reply.buttons)
	return ""
}

func receiptUXButtonData(reply contractReply, cues ...string) string {
	for _, b := range reply.buttons {
		for _, cue := range cues {
			if strings.Contains(strings.ToLower(b.Text), strings.ToLower(cue)) {
				return b.Data
			}
		}
	}
	return ""
}
