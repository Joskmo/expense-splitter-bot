package app

import (
	"context"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	miniScanConcurrency = 2
	miniPhotoLimit      = 5
	miniPhotoWindow     = 10 * time.Minute
	miniQRLimit         = 15
	miniQRWindow        = time.Minute
)

const (
	miniScanCompletionTimeout = 3 * time.Second
	miniScanCompletionRetry   = 10 * time.Millisecond
)

type miniScanRate struct {
	photos []time.Time
	qr     []time.Time
}

func (b *Bot) miniScanAction(ctx context.Context, u MiniUser, in MiniInput) (MiniOutput, error) {
	r, e, err := b.miniBeginScan(ctx, u, in)
	if err != nil {
		return MiniOutput{}, err
	}
	defer func() { <-b.miniScanSlots }()

	// The scanner receives only the read snapshot; chat and other requests can proceed.
	token := miniToken(e)
	draft, scanErr := r.miniScan(e, in)

	if err := b.miniLockScanCompletion(ctx); err != nil {
		return MiniOutput{}, err
	}
	defer b.mu.Unlock()
	if ctx.Err() != nil {
		return MiniOutput{}, MiniError("unavailable")
	}
	r, err = b.miniRequest(ctx, u)
	if err != nil {
		return MiniOutput{}, err
	}
	e, err = r.miniLoad(in.EventID)
	if err != nil {
		return MiniOutput{}, err
	}
	if miniToken(e) != token {
		return MiniOutput{}, MiniError("stale")
	}
	if scanErr != nil {
		return MiniOutput{}, miniPublicError(scanErr)
	}
	out, err := r.miniOutput(e)
	if err != nil {
		return MiniOutput{}, err
	}
	out.Draft = draft
	return out, nil
}

// miniLockScanCompletion waits only after scanning, so brief contention doesn't waste the result.
func (b *Bot) miniLockScanCompletion(ctx context.Context) error {
	if b.mu.TryLock() {
		return nil
	}
	wait, cancel := context.WithTimeout(ctx, miniScanCompletionTimeout)
	defer cancel()
	retry := time.NewTicker(miniScanCompletionRetry)
	defer retry.Stop()
	for {
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return MiniError("unavailable")
			}
			return MiniError("busy")
		case <-retry.C:
			if wait.Err() == nil && b.mu.TryLock() {
				return nil
			}
		}
	}
}

func (b *Bot) miniBeginScan(ctx context.Context, u MiniUser, in MiniInput) (request, *domain.Event, error) {
	if !b.mu.TryLock() {
		return request{}, nil, MiniError("busy")
	}
	defer b.mu.Unlock()
	r, err := b.miniRequest(ctx, u)
	if err != nil {
		return request{}, nil, err
	}
	e, err := r.miniLoad(in.EventID)
	if err != nil {
		return request{}, nil, err
	}
	if (in.QR == "") == (in.Image == "") {
		return request{}, nil, MiniError("invalid")
	}
	if err := b.miniReserveScan(u.ID, in.Image != "", time.Now()); err != nil {
		return request{}, nil, err
	}
	return r, e, nil
}

// miniReserveScan runs under mu after admission and membership checks.
func (b *Bot) miniReserveScan(uid int64, photo bool, now time.Time) error {
	if b.miniScanRates == nil {
		b.miniScanRates = make(map[int64]miniScanRate)
	}
	for id, rate := range b.miniScanRates {
		rate.photos = miniRecentScans(rate.photos, now.Add(-miniPhotoWindow))
		rate.qr = miniRecentScans(rate.qr, now.Add(-miniQRWindow))
		if len(rate.photos)+len(rate.qr) == 0 {
			delete(b.miniScanRates, id)
		} else {
			b.miniScanRates[id] = rate
		}
	}
	rate := b.miniScanRates[uid]
	if (photo && len(rate.photos) >= miniPhotoLimit) || (!photo && len(rate.qr) >= miniQRLimit) {
		return MiniError("limited")
	}
	if b.miniScanSlots == nil {
		b.miniScanSlots = make(chan struct{}, miniScanConcurrency)
	}
	select {
	case b.miniScanSlots <- struct{}{}:
	default:
		return MiniError("busy")
	}
	if photo {
		rate.photos = append(rate.photos, now)
	} else {
		rate.qr = append(rate.qr, now)
	}
	b.miniScanRates[uid] = rate
	return nil
}

func miniRecentScans(times []time.Time, cutoff time.Time) []time.Time {
	for i, t := range times {
		if t.After(cutoff) {
			return times[i:]
		}
	}
	return nil
}
