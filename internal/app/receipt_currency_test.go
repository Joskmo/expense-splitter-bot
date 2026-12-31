package app_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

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
	h.bot = app.New(h.db, &h.wire, scanner, contractUsername)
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
