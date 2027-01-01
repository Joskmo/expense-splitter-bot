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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func TestScanCurrencyUsesEventCurrency(t *testing.T) {
	for _, tc := range []struct {
		code   string
		amount int64
	}{
		{code: "JPY", amount: 1234},
		{code: "USD", amount: 123456},
		{code: "KWD", amount: 1234567},
	} {
		t.Run(tc.code, func(t *testing.T) {
			scanner, _ := newCurrencyTestScanner(t, func(w http.ResponseWriter, r *http.Request, _ int32) {
				checkCurrencyRequest(t, r, tc.code)
				writeCurrencyTestReceipt(w, currencyTestReceipt(tc.code, tc.amount))
			})

			items, err := scanner.ScanCurrency(t.Context(), currencyTestPNG(t), tc.code)
			if err != nil {
				t.Fatalf("ScanCurrency: %v", err)
			}
			if len(items) != 1 || items[0].Name != "Tea" || items[0].Amount != tc.amount {
				t.Errorf("items = %+v, want Tea with %d minor units", items, tc.amount)
			}
		})
	}
}

func TestScanCurrencyRejectsInvalidEventCurrencyBeforeRequest(t *testing.T) {
	for _, code := range []string{"", "ZZZ", "XXX", "XTS"} {
		t.Run(fmt.Sprintf("%q", code), func(t *testing.T) {
			scanner, requests := newCurrencyTestScanner(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
				writeCurrencyTestReceipt(w, currencyTestReceipt("USD", 125))
			})

			if _, err := scanner.ScanCurrency(t.Context(), currencyTestPNG(t), code); err == nil {
				t.Error("ScanCurrency accepted an invalid event currency")
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("sent %d requests, want none", got)
			}
		})
	}
}

func TestScanCurrencyDoesNotRetryCurrencyMismatch(t *testing.T) {
	scanner, requests := newCurrencyTestScanner(t, func(w http.ResponseWriter, _ *http.Request, attempt int32) {
		code := "JPY"
		if attempt > 1 {
			code = "USD"
		}
		writeCurrencyTestReceipt(w, currencyTestReceipt(code, 125))
	})

	items, err := scanner.ScanCurrency(t.Context(), currencyTestPNG(t), "USD")
	if !errors.Is(err, domain.ErrCurrencyMismatch) || len(items) != 0 {
		t.Errorf("ScanCurrency = (%+v, %v), want no items and ErrCurrencyMismatch", items, err)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("sent %d requests, want exactly one", got)
	}
}

const currencyTestReceiptWithoutCode = `{"readable":true,"total":125,"items":[{"name":"Tea","amount":125}]}`

func TestScanCurrencyRejectsReadableReceiptWithoutValidCurrency(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "missing", content: currencyTestReceiptWithoutCode},
		{name: "empty", content: currencyTestReceipt("", 125)},
		{name: "unknown", content: currencyTestReceipt("ZZZ", 125)},
		{name: "no currency", content: currencyTestReceipt("XXX", 125)},
		{name: "testing currency", content: currencyTestReceipt("XTS", 125)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			scanner, _ := newCurrencyTestScanner(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
				writeCurrencyTestReceipt(w, tc.content)
			})

			items, err := scanner.ScanCurrency(t.Context(), currencyTestPNG(t), "USD")
			if err == nil || len(items) != 0 {
				t.Errorf("ScanCurrency = (%+v, %v), want no items and an error", items, err)
			}
		})
	}
}

func TestLegacyScanAcceptsReadableReceiptWithoutCurrency(t *testing.T) {
	scanner, _ := newCurrencyTestScanner(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
		writeCurrencyTestReceipt(w, currencyTestReceiptWithoutCode)
	})

	items, err := scanner.Scan(t.Context(), currencyTestPNG(t))
	if err != nil || len(items) != 1 || items[0].Name != "Tea" || items[0].Amount != 125 {
		t.Errorf("Scan = (%+v, %v), want Tea with 125 minor units", items, err)
	}
}

func TestScanCurrencyRetriesTransientProviderFailure(t *testing.T) {
	scanner, _ := newCurrencyTestScanner(t, func(w http.ResponseWriter, _ *http.Request, attempt int32) {
		if attempt == 1 {
			http.Error(w, "temporarily unavailable", http.StatusInternalServerError)
			return
		}
		writeCurrencyTestReceipt(w, currencyTestReceipt("CAD", 125))
	})

	items, err := scanner.ScanCurrency(t.Context(), currencyTestPNG(t), "CAD")
	if err != nil || len(items) != 1 || items[0].Amount != 125 {
		t.Errorf("ScanCurrency after transient failure = (%+v, %v), want Tea with 125 minor units", items, err)
	}
}

func TestScanCurrencyReportsProviderQuotaFailure(t *testing.T) {
	scanner, _ := newCurrencyTestScanner(t, func(w http.ResponseWriter, _ *http.Request, _ int32) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"error":{"message":"Quota exhausted","type":"insufficient_quota","code":"insufficient_quota"}}`)
	})

	items, err := scanner.ScanCurrency(t.Context(), currencyTestPNG(t), "CAD")
	if err == nil || len(items) != 0 || errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Errorf("ScanCurrency after quota failure = (%+v, %v), want no items and a provider error", items, err)
	}
}

func checkCurrencyRequest(t *testing.T, r *http.Request, code string) {
	t.Helper()
	var request struct {
		Messages []struct {
			Content json.RawMessage
		}
		ResponseFormat struct {
			Type       string
			JSONSchema struct {
				Strict bool
				Schema struct {
					Type       string
					Required   []string
					Properties map[string]struct{ Type string }
				}
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		t.Errorf("decode chat request: %v", err)
		return
	}
	format := request.ResponseFormat
	if format.Type != "json_schema" || !format.JSONSchema.Strict {
		t.Error("chat request does not use a strict JSON schema")
	}
	schema := format.JSONSchema.Schema
	if schema.Type != "object" || !slices.Contains(schema.Required, "currency") || schema.Properties["currency"].Type != "string" {
		t.Error("receipt schema does not require a currency string")
	}

	for _, message := range request.Messages {
		var text string
		if json.Unmarshal(message.Content, &text) == nil && strings.Contains(text, code) {
			return
		}
		var parts []struct{ Text string }
		if json.Unmarshal(message.Content, &parts) == nil {
			for _, part := range parts {
				if strings.Contains(part.Text, code) {
					return
				}
			}
		}
	}
	t.Errorf("chat prompt does not mention event currency %s", code)
}

func newCurrencyTestScanner(t *testing.T, respond func(http.ResponseWriter, *http.Request, int32)) (*vision.Scanner, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, requests.Add(1))
	}))
	t.Cleanup(server.Close)
	return vision.New("test-key", "test-model", server.URL+"/v1/chat/completions", server.Client()), &requests
}

func currencyTestReceipt(code string, amount int64) string {
	return fmt.Sprintf(`{"readable":true,"currency":%q,"total":%d,"items":[{"name":"Tea","amount":%d}]}`, code, amount, amount)
}

func writeCurrencyTestReceipt(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")
	encoded, _ := json.Marshal(content)
	fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}]}`, encoded)
}

func currencyTestPNG(t *testing.T) []byte {
	t.Helper()
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}
	return photo.Bytes()
}
