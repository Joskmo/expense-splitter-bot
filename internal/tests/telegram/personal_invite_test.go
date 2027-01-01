package telegram_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	botapp "github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
)

var (
	personalInviteContractLink    = regexp.MustCompile(`https://(?:t\.me|telegram\.me)/([A-Za-z0-9_]+)\?start=([^\s<>"'()\[\]{}]*)`)
	personalInviteContractPayload = regexp.MustCompile(`^access_[A-Za-z0-9_-]+$`)
)

func TestPersonalInviteRedeemsOnlyForIntendedTelegramID(t *testing.T) {
	h := newContractHarness(t)
	const admin int64 = 700001
	const target int64 = 700002
	const other int64 = 700003
	h.bot = botapp.New(h.db, &h.wire, &h.scan, contractUsername, admin, h.db)

	assertFound := func(uid int64, want bool) {
		t.Helper()
		_, found, err := h.db.User(t.Context(), uid)
		if err != nil {
			t.Fatalf("look up Telegram user %d: %v", uid, err)
		}
		if found != want {
			t.Fatalf("Telegram user %d: found = %t, want %t", uid, found, want)
		}
	}
	assertFound(target, false)
	assertFound(other, false)

	panel := personalInviteContractOK(t, "/admin", h.text(admin, "/admin"))
	personal := personalInviteContractButton(t, panel, "Personal", true)
	personalInviteContractOK(t, "click Personal", h.click(admin, personal))
	issued := personalInviteContractOK(t, "submit target ID", h.text(admin, strconv.FormatInt(target, 10)))
	if confirm := personalInviteContractButton(t, issued, "Confirm", false); confirm != "" {
		issued = personalInviteContractOK(t, "confirm personal invite", h.click(admin, confirm))
	}
	links := personalInviteContractLinks(issued)
	if len(links) != 1 {
		t.Fatalf("personal invite reply: found %d Telegram start links, want 1; text = %q, buttons = %+v", len(links), issued.text, issued.buttons)
	}
	if bot := links[0][1]; !strings.EqualFold(bot, strings.TrimPrefix(contractUsername, "@")) {
		t.Fatalf("personal invite links to Telegram bot %q, want %q", bot, contractUsername)
	}
	payload := links[0][2]
	if !personalInviteContractPayload.MatchString(payload) || len(payload) > 64 || payload == "access_"+strconv.FormatInt(target, 10) {
		t.Fatalf("personal invite has invalid or non-opaque start payload %q", payload)
	}
	assertFound(target, false)

	personalInviteContractOK(t, "try invite as another user", h.text(other, "/start "+payload))
	assertFound(other, false)
	assertFound(target, false)

	personalInviteContractOK(t, "redeem invite as intended user", h.text(target, "/start "+payload))
	assertFound(target, true)
	assertFound(other, false)

	menu := personalInviteContractOK(t, "open intended user's /menu", h.text(target, "/menu"))
	for _, button := range menu.buttons {
		if button.Data == "new" {
			return
		}
	}
	t.Fatalf("intended user's /menu has no button with callback data %q; buttons = %+v", "new", menu.buttons)
}

func TestAdminAddByIDDoesNotGrantOwnTelegramID(t *testing.T) {
	h := newContractHarness(t)
	const admin int64 = 700001
	h.bot = botapp.New(h.db, &h.wire, &h.scan, contractUsername, admin, h.db)

	panel := personalInviteContractOK(t, "/admin", h.text(admin, "/admin"))
	add := personalInviteContractButton(t, panel, "Add by ID", true)
	personalInviteContractOK(t, "click Add by ID", h.click(admin, add))
	_, found, err := h.db.User(t.Context(), admin)
	if err != nil || found {
		t.Fatalf("expected no stored grant before submitting admin ID %d: found = %t, err = %v", admin, found, err)
	}

	reply := personalInviteContractOK(t, "submit admin's own ID", h.text(admin, strconv.FormatInt(admin, 10)))
	if confirm := personalInviteContractButton(t, reply, "Confirm", false); confirm != "" {
		reply = personalInviteContractOK(t, "confirm admin's own ID", h.click(admin, confirm))
	}
	_, found, err = h.db.User(t.Context(), admin)
	if err != nil || found {
		t.Fatalf("Add by ID must not grant admin ID %d: found = %t, err = %v, reply = %q", admin, found, err, reply.text)
	}
}

func personalInviteContractOK(t *testing.T, step string, reply contractReply) contractReply {
	t.Helper()
	if reply.err != nil {
		t.Fatalf("%s: %v", step, reply.err)
	}
	return reply
}

func personalInviteContractButton(t *testing.T, reply contractReply, label string, required bool) string {
	t.Helper()
	var data string
	for _, button := range reply.buttons {
		if !strings.Contains(strings.ToLower(button.Text), strings.ToLower(label)) {
			continue
		}
		if button.Data == "" || data != "" {
			t.Fatalf("expected one clickable %q button; buttons = %+v", label, reply.buttons)
		}
		data = button.Data
	}
	if required && data == "" {
		t.Fatalf("missing %q button; text = %q, buttons = %+v", label, reply.text, reply.buttons)
	}
	return data
}

func personalInviteContractLinks(reply contractReply) [][]string {
	links := personalInviteContractLink.FindAllStringSubmatch(reply.text, -1)
	for _, button := range reply.buttons {
		links = append(links, personalInviteContractLink.FindAllStringSubmatch(button.Text, -1)...)
		links = append(links, personalInviteContractLink.FindAllStringSubmatch(button.Data, -1)...)
	}
	return links
}
