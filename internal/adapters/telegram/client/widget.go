package telegram

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"unicode/utf8"
)

const (
	maxWidgetHTMLBytes       = 32_768
	maxCompressedWidgetBytes = 4_096
)

// Widget sends plain HTML to a private Telegram chat without exposing public data.
func (c *Client) Widget(ctx context.Context, uid int64, html string) error {
	if uid <= 0 {
		return errors.New("telegram sendWidget: private chat ID must be positive")
	}
	if len(html) == 0 || len(html) > maxWidgetHTMLBytes {
		return errors.New("telegram sendWidget: HTML must be 1–32768 bytes")
	}
	if !utf8.ValidString(html) {
		return errors.New("telegram sendWidget: HTML must be valid UTF-8")
	}
	var compressed bytes.Buffer
	zw, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return err
	}
	_, writeErr := zw.Write([]byte(html))
	if closeErr := zw.Close(); writeErr != nil || closeErr != nil {
		return errors.New("telegram sendWidget: cannot compress HTML")
	}
	if compressed.Len() > maxCompressedWidgetBytes {
		return errors.New("telegram sendWidget: compressed HTML exceeds 4096 bytes")
	}
	return c.call(ctx, "sendWidget", struct {
		ChatID int64  `json:"chat_id"`
		HTML   string `json:"html"`
	}{ChatID: uid, HTML: html}, nil)
}
