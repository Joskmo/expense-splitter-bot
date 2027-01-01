package telegram_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Hold both writers just outside SQLite, where neither holds a transaction.
type concurrentManualStore struct {
	*sqlite.Store
	entered chan struct{}
	release chan struct{}
}

func (s *concurrentManualStore) Update(ctx context.Context, id string, update func(*domain.Event) error) error {
	if s.release != nil {
		select {
		case s.entered <- struct{}{}:
			select {
			case <-s.release:
			case <-ctx.Done():
				return ctx.Err()
			}
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.Store.Update(ctx, id, update)
}

func TestMiniConcurrentManualWritesByDifferentMembers(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	store, err := sqlite.Open(":memory:")
	must(err)
	t.Cleanup(func() { store.Close() })
	must(store.SetUser(ctx, 20, false, 10))
	event, err := domain.NewEvent("evt", "Concurrent writes", 10, "Owner")
	must(err)
	must(event.SetCurrency(10, "RUB"))
	memberID, err := event.Add(10, "Member", 0)
	must(err)
	now := time.Now()
	invite, err := event.Issue(10, memberID, now)
	must(err)
	must(event.Claim(20, invite, now))
	must(store.Create(ctx, event))

	gate := &concurrentManualStore{Store: store}
	b := bot.New(gate, nil, nil, "splitters_bot", 10, store)
	open := func(user miniapp.MiniUser, input *miniapp.MiniInput) {
		t.Helper()
		out, err := b.Mini(ctx, user, miniapp.MiniInput{Action: "open", EventID: "evt"})
		must(err)
		input.Token, input.Currency = out.Event.Token, out.Event.Currency
		if input.Token == "" || input.Currency != "RUB" {
			t.Fatalf("open for user %d: missing token or unexpected currency %q", user.ID, input.Currency)
		}
	}
	writes := []struct {
		user  miniapp.MiniUser
		input miniapp.MiniInput
	}{
		{miniapp.MiniUser{ID: 10, Language: "en"}, miniapp.MiniInput{Action: "manual", EventID: "evt", RequestID: "owner-manual-0001", Amount: 1250, Comment: "Owner expense"}},
		{miniapp.MiniUser{ID: 20, Language: "en"}, miniapp.MiniInput{Action: "manual", EventID: "evt", RequestID: "member-manual-0001", Amount: 2300, Comment: "Member expense"}},
	}
	for i := range writes {
		open(writes[i].user, &writes[i].input)
	}

	gate.entered, gate.release = make(chan struct{}), make(chan struct{})
	type result struct {
		userID int64
		err    error
	}
	results := make(chan result, len(writes))
	pending := len(writes)
	defer func() {
		cancel()
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		for pending > 0 {
			select {
			case <-results:
				pending--
			case <-timer.C:
				t.Error("manual writers did not exit after cancellation")
				return
			}
		}
	}()
	for _, w := range writes {
		go func(user miniapp.MiniUser, input miniapp.MiniInput) {
			_, err := b.Mini(ctx, user, input)
			results <- result{userID: user.ID, err: err}
		}(w.user, w.input)
	}
	for range writes {
		select {
		case <-gate.entered:
		case r := <-results:
			pending--
			t.Fatalf("user %d returned before both writers reached SQLite: %v", r.userID, r.err)
		case <-ctx.Done():
			t.Fatalf("both writers did not reach SQLite: %v", ctx.Err())
		}
	}
	close(gate.release)
	for pending > 0 {
		select {
		case r := <-results:
			pending--
			if r.err != nil {
				t.Errorf("manual write by user %d: %v", r.userID, r.err)
			}
		case <-ctx.Done():
			t.Fatalf("manual writes did not finish: %v", ctx.Err())
		}
	}

	verifyExpenses := func() {
		t.Helper()
		got, err := store.Get(ctx, "evt")
		must(err)
		a, b := writes[0].input.Amount, writes[1].input.Amount
		counts := make(map[int64]int)
		var total int64
		for _, expense := range got.Expenses {
			counts[expense.Amount]++
			total += expense.Amount
		}
		if len(got.Expenses) != len(writes) || counts[a] != 1 || counts[b] != 1 || total != a+b {
			t.Fatalf("persisted expense counts = %v, total = %d; want one each of %d and %d, total %d", counts, total, a, b, a+b)
		}
	}
	verifyExpenses()

	// Refresh the token so the stale result tests request-ID reuse, not token reuse.
	replay := writes[0]
	open(replay.user, &replay.input)
	if _, err := b.Mini(ctx, replay.user, replay.input); !errors.Is(err, miniapp.MiniError("stale")) {
		t.Errorf("replaying request %q: got %v, want stale", replay.input.RequestID, err)
	}
	verifyExpenses()
}
