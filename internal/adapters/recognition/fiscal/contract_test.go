package fiscal_test

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/fiscal"
)

const (
	contractQR    = "t=20261231T1510&s=475.50&fn=1234567890123456&i=123&fp=456789&n=1"
	contractToken = "fake token+&=/?"
	contractItems = `{"name":"Чай","sum":40000,"price":20000,"quantity":2},{"name":"Хлеб","sum":7550}`
)

func contractReceipt(total int, items string) string {
	return fmt.Sprintf(`{"code":1,"data":{"json":{"totalSum":%d,"items":[%s]}}}`, total, items)
}

func TestFiscalContractPostAndMapItems(t *testing.T) {
	const path = "/api/v1/check/get"
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != path || r.URL.RawQuery != "" {
			t.Error("want a POST to the configured path with no query parameters")
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/x-www-form-urlencoded" {
			t.Error("want a URL-encoded form body")
		}
		if err := r.ParseForm(); err != nil || len(r.PostForm) != 2 {
			t.Error("want exactly the token and qrraw form fields")
		}
		for key, want := range map[string]string{"token": contractToken, "qrraw": contractQR} {
			if values := r.PostForm[key]; len(values) != 1 || values[0] != want {
				t.Errorf("form field %q must be sent once and unchanged", key)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, contractReceipt(47550, contractItems))
	}))
	defer srv.Close()

	items, err := fiscal.New(contractToken, srv.URL+path, srv.Client()).Fetch(context.Background(), contractQR)
	if err != nil {
		t.Fatal("valid receipt was rejected")
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("got %d provider requests, want 1", n)
	}
	want := map[string]int64{"Чай": 40000, "Хлеб": 7550}
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d", len(items), len(want))
	}
	for _, item := range items {
		if amount, ok := want[item.Name]; !ok || item.Amount != amount {
			t.Errorf("unexpected item: %+v", item)
		}
		delete(want, item.Name)
	}
}

func TestFiscalContractRejectsInvalidResponses(t *testing.T) {
	valid := contractReceipt(47550, contractItems)
	const upstreamDetail = "private-provider-diagnostic"
	providerFailure := fmt.Sprintf(`{"code":2,"message":%q,"data":{"json":{"totalSum":47550,"items":[%s]}}}`,
		upstreamDetail+" "+contractToken+" "+contractQR, contractItems)

	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"non-2xx", http.StatusBadRequest, valid},
		{"provider failure", http.StatusOK, providerFailure},
		{"malformed JSON", http.StatusOK, `{"code":1,`},
		{"no items", http.StatusOK, contractReceipt(47550, "")},
		{"blank name", http.StatusOK, contractReceipt(47550, `{"name":"  ","sum":47550}`)},
		{"zero sum", http.StatusOK, contractReceipt(47550, `{"name":"A","sum":47550},{"name":"B","sum":0}`)},
		{"negative sum", http.StatusOK, contractReceipt(47550, `{"name":"A","sum":47551},{"name":"B","sum":-1}`)},
		{"fractional sum", http.StatusOK, contractReceipt(47550, `{"name":"A","sum":23775.5},{"name":"B","sum":23774.5}`)},
		{"lines differ from total", http.StatusOK, contractReceipt(47550, `{"name":"A","sum":47549}`)},
		{"total differs from QR", http.StatusOK, contractReceipt(47549, `{"name":"A","sum":47549}`)},
		{"81 items", http.StatusOK, contractReceipt(47550, strings.Repeat(`{"name":"A","sum":1},`, 80)+`{"name":"B","sum":47470}`)},
		{"body exceeds 1 MiB", http.StatusOK, valid + strings.Repeat(" ", 1<<20)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			_, err := fiscal.New(contractToken, srv.URL, srv.Client()).Fetch(context.Background(), contractQR)
			if err == nil {
				t.Fatal("invalid provider response was accepted")
			}
			for _, detail := range []string{upstreamDetail, contractToken, contractQR} {
				if strings.Contains(err.Error(), detail) {
					t.Error("error disclosed private request or provider data")
				}
			}
		})
	}
}

func TestFiscalContractDoesNotFollowRedirect(t *testing.T) {
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Store(true)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, contractReceipt(47550, contractItems))
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	if _, err := fiscal.New(contractToken, srv.URL, srv.Client()).Fetch(context.Background(), contractQR); err == nil {
		t.Error("redirect response was accepted")
	}
	if redirected.Load() {
		t.Error("request reached the redirect target")
	}
}

func TestFiscalContractMissingTokenDoesNotCallProvider(t *testing.T) {
	var called atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	if _, err := fiscal.New("", srv.URL, srv.Client()).Fetch(context.Background(), contractQR); err == nil {
		t.Error("missing token was accepted")
	}
	if called.Load() {
		t.Error("provider was called without a token")
	}
}

func TestFiscalContractBoundsStalledRequests(t *testing.T) {
	for _, tc := range []struct {
		name            string
		guardAfter      time.Duration
		cancelOnRequest bool
	}{
		{"caller cancels in flight", 2 * time.Second, true},
		{"provider timeout", 6 * time.Second, false}, // Allow scheduling slack around the 5-second limit.
	} {
		t.Run(tc.name, func(t *testing.T) {
			guard, stop := context.WithTimeout(context.Background(), tc.guardAfter)
			defer stop()
			ctx, cancel := context.WithCancel(guard)
			defer cancel()

			var reached atomic.Bool
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached.Store(true)
				if tc.cancelOnRequest {
					cancel()
				}
				select {
				case <-r.Context().Done():
				case <-release:
				}
			}))
			defer srv.Close()
			defer close(release)
			httpClient := srv.Client()
			httpClient.Timeout = tc.guardAfter + 2*time.Second // Backstop if Fetch ignores ctx.

			_, err := fiscal.New(contractToken, srv.URL, httpClient).Fetch(ctx, contractQR)
			if !reached.Load() || err == nil || guard.Err() != nil {
				t.Fatalf("want an error from a stalled request before the test deadline (reached=%t, failed=%t, deadline=%v)",
					reached.Load(), err != nil, guard.Err())
			}
		})
	}
}
