package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
)

func TestActiveKeyboardPerUser(t *testing.T) {
	ctx := t.Context()
	store := openKeyboardTestStore(t, filepath.Join(t.TempDir(), "keyboard.db"))

	requireActiveKeyboard(t, ctx, store, 101, 0)
	setKeyboardForTest(t, ctx, store, 101, 301)
	requireActiveKeyboard(t, ctx, store, 102, 0)
	setKeyboardForTest(t, ctx, store, 102, 302)

	requireActiveKeyboard(t, ctx, store, 101, 301)
	requireActiveKeyboard(t, ctx, store, 102, 302)
}

func TestActiveKeyboardPersistsAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keyboard.db")
	if !t.Run("write", func(t *testing.T) {
		store := openKeyboardTestStore(t, path)
		setKeyboardForTest(t, t.Context(), store, 101, 301)
	}) {
		return
	}

	store := openKeyboardTestStore(t, path)
	requireActiveKeyboard(t, t.Context(), store, 101, 301)
}

func TestSetActiveKeyboardOverwritesAndForgets(t *testing.T) {
	ctx := t.Context()
	store := openKeyboardTestStore(t, filepath.Join(t.TempDir(), "keyboard.db"))
	setKeyboardForTest(t, ctx, store, 101, 301)
	setKeyboardForTest(t, ctx, store, 102, 302)

	setKeyboardForTest(t, ctx, store, 101, 303)
	requireActiveKeyboard(t, ctx, store, 101, 303)

	setKeyboardForTest(t, ctx, store, 101, 0)
	requireActiveKeyboard(t, ctx, store, 101, 0)
	requireActiveKeyboard(t, ctx, store, 102, 302)
}

func TestActiveKeyboardRejectsInvalidUserIDs(t *testing.T) {
	ctx := t.Context()
	store := openKeyboardTestStore(t, filepath.Join(t.TempDir(), "keyboard.db"))

	for _, uid := range []int64{0, -1} {
		if _, err := store.ActiveKeyboard(ctx, uid); err == nil {
			t.Errorf("ActiveKeyboard(%d): expected an error", uid)
		}
		for _, mid := range []int64{301, 0} {
			if err := store.SetActiveKeyboard(ctx, uid, mid); err == nil {
				t.Errorf("SetActiveKeyboard(%d, %d): expected an error", uid, mid)
			}
		}
	}
}

func TestSetActiveKeyboardRejectsNegativeMessageID(t *testing.T) {
	ctx := t.Context()
	store := openKeyboardTestStore(t, filepath.Join(t.TempDir(), "keyboard.db"))
	setKeyboardForTest(t, ctx, store, 101, 301)

	if err := store.SetActiveKeyboard(ctx, 101, -1); err == nil {
		t.Error("SetActiveKeyboard(101, -1): expected an error")
	}
	requireActiveKeyboard(t, ctx, store, 101, 301)
}

func openKeyboardTestStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	store, err := sqlite.Open(path)
	if err != nil {
		t.Fatalf("sqlite.Open(%q): %v", path, err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close(%q): %v", path, err)
		}
	})
	return store
}

func setKeyboardForTest(t *testing.T, ctx context.Context, store *sqlite.Store, uid, mid int64) {
	t.Helper()
	if err := store.SetActiveKeyboard(ctx, uid, mid); err != nil {
		t.Fatalf("SetActiveKeyboard(%d, %d): %v", uid, mid, err)
	}
}

func requireActiveKeyboard(t *testing.T, ctx context.Context, store *sqlite.Store, uid, want int64) {
	t.Helper()
	got, err := store.ActiveKeyboard(ctx, uid)
	if err != nil {
		t.Fatalf("ActiveKeyboard(%d): %v", uid, err)
	}
	if got != want {
		t.Fatalf("ActiveKeyboard(%d) = %d, want %d", uid, got, want)
	}
}
