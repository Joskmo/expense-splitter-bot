package telegram_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

func TestUpdatesCallbackOriginID(t *testing.T) {
	const ownChat = `"chat":{"id":42,"type":"private"}`
	const groupChat = `"chat":{"id":-43,"type":"group"}`
	const otherChat = `"chat":{"id":43,"type":"private"}`
	const linkText = `,"text":"Join: https://t.me/expense_bot?start=event42"`

	for _, tc := range []struct {
		name          string
		message       string
		wantOriginID  int64
		wantMessageID int64
		accepted      bool
	}{
		{"private invite", ownChat + `,"message_id":720,"date":1700000000` + linkText, 720, 0, true},
		{"private editable text", ownChat + `,"message_id":721,"date":1700000000,"text":"Balance"`, 721, 721, true},
		{"private caption", ownChat + `,"message_id":722,"date":1700000000,"caption":"Receipt"`, 722, 0, true},
		{"inaccessible message", ownChat + `,"message_id":720,"date":0`, 0, 0, true},
		{"zero message ID", ownChat + `,"message_id":0,"date":1700000000` + linkText, 0, 0, true},
		{"group invite", groupChat + `,"message_id":720,"date":1700000000` + linkText, 0, 0, false},
		{"another user's private chat", otherChat + `,"message_id":720,"date":1700000000` + linkText, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newUXWireClient(t, "getUpdates", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":501,"callback_query":{"id":"cb501","from":{"id":42},"data":"balance","message":{%s}}}]}`, tc.message)
			})
			updates, err := c.Updates(t.Context(), 500)
			if err != nil {
				t.Fatal(err)
			}
			if len(updates) != 1 {
				t.Fatalf("got %d updates, want one", len(updates))
			}
			got := updates[0]
			if got.OriginID != tc.wantOriginID || got.MessageID != tc.wantMessageID {
				t.Errorf("(OriginID, MessageID) = (%d, %d), want (%d, %d)", got.OriginID, got.MessageID, tc.wantOriginID, tc.wantMessageID)
			}
			if tc.accepted {
				if got.UserID != 42 || got.CallbackID != "cb501" || got.Data != "balance" {
					t.Errorf("callback routing changed: %+v", got)
				}
			} else if want := (telegram.Update{ID: 501}); got != want {
				t.Errorf("filtered callback = %+v, want %+v", got, want)
			}
		})
	}
}
