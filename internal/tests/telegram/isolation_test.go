package telegram_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const isolationReceiptItem = "UniqueReceiptItem"

func TestSlowChatScanDoesNotBlockOtherUsersAndDropsBlockedResult(t *testing.T) {
	f := newIsolationFixture(t)
	f.event("evt", 20)
	f.event("other", 30)

	photo := f.chatScan(20, "evt", 101)
	f.awaitScan("photo", photo)

	start := f.run(func() error {
		return f.handle(f.ctx, telegram.Update{ID: 103, UserID: 30, Language: "en", Text: "/start"})
	})
	f.check("other user's /start", start)
	list := f.run(func() error {
		return f.mini(30, miniapp.MiniInput{Action: "list"})
	})
	f.check("other user's Mini list", list)
	f.check("admin block", f.run(func() error {
		return f.mini(10, miniapp.MiniInput{Action: "adminBlock", Account: 20})
	}))

	f.release()
	_ = f.await("blocked user's photo handler", photo)
	if f.wire.contains(isolationReceiptItem) {
		t.Error("receipt preview was sent after the actor was blocked")
	}
	event, err := f.store.Get(f.ctx, "evt")
	if err != nil {
		t.Fatalf("read event: %v", err)
	}
	if len(event.Expenses) != 0 {
		t.Errorf("blocked scan wrote expenses: %+v", event.Expenses)
	}
}

func TestChatPhotoAndMiniQRShareTwoScanSlots(t *testing.T) {
	f := newIsolationFixture(t)
	f.event("chat", 20)
	f.event("mini", 30)
	f.event("third", 40)

	photo := f.chatScan(20, "chat", 201)
	f.awaitScan("photo", photo)
	qr := f.run(func() error { return f.scanQR(30, "mini") })
	f.awaitScan("qr", qr)

	third := f.run(func() error { return f.scanQR(40, "third") })
	if err := f.await("third scan while both slots are occupied", third); !errors.Is(err, miniapp.MiniError("busy")) {
		t.Errorf("third scan error = %v, want busy", err)
	}
	select {
	case kind := <-f.scanner.entered:
		t.Errorf("third scan reached the scanner: %s", kind)
	default:
	}

	f.release()
	f.check("chat scan", photo)
	f.check("Mini QR scan", qr)
}

type isolationFixture struct {
	t        *testing.T
	ctx      context.Context
	store    *sqlite.Store
	wire     *isolationWire
	scanner  *isolationScanner
	handle   func(context.Context, telegram.Update) error
	callMini func(context.Context, miniapp.MiniUser, miniapp.MiniInput) (miniapp.MiniOutput, error)
	release  func()
	calls    []*isolationCall
}

func newIsolationFixture(t *testing.T) *isolationFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "isolation.sqlite"))
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	wire := &isolationWire{}
	scanner := &isolationScanner{ctx: ctx, entered: make(chan string, 3), released: make(chan struct{})}
	b := bot.New(store, wire, scanner, "splitters_bot", 10, store)
	f := &isolationFixture{
		t: t, ctx: ctx, store: store, wire: wire, scanner: scanner,
		handle: b.Handle, callMini: b.Mini, release: sync.OnceFunc(func() { close(scanner.released) }),
	}
	t.Cleanup(func() {
		f.release()
		cancel()
		cleanupCtx, stop := context.WithTimeout(context.WithoutCancel(t.Context()), time.Second)
		defer stop()
		for _, call := range f.calls {
			select {
			case <-call.done:
			case <-cleanupCtx.Done():
				t.Error("app call did not exit during cleanup")
				return
			}
		}
	})
	return f
}

func (f *isolationFixture) event(id string, owner int64) {
	f.t.Helper()
	if err := f.store.SetUser(f.ctx, owner, false, 10); err != nil {
		f.t.Fatalf("grant access to %d: %v", owner, err)
	}
	event, err := domain.NewEvent(id, "Isolation Event", owner, "Owner")
	if err != nil {
		f.t.Fatalf("new event %q: %v", id, err)
	}
	if err := event.SetCurrency(owner, "RUB"); err != nil {
		f.t.Fatalf("set currency for %q: %v", id, err)
	}
	if err := f.store.Create(f.ctx, event); err != nil {
		f.t.Fatalf("create event %q: %v", id, err)
	}
}

func (f *isolationFixture) chatScan(userID int64, eventID string, updateID int64) *isolationCall {
	f.t.Helper()
	f.check("enter chat photo input", f.run(func() error {
		return f.handle(f.ctx, telegram.Update{ID: updateID, UserID: userID, Language: "en", CallbackID: "c", Data: "scan:" + eventID})
	}))
	return f.run(func() error {
		return f.handle(f.ctx, telegram.Update{ID: updateID + 1, UserID: userID, Language: "en", PhotoID: "fixture"})
	})
}

func (f *isolationFixture) mini(userID int64, input miniapp.MiniInput) error {
	_, err := f.callMini(f.ctx, miniapp.MiniUser{ID: userID, Language: "en"}, input)
	return err
}

func (f *isolationFixture) scanQR(userID int64, eventID string) error {
	return f.mini(userID, miniapp.MiniInput{Action: "scan", EventID: eventID, QR: "fixture"})
}

type isolationCall struct {
	done chan struct{}
	err  error
}

func (f *isolationFixture) run(fn func() error) *isolationCall {
	call := &isolationCall{done: make(chan struct{})}
	f.calls = append(f.calls, call)
	go func() {
		defer close(call.done)
		call.err = fn()
	}()
	return call
}

func (f *isolationFixture) await(label string, call *isolationCall) error {
	f.t.Helper()
	select {
	case <-call.done:
		return call.err
	case <-f.ctx.Done():
		f.t.Fatalf("waiting for %s: %v", label, f.ctx.Err())
		return nil
	}
}

func (f *isolationFixture) check(label string, call *isolationCall) {
	f.t.Helper()
	if err := f.await(label, call); err != nil {
		f.t.Fatalf("%s: %v", label, err)
	}
}

func (f *isolationFixture) awaitScan(want string, call *isolationCall) {
	f.t.Helper()
	select {
	case got := <-f.scanner.entered:
		if got != want {
			f.t.Fatalf("scanner entered via %s, want %s", got, want)
		}
	case <-call.done:
		f.t.Fatalf("%s request returned before reaching the scanner: %v", want, call.err)
	case <-f.ctx.Done():
		f.t.Fatalf("waiting for %s scanner: %v", want, f.ctx.Err())
	}
}

type isolationScanner struct {
	ctx      context.Context
	entered  chan string
	released chan struct{}
}

func (s *isolationScanner) Scan(context.Context, []byte) ([]domain.Item, error) {
	return s.scan("photo")
}

func (s *isolationScanner) ScanCode(context.Context, string, string) ([]domain.Item, error) {
	return s.scan("qr")
}

func (s *isolationScanner) scan(kind string) ([]domain.Item, error) {
	// Deliver the result even if the app cancels the individual scan on block.
	select {
	case s.entered <- kind:
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
	select {
	case <-s.released:
		return []domain.Item{{Name: isolationReceiptItem, Amount: 1250, Quantity: 1}}, nil
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

type isolationWire struct {
	mu   sync.Mutex
	sent []string
}

func (w *isolationWire) Send(_ context.Context, _ int64, text string, _ [][]telegram.Button) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, text)
	return nil
}

func (*isolationWire) Answer(context.Context, string) error { return nil }

func (*isolationWire) Photo(context.Context, string) ([]byte, error) {
	return []byte("fixture"), nil
}

func (w *isolationWire) contains(fragment string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, text := range w.sent {
		if strings.Contains(text, fragment) {
			return true
		}
	}
	return false
}
