package receipt_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const mismatchEmptyItemsQR = `{"currency":"EUR","totalSum":250,"items":[]}`

func TestScanCurrencyRejectsMismatchedInvalidJSONReceipt(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"empty items", mismatchEmptyItemsQR},
		{"missing items", `{"currency":"EUR","totalSum":250}`},
		{"malformed line", `{"currency":"EUR","totalSum":250,"items":[{"name":"Bread","sum":"250"}]}`},
		{"totals mismatch", `{"currency":"EUR","totalSum":250,"items":[{"name":"Bread","sum":249}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			fallback := currencyTestNoFallback(t)
			fallback.scanCurrency = func(context.Context, []byte, string) ([]domain.Item, error) {
				calls++
				return nil, nil
			}
			chain := receipt.New(fallback, currencyTestNoLookup(t))
			got, err := chain.ScanCurrency(context.Background(), currencyTestQR(t, tc.raw), "USD")
			if !errors.Is(err, domain.ErrCurrencyMismatch) || len(got) != 0 || calls != 0 {
				t.Fatalf("ScanCurrency = (%v, %v), OCR calls = %d; want no items, ErrCurrencyMismatch, and no OCR", got, err, calls)
			}
		})
	}
}

func TestScanCurrencyFallsBackWithoutMismatchedReceiptEvidence(t *testing.T) {
	for _, tc := range []struct{ name, raw, code string }{
		{"same currency with invalid items", mismatchEmptyItemsQR, "EUR"},
		{"unrelated JSON object", `{"currency":"EUR","price":250}`, "USD"},
		{"JSON array", `[{"currency":"EUR","totalSum":250}]`, "USD"},
		{"invalid ISO code", `{"currency":"ZZZ","totalSum":250,"items":[]}`, "USD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			photo := currencyTestQR(t, tc.raw)
			original := bytes.Clone(photo)
			want := []domain.Item{{Name: "From OCR", Amount: 250}}
			calls := 0
			fallback := currencyTestNoFallback(t)
			fallback.scanCurrency = func(_ context.Context, image []byte, code string) ([]domain.Item, error) {
				calls++
				if code != tc.code || !bytes.Equal(image, original) {
					t.Fatalf("OCR got code %q, original image: %t; want code %q and original image", code, bytes.Equal(image, original), tc.code)
				}
				return want, nil
			}
			chain := receipt.New(fallback, currencyTestNoLookup(t))
			got, err := chain.ScanCurrency(context.Background(), photo, tc.code)
			if err != nil || !slices.Equal(got, want) || calls != 1 {
				t.Fatalf("ScanCurrency = (%v, %v), OCR calls = %d; want (%v, nil) and one OCR call", got, err, calls, want)
			}
		})
	}
}

func TestScanStillFallsBackForInvalidForeignJSONReceipt(t *testing.T) {
	want := []domain.Item{{Name: "From OCR", Amount: 250}}
	calls := 0
	fallback := currencyTestNoFallback(t)
	fallback.currencyTestScanner = func(context.Context, []byte) ([]domain.Item, error) {
		calls++
		return want, nil
	}
	chain := receipt.New(fallback, currencyTestNoLookup(t))
	got, err := chain.Scan(context.Background(), currencyTestQR(t, mismatchEmptyItemsQR))
	if err != nil || !slices.Equal(got, want) || calls != 1 {
		t.Fatalf("Scan = (%v, %v), legacy OCR calls = %d; want (%v, nil) and one legacy OCR call", got, err, calls, want)
	}
}
