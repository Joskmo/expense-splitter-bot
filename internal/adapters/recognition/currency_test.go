package receipt_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const (
	currencyTestEUR      = `{"currency":"EUR","totalSum":47550,"items":[{"name":"Bread","sum":12550},{"name":"Apples","sum":35000}]}`
	currencyTestUnmarked = `{"totalSum":47550,"items":[{"name":"Bread","sum":12550},{"name":"Apples","sum":35000}]}`
	currencyTestFiscal   = "t=20261231T1510&s=475.50&fn=1234567890123456&i=123&fp=456789&n=1"
)

func TestScanCurrencyEmbeddedMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		code, raw string
		want      map[string]int64
	}{
		{"EUR", currencyTestEUR, map[string]int64{"Bread": 12550, "Apples": 35000}},
		{"JPY", `{"currency":"JPY","totalSum":510,"items":[{"name":"Tea","sum":510}]}`, map[string]int64{"Tea": 510}},
		{"KWD", `{"currency":"KWD","totalSum":1255,"items":[{"name":"Rice","sum":1255}]}`, map[string]int64{"Rice": 1255}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			chain := receipt.New(currencyTestNoFallback(t), currencyTestNoLookup(t))
			got, err := chain.ScanCurrency(context.Background(), currencyTestQR(t, tc.raw), tc.code)
			if err != nil {
				t.Fatalf("ScanCurrency: %v", err)
			}
			currencyTestAssertRows(t, got, tc.want)
		})
	}
}

func TestScanCurrencyRejectsMismatchedQR(t *testing.T) {
	for _, tc := range []struct {
		name, raw, code string
	}{
		{"embedded", currencyTestEUR, "USD"},
		{"russian fiscal", currencyTestFiscal, "EUR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chain := receipt.New(currencyTestNoFallback(t), currencyTestNoLookup(t))
			got, err := chain.ScanCurrency(context.Background(), currencyTestQR(t, tc.raw), tc.code)
			if !errors.Is(err, domain.ErrCurrencyMismatch) || len(got) != 0 {
				t.Fatalf("ScanCurrency = (%v, %v), want no items and ErrCurrencyMismatch", got, err)
			}
		})
	}
}

func TestScanCurrencyUsesCurrencyAwareFallback(t *testing.T) {
	for _, tc := range []struct {
		name, raw, code string
	}{
		{"unmarked JSON in EUR event", currencyTestUnmarked, "EUR"},
		{"unusable QR in JPY event", "not a receipt", "JPY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			photo := currencyTestQR(t, tc.raw)
			original := bytes.Clone(photo)
			want := []domain.Item{{}}
			calls := 0
			fallback := currencyTestAwareScanner{
				currencyTestScanner: currencyTestNoFallback(t).currencyTestScanner,
				scanCurrency: func(_ context.Context, image []byte, code string) ([]domain.Item, error) {
					calls++
					if code != tc.code || !bytes.Equal(image, original) {
						t.Fatalf("fallback got code %q, original image: %t; want code %q and original image", code, bytes.Equal(image, original), tc.code)
					}
					return want, nil
				},
			}
			chain := receipt.New(fallback, currencyTestNoLookup(t))
			got, err := chain.ScanCurrency(context.Background(), photo, tc.code)
			if err != nil || !reflect.DeepEqual(got, want) || calls != 1 {
				t.Fatalf("ScanCurrency = (%v, %v), fallback called %d times; want (%v, nil) and one call", got, err, calls, want)
			}
		})
	}
}

func TestScanCurrencyDoesNotReturnLegacyFallbackItemsForNonRUB(t *testing.T) {
	legacy := currencyTestScanner(func(context.Context, []byte) ([]domain.Item, error) {
		return []domain.Item{{}}, nil
	})
	chain := receipt.New(legacy, currencyTestNoLookup(t))
	got, err := chain.ScanCurrency(context.Background(), currencyTestQR(t, "not a receipt"), "EUR")
	if len(got) != 0 {
		t.Fatalf("ScanCurrency = (%v, %v), want no items from a RUB-only fallback", got, err)
	}
}

func TestScanCurrencyKeepsUnmarkedEmbeddedRUB(t *testing.T) {
	photo := currencyTestQR(t, currencyTestUnmarked)
	want := map[string]int64{"Bread": 12550, "Apples": 35000}

	t.Run("explicit RUB", func(t *testing.T) {
		chain := receipt.New(currencyTestNoFallback(t), currencyTestNoLookup(t))
		got, err := chain.ScanCurrency(context.Background(), photo, "RUB")
		if err != nil {
			t.Fatalf("ScanCurrency: %v", err)
		}
		currencyTestAssertRows(t, got, want)
	})
	t.Run("legacy Scan", func(t *testing.T) {
		chain := receipt.New(currencyTestNoFallback(t), currencyTestNoLookup(t))
		got, err := chain.Scan(context.Background(), photo)
		if err != nil {
			t.Fatalf("Scan: %v", err)
		}
		currencyTestAssertRows(t, got, want)
	})
}

func TestScanCurrencyLooksUpFiscalQRForRUB(t *testing.T) {
	want := []domain.Item{{Name: "Tea", Amount: 47550}}
	calls := 0
	lookup := currencyTestLookup(func(_ context.Context, raw string) ([]domain.Item, error) {
		calls++
		if raw != currencyTestFiscal {
			t.Fatalf("lookup got %q, want %q", raw, currencyTestFiscal)
		}
		return want, nil
	})
	chain := receipt.New(currencyTestNoFallback(t), lookup)
	got, err := chain.ScanCurrency(context.Background(), currencyTestQR(t, currencyTestFiscal), "RUB")
	if err != nil || !reflect.DeepEqual(got, want) || calls != 1 {
		t.Fatalf("ScanCurrency = (%v, %v), lookup called %d times; want (%v, nil) and one call", got, err, calls, want)
	}
}

func currencyTestQR(t *testing.T, raw string) []byte {
	t.Helper()
	matrix, err := qrcode.NewQRCodeWriter().Encode(raw, gozxing.BarcodeFormat_QR_CODE, 320, 320, nil)
	if err != nil {
		t.Fatalf("encode QR: %v", err)
	}
	img := image.NewGray(image.Rect(0, 0, matrix.GetWidth(), matrix.GetHeight()))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if !matrix.Get(x, y) {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var photo bytes.Buffer
	if err := png.Encode(&photo, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	return photo.Bytes()
}

func currencyTestAssertRows(t *testing.T, got []domain.Item, want map[string]int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d items (%+v), want %d (%v)", len(got), got, len(want), want)
	}
	for name, amount := range want {
		found := false
		for _, item := range got {
			// The receipt contract specifies these values, not the Go field names.
			row := reflect.ValueOf(item)
			var hasName, hasAmount bool
			for i := 0; i < row.NumField(); i++ {
				field := row.Field(i)
				if !field.CanInterface() {
					continue
				}
				hasName = hasName || field.Kind() == reflect.String && field.String() == name
				hasAmount = hasAmount || field.CanInt() && field.Int() == amount
			}
			if hasName && hasAmount {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no item for %q with %d minor units in %+v", name, amount, got)
		}
	}
}

type currencyTestScanner func(context.Context, []byte) ([]domain.Item, error)

func (f currencyTestScanner) Scan(ctx context.Context, photo []byte) ([]domain.Item, error) {
	return f(ctx, photo)
}

type currencyTestAwareScanner struct {
	currencyTestScanner
	scanCurrency func(context.Context, []byte, string) ([]domain.Item, error)
}

func (f currencyTestAwareScanner) ScanCurrency(ctx context.Context, photo []byte, code string) ([]domain.Item, error) {
	return f.scanCurrency(ctx, photo, code)
}

func currencyTestNoFallback(t *testing.T) currencyTestAwareScanner {
	return currencyTestAwareScanner{
		currencyTestScanner: func(context.Context, []byte) ([]domain.Item, error) {
			t.Fatal("unexpected legacy fallback call")
			return nil, nil
		},
		scanCurrency: func(context.Context, []byte, string) ([]domain.Item, error) {
			t.Fatal("unexpected currency-aware fallback call")
			return nil, nil
		},
	}
}

type currencyTestLookup func(context.Context, string) ([]domain.Item, error)

func (f currencyTestLookup) Fetch(ctx context.Context, raw string) ([]domain.Item, error) {
	return f(ctx, raw)
}

func currencyTestNoLookup(t *testing.T) currencyTestLookup {
	return func(context.Context, string) ([]domain.Item, error) {
		t.Fatal("unexpected fiscal lookup call")
		return nil, nil
	}
}
