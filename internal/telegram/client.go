package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf16"
)

const (
	maxAPIResponse = 4 << 20
	maxPhoto       = 10 << 20
	maxDocument    = 20 << 20
	maxTextUnits   = 4000
)

type Client struct {
	base, botPath string
	http          *http.Client
}

type Button struct {
	Text   string      `json:"text"`
	Data   string      `json:"callback_data,omitempty"`
	Style  string      `json:"style,omitempty"`
	WebApp *WebAppInfo `json:"web_app,omitempty"`
}

type WebAppInfo struct {
	URL string `json:"url"`
}

func New(token, base string, client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	// Do not forward token-bearing requests (or their Referer) to redirects.
	transport := *client
	transport.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	c := &Client{botPath: "/bot" + url.PathEscape(token), http: &transport}
	u, err := url.Parse(base)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && !u.ForceQuery && u.RawQuery == "" && u.Fragment == "" {
		c.base = strings.TrimRight(u.String(), "/")
	}
	return c
}

func (c *Client) Username(ctx context.Context) (string, error) {
	var result struct {
		Username string `json:"username"`
	}
	if err := c.call(ctx, "getMe", nil, &result); err != nil {
		return "", err
	}
	if result.Username == "" {
		return "", errors.New("telegram getMe: missing username")
	}
	return result.Username, nil
}

func (c *Client) Send(ctx context.Context, uid int64, text string, rows [][]Button) error {
	return c.send(ctx, uid, text, rows, nil)
}

func (c *Client) send(ctx context.Context, uid int64, text string, rows [][]Button, finalMessageID *int64) error {
	paramsFor := func(chunk string, keyboard [][]Button) map[string]any {
		params := messageParams(uid, chunk)
		if len(keyboard) != 0 {
			params["reply_markup"] = map[string][][]Button{"inline_keyboard": keyboard}
		}
		return params
	}

	start, units := 0, 0
	for i, r := range text {
		n := utf16.RuneLen(r)
		if units+n > maxTextUnits {
			if err := c.call(ctx, "sendMessage", paramsFor(text[start:i], nil), nil); err != nil {
				return err
			}
			start, units = i, 0
		}
		units += n
	}
	params := paramsFor(text[start:], rows)
	if finalMessageID == nil {
		return c.call(ctx, "sendMessage", params, nil)
	}
	var result struct {
		MessageID int64 `json:"message_id"`
	}
	if err := c.call(ctx, "sendMessage", params, &result); err != nil {
		return err
	}
	if result.MessageID <= 0 {
		return errors.New("telegram sendMessage: missing message ID")
	}
	*finalMessageID = result.MessageID
	return nil
}

func messageParams(uid int64, text string) map[string]any {
	return map[string]any{
		"chat_id":              uid,
		"text":                 text,
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
}

func (c *Client) Answer(ctx context.Context, callbackID string) error {
	return c.call(ctx, "answerCallbackQuery", map[string]string{"callback_query_id": callbackID}, nil)
}

func (c *Client) Photo(ctx context.Context, fileID string) ([]byte, error) {
	var result struct {
		Path string `json:"file_path"`
		Size int64  `json:"file_size"`
	}
	if err := c.call(ctx, "getFile", map[string]string{"file_id": fileID}, &result); err != nil {
		return nil, err
	}
	if !validFilePath(result.Path) {
		return nil, errors.New("telegram getFile: invalid file path")
	}
	limit := int64(maxPhoto)
	if strings.HasPrefix(result.Path, "documents/") {
		limit = maxDocument
	}
	if result.Size > limit {
		return nil, errors.New("telegram getFile: photo exceeds size limit")
	}
	path := (&url.URL{Path: result.Path}).EscapedPath()
	return c.request(ctx, "download photo", "/file"+c.botPath+"/"+path, nil, limit)
}

func validFilePath(path string) bool {
	if strings.ContainsAny(path, `\:%?#`) || strings.ContainsFunc(path, unicode.IsControl) {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func (c *Client) call(ctx context.Context, method string, params, result any) error {
	var payload []byte
	if params != nil {
		var err error
		payload, err = json.Marshal(params)
		if err != nil {
			return fmt.Errorf("telegram %s: cannot encode request", method)
		}
	}
	body, err := c.request(ctx, method, c.botPath+"/"+method, payload, maxAPIResponse)
	if err != nil {
		return err
	}
	var reply struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return fmt.Errorf("telegram %s: invalid response", method)
	}
	if !reply.OK {
		return fmt.Errorf("telegram %s: API rejected request", method)
	}
	if result != nil && (bytes.Equal(reply.Result, []byte("null")) || json.Unmarshal(reply.Result, result) != nil) {
		return fmt.Errorf("telegram %s: invalid result", method)
	}
	return nil
}

func (c *Client) request(ctx context.Context, operation, path string, payload []byte, limit int64) ([]byte, error) {
	if c.base == "" {
		return nil, errors.New("telegram: invalid API base")
	}
	method := http.MethodGet
	if payload != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("telegram %s: cannot create request", operation)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, safeRequestError(operation, "request failed", err)
	}
	defer resp.Body.Close()
	inspectEditError := operation == "editMessageText" && resp.StatusCode == http.StatusBadRequest
	if !inspectEditError && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		return nil, fmt.Errorf("telegram %s: HTTP status %d", operation, resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("telegram %s: response exceeds size limit", operation)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, safeRequestError(operation, "cannot read response", err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("telegram %s: response exceeds size limit", operation)
	}
	if inspectEditError {
		if isEditNotModified(body) {
			return nil, errEditNotModified
		}
		return nil, fmt.Errorf("telegram %s: HTTP status %d", operation, resp.StatusCode)
	}
	return body, nil
}

func safeRequestError(operation, reason string, err error) error {
	// Never wrap a transport error: it can contain the token-bearing URL.
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("telegram %s: %w", operation, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("telegram %s: %w", operation, context.DeadlineExceeded)
	default:
		return fmt.Errorf("telegram %s: %s", operation, reason)
	}
}
