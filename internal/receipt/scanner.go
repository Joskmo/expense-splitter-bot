package receipt

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const legacyCurrency = "RUB"

type Scanner interface {
	Scan(context.Context, []byte) ([]domain.Item, error)
}

type currencyScanner interface {
	ScanCurrency(context.Context, []byte, string) ([]domain.Item, error)
}

type Lookup interface {
	Fetch(ctx context.Context, raw string) ([]domain.Item, error)
}

// ScannerChain reads the receipt QR before resorting to the fallback scanner.
type ScannerChain struct {
	fallback Scanner
	lookup   Lookup
}

// New requires a fallback scanner; lookup may be nil.
func New(fallback Scanner, lookup Lookup) *ScannerChain {
	return &ScannerChain{fallback: fallback, lookup: lookup}
}

func (s *ScannerChain) Scan(ctx context.Context, photo []byte) ([]domain.Item, error) {
	items, err := s.scanQR(ctx, photo, legacyCurrency)
	// Legacy callers treat a foreign QR as unusable and still try OCR.
	if err != domain.ErrCurrencyMismatch && (items != nil || err != nil) {
		return items, err
	}
	return s.fallback.Scan(ctx, photo)
}

// ScanCurrency scans a receipt in the event currency without converting amounts.
func (s *ScannerChain) ScanCurrency(ctx context.Context, photo []byte, code string) ([]domain.Item, error) {
	currency := strings.ToUpper(strings.TrimSpace(code))
	if _, err := domain.CurrencyScale(currency); err != nil {
		return nil, err
	}
	items, err := s.scanQR(ctx, photo, currency)
	if items != nil || err != nil {
		return items, err
	}
	if fallback, ok := s.fallback.(currencyScanner); ok {
		return fallback.ScanCurrency(ctx, photo, code)
	}
	if currency != legacyCurrency {
		return nil, errors.New("receipt fallback does not support the event currency")
	}
	return s.fallback.Scan(ctx, photo)
}

func (s *ScannerChain) scanQR(ctx context.Context, photo []byte, code string) ([]domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.scanQRText(ctx, readQR(ctx, photo), code)
}

// scanQRText returns no items and no error when the QR cannot supply usable receipt items.
func (s *ScannerChain) scanQRText(ctx context.Context, raw, code string) ([]domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	items, declared := jsonItems(raw)
	if items == nil {
		declared = jsonReceiptCurrency(raw)
	}
	if declared != "" && declared != code {
		return nil, domain.ErrCurrencyMismatch
	}
	if items != nil {
		if declared == "" && code != legacyCurrency {
			return nil, nil
		}
		return items, nil
	}
	// Only literal fiscal fields, never a URL, may reach the configured lookup.
	total := fiscalTotal(raw)
	if total == 0 {
		return nil, nil
	}
	if code != legacyCurrency {
		return nil, domain.ErrCurrencyMismatch
	}
	if s.lookup == nil {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := s.lookup.Fetch(ctx, raw)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil || !validItems(items, total) {
		return nil, nil
	}
	return items, nil
}

func readQR(ctx context.Context, photo []byte) string {
	const maxPixels = 16_000_000
	cfg, format, err := image.DecodeConfig(bytes.NewReader(photo))
	if err != nil || (format != "jpeg" && format != "png") ||
		cfg.Width < 21 || cfg.Height < 21 || cfg.Width > maxPixels/cfg.Height || ctx.Err() != nil {
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(photo))
	if err != nil || ctx.Err() != nil {
		return ""
	}
	source := gozxing.NewLuminanceSourceFromImage(img)
	if raw := scanQRRegions(ctx, source, false); raw != "" || ctx.Err() != nil {
		return raw
	}
	// Finder patterns are searched row by row. One quarter turn makes the
	// search run across the other axis; resampling also changes the sampling
	// grid and smooths jagged printed edges before local binarization.
	rotated, err := source.RotateCounterClockwise()
	if err != nil {
		return ""
	}
	if raw := scanQRRegions(ctx, rotated, true); raw != "" || ctx.Err() != nil {
		return raw
	}
	// Partial JPEG MCU blocks at the original right and bottom edges can
	// shift the QR sampling grid after rotation. Trim those edges only in
	// the last two search views, leaving the original photo untouched.
	const jpegBlockSize = 16
	var trimRight, trimBottom int
	if format == "jpeg" && cfg.Width >= 512 && cfg.Height >= 512 {
		trimRight, trimBottom = cfg.Width%jpegBlockSize, cfg.Height%jpegBlockSize
	}
	align := trimRight != 0 || trimBottom != 0
	third := rotated
	if align {
		third, err = rotated.Crop(0, trimRight, cfg.Height-trimBottom, cfg.Width-trimRight)
		if err != nil {
			return ""
		}
	}
	if raw := scanQRRegions(ctx, third, false); raw != "" || ctx.Err() != nil {
		return raw
	}
	// Cropping returns an RGBLuminanceSource that cannot rotate. Rotate the
	// uncropped source again before applying the same trim at 180 degrees.
	rotated, err = rotated.RotateCounterClockwise()
	if err != nil || ctx.Err() != nil {
		return ""
	}
	if align {
		rotated, err = rotated.Crop(trimRight, trimBottom, cfg.Width-trimRight, cfg.Height-trimBottom)
		if err != nil {
			return ""
		}
	}
	return scanQRRegions(ctx, rotated, true)
}

func scanQRRegions(ctx context.Context, source gozxing.LuminanceSource, resample bool) string {
	decode := func(region gozxing.LuminanceSource) string {
		if ctx.Err() != nil {
			return ""
		}
		if resample {
			region = resampleQR(region)
			if region == nil || ctx.Err() != nil {
				return ""
			}
		}
		return decodeQR(ctx, region)
	}
	if raw := decode(source); raw != "" {
		return raw
	}

	// A small QR can be crowded out by finder-like marks elsewhere on a page.
	// Overlap the halves so a QR near a crop boundary still gets a full view.
	w, h := source.GetWidth(), source.GetHeight()
	for _, ys := range qrSpans(h) {
		for _, xs := range qrSpans(w) {
			if ctx.Err() != nil {
				return ""
			}
			if xs.size == w && ys.size == h {
				continue
			}
			region, err := source.Crop(xs.start, ys.start, xs.size, ys.size)
			if err != nil {
				continue
			}
			if raw := decode(region); raw != "" {
				return raw
			}
		}
	}
	return ""
}

type qrSearchStopped struct{}

func decodeQR(ctx context.Context, source gozxing.LuminanceSource) (raw string) {
	bitmap, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(source))
	if err != nil {
		return ""
	}
	// gozxing checks finder triples in cubic time. Its point callback has no
	// error return; unwind only this attempt when the search exceeds its budget.
	defer func() {
		if stopped := recover(); stopped != nil && stopped != (qrSearchStopped{}) {
			panic(stopped)
		}
	}()
	const maxCandidates = 64
	candidates := 0
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
		gozxing.DecodeHintType_NEED_RESULT_POINT_CALLBACK: gozxing.ResultPointCallback(func(gozxing.ResultPoint) {
			candidates++
			if candidates > maxCandidates || ctx.Err() != nil {
				panic(qrSearchStopped{})
			}
		}),
	})
	if err != nil {
		return ""
	}
	return result.GetText()
}

type qrSpan struct{ start, size int }

func qrSpans(size int) []qrSpan {
	const minSplitSize = 512
	if size < minSplitSize {
		return []qrSpan{{0, size}}
	}
	tile := size/2 + size/8
	return []qrSpan{{0, tile}, {size - tile, tile}}
}

func resampleQR(src gozxing.LuminanceSource) gozxing.LuminanceSource {
	const num, den = 3, 4
	sw, sh := src.GetWidth(), src.GetHeight()
	w, h := sw*num/den, sh*num/den
	if w < 21 || h < 21 {
		return nil
	}
	srcPixels := src.GetMatrix()
	dst := make([]byte, w*h)
	const unit = 256
	for y := 0; y < h; y++ {
		sy := max(0, ((2*y+1)*den*unit/num-unit)/2)
		y0, fy := sy/unit, sy%unit
		y1 := min(y0+1, sh-1)
		for x := 0; x < w; x++ {
			sx := max(0, ((2*x+1)*den*unit/num-unit)/2)
			x0, fx := sx/unit, sx%unit
			x1 := min(x0+1, sw-1)
			a := (unit-fx)*int(srcPixels[y0*sw+x0]) + fx*int(srcPixels[y0*sw+x1])
			b := (unit-fx)*int(srcPixels[y1*sw+x0]) + fx*int(srcPixels[y1*sw+x1])
			dst[y*w+x] = byte(((unit-fy)*a + fy*b + unit*unit/2) / (unit * unit))
		}
	}
	scaled, _ := gozxing.NewPlanarYUVLuminanceSource(dst, w, h, 0, 0, w, h, false)
	return scaled
}
