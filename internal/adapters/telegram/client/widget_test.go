package telegram_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

func TestTelegramWidgetContract(t *testing.T) {
	type widgetSender interface {
		Widget(context.Context, int64, string) error
	}

	newClient := func(t *testing.T, check func(*http.Request)) (widgetSender, *atomic.Int32) {
		t.Helper()
		var requests atomic.Int32
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if check != nil {
				check(r)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"ok":true}`)
		}))
		t.Cleanup(s.Close)

		c := telegram.New("fixture", s.URL, s.Client())
		sender, ok := any(c).(widgetSender)
		if !ok {
			t.Fatalf("%T does not implement Widget(context.Context, int64, string) error", c)
		}
		return sender, &requests
	}

	const (
		privateChatID int64 = 4_294_967_301
		html                = `<p>Receipt &amp; total</p>`
	)

	t.Run("sends widget to private user", func(t *testing.T) {
		c, requests := newClient(t, func(r *http.Request) {
			if got := r.URL.Path; got != "/botfixture/sendWidget" {
				t.Errorf("request path = %q, want /botfixture/sendWidget", got)
			}

			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request JSON: %v", err)
				return
			}
			var chatID int64
			if err := json.Unmarshal(body["chat_id"], &chatID); err != nil || chatID != privateChatID {
				t.Errorf("JSON chat_id = %s, want %d", body["chat_id"], privateChatID)
			}
			var gotHTML string
			if err := json.Unmarshal(body["html"], &gotHTML); err != nil || gotHTML != html {
				t.Errorf("JSON html = %s, want %q", body["html"], html)
			}
			if _, present := body["public_data"]; present {
				t.Error("request JSON must omit public_data")
			}
		})

		if err := c.Widget(t.Context(), privateChatID, html); err != nil {
			t.Fatalf("Widget returned an error: %v", err)
		}
		if got := requests.Load(); got != 1 {
			t.Errorf("HTTP requests = %d, want 1", got)
		}
	})

	for _, tc := range []struct {
		name   string
		chatID int64
		html   string
	}{
		{name: "rejects empty HTML", chatID: privateChatID, html: ""},
		{name: "rejects negative chat ID", chatID: -privateChatID, html: html},
		{name: "rejects HTML over 32768 bytes", chatID: privateChatID, html: strings.Repeat("é", 16_384) + "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, requests := newClient(t, nil)
			if err := c.Widget(t.Context(), tc.chatID, tc.html); err == nil {
				t.Error("Widget returned nil, want a validation error")
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("HTTP requests = %d, want 0", got)
			}
		})
	}
}
