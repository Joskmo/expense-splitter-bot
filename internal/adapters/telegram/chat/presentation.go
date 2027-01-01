package chat

import (
	"context"
	"slices"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
)

type messageEditor interface {
	Edit(context.Context, int64, int64, string, [][]telegram.Button) error
}

type progressSender interface {
	Progress(context.Context, int64, string) (int64, error)
}

func (r request) renderedKeyboard(rows [][]telegram.Button) [][]telegram.Button {
	// Generated IDs fit; also guard IDs supplied by other repositories.
	keyboard := rows[:0]
	for _, row := range rows {
		row = slices.DeleteFunc(row, func(b telegram.Button) bool {
			if b.WebApp == nil {
				return len(b.Data) == 0 || len(b.Data) > 64
			}
			base, _, _ := strings.Cut(b.WebApp.URL, "?")
			return r.miniURL == "" || b.Data != "" || base != r.miniURL+"/" || strings.Contains(b.WebApp.URL, "#")
		})
		if len(row) != 0 {
			keyboard = append(keyboard, row)
		}
	}
	return keyboard
}

func (r request) say(text string, rows ...[]telegram.Button) error {
	keyboard := r.renderedKeyboard(rows)
	store, messenger, tracked := r.keyboardPorts()
	if r.editMessageID > 0 && !strings.Contains(text, "?start=") {
		if editor, ok := r.tg.(messageEditor); ok && editor.Edit(r.ctx, r.u.UserID, r.editMessageID, text, keyboard) == nil {
			if tracked {
				if len(keyboard) == 0 {
					r.forgetEditedKeyboard(store)
					if r.storedCard().mid == r.editMessageID {
						r.storeCard(miniCard{})
					}
				} else {
					r.recordKeyboard(store, messenger, r.editMessageID)
					r.rememberMiniCard(r.editMessageID)
				}
			}
			return nil
		}
	}
	if tracked && len(keyboard) != 0 {
		mid, err := messenger.SendScreen(r.ctx, r.u.UserID, text, keyboard)
		if err != nil {
			return errSend
		}
		r.recordKeyboard(store, messenger, mid)
		r.rememberMiniCard(mid)
		return nil
	}
	if r.tg.Send(r.ctx, r.u.UserID, text, keyboard) != nil {
		return errSend
	}
	return nil
}

func (r request) sayNew(text string, rows ...[]telegram.Button) error {
	r.editMessageID = 0
	return r.say(text, rows...)
}

func (r request) denied() error { return r.sayNew(r.m.Denied, r.homeButton()) }
func (r request) stale() error  { return r.sayNew(r.m.Stale, r.homeButton()) }

func (r request) photoHelp() error {
	text := "Choose an event, then tap “" + r.m.Scan + "” and send your photo."
	if r.m == &i18n.RU {
		text = "Выберите событие, затем нажмите «" + r.m.Scan + "» и отправьте фото."
	}
	return r.say(text, button(r.m.Events, "events"))
}

func (r request) withScanProgress() request {
	progress, ok := r.tg.(progressSender)
	if !ok {
		return r
	}
	text := "Reading the receipt…"
	if r.m == &i18n.RU {
		text = "Читаю чек…"
	}
	if id, err := progress.Progress(r.ctx, r.u.UserID, text); err == nil && id > 0 {
		r.editMessageID = id
	}
	return r
}
