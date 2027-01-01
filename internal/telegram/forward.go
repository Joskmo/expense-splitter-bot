package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

type Forward struct {
	Kind           string
	ID             int64
	Name, Username string
	Bot            bool
}

type SharedUser struct {
	RequestID      int32
	ID             int64
	Name, Username string
}

// nonNull allows an omitted field, but prevents a JSON null from silently
// becoming an empty string, zero, or false in an otherwise usable identity.
type nonNull[T any] struct{ value T }

func (v *nonNull[T]) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		return errors.New("unexpected JSON null")
	}
	return json.Unmarshal(raw, &v.value)
}

type wireIdentityName struct {
	FirstName nonNull[string] `json:"first_name"`
	LastName  nonNull[string] `json:"last_name"`
	Username  nonNull[string] `json:"username"`
}

func (n wireIdentityName) names() (name, username string) {
	name = strings.TrimSpace(strings.TrimSpace(n.FirstName.value) + " " + strings.TrimSpace(n.LastName.value))
	username = strings.TrimLeft(strings.TrimSpace(n.Username.value), "@")
	return name, username
}

func validTelegramUserID(id int64) bool { return id > 0 && id < 1<<52 }

func decodeForward(origin, legacy json.RawMessage) *Forward {
	if len(origin) == 0 && len(legacy) == 0 {
		return nil
	}
	// Presence alone blocks fallback to the message text. Only a verifiable
	// user origin can supply an ID; legacy fields are never an identity source.
	blocked := &Forward{Kind: "unknown"}
	var input struct {
		Kind   string         `json:"type"`
		Date   nonNull[int64] `json:"date"`
		Sender *struct {
			wireIdentityName
			ID  int64         `json:"id"`
			Bot nonNull[bool] `json:"is_bot"`
		} `json:"sender_user"`
	}
	if json.Unmarshal(origin, &input) != nil {
		return blocked
	}
	switch input.Kind {
	case "user":
		if s := input.Sender; s != nil && validTelegramUserID(s.ID) {
			name, username := s.names()
			return &Forward{Kind: "user", ID: s.ID, Name: name, Username: username, Bot: s.Bot.value}
		}
	case "hidden_user", "chat", "channel":
		blocked.Kind = input.Kind
	}
	return blocked
}

func decodeShared(raw json.RawMessage) *SharedUser {
	if len(raw) == 0 {
		return nil
	}
	shared := &SharedUser{}
	var input struct {
		RequestID int32           `json:"request_id"`
		Users     json.RawMessage `json:"users"`
	}
	if json.Unmarshal(raw, &input) != nil || input.RequestID == 0 {
		return shared
	}
	shared.RequestID = input.RequestID
	var users []struct {
		wireIdentityName
		ID int64 `json:"user_id"`
	}
	if json.Unmarshal(input.Users, &users) == nil && len(users) == 1 && validTelegramUserID(users[0].ID) {
		shared.ID = users[0].ID
		shared.Name, shared.Username = users[0].names()
	}
	return shared
}

func (c *Client) PickUser(ctx context.Context, uid int64, requestID int32, prompt, label string) error {
	if uid <= 0 || requestID == 0 {
		return errors.New("telegram sendMessage: invalid user picker IDs")
	}
	params := messageParams(uid, prompt)
	params["reply_markup"] = map[string]any{
		"one_time_keyboard": true,
		"resize_keyboard":   true,
		"keyboard": [][]map[string]any{{{
			"text": label,
			"request_users": map[string]any{
				"request_id":       requestID,
				"user_is_bot":      false,
				"max_quantity":     1,
				"request_name":     true,
				"request_username": true,
			},
		}}},
	}
	return c.call(ctx, "sendMessage", params, nil)
}

func (c *Client) RemovePicker(ctx context.Context, uid int64, text string) error {
	if uid <= 0 {
		return errors.New("telegram sendMessage: invalid user picker chat ID")
	}
	params := messageParams(uid, text)
	params["reply_markup"] = map[string]bool{"remove_keyboard": true}
	return c.call(ctx, "sendMessage", params, nil)
}
