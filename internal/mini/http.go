package mini

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
)

const (
	miniMaxBodyBytes = 15 << 20
	miniConcurrency  = 8
	miniCSP          = "default-src 'self'; script-src 'self' https://telegram.org; " +
		"style-src 'self' 'unsafe-inline'; frame-ancestors 'self' https://web.telegram.org; " +
		"base-uri 'none'; object-src 'none'; form-action 'self'"
)

type Service interface {
	Mini(context.Context, app.MiniUser, app.MiniInput) (app.MiniOutput, error)
}

func New(token string, service Service, root string) http.Handler {
	h := &miniHTTP{token: token, service: service, root: root, slots: make(chan struct{}, miniConcurrency)}
	return h
}

type miniHTTP struct {
	token   string
	service Service
	root    string
	slots   chan struct{}
}

func (h *miniHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	headers := w.Header()
	headers.Set("Cache-Control", "no-store")
	headers.Set("Content-Security-Policy", miniCSP)
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Referrer-Policy", "no-referrer")

	if r.URL.Path == "/api/mini" {
		if r.Method != http.MethodPost {
			headers.Set("Allow", http.MethodPost)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		h.serveAPI(w, r)
		return
	}

	var file string
	switch r.URL.Path {
	case "/healthz", "/favicon.ico":
	case "/":
		file = "index.html"
	default:
		name, ok := strings.CutPrefix(r.URL.Path, "/assets/")
		if !ok || name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\:") {
			http.NotFound(w, r)
			return
		}
		file = "assets/" + name
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		headers.Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/favicon.ico" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/healthz" {
		headers.Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "ok\n")
		}
		return
	}

	f, err := os.OpenInRoot(h.root, file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, file, info.ModTime(), f)
}

func (h *miniHTTP) serveAPI(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 {
		writeMiniError(w, "auth")
		return
	}
	scheme, initData, ok := strings.Cut(auth[0], " ")
	if !ok || !strings.EqualFold(scheme, "tma") || initData == "" || strings.ContainsAny(initData, " 	\r\n,") {
		writeMiniError(w, "auth")
		return
	}
	ident, err := validateInit(initData, h.token, time.Now())
	if err != nil {
		writeMiniError(w, "auth")
		return
	}

	contentType := r.Header.Values("Content-Type")
	if len(contentType) != 1 {
		writeMiniError(w, "invalid")
		return
	}
	mediaType, _, err := mime.ParseMediaType(contentType[0])
	if err != nil || mediaType != "application/json" || r.ContentLength > miniMaxBodyBytes {
		writeMiniError(w, "invalid")
		return
	}

	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		writeMiniError(w, "busy")
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, miniMaxBodyBytes))
	decoder.DisallowUnknownFields()
	var input *app.MiniInput
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(struct{})) != io.EOF {
		writeMiniError(w, "invalid")
		return
	}

	if h.service == nil {
		writeMiniError(w, "unavailable")
		return
	}
	user := app.MiniUser{ID: ident.ID, Name: ident.Name, Language: ident.Language}
	output, err := h.service.Mini(r.Context(), user, *input)
	if err != nil {
		var code app.MiniError
		errors.As(err, &code)
		writeMiniError(w, code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(output)
}

func writeMiniError(w http.ResponseWriter, code app.MiniError) {
	var status int
	switch code {
	case "auth":
		status = http.StatusUnauthorized
	case "denied":
		status = http.StatusForbidden
	case "invalid":
		status = http.StatusBadRequest
	case "stale", "currency":
		status = http.StatusConflict
	case "busy", "limited":
		status = http.StatusTooManyRequests
	case "unreadable":
		status = http.StatusUnprocessableEntity
	case "quota":
		status = http.StatusPaymentRequired
	default:
		code, status = "unavailable", http.StatusServiceUnavailable
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error app.MiniError `json:"error"`
	}{Error: code})
}
