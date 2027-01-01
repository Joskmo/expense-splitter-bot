package app

import (
	"errors"
	"net/url"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

// EnableMini configures the HTTPS origin used by chat buttons to open the Mini App.
func (b *Bot) EnableMini(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.Path != "" || u.ForceQuery || u.RawQuery != "" || strings.Contains(raw, "#") {
		return errors.New("Mini App URL must be an HTTPS origin without credentials, path, query or fragment")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.miniURL = u.String()
	return nil
}

func (r request) miniButton(query url.Values) []telegram.Button {
	if r.miniURL == "" {
		return nil
	}
	link := r.miniURL + "/"
	if encoded := query.Encode(); encoded != "" {
		link += "?" + encoded
	}
	var text string
	switch {
	case query.Has("draft"):
		text = r.revisionText("Open editor", "Открыть редактор")
	case query.Has("expense"):
		text = r.revisionText("Edit in app", "Изменить в приложении")
	case query.Has("event"):
		text = r.revisionText("Event overview", "Обзор события")
	default:
		text = r.revisionText("Events in app", "Все события в приложении")
	}
	return []telegram.Button{{
		Text:   text,
		Style:  "primary",
		WebApp: &telegram.WebAppInfo{URL: link},
	}}
}
