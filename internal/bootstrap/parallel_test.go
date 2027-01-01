package bootstrap

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

type parallelPollSourceFunc func(context.Context, int64) ([]telegram.Update, error)

func (f parallelPollSourceFunc) Updates(ctx context.Context, offset int64) ([]telegram.Update, error) {
	return f(ctx, offset)
}

type parallelPollHandlerFunc func(context.Context, telegram.Update) error

func (f parallelPollHandlerFunc) Handle(ctx context.Context, update telegram.Update) error {
	return f(ctx, update)
}

func TestPollKeepsUserFIFOAcrossRedelivery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		const finalOffset = 32
		backlog := []telegram.Update{
			{ID: 14, UserID: 1}, {ID: 10, UserID: 1}, {ID: 21, UserID: 2},
		}
		later := []telegram.Update{
			{ID: 31, UserID: 0}, {ID: 29, UserID: 1}, {ID: 25, UserID: 2},
		}
		previous := map[int64]int64{14: 10, 29: 14, 25: 21}
		type dispatch struct {
			started, finished chan struct{}
			calls             int
		}
		dispatches := make(map[int64]*dispatch)
		for _, id := range []int64{10, 14, 21, 25, 29} {
			dispatches[id] = &dispatch{started: make(chan struct{}), finished: make(chan struct{})}
		}
		release := map[int64]chan struct{}{10: make(chan struct{}), 14: make(chan struct{})}
		confirmed := make(chan struct{})

		var mu sync.Mutex // Protects backlog, acknowledgement, and dispatch counts.
		var acknowledged int64
		source := parallelPollSourceFunc(func(requestCtx context.Context, offset int64) ([]telegram.Update, error) {
			mu.Lock()
			if offset > acknowledged {
				for _, update := range backlog {
					if d := dispatches[update.ID]; update.ID < offset && d != nil && !parallelPollSignaled(d.finished) {
						t.Errorf("offset %d acknowledged unfinished update %d", offset, update.ID)
					}
				}
				acknowledged = offset
				if offset == finalOffset {
					close(confirmed)
				} else if offset > finalOffset {
					t.Errorf("offset %d exceeds final offset %d", offset, finalOffset)
				}
			}
			mu.Unlock()

			// Model a new Telegram response, including every still-unconfirmed ID.
			select {
			case <-requestCtx.Done():
				return nil, requestCtx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			mu.Lock()
			defer mu.Unlock()
			var batch []telegram.Update
			for _, update := range backlog {
				if update.ID >= acknowledged {
					batch = append(batch, update)
				}
			}
			return batch, nil
		})
		handler := parallelPollHandlerFunc(func(_ context.Context, update telegram.Update) error {
			d := dispatches[update.ID]
			if d == nil {
				t.Errorf("dispatched unexpected update %d (user %d)", update.ID, update.UserID)
				return nil
			}
			mu.Lock()
			d.calls++
			first := d.calls == 1
			mu.Unlock()
			if !first {
				return nil
			}
			if prev, ok := previous[update.ID]; ok && !parallelPollSignaled(dispatches[prev].finished) {
				t.Errorf("update %d started before same-user update %d finished", update.ID, prev)
			}
			close(d.started)
			defer close(d.finished)
			if gate := release[update.ID]; gate != nil {
				select {
				case <-gate:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			if update.ID == 25 {
				return errors.New("test handler failed")
			}
			return nil
		})

		done := make(chan error, 1)
		go func() { done <- poll(ctx, source, handler) }()
		awaitParallelPollSignal(t, dispatches[10].started, "first slow update to start")
		awaitParallelPollSignal(t, dispatches[21].finished, "another user to finish while update 10 is blocked")

		mu.Lock()
		backlog = append(backlog, later...)
		mu.Unlock()
		awaitParallelPollSignal(t, dispatches[25].finished, "another user to finish a later arrival while update 10 is blocked")
		close(release[10])
		awaitParallelPollSignal(t, dispatches[14].started, "second slow update to start")
		synctest.Wait()
		close(release[14])

		awaitParallelPollSignal(t, confirmed, "offset 32 after all updates are handled or skipped")
		cancel()
		awaitParallelPollExit(t, done)
		mu.Lock()
		defer mu.Unlock()
		for id, d := range dispatches {
			if d.calls != 1 {
				t.Errorf("update %d dispatched %d times, want 1", id, d.calls)
			}
		}
	})
}

func TestPollCancellationStopsFetchAndDrainsActiveHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		started, finished := make(chan struct{}), make(chan struct{})
		fetchWaiting, fetchStopped := make(chan struct{}), make(chan struct{})
		release := make(chan struct{})
		releaseHandler := sync.OnceFunc(func() { close(release) })
		defer releaseHandler()
		defer cancel()

		var firstFetch, firstDispatch atomic.Bool
		var waiting, stopped sync.Once
		source := parallelPollSourceFunc(func(requestCtx context.Context, _ int64) ([]telegram.Update, error) {
			if ctx.Err() != nil {
				t.Error("started a new fetch after cancellation")
				return nil, ctx.Err()
			}
			if firstFetch.CompareAndSwap(false, true) {
				return []telegram.Update{{ID: 10, UserID: 1}}, nil
			}
			waiting.Do(func() { close(fetchWaiting) })
			select {
			case <-requestCtx.Done():
				stopped.Do(func() { close(fetchStopped) })
				return nil, requestCtx.Err()
			case <-release: // Also unblock a misbehaving poll during test cleanup.
				return nil, ctx.Err()
			}
		})
		handler := parallelPollHandlerFunc(func(context.Context, telegram.Update) error {
			if !firstDispatch.CompareAndSwap(false, true) {
				t.Error("dispatched the active update more than once")
				return nil
			}
			close(started)
			<-release
			close(finished)
			return nil
		})

		done := make(chan error, 1)
		go func() { done <- poll(ctx, source, handler) }()
		awaitParallelPollSignal(t, started, "handler to start")
		awaitParallelPollSignal(t, fetchWaiting, "next fetch to wait while handler is active")
		cancel()
		awaitParallelPollSignal(t, fetchStopped, "cancellation to stop the pending fetch")
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("poll returned before the active handler drained: %v", err)
		default:
		}
		releaseHandler()
		awaitParallelPollExit(t, done)
		if !parallelPollSignaled(finished) {
			t.Error("poll returned before the active handler finished")
		}
	})
}

func parallelPollSignaled(signal <-chan struct{}) bool {
	select {
	case <-signal:
		return true
	default:
		return false
	}
}

func awaitParallelPollSignal(t *testing.T, signal <-chan struct{}, want string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", want)
	}
}

func awaitParallelPollExit(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("poll returned unexpected error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("poll did not return after cancellation")
	}
}
