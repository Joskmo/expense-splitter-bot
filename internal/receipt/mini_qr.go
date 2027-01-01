package receipt

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// ScanCode scans decoded QR text in the event currency without falling back to OCR.
func (s *ScannerChain) ScanCode(ctx context.Context, raw, code string) ([]domain.Item, error) {
	const maxCodeBytes = 16 << 10
	if len(raw) > maxCodeBytes {
		return nil, errors.New("receipt QR code exceeds 16 KiB")
	}
	if !utf8.ValidString(raw) {
		return nil, errors.New("receipt QR code is not valid UTF-8")
	}
	currency := strings.ToUpper(strings.TrimSpace(code))
	if _, err := domain.CurrencyScale(currency); err != nil {
		return nil, err
	}
	items, err := s.scanQRText(ctx, raw, currency)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, errors.New("invalid or unsupported receipt QR code")
	}
	return items, nil
}
