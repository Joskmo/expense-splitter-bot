package app_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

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
	h.bot = app.New(h.db, wire, &h.scan, contractUsername)
	dashboard := h.click(contractOwner, "open:"+id)
	dashboard.contains(t, "Weekend Picnic", "RUB")
	assertUXText(t, dashboard.text, `(?i)(\b2\b[^\n]*(participants|people|members|seats)|(participants|people|members|seats)[^\n]*\b2\b)`, "two active seats")
	assertUXText(t, dashboard.text, `(?i)(total|spent)[^\n]*\b12\.00\b`, "total spent")
	assertUXText(t, dashboard.text, `(?i)(you (paid|spent)|paid by you|your (payment|contribution)|you['’]ve paid)[^\n]*\b12\.00\b`, "what the viewer paid")
	assertUXText(t, dashboard.text, `(?i)(your (share|portion)|share for you)[^\n]*\b6\.00\b`, "the viewer's share")
	assertUXText(t, dashboard.text, `(?i)(owed|owes you|owe you|to receive|you (receive|get back)|due to you)[^\n]*\b6\.00\b`, "what the viewer is owed")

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
	for _, action := range []string{"balance:", "history:", "people:", "manage:"} {
		dashboard.button(t, action+id)
	}
	dashboard.labeled(t, "Events", "events", "Home", "home", "Menu", "menu")
	for _, action := range []string{"ttl:", "currency:", "manual:"} {
		assertUXNoAction(t, dashboard, action+id)
	}
}

func TestUXEventManagementIsOwnerOnlyAndLocksCurrency(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	owner := h.click(contractOwner, "manage:"+id)
	owner.contains(t, "RUB")
	assertUXText(t, owner.text, `(?i)\b[0-9]+\s*(days?|d)\b`, "link lifetime in days")
	owner.button(t, "ttl:"+id)
	owner.button(t, "currency:"+id)

	const otherUser = contractOwner + 1
	denied := h.click(otherUser, "manage:"+id)
	for _, action := range []string{"ttl:", "currency:"} {
		assertUXNoAction(t, denied, action+id)
	}

	h.update(id, func(e *domain.Event) error {
		return e.Record(contractOwner, "ux-lock-currency", 1200, "Picnic food", nil)
	})
	locked := h.click(contractOwner, "manage:"+id)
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
