package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	widgetEventID      = "widget-fixture-kyoto"
	widgetTitle        = "Kyoto <em>weekend</em> & tea"
	widgetCounterparty = "Мика <i>Сато</i> & друзья"
	widgetViewerID     = int64(4_294_967_301)
	widgetOtherID      = int64(4_294_967_302)
	widgetPayingID     = int64(4_294_967_303)
	widgetExcludedItem = "Excluded souvenir"
)

type widgetDelivery struct {
	uid  int64
	html string
}

type widgetWire struct {
	*contractWire
	widgets []widgetDelivery
	deliver func(context.Context, int64, string) error
}

func (w *widgetWire) Widget(ctx context.Context, uid int64, html string) error {
	w.widgets = append(w.widgets, widgetDelivery{uid, html})
	if w.deliver != nil {
		return w.deliver(ctx, uid, html)
	}
	return nil
}

func newWidgetHarness(t *testing.T, enabled bool) (*contractHarness, *widgetWire) {
	t.Helper()
	h := newContractHarness(t)
	wire := &widgetWire{contractWire: &h.wire}
	h.bot = bot.New(h.db, wire, &h.scan, contractUsername, contractOwner, testAccessStore{})
	if enabled {
		if err := h.bot.EnableMini("https://widget.example.invalid"); err != nil {
			t.Fatal(err)
		}
	}
	return h, wire
}

func seedWidgetEvent(t *testing.T, h *contractHarness, title, counterparty string) string {
	t.Helper()
	e, err := domain.NewEvent(widgetEventID, title, contractOwner, "Owner Creditor")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.SetCurrency(contractOwner, "JPY"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, person := range []struct {
		uid  int64
		name string
	}{
		{widgetViewerID, "Snapshot Viewer"},
		{widgetOtherID, "Unrelated Debtor"},
		{widgetPayingID, counterparty},
	} {
		id, err := e.Add(contractOwner, person.name, 0)
		if err != nil {
			t.Fatal(err)
		}
		token, err := e.Issue(contractOwner, id, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Claim(person.uid, token, now); err != nil {
			t.Fatal(err)
		}
	}
	// Four equal shares of 771 JPY. The owner is owed 1309 JPY, so the
	// unrelated debtor pays the owner and only the last debtor pays the viewer.
	receipt := domain.ExpenseDraft{Amount: 2080, Comment: "Market receipt", Lines: []domain.ReceiptLine{
		{Item: domain.Item{Name: "Lunch", Amount: 2080, Quantity: 1}, Kept: 1},
		{Item: domain.Item{Name: widgetExcludedItem, Amount: 98765, Quantity: 1}, Kept: 0},
	}}
	if err := e.RecordDraft(contractOwner, "widget-receipt-key", receipt, now); err != nil {
		t.Fatal(err)
	}
	if err := e.Record(widgetViewerID, "widget-manual-key", 1004, "Train tickets", nil); err != nil {
		t.Fatal(err)
	}
	pending, err := e.Add(contractOwner, "Pending Invitee", 0)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := e.Issue(contractOwner, pending, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.db.Create(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	return invite
}

func widgetDashboardButton(t *testing.T, h *contractHarness) telegram.Button {
	t.Helper()
	open := h.click(widgetViewerID, "open:"+widgetEventID)
	if open.err != nil {
		t.Fatal(open.err)
	}
	more := h.click(widgetViewerID, open.button(t, "more:"+widgetEventID).Data)
	return more.button(t, "widget:"+widgetEventID)
}

func TestWidgetDashboardDeliversPrivateSnapshot(t *testing.T) {
	h, wire := newWidgetHarness(t, true)
	invite := seedWidgetEvent(t, h, widgetTitle, widgetCounterparty)

	type payload struct {
		ChatID     int64           `json:"chat_id"`
		HTML       string          `json:"html"`
		PublicData json.RawMessage `json:"public_data"`
	}
	requests := make(chan payload, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/botfixture/sendWidget" {
			t.Errorf("unexpected Telegram request: %s %s", r.Method, r.URL.RequestURI())
			http.NotFound(w, r)
			return
		}
		var body payload
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode sendWidget: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case requests <- body:
		default:
			t.Error("received more than one sendWidget request")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(server.Close)
	client := server.Client()
	client.Timeout = 5 * time.Second
	wire.deliver = telegram.New("fixture", server.URL, client).Widget

	button := widgetDashboardButton(t, h)
	if got := len(wire.widgets); got != 0 {
		t.Fatalf("opening the dashboard sent %d widgets before the tap", got)
	}
	sendsBefore := len(h.wire.sent)
	if reply := h.click(widgetViewerID, button.Data); reply.err != nil {
		t.Fatal(reply.err)
	}
	if got := len(h.wire.sent) - sendsBefore; got != 0 {
		t.Errorf("successful widget sent %d extra chat messages", got)
	}
	if len(wire.widgets) != 1 || wire.widgets[0].uid != widgetViewerID {
		t.Fatalf("Widget should be called once for viewer %d; got %d calls", widgetViewerID, len(wire.widgets))
	}
	var got payload
	select {
	case got = <-requests:
	default:
		t.Fatal("Telegram did not receive sendWidget")
	}
	if got.ChatID != widgetViewerID || got.HTML != wire.widgets[0].html || got.PublicData != nil {
		t.Errorf("wrong sendWidget payload: chat_id=%d, HTML preserved=%t, public_data present=%t",
			got.ChatID, got.HTML == wire.widgets[0].html, got.PublicData != nil)
	}
	for _, value := range []string{widgetTitle, widgetCounterparty} {
		if strings.Contains(got.HTML, value) || !strings.Contains(got.HTML, html.EscapeString(value)) {
			t.Errorf("HTML did not escape %q", value)
		}
	}

	// Assert rendered copy and values together, independently of the HTML tags used.
	tags := regexp.MustCompile(`<[^>]+>`)
	text := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(got.HTML, " "))), " ")
	for _, want := range []string{
		"Balance +233 JPY", "Total spent: 3084 JPY", "You paid 1004 JPY", "Your share 771 JPY",
		"Receive from " + widgetCounterparty + " 233 JPY",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("snapshot does not show %q", want)
		}
	}
	if strings.Count(text, "Receive from") != 1 || strings.Contains(text, "Pay to") {
		t.Error("snapshot did not show exactly the viewer's one incoming transfer")
	}
	unescaped := html.UnescapeString(got.HTML)
	for _, unwanted := range []string{
		"Owner Creditor", "Unrelated Debtor", "Pending Invitee", widgetExcludedItem, "98765", "RUB",
		"t.me/", "start=", "widget.example.invalid", invite, widgetEventID, "widget-receipt-key",
		strconv.FormatInt(widgetViewerID, 10), strconv.FormatInt(widgetOtherID, 10), strconv.FormatInt(widgetPayingID, 10),
	} {
		if strings.Contains(unescaped, unwanted) {
			t.Errorf("snapshot exposes %q", unwanted)
		}
	}
}

func TestWidgetDashboardFallsBackToChatOnSendError(t *testing.T) {
	h, wire := newWidgetHarness(t, true)
	seedWidgetEvent(t, h, widgetTitle, widgetCounterparty)
	wire.deliver = func(context.Context, int64, string) error {
		return errors.New("fixture sendWidget error")
	}
	button := widgetDashboardButton(t, h)
	sendsBefore := len(h.wire.sent)
	reply := h.click(widgetViewerID, button.Data)
	if len(wire.widgets) != 1 || wire.widgets[0].uid != widgetViewerID {
		t.Fatalf("expected one attempted widget delivery to %d; got %d calls", widgetViewerID, len(wire.widgets))
	}
	assertWidgetChatOverview(t, h, reply, sendsBefore)
}

func TestWidgetDashboardDeniesReplayedCallbackAfterRemoval(t *testing.T) {
	h, wire := newWidgetHarness(t, true)
	seedWidgetEvent(t, h, widgetTitle, widgetCounterparty)
	button := widgetDashboardButton(t, h)
	h.update(widgetEventID, func(e *domain.Event) error {
		viewer, _ := e.MemberFor(widgetViewerID)
		return e.Kick(contractOwner, viewer.ID)
	})
	reply := h.click(widgetViewerID, button.Data)
	if reply.err != nil {
		t.Fatal(reply.err)
	}
	if len(wire.widgets) != 0 {
		t.Fatal("removed member received a widget")
	}
	reply.contains(t, "This event or action is unavailable to you.")
	if strings.Contains(reply.text, widgetTitle) || strings.Contains(reply.text, "JPY") {
		t.Fatal("denial exposed event data in normal chat")
	}
}

func TestWidgetDashboardDisabled(t *testing.T) {
	h, wire := newWidgetHarness(t, false)
	seedWidgetEvent(t, h, widgetTitle, widgetCounterparty)
	open := h.click(widgetViewerID, "open:"+widgetEventID)
	assertWidgetChatOverview(t, h, open, 0)
	more := h.click(widgetViewerID, open.button(t, "more:"+widgetEventID).Data)
	more.button(t, "people:"+widgetEventID)
	for _, reply := range []contractReply{open, more} {
		for _, button := range reply.buttons {
			if strings.HasPrefix(button.Data, "widget:") {
				t.Fatalf("disabled event menu offered a widget button: %+v", button)
			}
		}
	}

	// A stale keyboard can still send the callback after the feature is disabled.
	sendsBefore := len(h.wire.sent)
	reply := h.click(widgetViewerID, "widget:"+widgetEventID)
	if len(wire.widgets) != 0 {
		t.Fatal("disabled bot sent a widget")
	}
	assertWidgetChatOverview(t, h, reply, sendsBefore)
}

func assertWidgetChatOverview(t *testing.T, h *contractHarness, reply contractReply, sendsBefore int) {
	t.Helper()
	if reply.err != nil {
		t.Fatal(reply.err)
	}
	if sent := h.wire.sent[sendsBefore:]; len(sent) != 1 || sent[0].uid != widgetViewerID {
		t.Fatalf("expected one normal chat message to %d; got %d sends", widgetViewerID, len(sent))
	}
	reply.contains(t, widgetTitle, "You are owed 233 JPY", "Total spent: 3084 JPY", "You paid: 1004 JPY", "Your share: 771 JPY")
	reply.button(t, "balance:"+widgetEventID)
	reply.button(t, "history:"+widgetEventID)
}
