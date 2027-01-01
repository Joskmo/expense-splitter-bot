package receipt_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestScanCurrencyFindsFiscalQRInClockwiseJPEG(t *testing.T) {
	const payload = "t=20260131T1525&s=123.45&fn=1234567890123456&i=123&fp=456789&n=1"
	page, err := png.Decode(bytes.NewReader(makeRotatedQRPage(t, payload)))
	if err != nil {
		t.Fatalf("decode synthetic receipt page: %v", err)
	}

	// The client applies EXIF orientation to the pixels before encoding the JPEG.
	bounds := page.Bounds()
	landscape := image.NewRGBA(image.Rect(0, 0, bounds.Dy(), bounds.Dx()))
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			landscape.Set(bounds.Dy()-1-y, x, page.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, landscape, &jpeg.Options{Quality: 94}); err != nil {
		t.Fatalf("encode landscape receipt JPEG: %v", err)
	}

	want := domain.Item{Name: "Test item", Amount: 12345}
	fallback := pageOCRFunc(func(context.Context, []byte) ([]domain.Item, error) {
		t.Error("ScanCurrency called OCR for a JPEG with a valid fiscal QR code")
		return nil, errors.New("unexpected OCR fallback")
	})
	lookup := pageLookupFunc(func(_ context.Context, query string) ([]domain.Item, error) {
		if query != payload {
			t.Errorf("lookup query = %q; want %q", query, payload)
		}
		return []domain.Item{want}, nil
	})

	got, err := receipt.New(fallback, lookup).ScanCurrency(context.Background(), photo.Bytes(), "RUB")
	if err != nil {
		t.Fatalf("ScanCurrency: %v", err)
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("ScanCurrency returned %+v; want [%+v] from fiscal lookup", got, want)
	}
}
