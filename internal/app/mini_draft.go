package app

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

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/vision"
)

// miniChatDraft must be called with the bot lock held. The nonce binds a
// particular keyboard to its user's current, unsaved receipt preview.
func (r request) miniChatDraft(id, nonce string) (*dialogue, error) {
	d := r.steps[r.u.UserID]
	if nonce == "" || d == nil || d.nonce != nonce || d.eventID != id ||
		d.step != receiptStep || d.receipt == nil || d.receipt.revision != nil {
		return nil, MiniError("denied")
	}
	return d, nil
}

func (r request) miniDraft(e *domain.Event, in MiniInput) (*MiniDraft, error) {
	if _, ok := e.MemberFor(r.u.UserID); !ok {
		return nil, MiniError("denied")
	}
	code := e.CurrencyCode()
	if in.DraftID != "" || in.Number == 0 {
		d, err := r.miniChatDraft(e.ID, in.DraftID)
		if err != nil {
			return nil, err
		}
		if in.Number != 0 {
			return nil, MiniError("invalid")
		}
		if d.currency != code || (in.Currency != "" && in.Currency != code) {
			return nil, MiniError("currency")
		}
		x := d.receipt
		if in.Version != 0 || len(x.items) == 0 || len(x.kept) != len(x.items) || len(x.excluded) != len(x.items) {
			return nil, MiniError("stale")
		}
		rows := make([]domain.ReceiptLine, len(x.items))
		for i, item := range x.items {
			rows[i].Item = item
			if !x.excluded[i] {
				rows[i].Kept = x.kept[i]
			}
		}
		draft := r.miniNewReceiptDraft(e, rows)
		draft.ID = d.nonce
		return draft, nil
	}

	if in.Number < 0 {
		return nil, MiniError("invalid")
	}
	i := slices.Index(e.ExpenseNumbers(), in.Number)
	if i < 0 {
		return nil, MiniError("stale")
	}
	x := &e.Expenses[i]
	if !r.revisionIsPayer(e, x) || !x.IsReceipt() {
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
		Lines: miniLines(x.Draft().Lines), Seats: append([]int{}, x.Seats...), Token: miniToken(e),
	}, nil
}

func (r request) miniNewReceiptDraft(e *domain.Event, rows []domain.ReceiptLine) *MiniDraft {
	return &MiniDraft{
		Comment: r.m.receiptComment, Lines: miniLines(rows), Seats: miniSeats(e), Token: miniToken(e),
	}
}

// miniScan uses only the authorized event snapshot and scanner; it runs
// outside the bot lock. The caller revalidates access after scanning.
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
		case currencyScanner:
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
	case errors.Is(err, vision.ErrQuota):
		return nil, MiniError("quota")
	case errors.Is(err, vision.ErrUnavailable), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, MiniError("unavailable")
	case errors.Is(err, vision.ErrUnreadable), err != nil && in.QR != "":
		return nil, MiniError("unreadable")
	case err != nil:
		return nil, MiniError("unavailable")
	case !validItems(items):
		return nil, MiniError("unreadable")
	}

	rows := make([]domain.ReceiptLine, len(items))
	for i, item := range items {
		if !validReceiptName(item.Name, strings.TrimSpace(item.Name)) {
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
