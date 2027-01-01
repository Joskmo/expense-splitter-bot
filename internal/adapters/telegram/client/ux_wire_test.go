package telegram_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

const uxWireToken = "123456:fake-ux-wire-token"

func TestUpdatesEditableCallbackMessageID(t *testing.T) {
	const ownChat = `"chat":{"id":42,"type":"private","first_name":"Alex"}`
	const fromBot = `"from":{"id":123456,"is_bot":true,"first_name":"Expense","username":"expense_bot"}`
	const message = `"message_id":720,` + ownChat + `,"date":1700000000,` + fromBot
	cases := []struct {
		name     string
		origin   string
		accepted bool
		wantID   int64
	}{
		{"private text screen", `"message":{` + message + `,"text":"Balance"}`, true, 720},
		{"personal invite", `"message":{` + message + `,"text":"Join: https://t.me/expense_bot?start=event42"}`, true, 0},
		{"caption is not text", `"message":{` + message + `,"caption":"Receipt","photo":[{"file_id":"photo","file_unique_id":"unique","width":20,"height":20}]}`, true, 0},
		{"inaccessible message", `"message":{"message_id":720,` + ownChat + `,"date":0}`, true, 0},
		{"someone else's private chat", `"message":{"message_id":720,"chat":{"id":43,"type":"private","first_name":"Sam"},"date":1700000000,` + fromBot + `,"text":"Balance"}`, false, 0},
		{"group callback", `"message":{"message_id":720,"chat":{"id":-43,"type":"group","title":"Trip"},"date":1700000000,` + fromBot + `,"text":"Balance"}`, false, 0},
		{"inline callback without a private chat", `"inline_message_id":"inline720"`, false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newUXWireClient(t, "getUpdates", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":501,"callback_query":{"id":"cb501","from":{"id":42,"is_bot":false,"first_name":"Alex"},"chat_instance":"1001","data":"balance",%s}}]}`, tc.origin)
			})
			updates, err := c.Updates(context.Background(), 500)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.accepted {
				if len(updates) != 1 {
					t.Fatalf("unauthorized callback produced %d updates, want one", len(updates))
				}
				if got, want := updates[0], (telegram.Update{ID: 501}); got != want {
					t.Errorf("unauthorized callback update = %+v, want ID-only marker %+v", got, want)
				}
				return
			}
			if len(updates) != 1 {
				t.Fatalf("got %d updates, want one", len(updates))
			}
			if got := updates[0].MessageID; got != tc.wantID {
				t.Errorf("MessageID = %d, want %d", got, tc.wantID)
			}
		})
	}
}

func TestEditWireKeyboardAndTelegramErrors(t *testing.T) {
	const text = "<Balance> & *amount*\nОстаток"
	const bodyMarker = "private-wire-response"
	cases := []struct {
		name        string
		rows        [][]telegram.Button
		status      int
		description string
		wantErr     bool
	}{
		{"preserves callback data", [][]telegram.Button{{{Text: "Назад", Data: "back:42"}}}, http.StatusOK, "", false},
		{"clears keyboard on unchanged message", nil, http.StatusBadRequest, "Bad Request: message is not modified: specified new message content and reply markup are exactly the same", false},
		{"redacts other Telegram errors", nil, http.StatusBadRequest, "Bad Request: message can't be edited: " + bodyMarker + " " + uxWireToken + " " + text, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newUXWireClient(t, "editMessageText", func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				p := readUXWireMessage(t, r)
				if p.ChatID != 42 || p.MessageID != 720 || p.Text != text || p.ParseMode != "" {
					t.Error("edit must target the original message with the exact plain text")
				}
				keyboard := readUXWireKeyboard(t, p.ReplyMarkup)
				if len(keyboard) != len(tc.rows) {
					t.Errorf("keyboard has %d rows, want %d", len(keyboard), len(tc.rows))
				} else if len(tc.rows) != 0 && (len(keyboard[0]) != 1 || keyboard[0][0].Text != "Назад" || keyboard[0][0].Data != "back:42") {
					t.Error("edit changed the callback button label or data")
				}
				if tc.status != http.StatusOK {
					w.WriteHeader(tc.status)
					_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": tc.status, "description": tc.description})
					return
				}
				writeUXWireMessageResult(w, 720, text)
			})
			err := c.Edit(context.Background(), 42, 720, text, tc.rows)
			if (err != nil) != tc.wantErr {
				t.Errorf("Edit error present = %t, want %t", err != nil, tc.wantErr)
			}
			if err != nil {
				for _, private := range []string{bodyMarker, uxWireToken, "<Balance>", "Остаток"} {
					if strings.Contains(err.Error(), private) {
						t.Error("Edit exposed a Telegram response, credential, or chat text")
					}
				}
			}
			if got := calls.Load(); got != 1 {
				t.Errorf("got %d edit requests, want one", got)
			}
		})
	}
}

func TestEditUTF16Limit(t *testing.T) {
	atLimit := strings.Repeat("🙂", 2000)
	var calls atomic.Int32
	c := newUXWireClient(t, "editMessageText", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if p := readUXWireMessage(t, r); p.Text != atLimit {
			t.Error("edit truncated the boundary text or sent over-limit text")
		}
		writeUXWireMessageResult(w, 720, atLimit)
	})
	if err := c.Edit(context.Background(), 42, 720, atLimit, nil); err != nil {
		t.Error("Edit rejected 4000 UTF-16 units")
	}
	if err := c.Edit(context.Background(), 42, 720, atLimit+"x", nil); err == nil {
		t.Error("Edit accepted 4001 UTF-16 units")
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("got %d HTTP requests, want only the one at the boundary", got)
	}
}

func TestProgressReturnsIDFromSingleMessageWithoutKeyboard(t *testing.T) {
	const text = "Сканирую чек…"
	const messageID int64 = 870321
	var calls atomic.Int32
	c := newUXWireClient(t, "sendMessage", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		p := readUXWireMessage(t, r)
		if p.ChatID != 42 || p.Text != text || p.ParseMode != "" {
			t.Error("progress must send the exact plain text to the private chat")
		}
		if len(p.ReplyMarkup) != 0 && string(p.ReplyMarkup) != "null" && len(readUXWireKeyboard(t, p.ReplyMarkup)) != 0 {
			t.Error("progress sent an inline keyboard")
		}
		writeUXWireMessageResult(w, messageID, text)
	})
	id, err := c.Progress(context.Background(), 42, text)
	if err != nil {
		t.Fatal(err)
	}
	if id != messageID {
		t.Errorf("Progress message ID = %d, want %d", id, messageID)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("got %d send requests, want one", got)
	}
}

func newUXWireClient(t *testing.T, method string, handler http.HandlerFunc) *telegram.Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot"+uxWireToken+"/"+method {
			t.Errorf("request did not target Telegram method %s", method)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(s.Close)
	return telegram.New(uxWireToken, s.URL, s.Client())
}

type uxWireMessage struct {
	ChatID      int64           `json:"chat_id"`
	MessageID   int64           `json:"message_id"`
	Text        string          `json:"text"`
	ParseMode   string          `json:"parse_mode"`
	ReplyMarkup json.RawMessage `json:"reply_markup"`
}

func readUXWireMessage(t *testing.T, r *http.Request) uxWireMessage {
	t.Helper()
	var p uxWireMessage
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error("invalid Telegram message JSON")
		}
		return p
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error("invalid Telegram multipart request")
		}
	} else if err := r.ParseForm(); err != nil {
		t.Error("invalid Telegram form request")
	}
	p.ChatID, _ = strconv.ParseInt(r.Form.Get("chat_id"), 10, 64)
	p.MessageID, _ = strconv.ParseInt(r.Form.Get("message_id"), 10, 64)
	p.Text = r.Form.Get("text")
	p.ParseMode = r.Form.Get("parse_mode")
	p.ReplyMarkup = json.RawMessage(r.Form.Get("reply_markup"))
	return p
}

type uxWireButton struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

func readUXWireKeyboard(t *testing.T, raw json.RawMessage) [][]uxWireButton {
	t.Helper()
	var markup struct {
		Rows [][]uxWireButton `json:"inline_keyboard"`
	}
	if err := json.Unmarshal(raw, &markup); err != nil || markup.Rows == nil {
		t.Error("expected explicit inline_keyboard array, including [] when clearing")
	}
	return markup.Rows
}

func writeUXWireMessageResult(w http.ResponseWriter, id int64, text string) {
	encoded, _ := json.Marshal(text)
	_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d,"chat":{"id":42,"type":"private","first_name":"Alex"},"date":1700000000,"text":%s}}`, id, encoded)
}
