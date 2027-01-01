package coordination_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
)

func TestRuntimeSeparatesUserAndChatLanes(t *testing.T) {
	runtime := coordination.NewRuntime()
	if got := cap(runtime.Scans); got != 2 {
		t.Errorf("Scans capacity = %d, want 2", got)
	}

	user, ok := runtime.Users.Try(1)
	if !ok {
		t.Fatal("new user lane is busy")
	}
	defer user.Release()
	chat, ok := runtime.Chats.Try(1)
	if !ok {
		t.Fatal("holding the user lane blocked the chat lane with the same ID")
	}
	chat.Release()
}

func TestGatesAcquireFIFO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var gates coordination.Gates
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		owner := gateGrant(t, queueGate(ctx, &gates, 1))
		waiters := []<-chan gateResult{
			queueGate(ctx, &gates, 1),
			queueGate(ctx, &gates, 1),
			queueGate(ctx, &gates, 1),
		}
		if lease, ok := gates.Try(1); ok {
			lease.Release()
			t.Error("Try acquired a held lane")
		}
		gateGrant(t, queueGate(ctx, &gates, 2)).Release()

		for i, waiter := range waiters {
			for j, pending := range waiters[i:] {
				if len(pending) != 0 {
					t.Errorf("waiter %d completed while the preceding lease was held", i+j)
				}
			}
			owner.Release()
			synctest.Wait()
			select {
			case result := <-waiter:
				if result.err != nil || result.lease == nil {
					t.Fatalf("waiter %d: Acquire = (%v, %v)", i, result.lease, result.err)
				}
				owner = result.lease
			default:
				t.Fatalf("waiter %d did not acquire the lane in FIFO order", i)
			}
		}
		owner.Release()
	})
}

func TestGatesCanceledWaiterDoesNotBlockNextWaiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var gates coordination.Gates
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		owner := gateGrant(t, queueGate(ctx, &gates, 1))

		waitingCtx, cancelWaiter := context.WithCancel(ctx)
		defer cancelWaiter()
		canceled := queueGate(waitingCtx, &gates, 1)
		next := queueGate(ctx, &gates, 1)
		cancelWaiter()
		synctest.Wait()

		select {
		case result := <-canceled:
			if result.lease != nil || !errors.Is(result.err, context.Canceled) {
				t.Errorf("canceled Acquire = (%v, %v), want (nil, context.Canceled)", result.lease, result.err)
			}
		default:
			t.Error("canceled waiter did not return while the owner held the lane")
		}
		if len(next) != 0 {
			t.Error("next waiter completed before the owner released the lane")
		}
		owner.Release()
		synctest.Wait()
		gateGrant(t, next).Release()
		if lease, ok := gates.Try(1); ok {
			lease.Release()
		} else {
			t.Fatal("lane is still busy after canceling and draining its waiters")
		}
	})
}

func TestLeaseOutsideReacquires(t *testing.T) {
	for _, tc := range []struct {
		name       string
		panicValue any
	}{
		{name: "return"},
		{name: "panic", panicValue: "callback panic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var gates coordination.Gates
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				owner := gateGrant(t, queueGate(ctx, &gates, 1))
				entered := make(chan struct{})
				finish := make(chan struct{})
				returned := make(chan any, 1)
				go func() {
					defer func() { returned <- recover() }()
					owner.Outside(func() {
						close(entered)
						<-finish
						if tc.panicValue != nil {
							panic(tc.panicValue)
						}
					})
				}()
				synctest.Wait()
				select {
				case <-entered:
				default:
					t.Error("Outside did not enter its callback")
				}
				borrower, ok := gates.Try(1)
				if !ok {
					t.Error("Outside kept the lane during its callback")
				}
				cancel()
				close(finish)
				synctest.Wait()
				if len(returned) != 0 {
					t.Error("Outside completed before it could reacquire the lane")
				}
				if ok {
					borrower.Release()
				}
				synctest.Wait()
				select {
				case got := <-returned:
					if got != tc.panicValue {
						t.Errorf("Outside panic = %v, want %v", got, tc.panicValue)
					}
				default:
					t.Fatal("Outside did not complete when the lane became free")
				}
				if lease, ok := gates.Try(1); ok {
					lease.Release()
					t.Fatal("Outside did not restore ownership to the original lease")
				}
				owner.Release()
				if lease, ok := gates.Try(1); ok {
					lease.Release()
				} else {
					t.Fatal("releasing the original lease did not free the lane")
				}
			})
		})
	}
}

type gateResult struct {
	lease *coordination.Lease
	err   error
}

// Give each acquisition its own scheduling turn so queued requests have a known order.
func queueGate(ctx context.Context, gates *coordination.Gates, id int64) <-chan gateResult {
	result := make(chan gateResult, 1)
	go func() {
		lease, err := gates.Acquire(ctx, id)
		result <- gateResult{lease: lease, err: err}
	}()
	synctest.Wait()
	return result
}

func gateGrant(t *testing.T, result <-chan gateResult) *coordination.Lease {
	t.Helper()
	select {
	case got := <-result:
		if got.err != nil || got.lease == nil {
			t.Fatalf("Acquire = (%v, %v), want a lease", got.lease, got.err)
		}
		return got.lease
	default:
		t.Fatal("Acquire did not complete on an available lane")
		return nil
	}
}
