package vision_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	contractKey      = "test-scanner-bearer-secret"
	contractModel    = "test-receipt-model"
	contractPath     = "/v1/chat/completions"
	contractRawError = "private-upstream-error-marker"
	contractReceipt  = `{"readable":true,"total":4235,"items":[{"name":"Чай","amount":3020},{"name":"Хлеб","amount":1215}]}`
)

type contractSchema struct {
	Type       string
	Properties map[string]contractSchema
	Required   []string
	Items      *contractSchema
}

func TestScanContractRequestAndExactKopecks(t *testing.T) {
	photo := contractPhoto(t)
	server, calls := contractServer(t, func(_ int32, w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != contractPath {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+contractKey {
			t.Error("missing or incorrect bearer authorization")
		}
		var request struct {
			Model    string
			Store    *bool
			Messages []struct{ Content json.RawMessage }
			Format   struct {
				Type       string
				JSONSchema struct {
					Strict bool
					Schema contractSchema
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Model != contractModel || request.Store == nil || *request.Store {
			t.Error("request must use the configured model and explicitly disable storage")
		}
		if request.Format.Type != "json_schema" || !request.Format.JSONSchema.Strict {
			t.Error("request must use a strict JSON schema")
		}
		schema := request.Format.JSONSchema.Schema
		contractFields(t, schema, map[string]string{"readable": "boolean", "total": "integer", "items": "array"})
		if item := schema.Properties["items"].Items; item == nil {
			t.Error("items schema is missing")
		} else {
			contractFields(t, *item, map[string]string{"name": "string", "amount": "integer"})
		}

		wantURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(photo)
		var hasImage, hasText bool
		for _, message := range request.Messages {
			var text string
			if json.Unmarshal(message.Content, &text) == nil {
				hasText = hasText || strings.TrimSpace(text) != ""
				continue
			}
			var parts []struct {
				Type     string
				Text     string
				ImageURL struct{ URL string } `json:"image_url"`
			}
			if json.Unmarshal(message.Content, &parts) == nil {
				for _, part := range parts {
					hasImage = hasImage || (part.Type == "image_url" && part.ImageURL.URL == wantURL)
					hasText = hasText || (part.Type == "text" && strings.TrimSpace(part.Text) != "")
				}
			}
		}
		if !hasImage || !hasText {
			t.Error("request must include instructions and a data URL containing the original PNG")
		}
		contractCompletion(w, contractReceipt)
	})

	scanner := vision.New(contractKey, contractModel, server.URL+contractPath, server.Client())
	items, err := scanner.Scan(t.Context(), photo)
	want := []domain.Item{{Name: "Чай", Amount: 3020}, {Name: "Хлеб", Amount: 1215}}
	if err != nil || len(items) != len(want) || !slices.Contains(items, want[0]) || !slices.Contains(items, want[1]) {
		t.Fatalf("Scan() = (%v, %v), want (%v, nil)", items, err, want)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("got %d requests for valid content, want 1", got)
	}
}

func TestScanContractRejectsInvalidContent(t *testing.T) {
	line := `{"name":"Чай","amount":1}`
	cases := map[string]string{
		"unreadable despite valid amounts": `{"readable":false,"total":1,"items":[` + line + `]}`,
		"not JSON":                         contractRawError,
		"missing total":                    `{"readable":true,"items":[` + line + `]}`,
		"sum mismatch":                     `{"readable":true,"total":2,"items":[` + line + `]}`,
		"empty items":                      `{"readable":true,"total":1,"items":[]}`,
		"too many items":                   `{"readable":true,"total":81,"items":[` + strings.Repeat(line+",", 80) + line + `]}`,
		"blank name":                       `{"readable":true,"total":1,"items":[{"name":" \t","amount":1}]}`,
		"name over 80 runes":               fmt.Sprintf(`{"readable":true,"total":1,"items":[{"name":%q,"amount":1}]}`, strings.Repeat("я", 81)),
		"fractional kopecks":               `{"readable":true,"total":1.5,"items":[{"name":"Чай","amount":1.5}]}`,
		"nonpositive line":                 `{"readable":true,"total":1,"items":[` + line + `,{"name":"Хлеб","amount":0}]}`,
		"nonpositive total":                `{"readable":true,"total":0,"items":[{"name":"Чай","amount":-1},{"name":"Хлеб","amount":1}]}`,
		"total above limit":                `{"readable":true,"total":1000000000001,"items":[{"name":"Чай","amount":1000000000000},` + line + `]}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, calls := contractServer(t, func(_ int32, w http.ResponseWriter, _ *http.Request) {
				contractCompletion(w, content)
			})
			scanner := vision.New(contractKey, contractModel, server.URL+contractPath, server.Client())
			_, err := scanner.Scan(t.Context(), contractPhoto(t))
			contractError(t, err, vision.ErrUnreadable)
			if got := calls.Load(); got != 3 {
				t.Errorf("got %d requests for invalid content, want 3", got)
			}
		})
	}
}

func TestScanContractRecoversFromRetryableResponses(t *testing.T) {
	server, calls := contractServer(t, func(attempt int32, w http.ResponseWriter, _ *http.Request) {
		switch attempt {
		case 1:
			contractCompletion(w, "not JSON")
		case 2:
			contractHTTPError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "rate_limit_exceeded")
		default:
			contractCompletion(w, `{"readable":true,"total":1,"items":[{"name":"`+strings.Repeat("я", 80)+`","amount":1}]}`)
		}
	})
	scanner := vision.New(contractKey, contractModel, server.URL+contractPath, server.Client())
	items, err := scanner.Scan(t.Context(), contractPhoto(t))
	want := []domain.Item{{Name: strings.Repeat("я", 80), Amount: 1}}
	if err != nil || !slices.Equal(items, want) || calls.Load() != 3 {
		t.Fatalf("Scan() = (%v, %v) after %d requests; want (%v, nil) after 3", items, err, calls.Load(), want)
	}
}

func TestScanContractQuotaDoesNotRetry(t *testing.T) {
	check := func(t *testing.T, status int, code, kind string) {
		t.Helper()
		server, calls := contractServer(t, func(_ int32, w http.ResponseWriter, _ *http.Request) {
			contractHTTPError(w, status, code, kind)
		})
		scanner := vision.New(contractKey, contractModel, server.URL+contractPath, server.Client())
		_, err := scanner.Scan(t.Context(), contractPhoto(t))
		contractError(t, err, vision.ErrQuota)
		if got := calls.Load(); got != 1 {
			t.Errorf("got %d requests for quota error, want 1", got)
		}
	}
	for _, marker := range []string{
		"insufficient_quota",
		"billing_hard_limit_reached",
		"billing_not_active",
		"organization_usage_limit_exceeded",
		"organization_spend_limit_exceeded",
		"project_spend_limit_exceeded",
		"credit_balance_exhausted",
		"api_key_spend_limit_exceeded",
	} {
		t.Run(marker+" in code", func(t *testing.T) {
			check(t, http.StatusTooManyRequests, marker, "rate_limit_exceeded")
		})
		t.Run(marker+" in type", func(t *testing.T) {
			check(t, http.StatusTooManyRequests, "rate_limit_exceeded", marker)
		})
	}
	t.Run("HTTP 402 alone", func(t *testing.T) {
		check(t, http.StatusPaymentRequired, "unknown", "unknown")
	})
}

func TestScanContractUnavailableAndRetryBounds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		key    string
		status int
		min    int32
		max    int32
	}{
		{"empty key", "", http.StatusInternalServerError, 0, 0},
		{"permanent auth failure", contractKey, http.StatusUnauthorized, 1, 1},
		{"permanent bad request", contractKey, http.StatusBadRequest, 1, 1},
		{"transient rate limit", contractKey, http.StatusTooManyRequests, 2, 4},
		{"server failure", contractKey, http.StatusServiceUnavailable, 2, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server, calls := contractServer(t, func(_ int32, w http.ResponseWriter, _ *http.Request) {
				contractHTTPError(w, tc.status, "unknown", "unknown")
			})
			scanner := vision.New(tc.key, contractModel, server.URL+contractPath, server.Client())
			_, err := scanner.Scan(t.Context(), contractPhoto(t))
			contractError(t, err, vision.ErrUnavailable)
			if got := calls.Load(); got < tc.min || got > tc.max {
				t.Errorf("got %d requests, want between %d and %d", got, tc.min, tc.max)
			}
		})
	}
}

type contractTransport func(*http.Request) (*http.Response, error)

func (f contractTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestScanContractRetriesTransportErrors(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: contractTransport(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New(contractRawError + " " + contractKey)
	})}
	scanner := vision.New(contractKey, contractModel, "http://127.0.0.1"+contractPath, client)
	_, err := scanner.Scan(t.Context(), contractPhoto(t))
	contractError(t, err, vision.ErrUnavailable)
	if got := calls.Load(); got < 2 || got > 4 {
		t.Errorf("got %d transport attempts, want an initial attempt and 1–3 retries", got)
	}
}

func TestScanContractCancelsInflightRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	server, _ := contractServer(t, func(attempt int32, _ http.ResponseWriter, r *http.Request) {
		if attempt == 1 {
			close(started)
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	defer close(release)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	scanner := vision.New(contractKey, contractModel, server.URL+contractPath, server.Client())
	photo := contractPhoto(t)
	result := make(chan error, 1)
	go func() {
		_, err := scanner.Scan(ctx, photo)
		result <- err
	}()

	select {
	case <-started:
	case err := <-result:
		t.Fatalf("Scan returned before sending the request: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("canceled Scan returned no error")
		}
	case <-time.After(time.Second):
		t.Fatal("Scan did not return promptly after cancellation")
	}
}

func contractPhoto(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func contractServer(t *testing.T, respond func(int32, http.ResponseWriter, *http.Request)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		respond(calls.Add(1), w, r)
	}))
	t.Cleanup(server.Close)
	server.Client().Timeout = 5 * time.Second
	return server, &calls
}

func contractCompletion(w http.ResponseWriter, content string) {
	fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":%q}}]}`, content)
}

func contractHTTPError(w http.ResponseWriter, status int, code, kind string) {
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":{"code":%q,"type":%q,"message":%q}}`, code, kind, contractRawError+" "+contractKey)
}

func contractFields(t *testing.T, schema contractSchema, fields map[string]string) {
	t.Helper()
	if schema.Type != "object" {
		t.Errorf("schema type = %q, want object", schema.Type)
	}
	for name, wantType := range fields {
		if schema.Properties[name].Type != wantType || !slices.Contains(schema.Required, name) {
			t.Errorf("schema must require %q with type %q", name, wantType)
		}
	}
}

func contractError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("Scan error = %v, want errors.Is(_, %v)", err, want)
	}
	if strings.Contains(err.Error(), contractKey) || strings.Contains(err.Error(), contractRawError) {
		t.Error("Scan error leaks credentials or raw upstream content")
	}
}
