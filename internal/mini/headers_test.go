package mini

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiniHTTPFaviconReturnsNoContent(t *testing.T) {
	h := New(authFixtureToken, nil, t.TempDir())
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Errorf("status = %d, body = %q; want 204 and an empty body", res.Code, res.Body.String())
	}
}

func TestMiniHTTPSignedPostDuplicateHeaders(t *testing.T) {
	auth := "tma " + miniHTTPTestInitData()
	for _, tc := range []struct {
		header string
		values []string
		status int
		code   string
	}{
		{"Accept", []string{"application/json", "*/*"}, http.StatusOK, ""},
		{"Authorization", []string{auth, auth}, http.StatusUnauthorized, "auth"},
		{"Content-Type", []string{"application/json", "text/plain"}, http.StatusBadRequest, "invalid"},
	} {
		t.Run(tc.header, func(t *testing.T) {
			service := &miniHTTPRecordingService{}
			h := New(authFixtureToken, service, t.TempDir())
			req := httptest.NewRequest(http.MethodPost, "/api/mini", strings.NewReader(`{"action":"list"}`))
			req.Header.Set("Authorization", auth)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Del(tc.header)
			for _, value := range tc.values {
				req.Header.Add(tc.header, value)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)

			if tc.code != "" {
				miniHTTPRequireError(t, res, tc.status, tc.code)
				if service.calls != 0 {
					t.Errorf("service calls = %d; want 0", service.calls)
				}
				return
			}
			if res.Code != tc.status {
				t.Errorf("status = %d; want %d", res.Code, tc.status)
			}
			if service.calls != 1 {
				t.Errorf("service calls = %d; want 1", service.calls)
			}
		})
	}
}
