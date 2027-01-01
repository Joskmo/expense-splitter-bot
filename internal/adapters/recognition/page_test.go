package receipt_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestScanFindsSmallRotatedQRNearPageCorner(t *testing.T) {
	const payload = "t=20260131T1525&s=123.45&fn=1234567890123456&i=123&fp=456789&n=1"
	photo := makeRotatedQRPage(t, payload)
	want := domain.Item{Name: "Test item", Amount: 12345}

	fallback := pageOCRFunc(func(context.Context, []byte) ([]domain.Item, error) {
		t.Error("Scan called the OCR fallback for a page with a valid fiscal QR code")
		return nil, errors.New("unexpected OCR fallback")
	})
	lookup := pageLookupFunc(func(_ context.Context, query string) ([]domain.Item, error) {
		if query != payload {
			t.Errorf("lookup query = %q; want %q", query, payload)
		}
		return []domain.Item{want}, nil
	})

	got, err := receipt.New(fallback, lookup).Scan(context.Background(), photo)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("Scan returned %+v; want [%+v] from fiscal lookup", got, want)
	}
}

func makeRotatedQRPage(t *testing.T, payload string) []byte {
	t.Helper()

	const qrSize = 193
	const offsetX, offsetY = 40, 240
	matrix, err := qrcode.NewQRCodeWriter().Encode(payload, gozxing.BarcodeFormat_QR_CODE, qrSize, qrSize, nil)
	if err != nil {
		t.Fatalf("encode fiscal QR: %v", err)
	}

	page := image.NewRGBA(image.Rect(0, 0, 2480, 3508))
	paper := color.RGBA{R: 248, G: 246, B: 239, A: 255}
	ink := color.RGBA{R: 64, G: 64, B: 64, A: 255}
	draw.Draw(page, page.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	width, height := matrix.GetWidth(), matrix.GetHeight()
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if matrix.Get(x, y) {
				page.SetRGBA(offsetX+width-1-x, offsetY+height-1-y, ink)
			}
		}
	}

	var photo bytes.Buffer
	if err := png.Encode(&photo, page); err != nil {
		t.Fatalf("encode receipt page as PNG: %v", err)
	}
	return photo.Bytes()
}

type pageOCRFunc func(context.Context, []byte) ([]domain.Item, error)

func (f pageOCRFunc) Scan(ctx context.Context, photo []byte) ([]domain.Item, error) {
	return f(ctx, photo)
}

type pageLookupFunc func(context.Context, string) ([]domain.Item, error)

func (f pageLookupFunc) Fetch(ctx context.Context, query string) ([]domain.Item, error) {
	return f(ctx, query)
}
