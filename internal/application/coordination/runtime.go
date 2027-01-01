package coordination

import (
	"container/list"
	"context"
	"sync"
)

// Runtime holds the coordination shared by the bot and Mini App.
type Runtime struct {
	// Only admin ACL actions and session invalidation may nest Users gates:
	// acquire the admin's own gate before the non-self target's gate.
	Users Gates
	Chats Gates
	Scans chan struct{}
}

func NewRuntime() *Runtime {
	return &Runtime{Scans: make(chan struct{}, 2)}
}

// Gates serializes work in FIFO order per key. Its zero value is ready to use.
// A Gates must not be copied after first use.
type Gates struct {
	mu sync.Mutex
	// An entry exists while the permit is held or handed off to a waiter.
	lanes map[int64]*gateLane
}

type gateLane struct {
	waiters list.List // chan struct{}; closed when granted
}

// Acquire waits for the lane for id or returns the context error.
func (g *Gates) Acquire(ctx context.Context, id int64) (*Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	g.mu.Lock()
	lane := g.lanes[id]
	var ready chan struct{}
	var waiter *list.Element
	if lane == nil {
		lane = g.claimLocked(id)
	} else {
		ready = make(chan struct{})
		waiter = lane.waiters.PushBack(ready)
	}
	g.mu.Unlock()

	if waiter != nil {
		select {
		case <-ready:
		case <-ctx.Done():
		}
	}
	// Cancellation may race with either the initial claim or a handoff.
	if err := ctx.Err(); err != nil {
		g.mu.Lock()
		defer g.mu.Unlock()
		if waiter != nil {
			select {
			case <-ready:
				// The permit was handed to us; pass it on below.
			default:
				lane.waiters.Remove(waiter)
				return nil, err
			}
		}
		g.releaseLocked(id, lane)
		return nil, err
	}
	return &Lease{gates: g, id: id, lane: lane}, nil
}

// Try acquires the lane only if it is idle; it never jumps the queue.
func (g *Gates) Try(id int64) (*Lease, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lanes[id] != nil {
		return nil, false
	}
	return &Lease{gates: g, id: id, lane: g.claimLocked(id)}, true
}

func (g *Gates) claimLocked(id int64) *gateLane {
	if g.lanes == nil {
		g.lanes = make(map[int64]*gateLane)
	}
	lane := &gateLane{}
	g.lanes[id] = lane
	return lane
}

func (g *Gates) releaseLocked(id int64, lane *gateLane) {
	next := lane.waiters.Front()
	if next == nil {
		delete(g.lanes, id)
		return
	}

	// Keep the lane busy across the handoff so no newcomer can barge in.
	lane.waiters.Remove(next)
	close(next.Value.(chan struct{}))
}

// Lease owns one lane permit. Do not copy it or call its methods concurrently.
type Lease struct {
	gates *Gates
	id    int64
	lane  *gateLane
}

// Release relinquishes the permit. Repeated calls have no effect.
func (l *Lease) Release() {
	if l.lane == nil {
		return
	}
	l.gates.mu.Lock()
	l.gates.releaseLocked(l.id, l.lane)
	l.gates.mu.Unlock()
	l.lane = nil
}

// Outside runs fn without holding the lane. It reacquires the same key in FIFO
// order before returning or unwinding a panic, independently of any caller
// context. The lease must be held on entry and must not be used by fn.
func (l *Lease) Outside(fn func()) {
	if l.lane == nil {
		panic("application: Outside called on a released lease")
	}
	l.Release()
	defer func() {
		lease, _ := l.gates.Acquire(context.Background(), l.id)
		l.lane = lease.lane
	}()
	fn()
}
