package bootstrap

import (
	"cmp"
	"context"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

type pollEntry struct {
	update telegram.Update
	done   bool
}

func poll(ctx context.Context, source interface {
	Updates(context.Context, int64) ([]telegram.Update, error)
}, handler interface {
	Handle(context.Context, telegram.Update) error
}) error {
	const (
		maxWorkers      = 8
		maxPending      = 100
		pendingFetchGap = time.Second
		initialBackoff  = 250 * time.Millisecond
		maxBackoff      = 5 * time.Second
	)
	type fetchResult struct {
		updates []telegram.Update
		err     error
	}

	// Only the coordinator changes the window, offset and active-user set.
	window := make([]*pollEntry, 0, maxPending)
	active := make(map[int64]bool, maxWorkers)
	finished := make(chan *pollEntry, maxWorkers)
	fetched := make(chan fetchResult, 1)
	var tasks sync.WaitGroup
	defer tasks.Wait() // Buffered results let every in-flight task exit during shutdown.

	var offset int64
	var connected, fetching, retrying bool
	backoff := initialBackoff
	var timer *time.Timer
	var nextFetch <-chan time.Time
	delayFetch := func(delay time.Duration) {
		if timer == nil {
			timer = time.NewTimer(delay)
		} else {
			timer.Reset(delay)
		}
		nextFetch = timer.C
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for ctx.Err() == nil {
		// Confirm only the completed prefix, even when later users finish first.
		prefix := 0
		for prefix < len(window) && window[prefix].done {
			offset = window[prefix].update.ID + 1
			prefix++
		}
		window = slices.Delete(window, 0, prefix)

		for _, entry := range window {
			if len(active) == maxWorkers || ctx.Err() != nil {
				break
			}
			update := entry.update
			if entry.done || active[update.UserID] {
				continue
			}
			active[update.UserID] = true
			tasks.Add(1)
			go func() {
				defer tasks.Done()
				if ctx.Err() == nil {
					if err := handler.Handle(ctx, update); err != nil && ctx.Err() == nil {
						log.Printf("Telegram update %d failed", update.ID)
					}
				}
				finished <- entry
			}()
		}

		// Let short queues drain before fetching again, but don't let a slow
		// handler block updates for other users. Always honor network backoff.
		if ctx.Err() == nil && !fetching && len(window) < maxPending &&
			(nextFetch == nil || len(window) == 0 && !retrying) {
			if nextFetch != nil {
				timer.Stop()
				nextFetch = nil
			}
			fetching = true
			tasks.Add(1)
			go func(requestOffset int64) {
				defer tasks.Done()
				if ctx.Err() != nil {
					return
				}
				updates, err := source.Updates(ctx, requestOffset)
				fetched <- fetchResult{updates: updates, err: err}
			}(offset)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-nextFetch:
			nextFetch = nil
		case entry := <-finished:
			entry.done = true
			delete(active, entry.update.UserID)
		case result := <-fetched:
			fetching = false
			if ctx.Err() != nil {
				return nil
			}
			if result.err != nil {
				log.Print("Telegram polling failed; retrying")
				retrying = true
				delayFetch(backoff)
				backoff = min(backoff*2, maxBackoff)
				continue
			}
			retrying = false
			backoff = initialBackoff
			if !connected {
				log.Print("Telegram polling connected")
				connected = true
			}
			updates := slices.Clone(result.updates)
			slices.SortStableFunc(updates, func(a, b telegram.Update) int { return cmp.Compare(a.ID, b.ID) })
			for _, update := range updates {
				if update.ID < offset {
					continue
				}
				index, seen := slices.BinarySearchFunc(window, update.ID, func(entry *pollEntry, id int64) int {
					return cmp.Compare(entry.update.ID, id)
				})
				if seen {
					continue
				}
				if len(window) == maxPending {
					// Telegram delivers the oldest unconfirmed IDs first, so
					// the overflow is newer than the retained window. Leave
					// it unconfirmed so the next fetch can pick it up.
					break
				}
				window = slices.Insert(window, index, &pollEntry{update: update, done: update.UserID <= 0})
			}
			if len(window) > 0 {
				delayFetch(pendingFetchGap)
			}
		}
	}
	return nil
}
