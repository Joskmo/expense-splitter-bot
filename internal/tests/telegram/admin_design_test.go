package telegram_test

import (
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
)

func TestAdminDesignAddByIDBackLabel(t *testing.T) {
	cases := []struct {
		name     string
		language string
		addLabel string
		back     string
	}{
		{name: "English", addLabel: "Add by ID", back: "Back to admin"},
		{name: "Russian", language: "lang:ru", addLabel: "Добавить пользователя", back: "К управлению доступом"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)
			if tc.language != "" {
				h.click(adminTestID, tc.language)
			}

			panel := h.text(adminTestID, "/admin")
			prompt := h.click(adminTestID, adminTestButton(t, panel, tc.addLabel))
			if got := prompt.button(t, "admin").Text; got != tc.back {
				t.Errorf("Add by ID back button text = %q, want %q", got, tc.back)
			}
		})
	}
}

func TestAdminDesignAddByIDConfirmStyle(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)

	panel := h.text(adminTestID, "/admin")
	h.click(adminTestID, adminTestButton(t, panel, "Add by ID"))
	reply := h.text(adminTestID, "715683")
	callback := adminTestButton(t, reply, "Confirm")
	if got := reply.button(t, callback).Style; got != "success" {
		t.Errorf("Add by ID Confirm button style = %q, want %q", got, "success")
	}
}

func TestAdminDesignRevokeInviteConfirmStyle(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)

	panel := h.text(adminTestID, "/admin")
	h.click(adminTestID, adminTestButton(t, panel, "Invite"))

	panel = h.text(adminTestID, "/admin")
	links := h.click(adminTestID, adminTestButton(t, panel, "Links"))
	reply := h.click(adminTestID, adminTestButton(t, links, "Revoke"))
	callback := adminTestButton(t, reply, "Confirm")
	if got := reply.button(t, callback).Style; got != "danger" {
		t.Errorf("Revoke Confirm button style = %q, want %q", got, "danger")
	}
}
