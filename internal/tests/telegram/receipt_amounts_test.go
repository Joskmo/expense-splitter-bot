package telegram_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestReceiptQuantityRestoreAllAfterExcludingLine(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{{Name: "Вода ЭДЕЛЬВЕЙС", Amount: 41994, Quantity: 6}}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("file")
	assertReceiptQuantityPreview(t, d, "6/6", "419.94")

	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "−"))
	assertReceiptQuantityPreview(t, d, "5/6", "349.95")
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "+"))
	assertReceiptQuantityPreview(t, d, "6/6", "419.94")

	for range 6 {
		d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "−"))
	}
	if receiptQuantityButton(d, "Save") != "" {
		t.Fatal("Save is available with no units selected")
	}
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "Restore all"))
	assertReceiptQuantityPreview(t, d, "6/6", "419.94")
	requireReceiptQuantityButton(t, d, "Save")
}

func TestReceiptQuantityOnlyCurrentConfirmationSavesOnce(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{
		{Name: "Вода ЭДЕЛЬВЕЙС", Amount: 41994, Quantity: 6},
		{Name: "Other item", Amount: 982854, Quantity: 1},
	}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("file")
	oldSave := requireReceiptQuantityButton(t, d, "Save")
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "−"))
	currentSave := requireReceiptQuantityButton(t, d, "Save")

	h.click(contractOwner, oldSave)
	if n := len(h.event(id).Expenses); n != 0 {
		t.Fatalf("old confirmation saved %d expenses; want none", n)
	}
	h.click(contractOwner, currentSave)
	h.click(contractOwner, currentSave)
	h.reopen()

	e := requireReceiptQuantityExpense(t, h.event(id).Expenses, 1017849, 2)
	assertReceiptQuantityItem(t, e.Items, "Вода ЭДЕЛЬВЕЙС", 34995, 5)
	assertReceiptQuantityItem(t, e.Items, "Other item", 982854, 1)
}

func TestReceiptQuantitySelectionSurvivesPaging(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.scan.items = []domain.Item{
		{Name: "Вода ЭДЕЛЬВЕЙС", Amount: 41994, Quantity: 6},
		{Name: "Bread", Amount: 100, Quantity: 1},
		{Name: "Milk", Amount: 200, Quantity: 1},
		{Name: "Apples", Amount: 300, Quantity: 1},
		{Name: "Cheese", Amount: 400, Quantity: 1},
		{Name: "Last item", Amount: 500, Quantity: 1},
	}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("file")
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "−"))
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "→"))
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "←"))
	if !strings.Contains(d.text, "5/6") {
		t.Fatalf("preview lost the partial selection after paging: %q", d.text)
	}
}

func TestReceiptQuantityManualEditPersistsPartialSelection(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	const original = "Вода ЭДЕЛЬВЕЙС"
	const renamed = "Вода без газа"
	h.scan.items = []domain.Item{{Name: original, Amount: 41994, Quantity: 1}}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("file")
	edit := func(d contractReply, field string) {
		t.Helper()
		d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "Edit"))
		d = h.click(contractOwner, requireReceiptQuantityButton(t, d, original))
		h.click(contractOwner, requireReceiptQuantityButton(t, d, field))
	}

	edit(d, "Quantity")
	d = h.text(contractOwner, "not a number")
	if receiptQuantityButton(d, "Edit") != "" {
		// An invalid edit may return to the preview or leave the input open.
		d.amounts(t, "419.94")
		edit(d, "Quantity")
	}
	d = h.text(contractOwner, "6")
	assertReceiptQuantityPreview(t, d, "6/6", "419.94")
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "−"))
	assertReceiptQuantityPreview(t, d, "5/6", "349.95")

	edit(d, "Name")
	d = h.text(contractOwner, renamed)
	assertReceiptQuantityPreview(t, d, "5/6", "349.95")
	h.click(contractOwner, requireReceiptQuantityButton(t, d, "Save"))
	h.reopen()

	e := requireReceiptQuantityExpense(t, h.event(id).Expenses, 34995, 1)
	assertReceiptQuantityItem(t, e.Items, renamed, 34995, 5)
}

func TestReceiptQuantityCountActionsInRussian(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.click(contractOwner, "lang:ru")
	h.scan.items = []domain.Item{{Name: "Вода ЭДЕЛЬВЕЙС", Amount: 41994, Quantity: 6}}
	h.click(contractOwner, "scan:"+id)
	d := h.photo("file")
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "−"))
	assertReceiptQuantityPreview(t, d, "5/6", "349.95")
	requireReceiptQuantityButton(t, d, "Сохранить")
	d = h.click(contractOwner, requireReceiptQuantityButton(t, d, "+"))
	assertReceiptQuantityPreview(t, d, "6/6", "419.94")
}

func assertReceiptQuantityPreview(t *testing.T, d contractReply, count, amount string) {
	t.Helper()
	if !strings.Contains(d.text, count) {
		t.Fatalf("preview does not contain %q: %q", count, d.text)
	}
	d.amounts(t, amount)
}

func receiptQuantityButton(d contractReply, label string) string {
	for _, b := range d.buttons {
		if strings.Contains(b.Text, label) {
			return b.Data
		}
	}
	return ""
}

func requireReceiptQuantityButton(t *testing.T, d contractReply, label string) string {
	t.Helper()
	data := receiptQuantityButton(d, label)
	if data == "" {
		t.Fatalf("no button containing %q in %v", label, d.buttons)
	}
	return data
}

func requireReceiptQuantityExpense(t *testing.T, expenses []domain.Expense, amount int64, items int) domain.Expense {
	t.Helper()
	if len(expenses) != 1 {
		t.Fatalf("saved %d expenses; want one", len(expenses))
	}
	e := expenses[0]
	if e.Amount != amount || len(e.Items) != items {
		t.Fatalf("saved expense has amount %d and %d items; want %d and %d", e.Amount, len(e.Items), amount, items)
	}
	return e
}

func assertReceiptQuantityItem(t *testing.T, items []domain.Item, name string, amount int64, quantity int) {
	t.Helper()
	for _, item := range items {
		if item.Name == name {
			if item.Amount != amount || item.Quantity != quantity {
				t.Fatalf("saved item %q has amount %d and quantity %d; want %d and %d", name, item.Amount, item.Quantity, amount, quantity)
			}
			return
		}
	}
	t.Fatalf("saved items do not contain %q", name)
}

func TestReceiptPreviewQuantityHint(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		t.Run(lang, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			h.click(contractOwner, "lang:"+lang)
			h.scan.items = []domain.Item{
				{Name: "Soda", Amount: 41994, Quantity: 6},
				{Name: "Tea", Amount: 100, Quantity: 1},
			}
			h.click(contractOwner, "scan:"+id)
			d := h.photo("file")

			for _, symbol := range []string{"−", "+"} {
				if !strings.Contains(d.text, symbol) {
					t.Errorf("receipt preview is missing the %q control hint: %q", symbol, d.text)
				}
			}

			foundTea := false
			for _, line := range strings.Split(d.text, "\n") {
				if !strings.Contains(line, "Tea") {
					continue
				}
				foundTea = true
				if strings.Contains(line, "1/1") {
					t.Errorf("Tea line shows redundant quantity: %q", line)
				}
			}
			if !foundTea {
				t.Errorf("receipt preview is missing the Tea line: %q", d.text)
			}
		})
	}
}

type receiptCurrencyScan struct {
	photo string
	code  string
}

type receiptCurrencyScanner struct {
	t     *testing.T
	items []domain.Item
	err   error
	calls []receiptCurrencyScan
}

func (s *receiptCurrencyScanner) Scan(_ context.Context, _ []byte) ([]domain.Item, error) {
	s.t.Helper()
	s.t.Fatal("receipt scan used Scan instead of ScanCurrency")
	return nil, nil
}

func (s *receiptCurrencyScanner) ScanCurrency(_ context.Context, photo []byte, code string) ([]domain.Item, error) {
	s.calls = append(s.calls, receiptCurrencyScan{photo: string(photo), code: code})
	return slices.Clone(s.items), s.err
}

func newReceiptCurrencyHarness(t *testing.T, scanner *receiptCurrencyScanner) (*contractHarness, string) {
	t.Helper()
	h := newContractHarness(t)
	h.bot = newTestBot(h.db, &h.wire, scanner, contractUsername)
	id := h.seed()
	h.update(id, func(e *domain.Event) error { return e.SetCurrency(contractOwner, "KWD") })
	return h, id
}

func TestContractReceiptCurrencyKWDPreviewAndSave(t *testing.T) {
	items := []domain.Item{{Name: "Bread", Amount: 1234}, {Name: "Tea", Amount: 2366}}
	scanner := &receiptCurrencyScanner{t: t, items: items}
	h, id := newReceiptCurrencyHarness(t, scanner)

	h.click(contractOwner, "scan:"+id)
	preview := h.photo("kwd-receipt")
	if want := []receiptCurrencyScan{{photo: "receipt bytes", code: "KWD"}}; !slices.Equal(scanner.calls, want) {
		t.Fatalf("scanner calls = %+v, want %+v", scanner.calls, want)
	}
	preview.contains(t, "Bread", "Tea", "KWD")
	shown := preview.text
	for _, button := range preview.buttons {
		shown += "\n" + button.Text
	}
	for _, amount := range []string{"1.234", "2.366", "3.600"} {
		pattern := `(^|[^0-9])` + strings.ReplaceAll(amount, ".", `[.,]`) + `([^0-9]|$)`
		if !regexp.MustCompile(pattern).MatchString(shown) {
			t.Errorf("three-decimal amount %q not shown in %q", amount, shown)
		}
	}
	if got := h.event(id).Expenses; len(got) != 0 {
		t.Fatalf("preview recorded an expense before confirmation: %+v", got)
	}

	h.click(contractOwner, preview.confirmation(t).Data)
	got := h.event(id).Expenses
	if len(got) != 1 || got[0].Amount != 3600 || len(got[0].Items) != len(items) ||
		!slices.Contains(got[0].Items, items[0]) || !slices.Contains(got[0].Items, items[1]) {
		t.Fatalf("expenses after confirmation = %+v, want one expense of 3600 minor units with items %+v", got, items)
	}
}

func TestContractReceiptCurrencyChangeRejectsStaleDraft(t *testing.T) {
	scanner := &receiptCurrencyScanner{t: t, items: []domain.Item{{Name: "Bread", Amount: 1234}}}
	h, id := newReceiptCurrencyHarness(t, scanner)

	h.click(contractOwner, "scan:"+id)
	confirm := h.photo("stale-receipt").confirmation(t)
	if got := h.event(id).Expenses; len(got) != 0 {
		t.Fatalf("expected no expenses before changing currency, got %+v", got)
	}
	h.update(id, func(e *domain.Event) error { return e.SetCurrency(contractOwner, "USD") })

	h.click(contractOwner, confirm.Data)
	if got := h.event(id).Expenses; len(got) != 0 {
		t.Fatalf("confirmation recorded a stale KWD draft after changing to USD: %+v", got)
	}
}

func TestContractReceiptCurrencyMismatchOffersManualEntry(t *testing.T) {
	scanner := &receiptCurrencyScanner{t: t, err: domain.ErrCurrencyMismatch}
	h, id := newReceiptCurrencyHarness(t, scanner)

	h.click(contractOwner, "scan:"+id)
	h.photo("mismatched-receipt").button(t, "spend:"+id)
	if want := []receiptCurrencyScan{{photo: "receipt bytes", code: "KWD"}}; !slices.Equal(scanner.calls, want) {
		t.Fatalf("scanner calls = %+v, want %+v", scanner.calls, want)
	}
	if got := h.event(id).Expenses; len(got) != 0 {
		t.Fatalf("currency mismatch recorded an expense: %+v", got)
	}
}
