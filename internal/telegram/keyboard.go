package telegram

import (
	"context"
	"errors"
)

func (c *Client) SendScreen(ctx context.Context, uid int64, text string, rows [][]Button) (int64, error) {
	var messageID int64
	if err := c.send(ctx, uid, text, rows, &messageID); err != nil {
		return 0, err
	}
	return messageID, nil
}

func (c *Client) ClearKeyboard(ctx context.Context, uid, mid int64) error {
	if uid <= 0 || mid <= 0 {
		return errors.New("telegram editMessageReplyMarkup: invalid chat or message ID")
	}
	return c.call(ctx, "editMessageReplyMarkup", map[string]any{
		"chat_id":      uid,
		"message_id":   mid,
		"reply_markup": map[string][][]Button{"inline_keyboard": {}},
	}, nil)
}
