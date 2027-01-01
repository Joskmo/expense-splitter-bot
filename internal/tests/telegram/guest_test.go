package telegram_test

import (
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const guestContractAdmin int64 = 900001

func TestGuestScopeSurvivesRestartAndEndsWithLastKick(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, guestContractAdmin, h.db)
	ctx := context.Background()
	const guest, host int64 = 701, 702
	if err := h.db.SetUser(ctx, host, false, guestContractAdmin); err != nil {
		t.Fatal(err)
	}

	first := guestContractEvent(t, h.db.Create, "g-scope-1", "Harbor", host, 0)
	second := guestContractEvent(t, h.db.Create, "g-scope-2", "Orchard", host, 0)
	legacyMember := guestContractEvent(t, h.db.Create, "g-scope-3", "Museum", host, guest)
	legacyOwner := guestContractEvent(t, h.db.Create, "g-scope-4", "Theater", guest, host)
	for i, event := range []guestContractFixture{first, second} {
		reply := guestContractOK(t, h.text(guest, "/start "+event.token))
		if !guestContractShows(reply, event.title) {
			t.Fatalf("claim did not open %s: %+v", event.title, reply)
		}
		guestContractScope(t, h.db.GuestEvents, guest, []string{first.id, second.id}[:i+1]...)
	}

	h.reopen()
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, guestContractAdmin, h.db)
	guestContractScope(t, h.db.GuestEvents, guest, first.id, second.id)
	guestContractMenu(t, h.text(guest, "/menu"), true, false)
	guestEvents := guestContractOK(t, h.text(guest, "/events"))
	for _, event := range []guestContractFixture{first, second} {
		if _, ok := h.event(event.id).MemberFor(guest); !ok {
			t.Fatalf("guest lost membership in %s", event.title)
		}
	}
	guestView := guestContractOK(t, h.click(guest, adminTestButton(t, guestEvents, first.title)))
	guestContractOK(t, h.click(guest, adminTestButton(t, guestEvents, second.title)))

	hostEvents := guestContractOK(t, h.text(host, "/events"))
	hostView := guestContractOK(t, h.click(host, adminTestButton(t, hostEvents, first.title)))
	hostExpense := guestContractOK(t, h.click(host, guestContractExpense(t, hostView)))
	guestExpense := guestContractOK(t, h.click(guest, guestContractExpense(t, guestView)))
	if hostExpense.text == "" || guestExpense.text != hostExpense.text {
		t.Fatalf("guest could not open the participant expense flow: host %q, guest %q", hostExpense.text, guestExpense.text)
	}

	for _, event := range []guestContractFixture{legacyMember, legacyOwner} {
		if guestContractShows(guestEvents, event.title) {
			t.Fatalf("legacy event %s appeared in guest /events", event.title)
		}
		data := adminTestButton(t, hostEvents, event.title)
		legacyView := guestContractOK(t, h.click(host, data))
		expenseData := guestContractExpense(t, legacyView)
		guestContractOK(t, h.text(guest, "/events"))
		if reply := guestContractOK(t, h.click(guest, data)); guestContractShows(reply, event.title) || guestContractHas(reply, expenseData) {
			t.Fatalf("guest opened legacy event %s via callback: %+v", event.title, reply)
		}
		if reply := guestContractOK(t, h.click(guest, expenseData)); reply.text == hostExpense.text || guestContractShows(reply, event.title) {
			t.Fatalf("guest entered expense flow for legacy event %s: %+v", event.title, reply)
		}
	}

	guestContractOK(t, h.text(host, "/menu"))
	hostCreate := guestContractOK(t, h.click(host, "new"))
	guestContractOK(t, h.text(guest, "/menu"))
	if reply := guestContractOK(t, h.click(guest, "new")); hostCreate.text == "" || reply.text == hostCreate.text {
		t.Fatalf("forged create callback was not denied: host %q, guest %q", hostCreate.text, reply.text)
	}
	if panel := guestContractOK(t, h.text(guest, "/admin")); guestContractShows(panel, "Add by ID") {
		t.Fatal("guest could open the admin panel")
	}

	guestContractOK(t, h.text(guest, "/menu"))
	guestContractOK(t, h.click(guest, "host_request"))
	guestContractRole(t, h.db.User, guest, true, true, false)
	if err := h.db.Update(ctx, first.id, first.kick); err != nil {
		t.Fatal(err)
	}
	guestContractScope(t, h.db.GuestEvents, guest, second.id)
	guestContractRole(t, h.db.User, guest, true, true, false)
	menu := guestContractOK(t, h.text(guest, "/menu"))
	if guestContractHas(menu, "new") || !guestContractShows(menu, second.title) {
		t.Fatalf("menu should show %s without a create button: %+v", second.title, menu)
	}
	if err := h.db.Update(ctx, second.id, second.kick); err != nil {
		t.Fatal(err)
	}
	guestContractScope(t, h.db.GuestEvents, guest)
	if user, found, err := h.db.User(ctx, guest); err != nil || found {
		t.Fatalf("last kick left an access row or pending request: %+v, found=%v, err=%v", user, found, err)
	}
	guestContractMenu(t, h.text(guest, "/menu"), false, false)
}

func TestGuestHostRequestRequiresAdminConfirmationEvenAtCapacity(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, guestContractAdmin, h.db)
	ctx := context.Background()
	const guest int64 = 701
	event := guestContractEvent(t, h.db.Create, "g-request", "Picnic", guestContractAdmin, 0)
	guestContractOK(t, h.text(guest, "/start "+event.token))
	guestContractMenu(t, h.text(guest, "/menu"), true, false)
	for range 2 {
		guestContractOK(t, h.click(guest, "host_request"))
		guestContractRole(t, h.db.User, guest, true, true, false)
	}
	if changed, err := h.db.RequestHost(ctx, guest); err != nil || changed {
		t.Fatalf("duplicate host request changed state: changed=%v err=%v", changed, err)
	}

	panel := guestContractOK(t, h.text(guestContractAdmin, "/admin"))
	users := guestContractOK(t, h.click(guestContractAdmin, adminTestButton(t, panel, "Users")))
	details := guestContractOK(t, h.click(guestContractAdmin, adminTestButton(t, users, strconv.FormatInt(guest, 10))))
	approve := adminTestButton(t, details, "Approve")
	for uid := int64(1); uid <= access.MaxUsers-2; uid++ {
		if err := h.db.SetUser(ctx, uid, false, guestContractAdmin); err != nil {
			t.Fatalf("fill slot for %d: %v", uid, err)
		}
	}
	guestContractOK(t, h.click(guest, approve))
	guestContractRole(t, h.db.User, guest, true, true, false)
	confirmation := guestContractOK(t, h.click(guestContractAdmin, approve))
	confirm := adminTestButton(t, confirmation, "Confirm")
	guestContractOK(t, h.click(guest, confirm))
	guestContractRole(t, h.db.User, guest, true, true, false)
	guestContractOK(t, h.click(guestContractAdmin, confirm))

	guestContractRole(t, h.db.User, guest, false, false, false)
	guestContractMenu(t, h.text(guest, "/menu"), false, true)
	if reply := guestContractOK(t, h.text(guestContractAdmin, "/admin")); !guestContractShows(reply, "50/50") {
		t.Fatalf("expected 50/50 after promotion, got %+v", reply)
	}
}

func TestBlockedGuestCannotUpgradeUntilRestored(t *testing.T) {
	h := newContractHarness(t)
	h.bot = bot.New(h.db, &h.wire, &h.scan, contractUsername, guestContractAdmin, h.db)
	ctx := context.Background()
	const guest int64 = 703
	event := guestContractEvent(t, h.db.Create, "g-restore", "Supper", guestContractAdmin, 0)
	guestContractOK(t, h.text(guest, "/start "+event.token))
	guestContractMenu(t, h.text(guest, "/menu"), true, false)
	guestContractOK(t, h.click(guest, "host_request"))
	guestContractRole(t, h.db.User, guest, true, true, false)

	raw := make([]byte, 24)
	payload := "access_" + base64.RawURLEncoding.EncodeToString(raw)
	if _, err := h.db.AddInvite(ctx, domain.Hash(payload), guest, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := h.db.SetUser(ctx, guest, true, guestContractAdmin); err != nil {
		t.Fatal(err)
	}
	guestContractOK(t, h.click(guest, "host_request"))
	guestContractOK(t, h.text(guest, "/start "+payload))
	guestContractRole(t, h.db.User, guest, true, false, true)
	guestContractMenu(t, h.text(guest, "/menu"), false, false)

	if err := h.db.SetUser(ctx, guest, false, guestContractAdmin); err != nil {
		t.Fatal(err)
	}
	guestContractRole(t, h.db.User, guest, true, false, false)
	guestContractScope(t, h.db.GuestEvents, guest, event.id)
	guestContractMenu(t, h.text(guest, "/menu"), true, false)
	guestContractOK(t, h.click(guest, "host_request"))
	guestContractRole(t, h.db.User, guest, true, true, false)
	raw[0] = 1
	payload = "access_" + base64.RawURLEncoding.EncodeToString(raw)
	if _, err := h.db.AddInvite(ctx, domain.Hash(payload), guest, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	guestContractOK(t, h.text(guest, "/start "+payload))
	guestContractRole(t, h.db.User, guest, false, false, false)
	guestContractMenu(t, h.text(guest, "/menu"), false, true)
}

type guestContractFixture struct {
	id, title, token string
	kick             func(*domain.Event) error
}

func guestContractEvent(t *testing.T, create func(context.Context, *domain.Event) error, id, title string, owner, linked int64) guestContractFixture {
	t.Helper()
	e, err := domain.NewEvent(id, title, owner, "Owner")
	if err != nil {
		t.Fatal(err)
	}
	seat, err := e.Add(owner, "Amy", 0)
	if err != nil {
		t.Fatal(err)
	}
	fixture := guestContractFixture{id: id, title: title, kick: func(e *domain.Event) error { return e.Kick(owner, seat) }}
	fixture.token, err = e.Issue(owner, seat, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if linked != 0 {
		if err := e.Claim(linked, fixture.token, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := create(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func guestContractScope(t *testing.T, query func(context.Context, int64) ([]string, error), uid int64, want ...string) {
	t.Helper()
	got, err := query(context.Background(), uid)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("guest %d scope = %v, err=%v; want %v", uid, got, err, want)
	}
}

func guestContractRole(t *testing.T, query func(context.Context, int64) (access.User, bool, error), uid int64, guest, requested, blocked bool) {
	t.Helper()
	u, found, err := query(context.Background(), uid)
	if err != nil || !found || u.Guest != guest || u.Requested != requested || u.Blocked != blocked {
		t.Fatalf("user %d = %+v, found=%v, err=%v; want guest=%v requested=%v blocked=%v", uid, u, found, err, guest, requested, blocked)
	}
}

func guestContractOK(t *testing.T, r contractReply) contractReply {
	t.Helper()
	if r.err != nil {
		t.Fatal(r.err)
	}
	return r
}

func guestContractMenu(t *testing.T, r contractReply, request, create bool) {
	t.Helper()
	guestContractOK(t, r)
	if guestContractHas(r, "host_request") != request || guestContractHas(r, "new") != create {
		t.Fatalf("menu buttons = %v; want host_request=%v, new=%v", r.buttons, request, create)
	}
}

func guestContractHas(r contractReply, data string) bool {
	for _, b := range r.buttons {
		if b.Data == data {
			return true
		}
	}
	return false
}

func guestContractShows(r contractReply, text string) bool {
	text = strings.ToLower(text)
	if strings.Contains(strings.ToLower(r.text), text) {
		return true
	}
	for _, b := range r.buttons {
		if strings.Contains(strings.ToLower(b.Text), text) {
			return true
		}
	}
	return false
}

func guestContractExpense(t *testing.T, r contractReply) string {
	t.Helper()
	for _, b := range r.buttons {
		if strings.HasPrefix(b.Data, "spend:") {
			return b.Data
		}
	}
	t.Fatalf("expense button not found: %+v", r.buttons)
	return ""
}
