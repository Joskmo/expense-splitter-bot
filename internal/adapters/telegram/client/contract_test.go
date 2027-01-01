package telegram_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

const contractToken = "123456:contract-token-canary"

func contractServer(t *testing.T, handler http.HandlerFunc) (*telegram.Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return telegram.New(contractToken, srv.URL, srv.Client()), srv
}

func contractEndpoint(t *testing.T, method string, handler http.HandlerFunc) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if want := "/bot" + contractToken + "/" + method; r.URL.Path != want {
			t.Errorf("request path = %q, want %q", r.URL.Path, want)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}
}

type contractParams map[string]json.RawMessage

func contractRequest(t *testing.T, r *http.Request) contractParams {
	t.Helper()
	p := make(contractParams)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("decode request: %v", err)
		}
		return p
	}
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		err = r.ParseMultipartForm(1 << 20)
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		t.Errorf("parse request: %v", err)
	}
	for key := range r.Form {
		p[key], _ = json.Marshal(r.Form.Get(key))
	}
	return p
}

func (p contractParams) text(key string) string {
	var s string
	if json.Unmarshal(p[key], &s) == nil {
		return s
	}
	return string(p[key])
}

func (p contractParams) decode(t *testing.T, key string, dst any) {
	t.Helper()
	raw := p[key]
	if len(raw) == 0 {
		return
	}
	if raw[0] == '"' {
		raw = []byte(p.text(key))
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Errorf("decode %s: %v", key, err)
	}
}

func TestTelegramContractUsername(t *testing.T) {
	c, _ := contractServer(t, contractEndpoint(t, "getMe", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"ok":true,"result":{"id":123456,"first_name":"Expenses","username":"expense_contract_bot"}}`)
	}))
	if got, err := c.Username(t.Context()); err != nil || got != "expense_contract_bot" {
		t.Fatalf("Username() = %q, %v; want expense_contract_bot, nil", got, err)
	}
}

func TestTelegramContractUpdates(t *testing.T) {
	c, _ := contractServer(t, contractEndpoint(t, "getUpdates", func(w http.ResponseWriter, r *http.Request) {
		p := contractRequest(t, r)
		if p.text("offset") != "4200000001" || p.text("timeout") != "25" {
			t.Errorf("offset = %q, timeout = %q; want 4200000001 and 25", p.text("offset"), p.text("timeout"))
		}
		var allowed []string
		p.decode(t, "allowed_updates", &allowed)
		slices.Sort(allowed)
		if !slices.Equal(allowed, []string{"callback_query", "message"}) {
			t.Errorf("allowed_updates = %v", allowed)
		}
		io.WriteString(w, `{"ok":true,"result":[
			{"update_id":4200000001,"message":{"from":{"id":5000000001,"first_name":"Ada","language_code":"en"},"chat":{"id":5000000001,"type":"private"},"text":"/start"}},
			{"update_id":4200000002,"message":{"from":{"id":12,"first_name":"Léa"},"chat":{"id":12,"type":"private"},"photo":[{"file_id":"largest","width":800,"height":600,"file_size":42000},{"file_id":"small","width":80,"height":60,"file_size":2000}]}},
			{"update_id":4200000003,"callback_query":{"id":"callback-1","from":{"id":42,"first_name":"Ира","language_code":"ru"},"message":{"chat":{"id":42,"type":"private"}},"data":"expense:42"}},
			{"update_id":4200000004,"message":{"from":{"id":42},"chat":{"id":-3,"type":"group"},"text":"ignore"}},
			{"update_id":4200000005,"message":{"from":{"id":42},"chat":{"id":43,"type":"private"},"text":"ignore"}},
			{"update_id":4200000006,"edited_message":{"from":{"id":42},"chat":{"id":42,"type":"private"},"text":"ignore"}},
			{"update_id":4200000007,"callback_query":{"id":"callback-group","from":{"id":42},"message":{"chat":{"id":-3,"type":"group"}},"data":"ignore"}}
		]}`)
	}))
	got, err := c.Updates(t.Context(), 4200000001)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]telegram.Update{
		4200000001: {ID: 4200000001, UserID: 5000000001, Name: "Ada", Language: "en", Text: "/start"},
		4200000002: {ID: 4200000002, UserID: 12, Name: "Léa", PhotoID: "largest"},
		4200000003: {ID: 4200000003, UserID: 42, Name: "Ира", Language: "ru", CallbackID: "callback-1", Data: "expense:42"},
		4200000004: {ID: 4200000004},
		4200000005: {ID: 4200000005},
		4200000006: {ID: 4200000006},
		4200000007: {ID: 4200000007},
	}
	for _, u := range got {
		expected, ok := want[u.ID]
		if !ok {
			t.Errorf("unexpected or repeated update ID %d", u.ID)
			continue
		}
		delete(want, u.ID)
		if expected.UserID == 0 {
			if u.UserID != 0 {
				t.Errorf("ignored update %d has UserID %d", u.ID, u.UserID)
			}
		} else if u != expected {
			t.Errorf("update %d = %+v, want %+v", u.ID, u, expected)
		}
	}
	for id := range want {
		t.Errorf("missing update ID %d", id)
	}
}

func TestTelegramContractSend(t *testing.T) {
	type wireButton struct {
		Text string `json:"text"`
		Data string `json:"callback_data"`
	}
	type part struct {
		text     string
		keyboard [][]wireButton
	}
	var mu sync.Mutex
	var sent []part
	c, _ := contractServer(t, contractEndpoint(t, "sendMessage", func(w http.ResponseWriter, r *http.Request) {
		p := contractRequest(t, r)
		if p.text("chat_id") != "5000000001" {
			t.Errorf("chat_id = %q", p.text("chat_id"))
		}
		if mode := p.text("parse_mode"); mode != "" {
			t.Errorf("plain text sent with parse_mode %q", mode)
		}
		var preview struct {
			Disabled bool `json:"is_disabled"`
		}
		p.decode(t, "link_preview_options", &preview)
		if !preview.Disabled && p.text("disable_web_page_preview") != "true" {
			t.Error("link previews were not disabled")
		}
		var markup struct {
			Keyboard [][]wireButton `json:"inline_keyboard"`
		}
		p.decode(t, "reply_markup", &markup)
		mu.Lock()
		sent = append(sent, part{p.text("text"), markup.Keyboard})
		mu.Unlock()
		io.WriteString(w, `{"ok":true,"result":{"message_id":17}}`)
	}))
	text := strings.Repeat("a", 3999) + "😀<b>&_ https://example.invalid\n" + strings.Repeat("🧾", 2000)
	rows := [][]telegram.Button{
		{{Text: "Confirm", Data: "confirm:17"}, {Text: "Edit", Data: "edit:17"}},
		{{Text: "Cancel", Data: "cancel:17"}},
	}
	if err := c.Send(t.Context(), 5000000001, text, rows); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sent) < 2 {
		t.Fatalf("long message was sent in %d parts", len(sent))
	}
	var joined strings.Builder
	for i, chunk := range sent {
		if n := len(utf16.Encode([]rune(chunk.text))); n == 0 || n > 4000 {
			t.Errorf("part %d has %d UTF-16 units", i, n)
		}
		if i < len(sent)-1 && len(chunk.keyboard) != 0 {
			t.Errorf("part %d has a keyboard before the last part", i)
		}
		joined.WriteString(chunk.text)
	}
	if joined.String() != text {
		t.Error("message parts did not reconstruct the original plain text")
	}
	want := [][]wireButton{{{"Confirm", "confirm:17"}, {"Edit", "edit:17"}}, {{"Cancel", "cancel:17"}}}
	if got := sent[len(sent)-1].keyboard; !reflect.DeepEqual(got, want) {
		t.Errorf("last keyboard = %+v, want %+v", got, want)
	}
}

func TestTelegramContractAnswer(t *testing.T) {
	c, _ := contractServer(t, contractEndpoint(t, "answerCallbackQuery", func(w http.ResponseWriter, r *http.Request) {
		if got := contractRequest(t, r).text("callback_query_id"); got != "callback:43" {
			t.Errorf("callback_query_id = %q", got)
		}
		io.WriteString(w, `{"ok":true,"result":true}`)
	}))
	if err := c.Answer(t.Context(), "callback:43"); err != nil {
		t.Fatal(err)
	}
}

func TestTelegramContractPhoto(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		size   int
	}{
		{name: "binary", status: http.StatusOK, size: 4},
		{name: "too large", status: http.StatusOK, size: (10 << 20) + 1},
		{name: "download failure", status: http.StatusBadGateway, size: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			image := []byte{0xff, 0x00, 0x81, 0x42}
			c, srv := contractServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/bot" + contractToken + "/getFile":
					w.Header().Set("Content-Type", "application/json")
					if got := contractRequest(t, r).text("file_id"); got != "photo-id" {
						t.Errorf("file_id = %q", got)
					}
					io.WriteString(w, `{"ok":true,"result":{"file_id":"photo-id","file_path":"photos/receipt.jpg"}}`)
				case "/file/bot" + contractToken + "/photos/receipt.jpg":
					w.WriteHeader(tc.status)
					switch {
					case tc.status != http.StatusOK:
						io.WriteString(w, "download-body-canary")
					case tc.size > len(image):
						io.WriteString(w, strings.Repeat("x", tc.size))
					default:
						w.Write(image)
					}
				default:
					t.Errorf("unexpected photo request %q", r.URL.Path)
					http.NotFound(w, r)
				}
			})
			got, err := c.Photo(t.Context(), "photo-id")
			if tc.name == "binary" {
				if err != nil || !bytes.Equal(got, image) {
					t.Fatalf("Photo() = %x, %v; want %x, nil", got, err, image)
				}
				return
			}
			contractSafeError(t, err, srv.URL, "download-body-canary")
		})
	}
}

func TestTelegramContractRejectsUnsafePhotoPaths(t *testing.T) {
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("photo request reached a foreign origin")
		http.NotFound(w, r)
	}))
	t.Cleanup(foreign.Close)
	for name, path := range map[string]string{
		"traversal": "photos/../outside.jpg",
		"foreign":   foreign.URL + "/outside.jpg",
	} {
		t.Run(name, func(t *testing.T) {
			c, srv := contractServer(t, contractEndpoint(t, "getFile", func(w http.ResponseWriter, _ *http.Request) {
				json.NewEncoder(w).Encode(map[string]any{
					"ok": true, "result": map[string]string{"file_path": path},
				})
			}))
			_, err := c.Photo(t.Context(), "photo-id")
			contractSafeError(t, err, srv.URL, foreign.URL)
		})
	}
}

func TestTelegramContractRedactsAPIErrors(t *testing.T) {
	const message = "private-message-canary"
	const body = "response-body-canary"
	for _, tc := range []struct {
		name   string
		status int
		ok     bool
	}{
		{name: "API rejected", status: http.StatusOK, ok: false},
		{name: "HTTP rejected", status: http.StatusBadGateway, ok: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, srv := contractServer(t, contractEndpoint(t, "sendMessage", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				json.NewEncoder(w).Encode(map[string]any{
					"ok": tc.ok, "result": map[string]int{"message_id": 17},
					"description": body + " " + message + " http://" + r.Host + r.URL.Path,
				})
			}))
			contractSafeError(t, c.Send(t.Context(), 42, message, nil), srv.URL, body, message)
		})
	}
}

func TestTelegramContractRedactsTransportErrors(t *testing.T) {
	c, srv := contractServer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("request unexpectedly reached the closed server")
	})
	srv.Close()
	_, err := c.Username(t.Context())
	contractSafeError(t, err, srv.URL)
}

func contractSafeError(t *testing.T, err error, private ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, value := range append(private, contractToken) {
		if strings.Contains(err.Error(), value) {
			t.Fatal("error exposed a token, URL, or private body text")
		}
	}
}
