package telegram_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

const (
	keyboardFixtureToken         = "fixture"
	keyboardFixtureChat    int64 = 12345678901
	keyboardFixtureFirstID int64 = 8417
)

type keyboardFixtureCall struct {
	method   string
	endpoint string
	payload  map[string]json.RawMessage
}

func newKeyboardFixture(t *testing.T) (*telegram.Client, func() []keyboardFixtureCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []keyboardFixtureCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := keyboardFixtureCall{method: r.Method, endpoint: path.Base(r.URL.Path)}
		if err := json.NewDecoder(r.Body).Decode(&call.payload); err != nil {
			t.Errorf("decode %s request: %v", call.endpoint, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		id := keyboardFixtureFirstID + int64(len(calls))
		calls = append(calls, call)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch call.endpoint {
		case "sendMessage":
			fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, id)
		case "editMessageReplyMarkup":
			io.WriteString(w, `{"ok":true,"result":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return telegram.New(keyboardFixtureToken, srv.URL, srv.Client()), func() []keyboardFixtureCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]keyboardFixtureCall(nil), calls...)
	}
}

func decodeKeyboardFixtureField(t *testing.T, payload map[string]json.RawMessage, field string, dst any) {
	t.Helper()
	raw, ok := payload[field]
	if !ok {
		t.Fatalf("missing %q in request", field)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("decode %q: %v", field, err)
	}
}

func TestSendScreenReturnsTelegramMessageID(t *testing.T) {
	client, requests := newKeyboardFixture(t)
	id, err := client.SendScreen(context.Background(), keyboardFixtureChat, "Hello", nil)
	if err != nil {
		t.Fatalf("SendScreen: %v", err)
	}
	if id != keyboardFixtureFirstID {
		t.Errorf("message ID = %d, want %d from Telegram", id, keyboardFixtureFirstID)
	}
	calls := requests()
	if len(calls) != 1 || calls[0].method != http.MethodPost || calls[0].endpoint != "sendMessage" {
		t.Errorf("requests = %+v, want one POST sendMessage", calls)
	}
}

func TestSendScreenChunksAndAttachesKeyboardOnlyToLastMessage(t *testing.T) {
	client, requests := newKeyboardFixture(t)
	text := strings.Repeat("abcde", 1000)
	const buttons = `[[{"text":"Continue","callback_data":"continue"}]]`
	var rows [][]telegram.Button
	if err := json.Unmarshal([]byte(buttons), &rows); err != nil {
		t.Fatalf("decode fixture buttons: %v", err)
	}
	id, err := client.SendScreen(context.Background(), keyboardFixtureChat, text, rows)
	if err != nil {
		t.Fatalf("SendScreen: %v", err)
	}
	calls := requests()
	if len(calls) < 2 {
		t.Fatalf("requests = %d, want multiple chunks", len(calls))
	}
	if want := keyboardFixtureFirstID + int64(len(calls)-1); id != want {
		t.Errorf("message ID = %d, want last Telegram message ID %d", id, want)
	}

	var joined strings.Builder
	for i, call := range calls {
		if call.method != http.MethodPost || call.endpoint != "sendMessage" {
			t.Fatalf("chunk %d: request = %s %s, want POST sendMessage", i, call.method, call.endpoint)
		}
		var chatID int64
		decodeKeyboardFixtureField(t, call.payload, "chat_id", &chatID)
		if chatID != keyboardFixtureChat {
			t.Errorf("chunk %d: chat_id = %d, want %d", i, chatID, keyboardFixtureChat)
		}
		var chunk string
		decodeKeyboardFixtureField(t, call.payload, "text", &chunk)
		if len(chunk) == 0 || len(chunk) > 4096 {
			t.Errorf("chunk %d: text length = %d, want 1–4096 ASCII bytes", i, len(chunk))
		}
		joined.WriteString(chunk)
		if i < len(calls)-1 {
			if _, present := call.payload["reply_markup"]; present {
				t.Errorf("chunk %d: unexpected reply_markup before final chunk", i)
			}
			continue
		}
		var markup struct {
			InlineKeyboard [][]map[string]string `json:"inline_keyboard"`
		}
		decodeKeyboardFixtureField(t, call.payload, "reply_markup", &markup)
		want := [][]map[string]string{{{"text": "Continue", "callback_data": "continue"}}}
		if !reflect.DeepEqual(markup.InlineKeyboard, want) {
			t.Errorf("last chunk inline_keyboard = %v, want %v", markup.InlineKeyboard, want)
		}
	}
	if joined.String() != text {
		t.Error("joining chunk text did not reproduce the original text")
	}
}

func TestClearKeyboardOnlyEditsReplyMarkup(t *testing.T) {
	client, requests := newKeyboardFixture(t)
	const messageID int64 = 4713
	if err := client.ClearKeyboard(context.Background(), keyboardFixtureChat, messageID); err != nil {
		t.Fatalf("ClearKeyboard: %v", err)
	}
	calls := requests()
	if len(calls) != 1 || calls[0].method != http.MethodPost || calls[0].endpoint != "editMessageReplyMarkup" {
		t.Fatalf("requests = %+v, want only one POST editMessageReplyMarkup", calls)
	}
	payload := calls[0].payload
	if len(payload) != 3 {
		t.Fatalf("clear payload = %v, want only chat_id, message_id and reply_markup", payload)
	}
	var chatID, gotMessageID int64
	decodeKeyboardFixtureField(t, payload, "chat_id", &chatID)
	decodeKeyboardFixtureField(t, payload, "message_id", &gotMessageID)
	if chatID != keyboardFixtureChat || gotMessageID != messageID {
		t.Errorf("clear target = (%d, %d), want (%d, %d)", chatID, gotMessageID, keyboardFixtureChat, messageID)
	}
	var markup map[string]json.RawMessage
	decodeKeyboardFixtureField(t, payload, "reply_markup", &markup)
	if len(markup) != 1 {
		t.Fatalf("reply_markup = %v, want only inline_keyboard", markup)
	}
	var keyboard []json.RawMessage
	decodeKeyboardFixtureField(t, markup, "inline_keyboard", &keyboard)
	if keyboard == nil || len(keyboard) != 0 {
		t.Errorf("inline_keyboard = %s, want an empty array []", markup["inline_keyboard"])
	}
}

func TestKeyboardMethodsRedactTokenFromErrors(t *testing.T) {
	methods := []struct {
		name string
		call func(*telegram.Client) error
	}{
		{"SendScreen", func(client *telegram.Client) error {
			_, err := client.SendScreen(context.Background(), keyboardFixtureChat, "Hello", nil)
			return err
		}},
		{"ClearKeyboard", func(client *telegram.Client) error {
			return client.ClearKeyboard(context.Background(), keyboardFixtureChat, keyboardFixtureFirstID)
		}},
	}
	failures := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"transport", func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}},
		{"http_status", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"ok":false,"error_code":400,"description":%q}`, r.URL.String()+"/bot"+keyboardFixtureToken)
		}},
		{"telegram_rejection", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"ok":false,"error_code":400,"description":%q}`, r.URL.String()+"/bot"+keyboardFixtureToken)
		}},
	}
	for _, method := range methods {
		for _, failure := range failures {
			t.Run(method.name+"/"+failure.name, func(t *testing.T) {
				srv := httptest.NewServer(failure.handler)
				defer srv.Close()
				client := telegram.New(keyboardFixtureToken, srv.URL, srv.Client())
				err := method.call(client)
				if err == nil {
					t.Fatal("expected an error")
				}
				if strings.Contains(err.Error(), keyboardFixtureToken) {
					t.Error("error exposes the bot token")
				}
			})
		}
	}
}
