package telegram_test

import (
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

func TestAdminPendingTarget(t *testing.T) {
	const firstID = 715683
	const otherID = 715684

	t.Run("extra inputs do not replace the target", func(t *testing.T) {
		h := newContractHarness(t)
		h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)
		panel := h.text(adminTestID, "/admin")
		h.click(adminTestID, adminTestButton(t, panel, "Add by ID"))
		confirm := adminTestButton(t, h.text(adminTestID, "715683"), "Confirm")

		for _, tc := range []struct {
			name   string
			update telegram.Update
		}{
			{"another ID", telegram.Update{UserID: adminTestID, Text: "715684"}},
			{"ordinary text", telegram.Update{UserID: adminTestID, Text: "hello"}},
			{"unknown command", telegram.Update{UserID: adminTestID, Text: "/oops"}},
			{"photo", telegram.Update{UserID: adminTestID, PhotoID: "test-photo"}},
			{"forward", telegram.Update{UserID: adminTestID, Forward: &telegram.Forward{Kind: "user", ID: otherID}}},
		} {
			reply := h.step(tc.update)
			if reply.err != nil {
				t.Errorf("%s: unexpected error: %v", tc.name, reply.err)
			}
			if !strings.Contains(reply.text, "/cancel") {
				t.Errorf("%s: reply %q does not mention /cancel", tc.name, reply.text)
			}
			if len(reply.buttons) != 0 {
				t.Errorf("%s: got %d buttons, want none", tc.name, len(reply.buttons))
			}
		}

		if _, found, err := h.db.User(t.Context(), firstID); err != nil || found {
			t.Errorf("before confirmation: User(%d) found=%t, err=%v; want false, nil", firstID, found, err)
		}
		h.click(adminTestID, confirm)
		if _, found, err := h.db.User(t.Context(), firstID); err != nil || !found {
			t.Errorf("after confirmation: User(%d) found=%t, err=%v; want true, nil", firstID, found, err)
		}
		if _, found, err := h.db.User(t.Context(), otherID); err != nil || found {
			t.Errorf("after confirmation: User(%d) found=%t, err=%v; want false, nil", otherID, found, err)
		}
	})

	t.Run("cancel invalidates the confirm button", func(t *testing.T) {
		h := newContractHarness(t)
		h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)
		panel := h.text(adminTestID, "/admin")
		h.click(adminTestID, adminTestButton(t, panel, "Add by ID"))
		confirm := adminTestButton(t, h.text(adminTestID, "715683"), "Confirm")

		if reply := h.text(adminTestID, "/cancel"); reply.err != nil {
			t.Fatalf("/cancel: %v", reply.err)
		}
		h.click(adminTestID, confirm)
		if _, found, err := h.db.User(t.Context(), firstID); err != nil || found {
			t.Errorf("after cancellation and stale confirmation: User(%d) found=%t, err=%v; want false, nil", firstID, found, err)
		}
	})
}
