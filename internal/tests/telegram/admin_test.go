package telegram_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const adminTestID int64 = 900001

var (
	adminTestLink     = regexp.MustCompile(`https://t\.me/` + regexp.QuoteMeta(contractUsername) + `\?start=(access_[A-Za-z0-9_-]+)`)
	adminTestCyrillic = regexp.MustCompile(`\p{Cyrillic}`)
)

func adminTestOK(t *testing.T, r contractReply) {
	t.Helper()
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, b := range r.buttons {
		if len(b.Data) > 64 {
			t.Fatalf("callback for %q has %d bytes; want at most 64", b.Text, len(b.Data))
		}
	}
}

func adminTestButton(t *testing.T, r contractReply, label string) string {
	t.Helper()
	adminTestOK(t, r)
	for _, b := range r.buttons {
		if b.Data != "" && strings.Contains(strings.ToLower(b.Text), strings.ToLower(label)) {
			return b.Data
		}
	}
	t.Fatalf("no %q callback button in %v", label, r.buttons)
	return ""
}

func adminTestMenu(t *testing.T, r contractReply, wantAccess, wantAdmin bool) {
	t.Helper()
	adminTestOK(t, r)
	var hasNew, hasAdmin bool
	for _, b := range r.buttons {
		hasNew = hasNew || b.Data == "new"
		hasAdmin = hasAdmin || b.Data == "admin"
	}
	if hasNew != wantAccess || hasAdmin != wantAdmin {
		t.Fatalf("menu new=%v admin=%v; want new=%v admin=%v", hasNew, hasAdmin, wantAccess, wantAdmin)
	}
}

func adminTestPayload(t *testing.T, r contractReply) string {
	t.Helper()
	adminTestOK(t, r)
	m := adminTestLink.FindStringSubmatch(r.text)
	if m == nil || len(m[1]) > 64 {
		t.Fatal("expected a Telegram access invite with a start payload of at most 64 bytes")
	}
	return m[1]
}

func TestAdminAccessGateAdmitsThroughValidInvitesOnly(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)

	denied := h.step(telegram.Update{UserID: contractOwner, Text: "/menu", Language: "ru"})
	adminTestMenu(t, denied, false, false)
	if !strings.Contains(denied.text, strconv.FormatInt(contractOwner, 10)) || !adminTestCyrillic.MatchString(denied.text) {
		t.Fatalf("Russian denial should show the owner's Telegram ID: %q", denied.text)
	}
	adminTestOK(t, h.click(contractOwner, "new"))
	adminTestOK(t, h.click(contractOwner, "scan:"+id))
	adminTestOK(t, h.step(telegram.Update{UserID: contractOwner, PhotoID: "denied-receipt"}))
	if len(h.scan.photos) != 0 {
		t.Fatal("receipt from an unadmitted event owner reached the scanner")
	}

	const guest, otherGuest int64 = 810001, 810002
	e, err := domain.NewEvent("a", "Private", contractOwner, "owner")
	if err != nil {
		t.Fatal(err)
	}
	seat, err := e.Add(contractOwner, "Friend", 0)
	if err != nil {
		t.Fatal(err)
	}
	token, err := e.Issue(contractOwner, seat, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	otherSeat, err := e.Add(contractOwner, "Other friend", 0)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := e.Issue(contractOwner, otherSeat, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.db.Create(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	claimed := h.text(guest, "/start "+token)
	adminTestOK(t, claimed)
	if !strings.Contains(claimed.text, "Private") {
		t.Fatalf("claiming the event invite did not show the event: %q", claimed.text)
	}
	if _, ok := h.event(e.ID).MemberFor(guest); !ok {
		t.Fatal("claiming the event invite did not join the new guest")
	}
	menu := h.text(guest, "/menu")
	adminTestMenu(t, menu, false, false)
	if !accessTestHasButton(menu, "open:"+e.ID) {
		t.Fatalf("guest menu missing joined event %q: %+v", e.ID, menu.buttons)
	}

	adminTestOK(t, h.text(otherGuest, "/start "+token))
	if _, ok := h.event(e.ID).MemberFor(otherGuest); ok {
		t.Fatal("replaying a used event invite joined another guest")
	}
	accessTestRequireUser(t, h.db, otherGuest, false, false)
	denied = h.text(otherGuest, "/menu")
	adminTestMenu(t, denied, false, false)
	message := strings.ToLower(denied.text)
	if !strings.Contains(message, strconv.FormatInt(otherGuest, 10)) ||
		(!strings.Contains(message, "invit") && !strings.Contains(message, "link")) {
		t.Fatalf("denial should show the guest's ID and invite instructions: %q", denied.text)
	}
	invite := adminTestButton(t, h.text(adminTestID, "/admin"), "Invite")
	payload := adminTestPayload(t, h.click(adminTestID, invite))
	adminTestOK(t, h.text(otherGuest, "/start "+payload))
	adminTestMenu(t, h.text(otherGuest, "/menu"), true, false)
	if _, ok := h.event(e.ID).MemberFor(otherGuest); ok {
		t.Fatal("claiming a bot access invite joined the guest to the event")
	}
	adminTestOK(t, h.text(otherGuest, "/start "+otherToken))
	if _, ok := h.event(e.ID).MemberFor(otherGuest); !ok {
		t.Fatal("the second event invite did not work after admission")
	}
}

func TestAdminAccessInviteIsOneUseAndRevocable(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)
	const first, second int64 = 810011, 810012

	adminTestMenu(t, h.text(adminTestID, "/menu"), true, true)
	panel := h.click(adminTestID, "admin")
	payload := adminTestPayload(t, h.click(adminTestID, adminTestButton(t, panel, "Invite")))
	adminTestOK(t, h.text(first, "/start "+payload))
	adminTestMenu(t, h.text(first, "/menu"), true, false)
	adminTestOK(t, h.text(second, "/start "+payload))
	adminTestMenu(t, h.text(second, "/menu"), false, false)

	panel = h.text(adminTestID, "/admin")
	payload = adminTestPayload(t, h.click(adminTestID, adminTestButton(t, panel, "Invite")))
	panel = h.text(adminTestID, "/admin")
	links := h.click(adminTestID, adminTestButton(t, panel, "Links"))
	revoke := adminTestButton(t, links, "Revoke")
	if strings.Contains(links.text, payload) {
		t.Fatal("Links exposed the raw invite payload")
	}
	for _, b := range links.buttons {
		if strings.Contains(b.Text, payload) || strings.Contains(b.Data, payload) {
			t.Fatal("Links exposed the raw invite payload in a button")
		}
	}
	adminTestOK(t, h.click(adminTestID, adminTestButton(t, h.click(adminTestID, revoke), "Confirm")))
	adminTestOK(t, h.text(second, "/start "+payload))
	adminTestMenu(t, h.text(second, "/menu"), false, false)

	ru := h.step(telegram.Update{UserID: adminTestID, Text: "/admin", Language: "ru"})
	adminTestOK(t, ru)
	for _, b := range ru.buttons {
		if adminTestCyrillic.MatchString(b.Text) {
			return
		}
	}
	t.Fatal("Russian admin panel did not localize its buttons")
}

func TestAdminAccessManualGrantBlockAndRestore(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, adminTestID, h.db)
	const regular, guest int64 = 810021, 810022

	panel := h.text(adminTestID, "/admin")
	invite := adminTestButton(t, panel, "Invite")
	adminTestOK(t, h.text(regular, "/start "+adminTestPayload(t, h.click(adminTestID, invite))))
	adminTestMenu(t, h.text(regular, "/menu"), true, false)
	for _, r := range []contractReply{h.text(regular, "/admin"), h.click(regular, "admin"), h.click(regular, invite)} {
		adminTestOK(t, r)
		if adminTestLink.MatchString(r.text) {
			t.Fatal("an admitted regular user could create an access invite")
		}
		for _, b := range r.buttons {
			if b.Data == invite {
				t.Fatal("an admitted regular user could open the admin panel")
			}
		}
	}

	ownerID := strconv.FormatInt(contractOwner, 10)
	panel = h.text(adminTestID, "/admin")
	adminTestOK(t, h.click(adminTestID, adminTestButton(t, panel, "Add by ID")))
	grant := adminTestButton(t, h.text(adminTestID, ownerID), "Confirm")
	adminTestOK(t, h.click(regular, grant))
	adminTestMenu(t, h.text(contractOwner, "/menu"), false, false)
	adminTestOK(t, h.click(adminTestID, grant))
	adminTestMenu(t, h.text(contractOwner, "/menu"), true, false)
	adminTestOK(t, h.click(contractOwner, "scan:"+id))

	userAction := func(action string) string {
		t.Helper()
		panel := h.text(adminTestID, "/admin")
		users := h.click(adminTestID, adminTestButton(t, panel, "Users"))
		user := h.click(adminTestID, adminTestButton(t, users, ownerID))
		return adminTestButton(t, h.click(adminTestID, adminTestButton(t, user, action)), "Confirm")
	}
	block := userAction("Block")
	adminTestOK(t, h.click(adminTestID, block))
	adminTestOK(t, h.click(adminTestID, grant)) // Replay a consumed confirmation.
	adminTestMenu(t, h.text(contractOwner, "/menu"), false, false)

	panel = h.text(adminTestID, "/admin")
	payload := adminTestPayload(t, h.click(adminTestID, adminTestButton(t, panel, "Invite")))
	adminTestOK(t, h.text(contractOwner, "/start "+payload))
	adminTestMenu(t, h.text(contractOwner, "/menu"), false, false)
	adminTestOK(t, h.text(guest, "/start "+payload))
	adminTestMenu(t, h.text(guest, "/menu"), true, false)

	adminTestOK(t, h.click(adminTestID, userAction("Restore")))
	adminTestOK(t, h.step(telegram.Update{UserID: contractOwner, PhotoID: "old-draft-receipt"}))
	if len(h.scan.photos) != 0 {
		t.Fatal("restoring the owner resumed a receipt draft from before the block")
	}
	adminTestMenu(t, h.text(contractOwner, "/menu"), true, false)
}

func TestAdminAccessInvalidConfigurationFailsClosed(t *testing.T) {
	h := newContractHarness(t)
	h.seed()
	if err := h.db.SetUser(t.Context(), contractOwner, false, adminTestID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		id    int64
		store access.Store
	}{
		{"zero admin ID", 0, h.db},
		{"negative admin ID", -1, h.db},
		{"missing store", adminTestID, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, tc.id, tc.store)
			if h.bot == nil {
				return
			}
			for _, uid := range []int64{contractOwner, adminTestID} {
				for _, b := range h.text(uid, "/menu").buttons {
					if b.Data == "admin" || b.Data == "new" {
						t.Fatalf("invalid access configuration exposed %q to %d", b.Data, uid)
					}
				}
			}
		})
	}
}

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
