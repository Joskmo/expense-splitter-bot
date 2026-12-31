package fiscal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

const (
	maxItems    = 80
	maxResponse = 1 << 20
	timeout     = 5 * time.Second
)

var (
	errUnavailable = errors.New("fiscal lookup is unavailable")
	errInvalidQR   = errors.New("invalid fiscal QR amount")
	errInvalidData = errors.New("invalid fiscal provider response")
)

// Client looks up itemized fiscal receipts at a configured provider endpoint.
type Client struct {
	token, endpoint string
	client          http.Client
}

// New configures a fiscal lookup without modifying the supplied HTTP client.
func New(token, endpoint string, client *http.Client) *Client {
	c := &Client{token: token, endpoint: endpoint}
	if client != nil {
		c.client = *client
	}
	c.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// Fetch sends a validated fiscal QR string and checks the item sums against it.
func (c *Client) Fetch(ctx context.Context, raw string) ([]domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.token) == "" {
		return nil, errUnavailable
	}
	query, err := url.ParseQuery(raw)
	if err != nil || len(query["s"]) != 1 {
		return nil, errInvalidQR
	}
	total, err := domain.ParseAmount(query.Get("s"))
	if err != nil {
		return nil, errInvalidQR
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	form := url.Values{"token": {c.token}, "qrraw": {raw}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	body, err := c.request(req)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, err
	}
	items, err := parseItems(body, total)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	return items, err
}

func (c *Client) request(req *http.Request) ([]byte, error) {
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, errUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(body) > maxResponse {
		return nil, errInvalidData
	}
	return body, nil
}

func parseItems(body []byte, total int64) ([]domain.Item, error) {
	var response struct {
		Code int `json:"code"`
		Data struct {
			JSON struct {
				TotalSum int64 `json:"totalSum"`
				Items    []struct {
					Name string `json:"name"`
					Sum  int64  `json:"sum"`
				} `json:"items"`
			} `json:"json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Code != 1 {
		return nil, errInvalidData
	}
	receipt := response.Data.JSON
	if receipt.TotalSum != total || len(receipt.Items) == 0 || len(receipt.Items) > maxItems {
		return nil, errInvalidData
	}
	items := make([]domain.Item, 0, len(receipt.Items))
	remaining := total
	for _, item := range receipt.Items {
		if strings.TrimSpace(item.Name) == "" || item.Sum <= 0 || item.Sum > remaining {
			return nil, errInvalidData
		}
		remaining -= item.Sum
		items = append(items, domain.Item{Name: item.Name, Amount: item.Sum})
	}
	if remaining != 0 {
		return nil, errInvalidData
	}
	return items, nil
}
