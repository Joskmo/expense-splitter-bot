package vision_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
)

const quantityReceipt = `{"readable":true,"currency":"RUB","total":41994,"items":[{"name":"Вода мин ЭДЕЛЬВЕЙС пит","amount":41994,"quantity":6}]}`

func TestScanCurrencyPreservesGroupedQuantity(t *testing.T) {
	server := quantityTestServer(t, quantityReceipt, nil)
	items, err := vision.New("test-key", "test-model", server.URL, server.Client()).
		ScanCurrency(t.Context(), quantityTestPNG(t), "RUB")
	if err != nil {
		t.Fatalf("ScanCurrency: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want one grouped line", len(items))
	}
	item := items[0]
	if item.Name != "Вода мин ЭДЕЛЬВЕЙС пит" || item.Amount != 41994 || item.Quantity != 6 {
		t.Errorf("got name %q, amount %d, quantity %d; want %q, 41994, 6",
			item.Name, item.Amount, item.Quantity, "Вода мин ЭДЕЛЬВЕЙС пит")
	}
}

func TestScanCurrencyQuantityRequest(t *testing.T) {
	server := quantityTestServer(t, quantityReceipt, func(r *http.Request) {
		type schema struct {
			Type       string
			Properties map[string]schema
			Items      *schema
			Required   []string
		}
		var request struct {
			Store    *bool
			Messages []struct {
				Content json.RawMessage
			}
			ResponseFormat struct {
				JSONSchema struct {
					Schema schema
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if request.Store == nil || *request.Store {
			t.Error("request must explicitly set store=false")
		}

		var highDetail bool
		for _, message := range request.Messages {
			var parts []struct {
				Type     string
				ImageURL struct {
					Detail string
				} `json:"image_url"`
			}
			// Text-only messages may use a string instead of a list of parts.
			if err := json.Unmarshal(message.Content, &parts); err != nil {
				continue
			}
			for _, part := range parts {
				if part.Type == "image_url" && part.ImageURL.Detail == "high" {
					highDetail = true
				}
			}
		}
		if !highDetail {
			t.Error("request must include an image_url with detail=high")
		}

		item := request.ResponseFormat.JSONSchema.Schema.Properties["items"].Items
		if item == nil {
			t.Error("request schema is missing the receipt item schema")
			return
		}
		if got := item.Properties["quantity"].Type; got != "integer" {
			t.Errorf("quantity schema type = %q, want integer", got)
		}
		if !slices.Contains(item.Required, "quantity") {
			t.Error("receipt item schema must require quantity")
		}
	})
	if _, err := vision.New("test-key", "test-model", server.URL, server.Client()).
		ScanCurrency(t.Context(), quantityTestPNG(t), "RUB"); err != nil {
		t.Fatalf("ScanCurrency: %v", err)
	}
}

func TestScanCurrencyRejectsInvalidExplicitQuantityAfterRetry(t *testing.T) {
	for _, tc := range []struct {
		name     string
		quantity string
	}{
		{"negative", "-1"},
		{"zero", "0"},
		{"fractional", "1.5"},
		{"above maximum", "1000001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			content := fmt.Sprintf(`{"readable":true,"currency":"RUB","total":41994,"items":[{"name":"Вода","amount":41994,"quantity":%s}]}`, tc.quantity)
			var attempts atomic.Int32
			server := quantityTestServer(t, content, func(*http.Request) { attempts.Add(1) })
			_, err := vision.New("test-key", "test-model", server.URL, server.Client()).
				ScanCurrency(t.Context(), quantityTestPNG(t), "RUB")
			if !errors.Is(err, vision.ErrUnreadable) {
				t.Errorf("ScanCurrency error = %v, want ErrUnreadable", err)
			}
			if got := attempts.Load(); got < 2 {
				t.Errorf("got %d request(s), want a retry", got)
			}
		})
	}
}

func TestScanCurrencyAcceptsLegacyItemWithoutQuantity(t *testing.T) {
	const content = `{"readable":true,"currency":"RUB","total":41994,"items":[{"name":"Вода","amount":41994}]}`
	server := quantityTestServer(t, content, nil)
	items, err := vision.New("test-key", "test-model", server.URL, server.Client()).
		ScanCurrency(t.Context(), quantityTestPNG(t), "RUB")
	if err != nil {
		t.Fatalf("ScanCurrency: %v", err)
	}
	if len(items) != 1 || items[0].Name != "Вода" || items[0].Amount != 41994 {
		t.Errorf("got %+v, want one item named Вода with amount 41994", items)
	}
}

func quantityTestServer(t *testing.T, content string, inspect func(*http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if inspect != nil {
			inspect(r)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{
				"message":       map[string]string{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
		}); err != nil {
			t.Errorf("write chat completion: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func quantityTestPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}
	return buf.Bytes()
}
