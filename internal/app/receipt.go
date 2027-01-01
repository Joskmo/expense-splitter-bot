package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/vision"
)

type receipt struct {
	updateID int64 // The photo update identifies the expense across confirmation attempts.
	items    []domain.Item
	kept     []int // Positive counts are retained while a line is toggled off.
	excluded []bool
	page     int
	revision *revision
}

type currencyScanner interface {
	ScanCurrency(context.Context, []byte, string) ([]domain.Item, error)
}

func (r request) scanPhoto(d *dialogue) error {
	if e, err := r.checkReceiptEvent(d.eventID, d.currency); e == nil {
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
	if e, err := r.checkReceiptEvent(d.eventID, d.currency); e == nil {
		return err
	}
	x := &receipt{updateID: r.u.ID, items: slices.Clone(items)}
	x.restoreAll()
	return r.previewReceipt(d.eventID, d.currency, x)
}

func (r request) checkReceiptEvent(id, code string) (*domain.Event, error) {
	e := r.loadEvent(id, false)
	if e == nil {
		r.clear()
		return nil, r.denied()
	}
	if e.CurrencyCode() != code {
		return nil, r.currencyChanged(id)
	}
	return e, nil
}

func (r request) startReceiptRevision(id, code string, v revision) error {
	lines := v.draft.Lines
	x := &receipt{revision: &v, items: make([]domain.Item, len(lines))}
	x.page = min(max(v.editorPage, 0), x.lastPage())
	for i, row := range lines {
		x.items[i] = row.Item
	}
	x.restoreAll()
	for i, row := range lines {
		if row.Kept == 0 {
			x.excluded[i] = true
		} else {
			x.kept[i] = row.Kept
		}
	}
	return r.previewReceipt(id, code, x)
}

func (r request) checkReceiptDraft(d *dialogue) (*domain.Event, error) {
	if d.receipt == nil {
		return nil, r.stale()
	}
	v := d.receipt.revision
	if v == nil {
		return r.checkReceiptEvent(d.eventID, d.currency)
	}
	e, x, err := r.revisionCurrent(d.eventID, d.currency, *v)
	if e == nil {
		r.clear()
		return nil, err
	}
	if viewer, ok := e.MemberFor(r.u.UserID); !ok || viewer.ID != x.Payer {
		r.clear()
		return nil, r.denied()
	}
	if x.Deleted {
		r.clear()
		return nil, r.stale()
	}
	return e, nil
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
			item.Amount > 1e12-total {
			return false
		}
		if _, err := item.Portion(item.Units()); err != nil {
			return false
		}
		total += item.Amount
	}
	return true
}

func (r request) excludeItems(d *dialogue, text string) error {
	if e, err := r.checkReceiptDraft(d); e == nil {
		return err
	}
	excluded, ok := exclusions(text, len(d.receipt.items))
	if !ok {
		return r.say(r.m.badExclusions)
	}
	x := *d.receipt
	if text == "0" {
		x.restoreAll()
	} else {
		if x.revision != nil {
			for i, wasExcluded := range x.excluded {
				excluded[i] = excluded[i] || wasExcluded
			}
		}
		x.excluded = excluded
	}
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

func (x *receipt) restoreAll() {
	x.kept = make([]int, len(x.items))
	x.excluded = make([]bool, len(x.items))
	for i, item := range x.items {
		x.kept[i] = item.Units()
	}
}

func (x *receipt) adjustUnits(i, delta int) {
	item := x.items[i]
	keep := x.kept[i] + delta
	if x.excluded[i] {
		// At zero, jump to the first positive-money count. Portion is monotone.
		keep = 1 + sort.Search(item.Units(), func(j int) bool {
			_, err := item.Portion(j + 1)
			return err == nil
		})
	}
	_, err := item.Portion(keep)
	x.excluded = slices.Clone(x.excluded)
	x.excluded[i] = err != nil
	if err == nil {
		x.kept = slices.Clone(x.kept)
		x.kept[i] = keep
	}
}

func (x *receipt) portions() ([]domain.Item, int64, error) {
	items := make([]domain.Item, len(x.items))
	var total int64
	for i, item := range x.items {
		if x.excluded[i] {
			continue
		}
		portion, err := item.Portion(x.kept[i])
		if err != nil {
			return nil, 0, err
		}
		items[i] = portion
		total += portion.Amount
	}
	return items, total, nil
}

func (r request) confirmReceipt(d *dialogue) error {
	if d.step != receiptStep || d.receipt == nil {
		return r.stale()
	}
	x := d.receipt
	_, amount, err := x.portions()
	if err != nil || amount == 0 {
		return r.stale()
	}
	draft := domain.ExpenseDraft{Amount: amount, Comment: r.m.receiptComment, Lines: make([]domain.ReceiptLine, len(x.items))}
	for i, item := range x.items {
		draft.Lines[i].Item = item
		if !x.excluded[i] {
			draft.Lines[i].Kept = x.kept[i]
		}
	}
	if x.revision != nil {
		if e, err := r.checkReceiptDraft(d); e == nil {
			return err
		}
		v := *x.revision
		draft.Comment = v.draft.Comment
		for i, row := range v.draft.Lines {
			draft.Lines[i].For = row.For
		}
		v.draft = draft
		v.editorPage = x.page
		return r.reviewRevision(d.eventID, d.currency, v)
	}
	return r.recordExpense(d, x.updateID, draft)
}
