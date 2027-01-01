package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestReceiptScannerQRWithoutAPIKeys(t *testing.T) {
	t.Setenv("PROVERKACHEKA_TOKEN", "")
	t.Setenv("CHATGPT_API_KEY", "")
	t.Setenv("OPENAI_MODEL", "")

	t.Run("embedded receipt returns exact items", func(t *testing.T) {
		const payload = `{"totalSum":47550,"items":[{"name":"Bread","sum":12550},{"name":"Apples","sum":35000}]}`
		got, err := newReceiptScanner().Scan(context.Background(), receiptQRTestPNG(t, payload))
		if err != nil {
			t.Fatalf("scan embedded receipt QR: %v", err)
		}
		want := []domain.Item{
			{Name: "Bread", Amount: 12550},
			{Name: "Apples", Amount: 35000},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("items = %#v, want %#v", got, want)
		}
	})

	t.Run("ordinary fiscal QR falls through to unavailable", func(t *testing.T) {
		const payload = "t=20261231T1510&s=475.50&fn=1234567890123456&i=123&fp=456789&n=1"
		_, err := newReceiptScanner().Scan(context.Background(), receiptQRTestPNG(t, payload))
		if !errors.Is(err, vision.ErrUnavailable) {
			t.Fatalf("scan ordinary fiscal QR error = %v, want %v", err, vision.ErrUnavailable)
		}
	})
}

func receiptQRTestPNG(t *testing.T, payload string) []byte {
	t.Helper()
	matrix, err := qrcode.NewQRCodeWriter().Encode(payload, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
	if err != nil {
		t.Fatalf("encode QR: %v", err)
	}

	img := image.NewGray(image.Rect(0, 0, matrix.GetWidth(), matrix.GetHeight()))
	for y := 0; y < matrix.GetHeight(); y++ {
		for x := 0; x < matrix.GetWidth(); x++ {
			if !matrix.Get(x, y) {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode QR PNG: %v", err)
	}
	return buf.Bytes()
}
