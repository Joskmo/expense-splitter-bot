package telegram

import (
	"context"
	"encoding/json"
	"strings"
)

// Update retains the Telegram ID even when there is no supported private input.
type Update struct {
	ID, UserID                                      int64
	Name, Language, Text, PhotoID, CallbackID, Data string
	MessageID                                       int64 // Editable callback origin; zero otherwise.
	OriginID                                        int64 // Accessible private callback origin; zero otherwise.
	Forward                                         *Forward
	Shared                                          *SharedUser
}

type user struct {
	ID       int64  `json:"id"`
	Name     string `json:"first_name"`
	Language string `json:"language_code"`
}

type chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

func (c chat) isPrivateFor(u user) bool {
	return c.Type == "private" && u.ID > 0 && c.ID == u.ID
}

type photoSize struct {
	ID     string `json:"file_id"`
	Width  int32  `json:"width"`
	Height int32  `json:"height"`
	Size   int64  `json:"file_size"`
}

func (p photoSize) area() int64 { return int64(p.Width) * int64(p.Height) }

func largestPhoto(photos []photoSize) string {
	var best photoSize
	for _, p := range photos {
		if p.ID != "" && (best.ID == "" || p.area() > best.area() ||
			(p.area() == best.area() && p.Size >= best.Size)) {
			best = p
		}
	}
	return best.ID
}

type wireUpdate struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		From     user        `json:"from"`
		Chat     chat        `json:"chat"`
		Text     string      `json:"text"`
		Photo    []photoSize `json:"photo"`
		Document *struct {
			ID       string `json:"file_id"`
			MIMEType string `json:"mime_type"`
		} `json:"document"`
		ForwardOrigin json.RawMessage `json:"forward_origin"`
		LegacyForward json.RawMessage `json:"forward_from"`
		UsersShared   json.RawMessage `json:"users_shared"`
	} `json:"message"`
	Callback *struct {
		ID      string `json:"id"`
		From    user   `json:"from"`
		Data    string `json:"data"`
		Message struct {
			Chat chat   `json:"chat"`
			ID   int64  `json:"message_id"`
			Date int64  `json:"date"`
			Text string `json:"text"`
		} `json:"message"`
	} `json:"callback_query"`
}

func (w wireUpdate) update() Update {
	u := Update{ID: w.ID}
	if m := w.Message; m != nil {
		if !m.Chat.isPrivateFor(m.From) {
			return u
		}
		u.Forward = decodeForward(m.ForwardOrigin, m.LegacyForward)
		if u.Forward == nil {
			u.Shared = decodeShared(m.UsersShared)
		}
		photoID := largestPhoto(m.Photo)
		if d := m.Document; photoID == "" && d != nil && (d.MIMEType == "image/png" || d.MIMEType == "image/jpeg") {
			photoID = d.ID
		}
		if m.Text != "" || photoID != "" || u.Forward != nil || u.Shared != nil {
			u.UserID, u.Name, u.Language = m.From.ID, m.From.Name, m.From.Language
			u.Text, u.PhotoID = m.Text, photoID
		}
	} else if q := w.Callback; q != nil && q.Message.Chat.isPrivateFor(q.From) && q.ID != "" && q.Data != "" {
		u.UserID, u.Name, u.Language = q.From.ID, q.From.Name, q.From.Language
		u.CallbackID, u.Data = q.ID, q.Data
		if m := q.Message; m.ID > 0 && m.Date > 0 {
			u.OriginID = m.ID
			if m.Text != "" && !strings.Contains(m.Text, "?start=") {
				u.MessageID = m.ID
			}
		}
	}
	return u
}

func (c *Client) Updates(ctx context.Context, offset int64) ([]Update, error) {
	params := map[string]any{
		"offset":          offset,
		"timeout":         25,
		"allowed_updates": []string{"message", "callback_query"},
	}
	var result []wireUpdate
	if err := c.call(ctx, "getUpdates", params, &result); err != nil {
		return nil, err
	}
	updates := make([]Update, len(result))
	for i, w := range result {
		updates[i] = w.update()
	}
	return updates, nil
}
