package mini

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
)

type miniHTTPRecordingService struct {
	calls int
	user  miniapp.MiniUser
	input miniapp.MiniInput
	out   miniapp.MiniOutput
	err   error
}

func (s *miniHTTPRecordingService) Mini(_ context.Context, user miniapp.MiniUser, input miniapp.MiniInput) (miniapp.MiniOutput, error) {
	s.calls++
	s.user, s.input = user, input
	return s.out, s.err
}

func miniHTTPTestInitData() string {
	fields := authFixtureFields(time.Now())
	fields["user"] = `{"id":123456789,"first_name":"Alex","language_code":"en"}`
	return signAuthFixture(authFixtureToken, fields)
}

func miniHTTPTestPost(h http.Handler, path, initData, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if initData != "" {
		req.Header.Set("Authorization", "tma "+initData)
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func miniHTTPRequireNoStore(t *testing.T, res *httptest.ResponseRecorder) {
	t.Helper()
	values := res.Header().Values("Cache-Control")
	for _, value := range values {
		for _, directive := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(directive), "no-store") {
				return
			}
		}
	}
	t.Errorf("Cache-Control = %q; want a no-store directive", values)
}

func miniHTTPRequireJSON(t *testing.T, res *httptest.ResponseRecorder) {
	t.Helper()
	contentType := res.Header().Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/json" {
		t.Errorf("Content-Type = %q; want application/json", contentType)
	}
}

func miniHTTPRequireError(t *testing.T, res *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if res.Code != status {
		t.Errorf("status = %d; want %d", res.Code, status)
	}
	miniHTTPRequireJSON(t, res)
	miniHTTPRequireNoStore(t, res)
	var got map[string]string
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding error response: %v", err)
	}
	if len(got) != 1 || got["error"] != code {
		t.Errorf("error response = %v; want only error=%q", got, code)
	}
}

func TestMiniHTTPSignedPostForwardsRequest(t *testing.T) {
	summary := miniapp.MiniSummary{ID: "trip-7", Title: "Trip", Currency: "USD", Scale: 2}
	service := &miniHTTPRecordingService{
		out: miniapp.MiniOutput{
			Language:          "en",
			CanCreate:         true,
			Events:            []miniapp.MiniSummary{summary},
			Event:             &miniapp.MiniEvent{MiniSummary: summary, Members: []miniapp.MiniMember{}, Expenses: []miniapp.MiniExpense{}, Transfers: []miniapp.MiniTransfer{}},
			Saved:             true,
			SuggestedCurrency: "USD",
		},
	}
	h := New(authFixtureToken, service, t.TempDir())
	res := miniHTTPTestPost(h, "/api/mini", miniHTTPTestInitData(), "application/json", `{
		"action":"save", "eventId":"trip-7", "draftId":"chat-draft", "number":0, "version":0,
		"comment":"Lunch", "currency":"USD", "token":"roster-snapshot",
		"requestId":"receipt_save_123", "lines":[{"name":"Soup","amount":1251,"quantity":3,"kept":2,"targets":[11,23]}]
	}`)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200", res.Code)
	}
	if service.calls != 1 {
		t.Fatalf("service calls = %d; want 1", service.calls)
	}
	wantUser := miniapp.MiniUser{ID: 123456789, Name: "Alex", Language: "en"}
	if service.user != wantUser {
		t.Errorf("forwarded user = %+v; want %+v", service.user, wantUser)
	}
	wantInput := miniapp.MiniInput{
		Action:    "save",
		EventID:   "trip-7",
		DraftID:   "chat-draft",
		Comment:   "Lunch",
		Currency:  "USD",
		Token:     "roster-snapshot",
		RequestID: "receipt_save_123",
		Lines:     []miniapp.MiniLine{{Name: "Soup", Amount: 1251, Quantity: 3, Kept: 2, Targets: []int{11, 23}}},
	}
	if !reflect.DeepEqual(service.input, wantInput) {
		t.Errorf("forwarded input = %+v; want %+v", service.input, wantInput)
	}
	miniHTTPRequireJSON(t, res)
	miniHTTPRequireNoStore(t, res)
	type summaryJSON struct {
		ID string `json:"id"`
	}
	var body struct {
		Language  string        `json:"language"`
		CanCreate bool          `json:"canCreate"`
		Events    []summaryJSON `json:"events"`
		Event     *struct {
			ID        string            `json:"id"`
			Members   []json.RawMessage `json:"members"`
			Expenses  []json.RawMessage `json:"expenses"`
			Transfers []json.RawMessage `json:"transfers"`
		} `json:"event"`
		Saved             bool   `json:"saved"`
		SuggestedCurrency string `json:"suggestedCurrency"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding success response: %v", err)
	}
	if body.Language != "en" || !body.CanCreate || !body.Saved || body.SuggestedCurrency != "USD" {
		t.Errorf("unexpected success response: %+v", body)
	}
	if len(body.Events) != 1 || body.Events[0].ID != "trip-7" {
		t.Errorf("events = %+v; want trip-7", body.Events)
	}
	if body.Event == nil || body.Event.ID != "trip-7" || body.Event.Members == nil || body.Event.Expenses == nil || body.Event.Transfers == nil {
		t.Errorf("event = %+v; want trip-7 with non-null arrays", body.Event)
	}
}

func TestMiniHTTPMapsServiceErrors(t *testing.T) {
	for _, tc := range []struct {
		code   miniapp.MiniError
		status int
	}{
		{"denied", http.StatusForbidden},
		{"stale", http.StatusConflict},
	} {
		t.Run(string(tc.code), func(t *testing.T) {
			service := &miniHTTPRecordingService{err: tc.code}
			h := New(authFixtureToken, service, t.TempDir())
			res := miniHTTPTestPost(h, "/api/mini", miniHTTPTestInitData(), "application/json", `{"action":"open","eventId":"trip-7"}`)
			miniHTTPRequireError(t, res, tc.status, string(tc.code))
			if service.calls != 1 {
				t.Errorf("service calls = %d; want 1", service.calls)
			}
		})
	}
}

func TestMiniHTTPRejectsUnsignedPost(t *testing.T) {
	service := &miniHTTPRecordingService{}
	h := New(authFixtureToken, service, t.TempDir())
	res := miniHTTPTestPost(h, "/api/mini", "", "application/json", `{"action":"list"}`)
	miniHTTPRequireError(t, res, http.StatusUnauthorized, "auth")
	if service.calls != 0 {
		t.Errorf("service calls = %d; want 0", service.calls)
	}
}

func TestMiniHTTPRejectsInvalidContentAndBody(t *testing.T) {
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
		mediaError  bool
	}{
		{"missing content type", "", `{"action":"list"}`, true},
		{"wrong content type", "text/plain", `{"action":"list"}`, true},
		{"empty body", "application/json", "", false},
		{"malformed JSON", "application/json", `{"action":`, false},
		{"wrong field type", "application/json", `{"action":123}`, false},
		{"trailing object", "application/json", `{"action":"list"}{"action":"list"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &miniHTTPRecordingService{}
			h := New(authFixtureToken, service, t.TempDir())
			res := miniHTTPTestPost(h, "/api/mini", miniHTTPTestInitData(), tc.contentType, tc.body)
			status := http.StatusBadRequest
			if tc.mediaError && res.Code == http.StatusUnsupportedMediaType {
				status = http.StatusUnsupportedMediaType
			}
			miniHTTPRequireError(t, res, status, "invalid")
			if service.calls != 0 {
				t.Errorf("service calls = %d; want 0", service.calls)
			}
		})
	}
}

func TestMiniHTTPHidesUnexpectedServiceErrors(t *testing.T) {
	const detail = "private service diagnostic: fake-internal-path"
	service := &miniHTTPRecordingService{err: errors.New(detail)}
	h := New(authFixtureToken, service, t.TempDir())
	res := miniHTTPTestPost(h, "/api/mini", miniHTTPTestInitData(), "application/json", `{"action":"list"}`)
	if res.Code < 400 {
		t.Errorf("status = %d; want an error status", res.Code)
	}
	miniHTTPRequireJSON(t, res)
	miniHTTPRequireNoStore(t, res)
	if strings.Contains(res.Body.String(), detail) {
		t.Error("response exposed the private service diagnostic")
	}
	for name, values := range res.Header() {
		for _, value := range values {
			if strings.Contains(value, detail) {
				t.Errorf("response header %s exposed the private service diagnostic", name)
			}
		}
	}
	var body map[string]string
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding error response: %v", err)
	}
	if len(body) != 1 {
		t.Error("error response must contain only an error code")
	}
	switch body["error"] {
	case "auth", "denied", "stale", "invalid", "busy", "quota", "unreadable", "currency", "unavailable", "limited":
	default:
		t.Error("response error is not a public error code")
	}
	if service.calls != 1 {
		t.Errorf("service calls = %d; want 1", service.calls)
	}
}

func TestMiniHTTPHealth(t *testing.T) {
	service := &miniHTTPRecordingService{}
	h := New(authFixtureToken, service, t.TempDir())
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if res.Code != http.StatusOK {
		t.Errorf("status = %d; want 200", res.Code)
	}
	if service.calls != 0 {
		t.Errorf("service calls = %d; want 0", service.calls)
	}
}

func TestMiniHTTPDoesNotServeDotfiles(t *testing.T) {
	const private = "private static fixture - must not be served"
	root := t.TempDir()
	for _, name := range []string{".hidden.txt", "assets/.hidden.txt", ".private/asset.txt"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(private), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := New(authFixtureToken, &miniHTTPRecordingService{}, root)
	for _, path := range []string{"/.hidden.txt", "/assets/.hidden.txt", "/.private/asset.txt"} {
		t.Run(path, func(t *testing.T) {
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
			if strings.Contains(res.Body.String(), private) {
				t.Error("private static file was served")
			}
		})
	}
}
