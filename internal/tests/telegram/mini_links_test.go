package telegram_test

import (
	"encoding/json"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const miniLinksOrigin = "https://split.example.com"

type miniLinksEnabler interface {
	EnableMini(string) error
}

func miniLinksEnablerFor(t *testing.T, bot any) miniLinksEnabler {
	t.Helper()
	enabler, ok := bot.(miniLinksEnabler)
	if !ok {
		t.Fatal("bot does not implement EnableMini(string) error")
	}
	return enabler
}

func TestMiniLinksRejectHTTP(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	if err := miniLinksEnablerFor(t, h.bot).EnableMini("http://split.example.com"); err == nil {
		t.Fatal("EnableMini accepted an HTTP URL")
	}
	miniLinksAssertDisabled(t, h.click(contractOwner, "open:"+id))
}

func TestMiniLinksEventAndMenu(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	miniLinksEnable(t, h.bot)

	t.Run("event", func(t *testing.T) {
		buttons := miniLinksDecode(t, h.click(contractOwner, "open:"+id))
		miniLinksAssertURL(t, buttons, url.Values{"event": {id}})
		miniLinksAssertRegularButtons(t, buttons)
	})
	t.Run("menu", func(t *testing.T) {
		buttons := miniLinksDecode(t, h.text(contractOwner, "/menu"))
		miniLinksAssertURL(t, buttons, url.Values{})
		miniLinksAssertRegularButtons(t, buttons)
	})
}

func TestMiniLinksReceiptDraft(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	miniLinksEnable(t, h.bot)
	h.scan.items = []domain.Item{{Name: "Jam", Amount: 200, Quantity: 1}}
	h.click(contractOwner, "scan:"+id)
	draft := h.photo("sample")

	save := savedUXButton(t, draft, "Save", true)
	parts := strings.Split(save, ":")
	if len(parts) != 3 || parts[0] != "act" || parts[1] == "" {
		t.Fatalf("Save callback = %q, want act:<nonce>:<index>", save)
	}
	// The exact query permits the opaque draft reference, not any receipt data.
	miniLinksAssertURL(t, miniLinksDecode(t, draft), url.Values{"event": {id}, "draft": {parts[1]}})
}

func TestMiniLinksSavedExpense(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	miniLinksEnable(t, h.bot)
	h.scan.items = []domain.Item{{Name: "Jam", Amount: 200, Quantity: 1}}
	h.click(contractOwner, "scan:"+id)
	draft := h.photo("sample")
	h.click(contractOwner, savedUXButton(t, draft, "Save", true))

	history := h.click(contractOwner, "history:"+id)
	expense := h.click(contractOwner, miniLinksExpenseOneCallback(t, history))
	miniLinksAssertURL(t, miniLinksDecode(t, expense), url.Values{"event": {id}, "expense": {"1"}})
}

func TestMiniLinksAbsentWhenNotEnabled(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	miniLinksAssertDisabled(t, h.click(contractOwner, "open:"+id))
	miniLinksAssertDisabled(t, h.text(contractOwner, "/menu"))

	h.scan.items = []domain.Item{{Name: "Jam", Amount: 200, Quantity: 1}}
	h.click(contractOwner, "scan:"+id)
	draft := h.photo("sample")
	miniLinksAssertDisabled(t, draft)
	h.click(contractOwner, savedUXButton(t, draft, "Save", true))
	history := h.click(contractOwner, "history:"+id)
	miniLinksAssertDisabled(t, h.click(contractOwner, miniLinksExpenseOneCallback(t, history)))
}

func miniLinksEnable(t *testing.T, bot any) {
	t.Helper()
	if err := miniLinksEnablerFor(t, bot).EnableMini(miniLinksOrigin); err != nil {
		t.Fatalf("EnableMini(%q): %v", miniLinksOrigin, err)
	}
}

type miniLinksButton struct {
	Text         string          `json:"text"`
	CallbackData json.RawMessage `json:"callback_data"`
	WebApp       *struct {
		URL string `json:"url"`
	} `json:"web_app"`
}

func miniLinksDecode(t *testing.T, reply contractReply) []miniLinksButton {
	t.Helper()
	wire, err := json.Marshal(reply.buttons)
	if err != nil {
		t.Fatalf("marshal Telegram buttons: %v", err)
	}
	var buttons []miniLinksButton
	if err := json.Unmarshal(wire, &buttons); err != nil {
		t.Fatalf("decode Telegram buttons: %v", err)
	}
	return buttons
}

func miniLinksAssertURL(t *testing.T, buttons []miniLinksButton, wantQuery url.Values) {
	t.Helper()
	wantBase := miniLinksOrigin + "/"
	wantURL := wantBase
	wantHasQuery := len(wantQuery) != 0
	if wantHasQuery {
		wantURL += "?" + wantQuery.Encode()
	}
	found := false
	for _, button := range buttons {
		if button.WebApp == nil {
			continue
		}
		if button.CallbackData != nil {
			t.Errorf("web_app button %q also encodes callback_data: %s", button.Text, button.CallbackData)
		}
		raw := button.WebApp.URL
		base, query, hasQuery := strings.Cut(raw, "?")
		gotQuery, err := url.ParseQuery(query)
		if base != wantBase || hasQuery != wantHasQuery || strings.Contains(raw, "#") ||
			err != nil || !reflect.DeepEqual(gotQuery, wantQuery) {
			t.Errorf("web_app.url = %q, want %s", raw, wantURL)
			continue
		}
		found = true
	}
	if !found {
		t.Fatalf("missing web_app button for %s", wantURL)
	}
}

func miniLinksAssertRegularButtons(t *testing.T, buttons []miniLinksButton) {
	t.Helper()
	for _, button := range buttons {
		var callback string
		if button.WebApp == nil && json.Unmarshal(button.CallbackData, &callback) == nil && callback != "" {
			return
		}
	}
	t.Fatal("no regular callback buttons alongside the web_app button")
}

func miniLinksAssertDisabled(t *testing.T, reply contractReply) {
	t.Helper()
	for _, button := range miniLinksDecode(t, reply) {
		if button.WebApp != nil {
			t.Errorf("button %q exposes web_app.url %q with Mini App disabled", button.Text, button.WebApp.URL)
		}
	}
}

var miniLinksExpenseOne = regexp.MustCompile(`#1\b`)

func miniLinksExpenseOneCallback(t *testing.T, history contractReply) string {
	t.Helper()
	for _, button := range miniLinksDecode(t, history) {
		if !miniLinksExpenseOne.MatchString(button.Text) {
			continue
		}
		var callback string
		if json.Unmarshal(button.CallbackData, &callback) == nil && callback != "" {
			return callback
		}
	}
	t.Fatal("history has no callback button for expense #1")
	return ""
}
