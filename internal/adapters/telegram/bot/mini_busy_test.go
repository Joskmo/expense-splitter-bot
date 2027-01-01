package bot

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type miniBusyRepo struct {
	application.Repository
	access.Store
	event *domain.Event
}

func (r miniBusyRepo) User(_ context.Context, id int64) (access.User, bool, error) {
	return access.User{ID: id}, id == r.event.Owner, nil
}

func (r miniBusyRepo) Language(context.Context, int64) (string, error) {
	return "en", nil
}

func (r miniBusyRepo) Get(_ context.Context, id string) (*domain.Event, error) {
	if id != r.event.ID {
		return nil, application.ErrNotFound
	}
	return r.event, nil
}

func (r miniBusyRepo) List(context.Context, int64) ([]domain.Event, error) {
	return []domain.Event{*r.event}, nil
}

type miniBusyScanner struct {
	application.Scanner
	entered chan struct{}
	finish  chan struct{}
}

func (s miniBusyScanner) ScanCode(context.Context, string, string) ([]domain.Item, error) {
	close(s.entered)
	<-s.finish
	return []domain.Item{{Name: "Bread", Amount: 1250, Quantity: 1}}, nil
}

func TestMiniScanCompletionLock(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
	}{
		{name: "brief contention"},
		{name: "cancellation", cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const owner = 10
				event, err := domain.NewEvent("busy-event", "Scan lock test", owner, "Owner")
				if err != nil {
					t.Fatal(err)
				}
				repo := miniBusyRepo{event: event}
				scanner := miniBusyScanner{entered: make(chan struct{}), finish: make(chan struct{})}
				b := New(repo, nil, scanner, "", 20, repo)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				type result struct {
					out miniapp.MiniOutput
					err error
				}
				done := make(chan result, 1)
				go func() {
					out, err := b.Mini(ctx, miniapp.MiniUser{ID: owner}, miniapp.MiniInput{Action: "scan", EventID: event.ID, QR: "receipt"})
					done <- result{out, err}
				}()
				select {
				case <-scanner.entered:
				case res := <-done:
					t.Fatalf("scan returned before reaching the scanner: %v", res.err)
				}

				lease, err := b.runtime.Users.Acquire(ctx, owner)
				if err != nil {
					t.Fatal(err)
				}
				close(scanner.finish)
				// Run completion up to its lock wait (or return) before releasing or cancelling.
				synctest.Wait()
				if tc.cancel {
					defer lease.Release()
					cancel()
					select {
					case res := <-done:
						if res.err != miniapp.MiniError("unavailable") || res.out.Draft != nil {
							t.Fatalf("cancelled scan: draft=%+v, err=%v; want unavailable without a draft", res.out.Draft, res.err)
						}
					case <-time.After(150 * time.Millisecond):
						t.Fatal("cancelled scan did not return within 150ms while the mutex was held")
					}
					return
				}

				time.Sleep(100 * time.Millisecond)
				lease.Release()
				select {
				case res := <-done:
					draft := res.out.Draft
					if res.err != nil || draft == nil || len(draft.Lines) != 1 || draft.Lines[0].Amount != 1250 {
						t.Fatalf("scan after brief contention: draft=%+v, err=%v; want the scanned draft", draft, res.err)
					}
				case <-time.After(time.Second):
					t.Fatal("scan did not return after the mutex was released")
				}
			})
		})
	}
}
