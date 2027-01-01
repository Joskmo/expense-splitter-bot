package bootstrap

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

type contractPollSource func(context.Context, int64) ([]telegram.Update, error)

func (f contractPollSource) Updates(ctx context.Context, offset int64) ([]telegram.Update, error) {
	return f(ctx, offset)
}

type contractPollHandler func(context.Context, telegram.Update) error

func (f contractPollHandler) Handle(ctx context.Context, update telegram.Update) error {
	return f(ctx, update)
}

func startContractPoll(t *testing.T, source contractPollSource, handler contractPollHandler) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- poll(ctx, source, handler) }()
	return cancel, done
}

func awaitContractPollStop(t *testing.T, done <-chan error, within time.Duration) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("poll stopped with %v, want graceful cancellation", err)
		}
	case <-time.After(within):
		t.Fatal("poll did not stop")
	}
}

func TestPollContractDispatchAndOffset(t *testing.T) {
	var offsets []int64
	nextRequest := make(chan struct{})
	source := func(ctx context.Context, offset int64) ([]telegram.Update, error) {
		offsets = append(offsets, offset)
		if len(offsets) == 1 {
			return []telegram.Update{
				{ID: 54, UserID: 0}, // No user, but its ID must still advance the offset.
				// Dispatch is sequential per user, not across users.
				{ID: 51, UserID: 100, Text: "second"},
				{ID: 49, UserID: 100, Text: "first"},
				{ID: 52, UserID: 100, Text: "third"},
			}, nil
		}
		close(nextRequest)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	var mu sync.Mutex
	var handled []int64
	var firstFinished, overlapped bool
	handler := func(ctx context.Context, update telegram.Update) error {
		mu.Lock()
		handled = append(handled, update.ID)
		if update.ID != 49 {
			overlapped = overlapped || !firstFinished
			mu.Unlock()
			return nil
		}
		mu.Unlock()

		// Leave the first handler in flight so concurrent dispatch is observable.
		select {
		case <-time.After(25 * time.Millisecond):
		case <-ctx.Done():
		}
		mu.Lock()
		firstFinished = true
		mu.Unlock()
		return errors.New("handler failed")
	}

	cancel, done := startContractPoll(t, source, handler)
	select {
	case <-nextRequest:
	case <-time.After(5 * time.Second):
		t.Fatal("poll did not request the next batch after a handler failure")
	}
	cancel()
	awaitContractPollStop(t, done, time.Second)

	mu.Lock()
	defer mu.Unlock()
	if want := []int64{49, 51, 52}; !slices.Equal(handled, want) {
		t.Errorf("handled IDs = %v, want %v", handled, want)
	}
	if overlapped {
		t.Error("an update was dispatched before the first handler finished")
	}
	if want := []int64{0, 55}; !slices.Equal(offsets, want) {
		t.Errorf("requested offsets = %v, want %v", offsets, want)
	}
}

func TestPollContractRetriesNetworkErrorWithBackoff(t *testing.T) {
	var failedAt time.Time
	var retriedAfter time.Duration
	delivered := make(chan telegram.Update, 1)
	source := func(ctx context.Context, _ int64) ([]telegram.Update, error) {
		if failedAt.IsZero() {
			failedAt = time.Now()
			return nil, &net.DNSError{Err: "temporary network failure", Name: "telegram.invalid", IsTemporary: true}
		}
		if retriedAfter == 0 {
			retriedAfter = time.Since(failedAt)
			return []telegram.Update{{ID: 17, UserID: 100, Text: "after retry"}}, nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	handler := func(ctx context.Context, update telegram.Update) error {
		select {
		case delivered <- update:
		case <-ctx.Done():
		}
		return nil
	}

	cancel, done := startContractPoll(t, source, handler)
	select {
	case update := <-delivered:
		if update.ID != 17 {
			t.Errorf("handled ID after retry = %d, want 17", update.ID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("poll did not recover from a temporary network failure")
	}
	cancel()
	awaitContractPollStop(t, done, time.Second)
	// Reject an immediate retry without prescribing a backoff schedule.
	if retriedAfter < 10*time.Millisecond {
		t.Errorf("poll retried after %v, want a network backoff", retriedAfter)
	}
}

func TestPollContractCancelsInFlightRequest(t *testing.T) {
	started := make(chan struct{})
	source := func(ctx context.Context, _ int64) ([]telegram.Update, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	cancel, done := startContractPoll(t, source, func(context.Context, telegram.Update) error {
		return nil
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("poll did not start a request")
	}
	cancel()
	awaitContractPollStop(t, done, time.Second)
}

func TestRunContractRequiresTelegramToken(t *testing.T) {
	t.Setenv("TG_BOT_API_KEY", "")
	t.Setenv("CHATGPT_API_KEY", "")
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "events.db"))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := Run(ctx); err == nil {
		t.Fatal("run accepted a missing TG_BOT_API_KEY")
	}
}
