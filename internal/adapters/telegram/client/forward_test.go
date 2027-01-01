package telegram_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

const (
	forwardFixtureUpdateID = 391
	forwardFixtureActorID  = 214
	forwardFixturePrivate  = `"chat":{"type":"private","id":214},"from":{"id":214,"first_name":"Actor","username":"actor"}`
	forwardFixtureOrigin   = `"forward_origin":{"type":"user","date":1700000000,"sender_user":{"id":5350000012,"first_name":" Ada","last_name":"Lovelace ","username":"ada_dev","is_bot":false}}`
	forwardFixtureShared   = `"users_shared":{"request_id":-37,"users":[{"user_id":5350000013,"first_name":" Grace","last_name":"Hopper ","username":"grace_dev"}]}`
)

func fetchForwardFixture(t *testing.T, updateFields string) telegram.Update {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getUpdates") {
			t.Errorf("unexpected Telegram endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":%d,%s}]}`, forwardFixtureUpdateID, updateFields)
	}))
	t.Cleanup(srv.Close)

	updates, err := telegram.New("fixture", srv.URL, srv.Client()).Updates(t.Context(), 0)
	if err != nil {
		t.Fatalf("Updates: %v", err)
	}
	if len(updates) != 1 {
		t.Fatalf("Updates returned %d results, want 1", len(updates))
	}
	got := updates[0]
	if got.ID != forwardFixtureUpdateID {
		t.Errorf("update ID = %v, want %d", got.ID, forwardFixtureUpdateID)
	}
	return got
}

func fetchForwardFixturePrivate(t *testing.T, messageFields string) telegram.Update {
	t.Helper()
	got := fetchForwardFixture(t, `"message":{"message_id":6,`+forwardFixturePrivate+`,`+messageFields+`}`)
	if got.UserID != forwardFixtureActorID {
		t.Errorf("routing user ID = %v, want forwarding actor %d", got.UserID, forwardFixtureActorID)
	}
	return got
}

func TestForwardFixtureUserOriginPreservesRouting(t *testing.T) {
	for _, tc := range []struct {
		name, fields, wantText, wantPhoto string
	}{
		{name: "origin only"},
		{name: "sticker without text", fields: `"sticker":{"file_id":"sticker"}`},
		{name: "command body", fields: `"text":"/start"`, wantText: "/start"},
		{name: "photo", fields: `"photo":[{"file_id":"receipt","file_unique_id":"unique","width":100,"height":100}]`, wantPhoto: "receipt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := forwardFixtureOrigin
			if tc.fields != "" {
				fields += `,` + tc.fields
			}
			got := fetchForwardFixturePrivate(t, fields)
			want := telegram.Forward{Kind: "user", ID: 5350000012, Name: "Ada Lovelace", Username: "ada_dev"}
			if got.Forward == nil || *got.Forward != want {
				t.Errorf("Forward = %+v, want %+v", got.Forward, want)
			}
			if got.Text != tc.wantText || got.PhotoID != tc.wantPhoto || got.Shared != nil {
				t.Errorf("routing payload: Text=%q PhotoID=%q Shared=%+v", got.Text, got.PhotoID, got.Shared)
			}
		})
	}
}

func TestForwardFixturePreservesBotFlag(t *testing.T) {
	got := fetchForwardFixturePrivate(t, `"voice":{"file_id":"voice"},"forward_origin":{"type":"user","date":1700000000,"sender_user":{"id":622,"first_name":"Helper","is_bot":true}}`)
	want := telegram.Forward{Kind: "user", ID: 622, Name: "Helper", Bot: true}
	if got.Forward == nil || *got.Forward != want {
		t.Errorf("Forward = %+v, want %+v", got.Forward, want)
	}
}

func TestForwardFixtureBlocksUnusableOrigins(t *testing.T) {
	for _, tc := range []struct {
		name, fields, text string
	}{
		{"hidden user", `"forward_origin":{"type":"hidden_user","date":1700000000,"sender_user_name":"Private Person"}`, "123456"},
		{"chat", `"forward_origin":{"type":"chat","date":1700000000,"sender_chat":{"type":"supergroup","id":551,"title":"Not a user"},"author_signature":"Signed Name"}`, "/start"},
		{"channel", `"forward_origin":{"type":"channel","date":1700000000,"chat":{"type":"channel","id":552,"title":"Not a user"},"message_id":9}`, "123456"},
		{"unknown type", `"forward_origin":{"type":"new_type","sender_user":{"id":553,"first_name":"Not the target"}}`, "/start"},
		{"missing origin type", `"forward_origin":{"sender_user":{"id":553,"first_name":"Not the target"}}`, "123456"},
		{"user missing sender", `"forward_origin":{"type":"user"},"forward_from":{"id":554,"first_name":"Legacy"}`, "/start"},
		{"user missing ID", `"forward_origin":{"type":"user","sender_user":{"first_name":"Name without ID"}}`, "123456"},
		{"invalid ID type", `"forward_origin":{"type":"user","sender_user":{"id":"555","first_name":"Invalid ID"}}`, "123456"},
		{"invalid origin shape", `"forward_origin":"user"`, "/start"},
		{"legacy only", `"forward_from":{"id":556,"first_name":"Legacy"}`, "123456"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fetchForwardFixturePrivate(t, fmt.Sprintf(`"text":%q,%s`, tc.text, tc.fields))
			if got.Forward == nil || got.Forward.ID > 0 || got.Forward.Name != "" || got.Forward.Username != "" {
				t.Errorf("Forward = %+v, want a blocked marker without a target or target metadata", got.Forward)
			}
			if got.Text != tc.text || got.Shared != nil {
				t.Errorf("routing payload: Text=%q Shared=%+v", got.Text, got.Shared)
			}
		})
	}
}

func TestForwardFixtureDoesNotUseOtherMessageActors(t *testing.T) {
	got := fetchForwardFixturePrivate(t, `"text":"123456","sender_chat":{"type":"channel","id":551,"title":"Sender Chat"},"author_signature":"Signed Name","reply_to_message":{"message_id":3,`+forwardFixturePrivate+`,`+forwardFixtureOrigin+`}`)
	if got.Forward != nil || got.Shared != nil || got.Text != "123456" {
		t.Errorf("ordinary message: Text=%q Forward=%+v Shared=%+v", got.Text, got.Forward, got.Shared)
	}
}

func TestForwardFixtureIgnoresOtherDestinations(t *testing.T) {
	for _, tc := range []struct {
		name, updateFields string
	}{
		{"group", `"message":{"message_id":6,"chat":{"type":"group","id":-215},"from":{"id":214},` + forwardFixtureOrigin + `}`},
		{"supergroup", `"message":{"message_id":6,"chat":{"type":"supergroup","id":-100215},"from":{"id":214},` + forwardFixtureShared + `}`},
		{"channel", `"channel_post":{"message_id":6,"chat":{"type":"channel","id":-100216},` + forwardFixtureOrigin + `}`},
		{"non-private matching IDs", `"message":{"message_id":6,"chat":{"type":"group","id":214},"from":{"id":214},` + forwardFixtureOrigin + `}`},
		{"private mismatch", `"message":{"message_id":6,"chat":{"type":"private","id":215},"from":{"id":214},` + forwardFixtureOrigin + `,` + forwardFixtureShared + `}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fetchForwardFixture(t, tc.updateFields)
			if got.UserID != 0 || got.Forward != nil || got.Shared != nil {
				t.Errorf("ignored destination: UserID=%v Forward=%+v Shared=%+v", got.UserID, got.Forward, got.Shared)
			}
		})
	}
}

func TestForwardFixtureReadsSharedUserWithoutText(t *testing.T) {
	got := fetchForwardFixturePrivate(t, forwardFixtureShared)
	want := telegram.SharedUser{RequestID: -37, ID: 5350000013, Name: "Grace Hopper", Username: "grace_dev"}
	if got.Shared == nil || *got.Shared != want || got.Forward != nil || got.Text != "" {
		t.Errorf("Shared=%+v Forward=%+v Text=%q, want Shared=%+v only", got.Shared, got.Forward, got.Text, want)
	}
}

func TestForwardFixtureSharedRequiresExactlyOneUser(t *testing.T) {
	for _, tc := range []struct {
		name, users string
	}{
		{"missing users", ""},
		{"empty users", `,"users":[]`},
		{"multiple users", `,"users":[{"user_id":617},{"user_id":618}]`},
		{"missing user ID", `,"users":[{"first_name":"Name only"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fetchForwardFixturePrivate(t, `"users_shared":{"request_id":-37`+tc.users+`}`)
			if got.Shared == nil || got.Shared.RequestID != -37 || got.Shared.ID > 0 || got.Forward != nil {
				t.Errorf("Shared=%+v Forward=%+v, want shared request -37 without a usable user ID", got.Shared, got.Forward)
			}
		})
	}
}

func TestForwardFixtureTakesPrecedenceOverShared(t *testing.T) {
	for _, tc := range []struct {
		name, origin string
		wantID       int64
	}{
		{"user origin", forwardFixtureOrigin, 5350000012},
		{"blocked origin", `"forward_origin":{"type":"hidden_user","date":1700000000,"sender_user_name":"Private Person"}`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fetchForwardFixturePrivate(t, tc.origin+`,`+forwardFixtureShared)
			if got.Forward == nil || (tc.wantID > 0 && got.Forward.ID != tc.wantID) || (tc.wantID == 0 && got.Forward.ID > 0) || got.Shared != nil {
				t.Errorf("Forward=%+v Shared=%+v, want only the forward (target %d)", got.Forward, got.Shared, tc.wantID)
			}
		})
	}
}

type forwardFixtureRequestUsers struct {
	RequestID       int32 `json:"request_id"`
	UserIsBot       *bool `json:"user_is_bot"`
	MaxQuantity     int   `json:"max_quantity"`
	RequestName     bool  `json:"request_name"`
	RequestUsername bool  `json:"request_username"`
}

type forwardFixtureSendMessage struct {
	ChatID      int64           `json:"chat_id"`
	Text        string          `json:"text"`
	Photo       json.RawMessage `json:"photo"`
	ReplyMarkup struct {
		OneTimeKeyboard bool            `json:"one_time_keyboard"`
		ResizeKeyboard  bool            `json:"resize_keyboard"`
		RemoveKeyboard  bool            `json:"remove_keyboard"`
		InlineKeyboard  json.RawMessage `json:"inline_keyboard"`
		Keyboard        [][]struct {
			Text         string                      `json:"text"`
			RequestUsers *forwardFixtureRequestUsers `json:"request_users"`
		} `json:"keyboard"`
	} `json:"reply_markup"`
}

func makeForwardFixtureSender(t *testing.T, check func(forwardFixtureSendMessage)) *telegram.Client {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if check == nil {
			t.Errorf("invalid picker input made an HTTP request to %s", r.URL.Path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/sendMessage") {
			t.Errorf("unexpected Telegram endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var req forwardFixtureSendMessage
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("invalid sendMessage JSON: %v", err)
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		check(req)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":7}}`)
	}))
	t.Cleanup(func() {
		srv.Close()
		want := int32(0)
		if check != nil {
			want = 1
		}
		if got := calls.Load(); got != want {
			t.Errorf("Telegram request count = %d, want %d", got, want)
		}
	})
	return telegram.New("fixture", srv.URL, srv.Client())
}

func TestForwardFixturePickUserSendsReplyKeyboard(t *testing.T) {
	const (
		uid       = 5350000014
		requestID = -37
		prompt    = "Choose an account"
		label     = "Choose user"
	)
	client := makeForwardFixtureSender(t, func(req forwardFixtureSendMessage) {
		markup := req.ReplyMarkup
		if req.ChatID != uid || req.Text != prompt || len(req.Photo) != 0 {
			t.Errorf("sendMessage: chat_id=%d text=%q photo=%s", req.ChatID, req.Text, req.Photo)
		}
		if !markup.OneTimeKeyboard || !markup.ResizeKeyboard || markup.RemoveKeyboard || len(markup.InlineKeyboard) != 0 {
			t.Errorf("incorrect picker reply_markup: %+v", markup)
		}
		if len(markup.Keyboard) != 1 || len(markup.Keyboard[0]) != 1 {
			t.Errorf("keyboard = %+v, want one row with one button", markup.Keyboard)
			return
		}
		button := markup.Keyboard[0][0]
		if button.Text != label {
			t.Errorf("button text = %q, want %q", button.Text, label)
		}
		chooser := button.RequestUsers
		if chooser == nil || chooser.RequestID != requestID || chooser.UserIsBot == nil || *chooser.UserIsBot || chooser.MaxQuantity != 1 || !chooser.RequestName || !chooser.RequestUsername {
			t.Errorf("request_users = %+v, want request %d, one non-bot with name and username", chooser, requestID)
		}
	})
	if err := client.PickUser(t.Context(), uid, requestID, prompt, label); err != nil {
		t.Fatalf("PickUser: %v", err)
	}
}

func TestForwardFixtureRemovePickerSendsRemoveKeyboard(t *testing.T) {
	const text = "Selection canceled"
	client := makeForwardFixtureSender(t, func(req forwardFixtureSendMessage) {
		markup := req.ReplyMarkup
		if req.ChatID != forwardFixtureActorID || req.Text != text || len(req.Photo) != 0 {
			t.Errorf("sendMessage: chat_id=%d text=%q photo=%s", req.ChatID, req.Text, req.Photo)
		}
		if !markup.RemoveKeyboard || len(markup.Keyboard) != 0 || len(markup.InlineKeyboard) != 0 {
			t.Errorf("incorrect remove-picker reply_markup: %+v", markup)
		}
	})
	if err := client.RemovePicker(t.Context(), forwardFixtureActorID, text); err != nil {
		t.Fatalf("RemovePicker: %v", err)
	}
}

func TestForwardFixturePickerRejectsInvalidIDsWithoutHTTP(t *testing.T) {
	client := makeForwardFixtureSender(t, nil)
	for _, uid := range []int64{0, -1} {
		if err := client.PickUser(t.Context(), uid, 37, "Choose an account", "Choose user"); err == nil {
			t.Errorf("PickUser with uid %d returned no error", uid)
		}
		if err := client.RemovePicker(t.Context(), uid, "Canceled"); err == nil {
			t.Errorf("RemovePicker with uid %d returned no error", uid)
		}
	}
	if err := client.PickUser(t.Context(), forwardFixtureActorID, 0, "Choose an account", "Choose user"); err == nil {
		t.Error("PickUser with zero request ID returned no error")
	}
}
