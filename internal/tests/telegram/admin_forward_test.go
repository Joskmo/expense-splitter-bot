package telegram_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const adminForwardActor int64 = 700001

func TestAdminForwardAddUsesPhotoAuthorOnlyAfterAdminConfirms(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminForwardActor, h.db)
	const regular, target int64 = 700101, 700102
	menu := h.text(adminForwardActor, "/admin")
	add := adminTestButton(t, menu, "Add by ID")
	adminForwardOK(t, h.click(adminForwardActor, add))
	setup := h.text(adminForwardActor, strconv.FormatInt(regular, 10))
	adminForwardOK(t, setup)
	adminForwardOK(t, h.click(adminForwardActor, adminTestButton(t, setup, "Confirm")))
	if _, found, err := h.db.User(t.Context(), regular); err != nil || !found {
		t.Fatalf("regular user setup: found = %t, err = %v", found, err)
	}
	menu = h.text(adminForwardActor, "/admin")
	adminForwardOK(t, h.click(adminForwardActor, adminTestButton(t, menu, "Add by ID")))

	author := telegram.Forward{Kind: "user", ID: target, Name: "Photo Author", Username: "receipt_author"}
	const body = "private receipt caption: don't copy this"
	photo := telegram.Update{UserID: adminForwardActor, Text: body, PhotoID: "forward-contract-receipt-photo", Forward: &author}
	before := len(h.scan.photos)
	reply := h.step(photo)
	confirm := adminForwardConfirmation(t, reply, author, body)
	if got := len(h.scan.photos); got != before {
		t.Fatalf("admin forward invoked receipt scanning: scans = %d, want %d", got, before)
	}
	checkTarget := func(want bool) {
		t.Helper()
		if _, found, err := h.db.User(t.Context(), target); err != nil || found != want {
			t.Fatalf("target %d found = %t, err = %v; want found = %t", target, found, err, want)
		}
	}
	checkTarget(false)
	adminForwardNoLeak(t, h.click(regular, confirm), "access_")
	checkTarget(false)
	adminForwardOK(t, h.click(adminForwardActor, confirm))
	checkTarget(true)
}

func TestAdminForwardPersonalLinkIsBoundToAuthorAndForwardedStartIsIgnored(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminForwardActor, h.db)
	const target, outsider int64 = 700201, 700202
	menu := h.text(adminForwardActor, "/admin")
	adminForwardOK(t, h.click(adminForwardActor, adminTestButton(t, menu, "Personal link")))

	author := telegram.Forward{Kind: "user", ID: target, Name: "Link Author", Username: "link_author"}
	const body = "/start access_forwarded_body_must_not_appear"
	reply := h.step(telegram.Update{UserID: adminForwardActor, Text: body, Forward: &author})
	confirm := adminForwardConfirmation(t, reply, author, "access_")
	checkUser := func(id int64, want bool) {
		t.Helper()
		if _, found, err := h.db.User(t.Context(), id); err != nil || found != want {
			t.Fatalf("user %d found = %t, err = %v; want found = %t", id, found, err, want)
		}
	}
	checkUser(target, false)
	issued := h.click(adminForwardActor, confirm)
	adminForwardOK(t, issued)
	payload := adminTestPayload(t, issued)
	checkUser(target, false)

	start := "/start " + payload
	adminForwardOK(t, h.text(outsider, start))
	checkUser(outsider, false)
	adminForwardNoLeak(t, h.step(telegram.Update{UserID: target, Text: start, Forward: &author}), payload)
	checkUser(target, false)
	adminForwardOK(t, h.text(target, start))
	checkUser(target, true)
}

func TestAdminForwardRejectionsKeepBothPromptsOpenForNumericRetry(t *testing.T) {
	for _, action := range []string{"Add by ID", "Personal link"} {
		t.Run(action, func(t *testing.T) {
			h := newContractHarness(t)
			h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminForwardActor, h.db)
			menu := h.text(adminForwardActor, "/admin")
			adminForwardOK(t, h.click(adminForwardActor, adminTestButton(t, menu, action)))
			const bodyID, retryID int64 = 700301, 700302
			const hidden = "Private Hidden Author"
			body := strconv.FormatInt(bodyID, 10)
			for _, forward := range []telegram.Forward{
				{Kind: "channel", ID: 700303, Name: "A channel"},
				{Kind: "chat", ID: 700304, Name: "An anonymous chat"},
				{Kind: "user", ID: 700305, Name: "A bot", Bot: true},
				{Kind: "user", ID: -1, Name: "Invalid ID"},
				{Kind: "user", ID: adminForwardActor, Name: "The admin"},
				{Kind: "hidden_user", Name: hidden},
			} {
				reply := h.step(telegram.Update{
					UserID:  adminForwardActor,
					Text:    body,
					Forward: &forward,
				})
				adminForwardNoLeak(t, reply, "access_")
				adminForwardNoLeak(t, reply, body)
				if forward.Kind == "hidden_user" {
					adminForwardNoLeak(t, reply, hidden)
				}
				if !strings.Contains(strings.ToLower(reply.text), "id") {
					t.Errorf("rejection for %+v should explain the ID alternative; reply = %q", forward, reply.text)
				}
				for _, button := range reply.buttons {
					if strings.Contains(strings.ToLower(button.Text), "confirm") {
						t.Fatalf("invalid forward %+v offered confirmation: %q", forward, button.Text)
					}
				}
			}
			for _, id := range []int64{bodyID, 700303, 700304, 700305} {
				if _, found, err := h.db.User(t.Context(), id); err != nil || found {
					t.Fatalf("rejected target or message-body ID %d found = %t, err = %v", id, found, err)
				}
			}
			retry := h.text(adminForwardActor, strconv.FormatInt(retryID, 10))
			adminForwardOK(t, retry)
			confirmed := h.click(adminForwardActor, adminTestButton(t, retry, "Confirm"))
			adminForwardOK(t, confirmed)
			if action == "Personal link" {
				adminForwardOK(t, h.text(retryID, "/start "+adminTestPayload(t, confirmed)))
			}
			if _, found, err := h.db.User(t.Context(), retryID); err != nil || !found {
				t.Fatalf("numeric retry target %d found = %t, err = %v", retryID, found, err)
			}
		})
	}
}

func TestAdminForwardConfirmCallbackIsStaleAfterCancel(t *testing.T) {
	for _, action := range []string{"Add by ID", "Personal link"} {
		t.Run(action, func(t *testing.T) {
			h := newContractHarness(t)
			h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminForwardActor, h.db)
			menu := h.text(adminForwardActor, "/admin")
			open := adminTestButton(t, menu, action)
			adminForwardOK(t, h.click(adminForwardActor, open))
			author := telegram.Forward{Kind: "user", ID: 700401, Name: "Canceled Author", Username: "canceled_author"}
			const body = "unrelated forwarded words"
			reply := h.step(telegram.Update{UserID: adminForwardActor, Text: body, Forward: &author})
			confirm := adminForwardConfirmation(t, reply, author, body)
			adminForwardOK(t, h.text(adminForwardActor, "/cancel"))
			adminForwardNoLeak(t, h.click(adminForwardActor, confirm), "access_")
			adminForwardOK(t, h.click(adminForwardActor, open))
			adminForwardNoLeak(t, h.click(adminForwardActor, confirm), "access_")
			if _, found, err := h.db.User(t.Context(), author.ID); err != nil || found {
				t.Fatalf("stale confirmation changed target %d: found = %t, err = %v", author.ID, found, err)
			}
		})
	}
}

func TestAdminForwardedReceiptStillScansOutsideAdminPrompt(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, contractOwner, h.db)
	h.scan.items = []domain.Item{{Name: "Tea", Amount: 200, Quantity: 1}}
	adminForwardOK(t, h.click(contractOwner, "scan:"+id))
	author := telegram.Forward{Kind: "user", ID: 700501, Name: "Receipt Sender"}
	photo := telegram.Update{UserID: contractOwner, PhotoID: "forward-contract-receipt-photo", Forward: &author}
	before := len(h.scan.photos)
	adminForwardOK(t, h.step(photo))
	if got := len(h.scan.photos); got != before+1 {
		t.Fatalf("ordinary forwarded receipt scans = %d, want %d", got, before+1)
	}
}

func TestAdminForwardAddPromptInRussian(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminForwardActor, h.db)
	if err := h.db.SetLanguage(t.Context(), adminForwardActor, "ru"); err != nil {
		t.Fatal(err)
	}
	menu := h.text(adminForwardActor, "/admin")
	add := adminTestButton(t, menu, "Добавить пользователя")
	reply := h.click(adminForwardActor, add)
	adminForwardOK(t, reply)
	text := strings.ToLower(reply.text)
	if !strings.Contains(text, "id") || (!strings.Contains(text, "перешл") && !strings.Contains(text, "пересл") && !strings.Contains(text, "пересыл")) {
		t.Fatalf("Russian prompt should explain forwarding and numeric ID; got %q", reply.text)
	}
}

func adminForwardOK(t *testing.T, reply contractReply) {
	t.Helper()
	if reply.err != nil {
		t.Fatalf("update returned error: %v", reply.err)
	}
}

func adminForwardNoLeak(t *testing.T, reply contractReply, secret string) {
	t.Helper()
	adminForwardOK(t, reply)
	if strings.Contains(reply.text, secret) {
		t.Errorf("reply exposed %q: %q", secret, reply.text)
	}
	for _, button := range reply.buttons {
		if strings.Contains(button.Text, secret) || strings.Contains(button.Data, secret) {
			t.Errorf("button exposed %q: %+v", secret, button)
		}
	}
}

func adminForwardConfirmation(t *testing.T, reply contractReply, author telegram.Forward, secret string) string {
	t.Helper()
	adminForwardNoLeak(t, reply, secret)
	for _, want := range []string{author.Name, strconv.FormatInt(author.ID, 10), "@" + author.Username} {
		if !strings.Contains(reply.text, want) {
			t.Errorf("confirmation should show %q; got %q", want, reply.text)
		}
	}
	return adminTestButton(t, reply, "Confirm")
}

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
