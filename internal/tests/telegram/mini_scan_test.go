package telegram_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"slices"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const miniScanJSON = `{"currency":"EUR","totalSum":1250,"items":[{"name":"Bread","sum":1250,"quantity":2}]}`

func miniScanFixture(t *testing.T, scanner application.Scanner, currency string) (context.Context, *contractHarness, miniapp.MiniUser, *miniapp.MiniEvent) {
	t.Helper()
	h := newContractHarness(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	h.bot = bot.New(h.db, nil, scanner, contractUsername, contractOwner, h.db)
	owner := miniapp.MiniUser{ID: contractOwner, Name: "Owner", Language: "en"}
	out, err := h.bot.Mini(ctx, owner, miniapp.MiniInput{
		Action: "create", Title: "Scan test", Currency: currency, RequestID: "mini-scan-fixture",
	})
	if err != nil || out.Event == nil {
		t.Fatalf("create scan event: event=%+v, err=%v", out.Event, err)
	}
	return ctx, h, owner, out.Event
}

func miniScanPNG(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func requireMiniScanError(t *testing.T, out miniapp.MiniOutput, err error, want miniapp.MiniError) {
	t.Helper()
	if !errors.Is(err, want) || out.Draft != nil || out.Saved {
		t.Fatalf("scan error=%v, draft=%+v, saved=%t; want %q without a draft or save", err, out.Draft, out.Saved, want)
	}
}

func TestMiniScanDirectJSONWithoutVision(t *testing.T) {
	ctx, h, owner, event := miniScanFixture(t, receipt.New(nil, nil), "EUR")
	out, err := h.bot.Mini(ctx, owner, miniapp.MiniInput{Action: "scan", EventID: event.ID, QR: miniScanJSON})
	if err != nil || out.Draft == nil || out.Event == nil {
		t.Fatalf("scan direct JSON: draft=%+v, event=%+v, err=%v", out.Draft, out.Event, err)
	}
	draft := out.Draft
	if out.Saved || len(out.Event.Expenses) != 0 || draft.Token != event.Token || !slices.Equal(draft.Seats, []int{event.Me}) {
		t.Fatalf("expected an unsaved draft for the current roster, got draft=%+v, expenses=%+v, saved=%t", draft, out.Event.Expenses, out.Saved)
	}
	if len(draft.Lines) != 1 {
		t.Fatalf("draft lines=%+v, want one line", draft.Lines)
	}
	if line := draft.Lines[0]; line.Name != "Bread" || line.Amount != 1250 || line.Quantity != 2 || line.Kept != 2 || len(line.Targets) != 0 {
		t.Fatalf("draft line=%+v, want two kept units of Bread totaling 1250 minor units", line)
	}
}

func TestMiniScanRejectsForeignReceiptCurrency(t *testing.T) {
	ctx, h, owner, event := miniScanFixture(t, receipt.New(nil, nil), "RUB")
	out, err := h.bot.Mini(ctx, owner, miniapp.MiniInput{
		Action: "scan", EventID: event.ID, QR: miniScanJSON, Currency: event.Currency,
	})
	requireMiniScanError(t, out, err, "currency")
}

func TestMiniScanDeniesUnknownUserAndOutsider(t *testing.T) {
	scanner := &contractScanner{items: []domain.Item{{Name: "Bread", Amount: 1250, Quantity: 1}}}
	ctx, h, _, event := miniScanFixture(t, scanner, "RUB")
	const outsider = 30
	if err := h.db.SetUser(ctx, outsider, false, contractOwner); err != nil {
		t.Fatalf("admit outsider without event membership: %v", err)
	}
	in := miniapp.MiniInput{Action: "scan", EventID: event.ID, Image: miniScanPNG(t)}
	for _, user := range []miniapp.MiniUser{{ID: 31, Name: "Unknown"}, {ID: outsider, Name: "Outsider"}} {
		t.Run(user.Name, func(t *testing.T) {
			out, err := h.bot.Mini(ctx, user, in)
			requireMiniScanError(t, out, err, "denied")
		})
	}
	if calls := len(scanner.photos); calls != 0 {
		t.Fatalf("denied requests reached the scanner %d times", calls)
	}
}

func TestMiniScanQuotaDoesNotRetry(t *testing.T) {
	scanner := &contractScanner{err: vision.ErrQuota}
	ctx, h, owner, event := miniScanFixture(t, scanner, "RUB")
	out, err := h.bot.Mini(ctx, owner, miniapp.MiniInput{Action: "scan", EventID: event.ID, Image: miniScanPNG(t)})
	requireMiniScanError(t, out, err, "quota")
	if calls := len(scanner.photos); calls != 1 {
		t.Fatalf("quota response made %d scanner calls, want 1", calls)
	}
}

type miniScanRateProbe struct {
	contractScanner
	chain *receipt.ScannerChain
	codes int
}

func (s *miniScanRateProbe) ScanCode(ctx context.Context, raw, currency string) ([]domain.Item, error) {
	s.codes++
	return s.chain.ScanCode(ctx, raw, currency)
}

func TestMiniScanRateLimitsQRAndPhotoSeparately(t *testing.T) {
	scanner := &miniScanRateProbe{
		contractScanner: contractScanner{items: []domain.Item{{Name: "Bread", Amount: 1250, Quantity: 1}}},
		chain:           receipt.New(nil, nil),
	}
	ctx, h, owner, event := miniScanFixture(t, scanner, "RUB")
	for _, tc := range []struct {
		name  string
		in    miniapp.MiniInput
		limit int
	}{
		{"QR", miniapp.MiniInput{Action: "scan", EventID: event.ID, QR: `{"currency":"RUB","totalSum":1250,"items":[{"name":"Bread","sum":1250}]}`}, 15},
		{"photo", miniapp.MiniInput{Action: "scan", EventID: event.ID, Image: miniScanPNG(t)}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := 1; i <= tc.limit; i++ {
				out, err := h.bot.Mini(ctx, owner, tc.in)
				if err != nil || out.Draft == nil {
					t.Fatalf("scan %d of %d: draft=%+v, err=%v", i, tc.limit, out.Draft, err)
				}
			}
			out, err := h.bot.Mini(ctx, owner, tc.in)
			requireMiniScanError(t, out, err, "limited")
		})
	}
	if scanner.codes != 15 || len(scanner.photos) != 5 {
		t.Fatalf("scanner received %d QR and %d photo calls, want 15 and 5", scanner.codes, len(scanner.photos))
	}
}

type miniScanFunc func(context.Context, []byte) ([]domain.Item, error)

func (f miniScanFunc) Scan(ctx context.Context, photo []byte) ([]domain.Item, error) {
	return f(ctx, photo)
}

func TestMiniScanRejectsDraftAfterConcurrentRosterEdit(t *testing.T) {
	started, release := make(chan struct{}, 1), make(chan struct{})
	scanner := miniScanFunc(func(ctx context.Context, _ []byte) ([]domain.Item, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-release:
			return []domain.Item{{Name: "Bread", Amount: 1250, Quantity: 1}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	ctx, h, owner, event := miniScanFixture(t, scanner, "RUB")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		out miniapp.MiniOutput
		err error
	}
	request := func(in miniapp.MiniInput) <-chan result {
		done := make(chan result, 1)
		go func() {
			out, err := h.bot.Mini(ctx, owner, in)
			done <- result{out, err}
		}()
		return done
	}
	await := func(action string, done <-chan result) result {
		select {
		case res := <-done:
			return res
		case <-ctx.Done():
			t.Fatalf("waiting for %s: %v", action, ctx.Err())
			return result{}
		}
	}

	scan := request(miniapp.MiniInput{Action: "scan", EventID: event.ID, Image: miniScanPNG(t)})
	select {
	case <-started:
	case res := <-scan:
		t.Fatalf("photo scan returned before entering scanner: %+v", res)
	case <-ctx.Done():
		t.Fatalf("waiting for scanner to start: %v", ctx.Err())
	}

	edit := await("roster edit while scanner is blocked", request(miniapp.MiniInput{
		Action: "addMember", EventID: event.ID, Name: "New participant", Sponsor: event.Me,
	}))
	if edit.err != nil || edit.out.Event == nil || edit.out.Event.Token == event.Token || edit.out.Event.People != event.People+1 {
		t.Fatalf("roster edit did not add an active participant: event=%+v, err=%v", edit.out.Event, edit.err)
	}
	close(release)
	res := await("scan to finish", scan)
	requireMiniScanError(t, res.out, res.err, "stale")

	current := await("reopening event after stale scan", request(miniapp.MiniInput{Action: "open", EventID: event.ID}))
	if current.err != nil || current.out.Event == nil || current.out.Event.Token != edit.out.Event.Token || len(current.out.Event.Expenses) != 0 {
		t.Fatalf("stale scan must preserve the roster and save no expense: event=%+v, err=%v", current.out.Event, current.err)
	}
}
