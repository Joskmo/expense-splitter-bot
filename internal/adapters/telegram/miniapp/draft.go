package miniapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// chatDraft reads the preview while the actor's Users lane is held.
func (r request) chatDraft(id, nonce string) (telegram.Draft, bool) {
	if nonce == "" || r.chat == nil {
		return telegram.Draft{}, false
	}
	return r.chat.Draft(r.ID, id, nonce)
}

func (r request) miniDraft(e *domain.Event, in MiniInput) (*MiniDraft, error) {
	if _, ok := e.MemberFor(r.ID); !ok {
		return nil, MiniError("denied")
	}
	code := e.CurrencyCode()
	if in.DraftID != "" || in.Number == 0 {
		draft, ok := r.chatDraft(e.ID, in.DraftID)
		if !ok {
			return nil, MiniError("denied")
		}
		if in.Number != 0 {
			return nil, MiniError("invalid")
		}
		if draft.Currency != code || (in.Currency != "" && in.Currency != code) {
			return nil, MiniError("currency")
		}
		if in.Version != 0 || len(draft.Lines) == 0 || draft.Snapshot != application.Snapshot(e) {
			return nil, MiniError("stale")
		}
		out := r.miniNewReceiptDraft(e, draft.Lines)
		out.ID = in.DraftID
		return out, nil
	}

	if in.Number < 0 {
		return nil, MiniError("invalid")
	}
	i := slices.Index(e.ExpenseNumbers(), in.Number)
	if i < 0 {
		return nil, MiniError("stale")
	}
	x := &e.Expenses[i]
	if !r.IsPayer(e, x) || !x.IsReceipt() {
		return nil, MiniError("denied")
	}
	if x.Deleted || (in.Version != 0 && in.Version != x.Version()) {
		return nil, MiniError("stale")
	}
	if in.Currency != "" && in.Currency != code {
		return nil, MiniError("currency")
	}
	return &MiniDraft{
		Number: in.Number, Version: x.Version(), Comment: x.Comment,
		Lines: miniLines(x.Draft().Lines), Seats: append([]int{}, x.Seats...), Token: application.Snapshot(e),
	}, nil
}

func (r request) miniNewReceiptDraft(e *domain.Event, rows []domain.ReceiptLine) *MiniDraft {
	return &MiniDraft{
		Comment: r.m.ReceiptComment, Lines: miniLines(rows), Seats: miniSeats(e), Token: application.Snapshot(e),
	}
}

// miniScan uses only the authorized event snapshot and scanner; it runs
// outside the user lane. The caller revalidates access after scanning.
func (r request) miniScan(e *domain.Event, in MiniInput) (*MiniDraft, error) {
	if r.ctx.Err() != nil {
		return nil, MiniError("unavailable")
	}
	if (in.QR == "") == (in.Image == "") {
		return nil, MiniError("invalid")
	}
	code := e.CurrencyCode()
	if in.Currency != "" && in.Currency != code {
		return nil, MiniError("currency")
	}

	var items []domain.Item
	var err error
	if in.QR != "" {
		const maxQRBytes = 16 << 10
		if len(in.QR) > maxQRBytes || !utf8.ValidString(in.QR) || strings.TrimSpace(in.QR) == "" {
			return nil, MiniError("invalid")
		}
		scanner, ok := r.scanner.(interface {
			ScanCode(context.Context, string, string) ([]domain.Item, error)
		})
		if !ok {
			return nil, MiniError("unavailable")
		}
		items, err = scanner.ScanCode(r.ctx, in.QR, code)
	} else {
		photo, decodeErr := miniDecodeReceiptImage(in.Image)
		if r.ctx.Err() != nil {
			return nil, MiniError("unavailable")
		}
		if decodeErr != nil {
			return nil, decodeErr
		}
		switch scanner := r.scanner.(type) {
		case nil:
			return nil, MiniError("unavailable")
		case application.CurrencyScanner:
			items, err = scanner.ScanCurrency(r.ctx, photo, code)
		default:
			if code != "RUB" {
				return nil, MiniError("currency")
			}
			items, err = r.scanner.Scan(r.ctx, photo)
		}
	}
	if r.ctx.Err() != nil {
		return nil, MiniError("unavailable")
	}
	switch {
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return nil, MiniError("currency")
	case errors.Is(err, application.ErrQuota):
		return nil, MiniError("quota")
	case errors.Is(err, application.ErrUnavailable), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, MiniError("unavailable")
	case errors.Is(err, application.ErrUnreadable), err != nil && in.QR != "":
		return nil, MiniError("unreadable")
	case err != nil:
		return nil, MiniError("unavailable")
	case !application.ValidItems(items):
		return nil, MiniError("unreadable")
	}

	rows := make([]domain.ReceiptLine, len(items))
	for i, item := range items {
		if !application.ValidReceiptName(item.Name, strings.TrimSpace(item.Name)) {
			return nil, MiniError("unreadable")
		}
		rows[i] = domain.ReceiptLine{Item: item, Kept: item.Units()}
	}
	return r.miniNewReceiptDraft(e, rows), nil
}

func miniDecodeReceiptImage(encoded string) ([]byte, error) {
	const (
		maxBytes  = 10 << 20
		maxPixels = 16_000_000
	)
	if len(encoded) > base64.StdEncoding.EncodedLen(maxBytes) || strings.ContainsAny(encoded, "\r\n") {
		return nil, MiniError("invalid")
	}
	photo, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(photo) > maxBytes {
		return nil, MiniError("invalid")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(photo))
	if err != nil || (format != "jpeg" && format != "png") ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxPixels/cfg.Height {
		return nil, MiniError("invalid")
	}
	return photo, nil
}
