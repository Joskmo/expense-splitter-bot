package receipt_test

import (
	"errors"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const miniQRReceipt = `{"currency":"EUR","totalSum":1250,"items":[{"name":"Bread","sum":1250,"quantity":2}]}`

func TestScanCodeParsesDirectReceiptQR(t *testing.T) {
	chain := receipt.New(nil, nil)
	items, err := chain.ScanCode(t.Context(), miniQRReceipt, "EUR")
	if err != nil {
		t.Fatalf("ScanCode: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("ScanCode returned %d items, want 1", len(items))
	}
	item := items[0]
	if item.Name != "Bread" || item.Amount != 1250 || item.Quantity != 2 {
		t.Errorf("item = {Name: %q, Amount: %v, Quantity: %v}, want {Name: Bread, Amount: 1250, Quantity: 2}", item.Name, item.Amount, item.Quantity)
	}
}

func TestScanCodeRejectsReceiptInDifferentCurrency(t *testing.T) {
	chain := receipt.New(nil, nil)
	_, err := chain.ScanCode(t.Context(), miniQRReceipt, "USD")
	if !errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Errorf("ScanCode error = %v, want %v", err, domain.ErrCurrencyMismatch)
	}
}

func TestScanCodeRejectsUnusableQR(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{name: "promo code", raw: "PROMO:SUMMER-SALE"},
		{name: "fiscal code without lookup", raw: "t=20260101T1200&s=12.50&fn=9287440300123456&i=123&fp=1234567890&n=1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chain := receipt.New(nil, nil)
			if _, err := chain.ScanCode(t.Context(), tc.raw, "RUB"); err == nil {
				t.Fatal("ScanCode succeeded, want an error")
			}
		})
	}
}
