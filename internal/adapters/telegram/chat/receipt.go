package chat

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type receipt struct {
	updateID int64 // The photo update identifies the expense across confirmation attempts.
	snapshot string
	items    []domain.Item
	kept     []int // Positive counts are retained while a line is toggled off.
	excluded []bool
	page     int
	revision *revision
}

func (r request) scanPhoto(d *dialogue) error {
	e, err := r.checkReceiptEvent(d.eventID, d.currency)
	if e == nil {
		return err
	}
	if r.scanner == nil {
		return r.scanFailure(d, application.ErrUnavailable)
	}
	scanner, aware := r.scanner.(application.CurrencyScanner)
	code := d.currency
	if !aware && code != "RUB" {
		return r.show(nil, fmt.Sprintf(r.m.ScanUnsupportedCurrency, code),
			eventButton(r.m.Spend, "spend", d.eventID), r.backButton(d.eventID))
	}
	snapshot := application.Snapshot(e)
	select {
	case r.runtime.Scans <- struct{}{}:
		defer func() { <-r.runtime.Scans }()
	default:
		return r.scanFailure(d, application.ErrUnavailable)
	}
	r = r.withScanProgress()
	var items []domain.Item
	var scanErr error
	// Release only the Users gate; the Chats gate still orders chat updates.
	r.lease.Outside(func() {
		photo, err := r.tg.Photo(r.ctx, r.u.PhotoID)
		if err != nil {
			scanErr = application.ErrUnavailable
			return
		}
		if r.ctx.Err() != nil {
			return
		}
		if aware {
			items, scanErr = scanner.ScanCurrency(r.ctx, photo, code)
		} else {
			items, scanErr = r.scanner.Scan(r.ctx, photo)
		}
	})
	if r.ctx.Err() != nil || r.dialog() != d {
		return nil
	}
	found, blocked, err := r.reloadActor()
	if r.ctx.Err() != nil {
		return nil
	}
	switch {
	case err != nil:
		return r.accessError()
	case blocked:
		r.clear()
		return r.accessBlocked()
	case !found:
		r.clear()
		return r.accessRequired()
	}
	e, err = r.checkReceiptEvent(d.eventID, code)
	if e == nil {
		return err
	}
	if r.ctx.Err() != nil {
		return nil
	}
	if application.Snapshot(e) != snapshot {
		return r.staleReceipt(d.eventID)
	}
	if scanErr != nil {
		return r.scanFailure(d, scanErr)
	}
	if !application.ValidItems(items) {
		return r.scanFailure(d, application.ErrUnreadable)
	}
	x := &receipt{updateID: r.u.ID, snapshot: snapshot, items: slices.Clone(items)}
	x.restoreAll()
	return r.previewReceipt(d.eventID, code, x)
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

func (r request) staleReceipt(id string) error {
	return r.show(nil, r.m.Stale, eventButton(r.m.BackToScan, "scan", id), r.backButton(id))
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
		e, err := r.checkReceiptEvent(d.eventID, d.currency)
		if e == nil {
			return nil, err
		}
		if d.receipt.snapshot != application.Snapshot(e) {
			return nil, r.staleReceipt(d.eventID)
		}
		return e, nil
	}
	e, x, err := r.revisionCurrent(d.eventID, d.currency, *v)
	if e == nil {
		r.clear()
		return nil, err
	}
	if !r.actor().IsPayer(e, x) {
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
	text := r.m.ScanUnavailable
	switch {
	case errors.Is(err, domain.ErrCurrencyMismatch):
		r.clear()
		text = fmt.Sprintf(r.m.ScanCurrencyMismatch, d.currency)
	case errors.Is(err, application.ErrQuota):
		r.clear()
		text = r.m.ScanQuota
	case errors.Is(err, application.ErrUnreadable):
		text = r.m.ScanUnreadable
	}
	return r.say(text, eventButton(r.m.Spend, "spend", d.eventID), r.backButton(d.eventID))
}

func (r request) excludeItems(d *dialogue, text string) error {
	if e, err := r.checkReceiptDraft(d); e == nil {
		return err
	}
	excluded, ok := exclusions(text, len(d.receipt.items))
	if !ok {
		return r.say(r.m.BadExclusions)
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
	draft := domain.ExpenseDraft{Amount: amount, Comment: r.m.ReceiptComment, Lines: make([]domain.ReceiptLine, len(x.items))}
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
