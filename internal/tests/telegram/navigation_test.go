package telegram_test

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestTelegramButtonDesignHierarchy(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()

	checkHierarchy := func(t *testing.T) {
		t.Helper()

		menu := h.text(contractOwner, "/menu")
		newButton := menu.button(t, "new")
		if newButton.Style != "primary" {
			t.Errorf("/menu button %q (%q): style = %q, want %q", newButton.Text, newButton.Data, newButton.Style, "primary")
		}

		expense := h.click(contractOwner, "open:"+id)
		for _, tc := range []struct {
			data  string
			style string
		}{
			{"spend:" + id, "primary"},
			{"scan:" + id, "primary"},
			{"balance:" + id, ""},
			{"history:" + id, ""},
		} {
			button := expense.button(t, tc.data)
			if button.Style != tc.style {
				t.Errorf("expense button %q (%q): style = %q, want %q", button.Text, button.Data, button.Style, tc.style)
			}
		}
	}

	t.Run("default", checkHierarchy)
	t.Run("russian", func(t *testing.T) {
		h.click(contractOwner, "lang:ru")
		checkHierarchy(t)
	})
}

func TestCompactEventMenu(t *testing.T) {
	for _, tc := range []struct {
		name string
		mini bool
	}{
		{name: "with Mini App", mini: true},
		{name: "without Mini App"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			if tc.mini {
				miniLinksEnable(t, h.bot)
			}

			assertNoMini := func(reply contractReply) {
				t.Helper()
				for _, button := range reply.buttons {
					if button.WebApp != nil || button.Data == "widget:"+id {
						t.Errorf("unexpected Mini App control while disabled: %q (%q)", button.Text, button.Data)
					}
				}
			}
			assertEvent := func(reply contractReply, moreLabel string) string {
				t.Helper()
				for _, action := range []string{"spend:", "scan:", "balance:", "history:"} {
					reply.button(t, action+id)
				}
				more := reply.button(t, "more:"+id)
				if more.Text != moreLabel {
					t.Errorf("More label = %q, want %q", more.Text, moreLabel)
				}
				if !tc.mini {
					assertNoMini(reply)
					return more.Data
				}

				reply.button(t, "invite:"+id)
				// The empty owner's invite gets one slot beyond the six-button budget.
				if len(reply.buttons) > 7 {
					t.Errorf("empty owner's event menu has %d buttons, want at most 7 including Invite", len(reply.buttons))
				}
				for _, button := range reply.buttons {
					if button.WebApp != nil {
						return more.Data
					}
				}
				t.Error("event menu is missing a Web App button")
				return more.Data
			}

			event := h.click(contractOwner, "open:"+id)
			more := h.click(contractOwner, assertEvent(event, "More"))
			for _, data := range []string{"people:" + id, "manage:" + id, "home", "events"} {
				more.button(t, data)
			}
			if tc.mini {
				more.button(t, "widget:"+id)
			} else {
				assertNoMini(more)
			}
			back := more.button(t, "open:"+id)
			assertEvent(h.click(contractOwner, back.Data), "More")

			if tc.mini {
				h.click(contractOwner, "lang:ru")
				assertEvent(h.click(contractOwner, "open:"+id), "Ещё")
			}
		})
	}
}

func TestUXStartOffersDirectEventNavigation(t *testing.T) {
	h := newContractHarness(t)
	empty := h.text(contractOwner, "/start")
	assertUXHomeActions(t, empty)
	if strings.TrimSpace(empty.text) == "" {
		t.Error("empty home has no hint")
	}
	for _, button := range empty.buttons {
		if strings.HasPrefix(button.Data, "open:") {
			t.Errorf("empty home offers an event: %q", button.Data)
		}
	}

	id := h.seed()
	home := h.text(contractOwner, "/start")
	assertUXHomeActions(t, home)
	open := home.button(t, "open:"+id)
	h.click(contractOwner, open.Data).contains(t, "Weekend Picnic")
}

func TestUXEventDashboardShowsPersonalBalance(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	empty := h.click(contractOwner, "open:"+id)
	empty.contains(t, "Weekend Picnic")
	empty.button(t, "invite:"+id)

	h.update(id, func(e *domain.Event) error {
		if _, err := e.Add(contractOwner, "Jordan Guest", 0); err != nil {
			return err
		}
		return e.Record(contractOwner, "ux-dashboard-expense", 1200, "Picnic food", nil)
	})

	wire := &uxNavWire{contractWire: &h.wire, send: h.wire.Send}
	h.bot = newTestBot(h.db, wire, &h.scan, contractUsername)
	miniLinksEnable(t, h.bot)
	dashboard := h.click(contractOwner, "open:"+id)
	dashboard.contains(t, "Weekend Picnic", "RUB")
	assertUXText(t, dashboard.text, `(?i)(\b2\b[^\n]*(participants|people|members|seats)|(participants|people|members|seats)[^\n]*\b2\b)`, "two active seats")
	assertUXText(t, dashboard.text, `(?i)(total|spent)[^\n]*\b12\.00\b`, "total spent")
	assertUXText(t, dashboard.text, `(?i)(you (paid|spent)|paid by you|your (payment|contribution)|you['’]ve paid)[^\n]*\b12\.00\b`, "what the viewer paid")
	assertUXText(t, dashboard.text, `(?i)(your (share|portion)|share for you)[^\n]*\b6\.00\b`, "the viewer's share")
	assertUXText(t, dashboard.text, `(?i)(owed|owes you|owe you|to receive|you (receive|get back)|due to you)[^\n]*\b6\.00\b`, "what the viewer is owed")

	if len(dashboard.buttons) > 6 {
		t.Errorf("populated dashboard has %d buttons; want at most 6", len(dashboard.buttons))
	}
	if len(wire.rows) == 0 || len(wire.rows) > 5 {
		t.Fatalf("dashboard keyboard has %d rows; want 1–5", len(wire.rows))
	}
	for i, row := range wire.rows {
		if len(row) > 2 {
			t.Errorf("dashboard row %d has %d buttons; want at most 2", i+1, len(row))
		}
	}
	first := wire.rows[0]
	if len(first) != 2 || first[0].Data != "spend:"+id || first[1].Data != "scan:"+id {
		t.Errorf("first row must offer manual expense and scan; got %+v", first)
	}
	for _, action := range []string{"balance:", "history:"} {
		dashboard.button(t, action+id)
	}
	for _, action := range []string{"people:" + id, "manage:" + id, "widget:" + id, "home", "events"} {
		assertUXNoAction(t, dashboard, action)
	}
	more := h.click(contractOwner, dashboard.button(t, "more:"+id).Data)
	for _, action := range []string{"people:" + id, "manage:" + id, "widget:" + id, "home", "events"} {
		more.button(t, action)
	}
	more.labeled(t, "Events", "events", "Home", "home", "Menu", "menu")
	for _, action := range []string{"ttl:", "currency:", "manual:"} {
		assertUXNoAction(t, dashboard, action+id)
		assertUXNoAction(t, more, action+id)
	}
}

func TestUXEventManagementIsOwnerOnlyAndLocksCurrency(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	dashboard := h.click(contractOwner, "open:"+id)
	more := h.click(contractOwner, dashboard.button(t, "more:"+id).Data)
	manage := more.button(t, "manage:"+id)
	owner := h.click(contractOwner, manage.Data)
	owner.contains(t, "RUB")
	assertUXText(t, owner.text, `(?i)\b[0-9]+\s*(days?|d)\b`, "link lifetime in days")
	owner.button(t, "ttl:"+id)
	owner.button(t, "currency:"+id)

	const otherUser = contractOwner + 1
	denied := h.click(otherUser, manage.Data)
	for _, action := range []string{"ttl:", "currency:"} {
		assertUXNoAction(t, denied, action+id)
	}

	h.update(id, func(e *domain.Event) error {
		seat, err := e.Add(contractOwner, "Jordan Guest", 0)
		if err != nil {
			return err
		}
		now := time.Now()
		token, err := e.Issue(contractOwner, seat, now)
		if err != nil {
			return err
		}
		return e.Claim(contractGuest, token, now)
	})
	guest := h.click(contractGuest, "open:"+id)
	guestMore := h.click(contractGuest, guest.button(t, "more:"+id).Data)
	guestMore.button(t, "people:"+id)
	for _, action := range []string{"manage:", "ttl:", "currency:"} {
		assertUXNoAction(t, guestMore, action+id)
	}

	h.update(id, func(e *domain.Event) error {
		return e.Record(contractOwner, "ux-lock-currency", 1200, "Picnic food", nil)
	})
	dashboard = h.click(contractOwner, "open:"+id)
	more = h.click(contractOwner, dashboard.button(t, "more:"+id).Data)
	locked := h.click(contractOwner, more.button(t, "manage:"+id).Data)
	locked.contains(t, "RUB")
	assertUXNoAction(t, locked, "currency:"+id)
}

// Capture row boundaries without changing how the harness receives replies.
type uxNavWire struct {
	*contractWire
	send func(context.Context, int64, string, [][]telegram.Button) error
	rows [][]telegram.Button
}

func (w *uxNavWire) Send(ctx context.Context, uid int64, text string, rows [][]telegram.Button) error {
	w.rows = rows
	return w.send(ctx, uid, text, rows)
}

func assertUXHomeActions(t *testing.T, reply contractReply) {
	t.Helper()
	reply.labeled(t, "New", "Create", "new", "create")
	reply.labeled(t, "Events", "events")
	reply.labeled(t, "Settings", "settings")
}

func assertUXNoAction(t *testing.T, reply contractReply, data string) {
	t.Helper()
	for _, button := range reply.buttons {
		if button.Data == data {
			t.Errorf("unexpected action %q", data)
		}
	}
}

func assertUXText(t *testing.T, text, pattern, cue string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("reply does not show %s: %q", cue, text)
	}
}
