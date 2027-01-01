package receipt

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const contractFiscalQR = "t=20261231T1510&s=475.50&fn=1234567890123456&i=123&fp=456789&n=1"

const contractJSONQR = `{"totalSum":47550,"items":[{"name":"Bread","sum":12550},{"name":"Apples","sum":35000}]}`

type contractScanFunc func(context.Context, []byte) ([]domain.Item, error)

func (f contractScanFunc) Scan(ctx context.Context, photo []byte) ([]domain.Item, error) {
	return f(ctx, photo)
}

type contractLookupFunc func(context.Context, string) ([]domain.Item, error)

func (f contractLookupFunc) Fetch(ctx context.Context, raw string) ([]domain.Item, error) {
	return f(ctx, raw)
}

func TestReceiptContractReadsLocalJSON(t *testing.T) {
	name := strings.Repeat("я", 80)
	tests := []struct {
		name, raw string
		asJPEG    bool
		want      []domain.Item
	}{
		{
			name: "PNG without currency",
			raw:  contractJSONQR,
			want: []domain.Item{{Name: "Bread", Amount: 12550}, {Name: "Apples", Amount: 35000}},
		},
		{
			name:   "JPEG with RUB and a line sum",
			raw:    `{"totalSum":250,"currency":"RUB","items":[{"name":"` + name + `","price":125,"quantity":2,"sum":250}]}`,
			asJPEG: true,
			want:   []domain.Item{{Name: name, Amount: 250, Quantity: 2}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			chain := New(contractNoOCR(t), contractNoLookup(t))
			got, err := chain.Scan(context.Background(), contractQRPhoto(t, tc.raw, 320, tc.asJPEG))
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("Scan = (%v, %v), want (%v, nil)", got, err, tc.want)
			}
		})
	}
}

func TestReceiptContractLooksUpExactFiscalQR(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"minute timestamp", contractFiscalQR},
		{"reordered with seconds", "n=1&fp=456789&i=123&s=475.50&fn=1234567890123456&t=20261231T151030"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := []domain.Item{{Name: "Flour", Amount: 17001}, {Name: "Milk", Amount: 30549}}
			calls := 0
			lookup := contractLookupFunc(func(_ context.Context, raw string) ([]domain.Item, error) {
				calls++
				if raw != tc.raw {
					t.Errorf("lookup payload = %q, want exact QR %q", raw, tc.raw)
				}
				return slices.Clone(want), nil
			})
			got, err := New(contractNoOCR(t), lookup).Scan(context.Background(), contractQRPhoto(t, tc.raw, 320, false))
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("Scan = (%v, %v), want (%v, nil)", got, err, want)
			}
			if calls != 1 {
				t.Errorf("lookup calls = %d, want 1", calls)
			}
		})
	}
}

func TestReceiptContractRejectsInvalidQRData(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"duplicate fiscal field", contractFiscalQR + "&i=123"},
		{"extra fiscal field", contractFiscalQR + "&other=1"},
		{"impossible fiscal date", strings.Replace(contractFiscalQR, "20261231", "20260229", 1)},
		{"not a sale", strings.Replace(contractFiscalQR, "&n=1", "&n=2", 1)},
		{"URL containing fiscal fields", "https://example.invalid/?" + contractFiscalQR},
		{"foreign currency", `{"totalSum":12550,"currency":"USD","items":[{"name":"Bread","sum":12550}]}`},
		{"total mismatch", strings.Replace(contractJSONQR, "47550", "47551", 1)},
		{"fractional kopecks", `{"totalSum":250,"items":[{"name":"Bread","sum":249.5}]}`},
		{"missing items", `{"totalSum":47550}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contractCheckFallback(t, contractQRPhoto(t, tc.raw, 320, false), contractNoLookup(t), nil)
		})
	}
}

func TestReceiptContractFallsBackOnUnusableLookup(t *testing.T) {
	var tooMany []domain.Item
	for range 81 {
		tooMany = append(tooMany, domain.Item{Name: "Bread", Amount: 1})
	}
	for _, tc := range []struct {
		name, total string
		rows        []domain.Item
		err         error
	}{
		{name: "lookup failure", total: "475.50", rows: []domain.Item{{Name: "Bread", Amount: 47550}}, err: errors.New("lookup unavailable")},
		{name: "no rows", total: "475.50"},
		{name: "total mismatch", total: "475.50", rows: []domain.Item{{Name: "Bread", Amount: 47549}}},
		{name: "blank name", total: "475.50", rows: []domain.Item{{Name: "  ", Amount: 47550}}},
		{name: "name too long", total: "475.50", rows: []domain.Item{{Name: strings.Repeat("я", 81), Amount: 47550}}},
		{name: "zero line amount", total: "475.50", rows: []domain.Item{{Name: "Bread", Amount: 47550}, {Name: "Apples", Amount: 0}}},
		{name: "too many rows", total: "0.81", rows: tooMany},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(contractFiscalQR, "475.50", tc.total, 1)
			calls := 0
			lookup := contractLookupFunc(func(_ context.Context, payload string) ([]domain.Item, error) {
				calls++
				if payload != raw {
					t.Errorf("lookup payload = %q, want %q", payload, raw)
				}
				return tc.rows, tc.err
			})
			contractCheckFallback(t, contractQRPhoto(t, raw, 320, false), lookup, nil)
			if calls != 1 {
				t.Errorf("lookup calls = %d, want 1", calls)
			}
		})
	}
}

func TestReceiptContractFallsBackWithoutLocalReceipt(t *testing.T) {
	t.Run("unreadable image preserves quota error", func(t *testing.T) {
		contractCheckFallback(t, []byte("not an image"), contractNoLookup(t), vision.ErrQuota)
	})
	t.Run("image without QR", func(t *testing.T) {
		var photo bytes.Buffer
		if err := png.Encode(&photo, image.NewGray(image.Rect(0, 0, 64, 64))); err != nil {
			t.Fatal(err)
		}
		contractCheckFallback(t, photo.Bytes(), contractNoLookup(t), nil)
	})
	t.Run("fiscal QR without lookup", func(t *testing.T) {
		contractCheckFallback(t, contractQRPhoto(t, contractFiscalQR, 320, false), nil, nil)
	})
	t.Run("oversized image with valid QR", func(t *testing.T) {
		contractCheckFallback(t, contractQRPhoto(t, contractJSONQR, 4200, false), contractNoLookup(t), nil)
	})
}

func TestReceiptContractCanceledParentMakesNoCalls(t *testing.T) {
	photo := contractQRPhoto(t, contractFiscalQR, 320, false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = New(contractNoOCR(t), contractNoLookup(t)).Scan(ctx, photo)
}

func contractCheckFallback(t *testing.T, photo []byte, lookup Lookup, wantErr error) {
	t.Helper()
	original := bytes.Clone(photo)
	want := []domain.Item{{Name: "From OCR", Amount: 725}}
	calls := 0
	fallback := contractScanFunc(func(_ context.Context, gotPhoto []byte) ([]domain.Item, error) {
		calls++
		if !bytes.Equal(gotPhoto, original) {
			t.Error("fallback did not receive the original photo")
		}
		if wantErr != nil {
			return nil, wantErr
		}
		return slices.Clone(want), nil
	})
	got, err := New(fallback, lookup).Scan(context.Background(), photo)
	if calls != 1 {
		t.Errorf("fallback calls = %d, want 1", calls)
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("Scan error = %v, want %v", err, wantErr)
	}
	if wantErr == nil && !slices.Equal(got, want) {
		t.Errorf("Scan items = %v, want fallback items %v", got, want)
	}
}

func contractNoOCR(t *testing.T) contractScanFunc {
	return func(context.Context, []byte) ([]domain.Item, error) {
		t.Error("unexpected fallback call")
		return nil, nil
	}
}

func contractNoLookup(t *testing.T) contractLookupFunc {
	return func(context.Context, string) ([]domain.Item, error) {
		t.Error("unexpected lookup call")
		return nil, nil
	}
}

func contractQRPhoto(t *testing.T, raw string, size int, asJPEG bool) []byte {
	t.Helper()
	hints := map[gozxing.EncodeHintType]interface{}{gozxing.EncodeHintType_CHARACTER_SET: "UTF-8"}
	matrix, err := qrcode.NewQRCodeWriter().Encode(raw, gozxing.BarcodeFormat_QR_CODE, size, size, hints)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewPaletted(image.Rect(0, 0, matrix.GetWidth(), matrix.GetHeight()), color.Palette{color.White, color.Black})
	for y := range img.Rect.Dy() {
		row := img.Pix[y*img.Stride : (y+1)*img.Stride]
		for x := range row {
			if matrix.Get(x, y) {
				row[x] = 1
			}
		}
	}
	var photo bytes.Buffer
	if asJPEG {
		err = jpeg.Encode(&photo, img, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(&photo, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return photo.Bytes()
}
