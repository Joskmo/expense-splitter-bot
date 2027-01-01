package telegram_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

const adminPickerTestAdmin int64 = 700001

type adminPickerTestRequest struct {
	userID    int64
	requestID int32
}

type adminPickerTestWire struct {
	*contractWire
	requests []adminPickerTestRequest
	removals []int64
	pickErr  error
}

func (w *adminPickerTestWire) PickUser(_ context.Context, userID int64, requestID int32, _, _ string) error {
	w.requests = append(w.requests, adminPickerTestRequest{userID: userID, requestID: requestID})
	return w.pickErr
}

func (w *adminPickerTestWire) RemovePicker(_ context.Context, userID int64, _ string) error {
	w.removals = append(w.removals, userID)
	return nil
}

func adminPickerTestOpen(t *testing.T, text, click func(int64, string) contractReply, action string) contractReply {
	t.Helper()
	menu := text(adminPickerTestAdmin, "/admin")
	if menu.err != nil {
		t.Fatalf("open admin menu: %v", menu.err)
	}
	prompt := click(adminPickerTestAdmin, adminTestButton(t, menu, action))
	if prompt.err != nil {
		t.Fatalf("open %s prompt: %v", action, prompt.err)
	}
	return prompt
}

func (w *adminPickerTestWire) choose(t *testing.T, click func(int64, string) contractReply, prompt contractReply) int32 {
	t.Helper()
	before := len(w.requests)
	reply := click(adminPickerTestAdmin, adminTestButton(t, prompt, "Choose"))
	if reply.err != nil && w.pickErr == nil {
		t.Fatalf("open Telegram picker: %v", reply.err)
	}
	if len(w.requests) == before {
		t.Fatal("Choose did not request a native picker")
	}
	request := w.requests[len(w.requests)-1]
	if request.userID != adminPickerTestAdmin || request.requestID <= 0 {
		t.Fatalf("invalid picker request: %+v", request)
	}
	return request.requestID
}

func (w *adminPickerTestWire) assertRemoved(t *testing.T, since int) {
	t.Helper()
	for _, userID := range w.removals[since:] {
		if userID == adminPickerTestAdmin {
			return
		}
	}
	t.Fatal("admin's native picker keyboard was not cleared")
}

func adminPickerTestShare(sender int64, requestID int32, target int64) telegram.Update {
	return telegram.Update{
		UserID: sender,
		Shared: &telegram.SharedUser{RequestID: requestID, ID: target, Name: "Picker User", Username: "picker_user"},
	}
}

func adminPickerTestHasConfirm(reply contractReply) bool {
	for _, button := range reply.buttons {
		if strings.Contains(button.Text, "Confirm") {
			return true
		}
	}
	return false
}

func TestAdminPickerAddsSelectedUserOnlyAfterConfirmation(t *testing.T) {
	h := newContractHarness(t)
	wire := &adminPickerTestWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, adminPickerTestAdmin, h.db)

	const target int64 = 4_300_700_002
	prompt := adminPickerTestOpen(t, h.text, h.click, "Add by ID")
	requestID := wire.choose(t, h.click, prompt)
	removals := len(wire.removals)
	preview := h.step(adminPickerTestShare(adminPickerTestAdmin, requestID, target))
	if preview.err != nil {
		t.Fatalf("handle selected user: %v", preview.err)
	}
	wire.assertRemoved(t, removals)
	confirm := adminTestButton(t, preview, "Confirm")
	if _, found, err := h.db.User(t.Context(), target); err != nil || found {
		t.Fatalf("selected user before confirmation: found=%t err=%v", found, err)
	}

	if reply := h.click(adminPickerTestAdmin, confirm); reply.err != nil {
		t.Fatalf("confirm selected user: %v", reply.err)
	}
	if _, found, err := h.db.User(t.Context(), target); err != nil || !found {
		t.Fatalf("selected user after confirmation: found=%t err=%v", found, err)
	}
}

func TestAdminPickerPersonalLinkIsBoundToSelectedUser(t *testing.T) {
	h := newContractHarness(t)
	wire := &adminPickerTestWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, adminPickerTestAdmin, h.db)

	const target, other int64 = 700003, 700004
	prompt := adminPickerTestOpen(t, h.text, h.click, "Personal link")
	requestID := wire.choose(t, h.click, prompt)
	preview := h.step(adminPickerTestShare(adminPickerTestAdmin, requestID, target))
	if preview.err != nil {
		t.Fatalf("handle selected user: %v", preview.err)
	}
	if strings.Contains(preview.text, "start=access_") {
		t.Fatal("personal link was shown before confirmation")
	}
	confirm := adminTestButton(t, preview, "Confirm")
	if _, found, err := h.db.User(t.Context(), target); err != nil || found {
		t.Fatalf("selected user before link confirmation: found=%t err=%v", found, err)
	}

	link := h.click(adminPickerTestAdmin, confirm)
	if link.err != nil {
		t.Fatalf("confirm personal link: %v", link.err)
	}
	start := "/start " + adminTestPayload(t, link)
	if _, found, err := h.db.User(t.Context(), target); err != nil || found {
		t.Fatalf("creating the link granted access: found=%t err=%v", found, err)
	}
	h.text(other, start)
	if _, found, err := h.db.User(t.Context(), other); err != nil || found {
		t.Fatalf("unselected user redeemed the link: found=%t err=%v", found, err)
	}
	if reply := h.text(target, start); reply.err != nil {
		t.Fatalf("redeem selected user's link: %v", reply.err)
	}
	if _, found, err := h.db.User(t.Context(), target); err != nil || !found {
		t.Fatalf("selected user did not redeem the link: found=%t err=%v", found, err)
	}
}

func TestAdminPickerCancelClearsKeyboardAndRejectsLateChoice(t *testing.T) {
	h := newContractHarness(t)
	wire := &adminPickerTestWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, adminPickerTestAdmin, h.db)

	const target int64 = 700005
	prompt := adminPickerTestOpen(t, h.text, h.click, "Add by ID")
	requestID := wire.choose(t, h.click, prompt)
	removals := len(wire.removals)
	if reply := h.text(adminPickerTestAdmin, "/cancel"); reply.err != nil {
		t.Fatalf("cancel picker: %v", reply.err)
	}
	wire.assertRemoved(t, removals)

	adminPickerTestOpen(t, h.text, h.click, "Add by ID")
	if reply := h.step(adminPickerTestShare(adminPickerTestAdmin, requestID, target)); adminPickerTestHasConfirm(reply) {
		t.Fatal("cancelled picker request offered confirmation in a new prompt")
	}
	if _, found, err := h.db.User(t.Context(), target); err != nil || found {
		t.Fatalf("late choice granted access: found=%t err=%v", found, err)
	}
}

func TestAdminPickerMovingAwayClearsKeyboardAndFreshPickRejectsOldChoice(t *testing.T) {
	h := newContractHarness(t)
	wire := &adminPickerTestWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, adminPickerTestAdmin, h.db)

	const oldTarget, currentTarget int64 = 700006, 700007
	prompt := adminPickerTestOpen(t, h.text, h.click, "Personal link")
	oldRequest := wire.choose(t, h.click, prompt)
	removals := len(wire.removals)
	prompt = adminPickerTestOpen(t, h.text, h.click, "Add by ID")
	wire.assertRemoved(t, removals)
	currentRequest := wire.choose(t, h.click, prompt)
	if oldRequest == currentRequest {
		t.Fatalf("a new picker reused request ID %d", oldRequest)
	}

	if reply := h.step(adminPickerTestShare(adminPickerTestAdmin, oldRequest, oldTarget)); adminPickerTestHasConfirm(reply) {
		t.Fatal("old picker request offered confirmation while a new picker was active")
	}
	preview := h.step(adminPickerTestShare(adminPickerTestAdmin, currentRequest, currentTarget))
	if preview.err != nil {
		t.Fatalf("handle current picker choice: %v", preview.err)
	}
	if reply := h.click(adminPickerTestAdmin, adminTestButton(t, preview, "Confirm")); reply.err != nil {
		t.Fatalf("confirm current choice: %v", reply.err)
	}
	if _, found, err := h.db.User(t.Context(), oldTarget); err != nil || found {
		t.Fatalf("old picker target: found=%t err=%v", found, err)
	}
	if _, found, err := h.db.User(t.Context(), currentTarget); err != nil || !found {
		t.Fatalf("current picker target: found=%t err=%v", found, err)
	}
}

func TestAdminPickerRejectsSharedUpdateFromNonAdmin(t *testing.T) {
	h := newContractHarness(t)
	wire := &adminPickerTestWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, adminPickerTestAdmin, h.db)

	const other, forgedTarget, target int64 = 700008, 700009, 700010
	prompt := adminPickerTestOpen(t, h.text, h.click, "Add by ID")
	requestID := wire.choose(t, h.click, prompt)
	if reply := h.step(adminPickerTestShare(other, requestID, forgedTarget)); adminPickerTestHasConfirm(reply) {
		t.Fatal("non-admin shared update offered confirmation")
	}
	if _, found, err := h.db.User(t.Context(), forgedTarget); err != nil || found {
		t.Fatalf("non-admin's shared target: found=%t err=%v", found, err)
	}

	preview := h.step(adminPickerTestShare(adminPickerTestAdmin, requestID, target))
	if preview.err != nil {
		t.Fatalf("handle admin's choice after non-admin update: %v", preview.err)
	}
	adminTestButton(t, preview, "Confirm")
}

func TestAdminPickerDeliveryFailureLeavesFallbacksAvailable(t *testing.T) {
	const target int64 = 700011
	for _, input := range []struct {
		name   string
		update telegram.Update
	}{
		{
			name:   "typed ID",
			update: telegram.Update{UserID: adminPickerTestAdmin, Text: "700011"},
		},
		{
			name: "forward",
			update: telegram.Update{
				UserID:  adminPickerTestAdmin,
				Forward: &telegram.Forward{Kind: "user", ID: target, Name: "Fallback User"},
			},
		},
	} {
		t.Run(input.name, func(t *testing.T) {
			h := newContractHarness(t)
			wire := &adminPickerTestWire{contractWire: &h.wire, pickErr: errors.New("picker delivery failed")}
			h.bot = bot.New(h.db, wire, &h.scan, contractUsername, adminPickerTestAdmin, h.db)

			prompt := adminPickerTestOpen(t, h.text, h.click, "Add by ID")
			wire.choose(t, h.click, prompt)
			reply := h.step(input.update)
			if reply.err != nil {
				t.Fatalf("handle fallback input: %v", reply.err)
			}
			if input.update.Forward != nil || adminPickerTestHasConfirm(reply) {
				if result := h.click(adminPickerTestAdmin, adminTestButton(t, reply, "Confirm")); result.err != nil {
					t.Fatalf("confirm fallback input: %v", result.err)
				}
			}
			if _, found, err := h.db.User(t.Context(), target); err != nil || !found {
				t.Fatalf("fallback input did not grant access: found=%t err=%v", found, err)
			}
		})
	}
}
