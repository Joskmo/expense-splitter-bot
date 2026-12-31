package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf16"
)

var errEditNotModified = errors.New("telegram editMessageText: message is not modified")

func (c *Client) Edit(ctx context.Context, uid, mid int64, text string, rows [][]Button) error {
	units := 0
	for _, r := range text {
		units += utf16.RuneLen(r)
		if units > maxTextUnits {
			return errors.New("telegram editMessageText: text exceeds size limit")
		}
	}
	params := messageParams(uid, text)
	params["message_id"] = mid
	if rows == nil {
		rows = [][]Button{}
	}
	params["reply_markup"] = map[string][][]Button{"inline_keyboard": rows}
	err := c.call(ctx, "editMessageText", params, nil)
	if errors.Is(err, errEditNotModified) {
		return nil
	}
	return err
}

func isEditNotModified(body []byte) bool {
	var reply struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if json.Unmarshal(body, &reply) != nil || reply.OK {
		return false
	}
	const notModified = "message is not modified"
	description := strings.TrimPrefix(reply.Description, "Bad Request: ")
	return description == notModified || strings.HasPrefix(description, notModified+":")
}

func (c *Client) Progress(ctx context.Context, uid int64, text string) (int64, error) {
	var result struct {
		MessageID int64 `json:"message_id"`
	}
	if err := c.call(ctx, "sendMessage", messageParams(uid, text), &result); err != nil {
		return 0, err
	}
	if result.MessageID <= 0 {
		return 0, errors.New("telegram sendMessage: missing message ID")
	}
	return result.MessageID, nil
}
