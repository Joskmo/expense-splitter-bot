package miniapp

import (
	"context"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	miniPhotoLimit            = 5
	miniPhotoWindow           = 10 * time.Minute
	miniQRLimit               = 15
	miniQRWindow              = time.Minute
	miniScanCompletionTimeout = 3 * time.Second
)

type scanRate struct {
	photos []time.Time
	qr     []time.Time
}

func (s *Service) scanAction(ctx context.Context, u MiniUser, in MiniInput) (MiniOutput, error) {
	r, e, err := s.beginScan(ctx, u, in)
	if err != nil {
		return MiniOutput{}, err
	}
	defer func() { <-s.runtime.Scans }()

	// The scanner receives only the read snapshot; chat and other requests can proceed.
	token := application.Snapshot(e)
	draft, scanErr := r.miniScan(e, in)

	wait, cancel := context.WithTimeout(ctx, miniScanCompletionTimeout)
	lease, err := s.runtime.Users.Acquire(wait, u.ID)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return MiniOutput{}, MiniError("unavailable")
		}
		return MiniOutput{}, MiniError("busy")
	}
	defer lease.Release()
	if ctx.Err() != nil {
		return MiniOutput{}, MiniError("unavailable")
	}
	r, err = s.admit(ctx, u)
	if err != nil {
		return MiniOutput{}, err
	}
	e, err = r.miniLoad(in.EventID)
	if err != nil {
		return MiniOutput{}, err
	}
	if application.Snapshot(e) != token {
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

func (s *Service) beginScan(ctx context.Context, u MiniUser, in MiniInput) (request, *domain.Event, error) {
	lease, ok := s.runtime.Users.Try(u.ID)
	if !ok {
		return request{}, nil, MiniError("busy")
	}
	defer lease.Release()
	r, err := s.admit(ctx, u)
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
	if err := s.reserveScan(u.ID, in.Image != "", time.Now()); err != nil {
		return request{}, nil, err
	}
	return r, e, nil
}

func (s *Service) reserveScan(uid int64, photo bool, now time.Time) error {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	if s.rates == nil {
		s.rates = make(map[int64]scanRate)
	}
	for id, rate := range s.rates {
		rate.photos = recentScans(rate.photos, now.Add(-miniPhotoWindow))
		rate.qr = recentScans(rate.qr, now.Add(-miniQRWindow))
		if len(rate.photos)+len(rate.qr) == 0 {
			delete(s.rates, id)
		} else {
			s.rates[id] = rate
		}
	}
	rate := s.rates[uid]
	if (photo && len(rate.photos) >= miniPhotoLimit) || (!photo && len(rate.qr) >= miniQRLimit) {
		return MiniError("limited")
	}
	select {
	case s.runtime.Scans <- struct{}{}:
	default:
		return MiniError("busy")
	}
	if photo {
		rate.photos = append(rate.photos, now)
	} else {
		rate.qr = append(rate.qr, now)
	}
	s.rates[uid] = rate
	return nil
}

func recentScans(times []time.Time, cutoff time.Time) []time.Time {
	for i, t := range times {
		if t.After(cutoff) {
			return times[i:]
		}
	}
	return nil
}
