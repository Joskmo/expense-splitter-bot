package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/vision"
)

type receipt struct {
	updateID int64 // The photo update identifies the expense across confirmation attempts.
	items    []domain.Item
	excluded []bool
	page     int
}

type currencyScanner interface {
	ScanCurrency(context.Context, []byte, string) ([]domain.Item, error)
}

func (r request) scanPhoto(d *dialogue) error {
	if ok, err := r.checkReceiptEvent(d.eventID, d.currency); !ok {
		return err
	}
	if r.scanner == nil {
		return r.scanFailure(d, vision.ErrUnavailable)
	}
	scanner, aware := r.scanner.(currencyScanner)
	if !aware && d.currency != "RUB" {
		return r.show(nil, fmt.Sprintf(r.m.scanUnsupportedCurrency, d.currency),
			eventButton(r.m.spend, "spend", d.eventID), r.backButton(d.eventID))
	}
	r = r.withScanProgress()
	photo, err := r.tg.Photo(r.ctx, r.u.PhotoID)
	if err != nil {
		return r.scanFailure(d, vision.ErrUnavailable)
	}
	var items []domain.Item
	if aware {
		items, err = scanner.ScanCurrency(r.ctx, photo, d.currency)
	} else {
		items, err = r.scanner.Scan(r.ctx, photo)
	}
	if err != nil {
		return r.scanFailure(d, err)
	}
	if !validItems(items) {
		return r.scanFailure(d, vision.ErrUnreadable)
	}
	x := &receipt{updateID: r.u.ID, items: slices.Clone(items), excluded: make([]bool, len(items))}
	return r.previewReceipt(d.eventID, d.currency, x)
}

func (r request) checkReceiptEvent(id, code string) (bool, error) {
	e := r.loadEvent(id, false)
	if e == nil {
		r.clear()
		return false, r.denied()
	}
	if e.CurrencyCode() != code {
		return false, r.currencyChanged(id)
	}
	return true, nil
}

func (r request) scanFailure(d *dialogue, err error) error {
	text := r.m.scanUnavailable
	switch {
	case errors.Is(err, domain.ErrCurrencyMismatch):
		r.clear()
		text = fmt.Sprintf(r.m.scanCurrencyMismatch, d.currency)
	case errors.Is(err, vision.ErrQuota):
		r.clear()
		text = r.m.scanQuota
	case errors.Is(err, vision.ErrUnreadable):
		text = r.m.scanUnreadable
	}
	return r.say(text, eventButton(r.m.spend, "spend", d.eventID), r.backButton(d.eventID))
}

func validItems(items []domain.Item) bool {
	if len(items) == 0 || len(items) > 80 {
		return false
	}
	var total int64
	for _, item := range items {
		if strings.TrimSpace(item.Name) == "" || !utf8.ValidString(item.Name) || utf8.RuneCountInString(item.Name) > 80 ||
			item.Amount <= 0 || item.Amount > 1e12-total {
			return false
		}
		total += item.Amount
	}
	return true
}

func (r request) excludeItems(d *dialogue, text string) error {
	excluded, ok := exclusions(text, len(d.receipt.items))
	if !ok {
		if ok, err := r.checkReceiptEvent(d.eventID, d.currency); !ok {
			return err
		}
		return r.say(r.m.badExclusions)
	}
	x := *d.receipt
	x.excluded = excluded
	return r.previewReceipt(d.eventID, d.currency, &x)
}

func exclusions(text string, count int) ([]bool, bool) {
	excluded := make([]bool, count)
	if text == "0" {
		return excluded, true
	}
	for _, s := range strings.Split(text, ",") {
		n, ok := pageNumber(strings.TrimSpace(s))
		if !ok || n == 0 || n > count {
			return nil, false
		}
		excluded[n-1] = true
	}
	return excluded, true
}

func (r request) confirmReceipt(d *dialogue) error {
	x := d.receipt
	var items []domain.Item
	var amount int64
	for i, item := range x.items {
		if !x.excluded[i] {
			items = append(items, item)
			amount += item.Amount
		}
	}
	if amount == 0 {
		return r.stale()
	}
	return r.recordExpense(d, x.updateID, amount, r.m.receiptComment, items)
}
