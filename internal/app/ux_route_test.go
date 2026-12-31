package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

type uxRouteCall struct {
	method string
	userID int64
	msgID  int64
}

type uxRouteWire struct {
	*contractWire
	deliver func(context.Context, int64, string, [][]telegram.Button) error
	editErr error
	calls   []uxRouteCall
}

func (w *uxRouteWire) Send(ctx context.Context, uid int64, text string, rows [][]telegram.Button) error {
	w.calls = append(w.calls, uxRouteCall{method: "send", userID: uid})
	return w.deliver(ctx, uid, text, rows)
}

func (w *uxRouteWire) Edit(ctx context.Context, uid, mid int64, text string, rows [][]telegram.Button) error {
	w.calls = append(w.calls, uxRouteCall{method: "edit", userID: uid, msgID: mid})
	if w.editErr != nil {
		return w.editErr
	}
	// Let the harness capture the visible screen without recording a Send call.
	return w.deliver(ctx, uid, text, rows)
}

func (w *uxRouteWire) requireCalls(t *testing.T, want ...uxRouteCall) {
	t.Helper()
	if len(w.calls) != len(want) {
		t.Fatalf("delivery calls = %+v, want %+v", w.calls, want)
	}
	for i, call := range w.calls {
		if call != want[i] {
			t.Fatalf("delivery calls = %+v, want %+v", w.calls, want)
		}
	}
	w.calls = nil
}

func uxRouteButton(t *testing.T, reply contractReply, data string, cues ...string) telegram.Button {
	t.Helper()
	for _, button := range reply.buttons {
		if button.Data == data {
			return button
		}
	}
	for _, button := range reply.buttons {
		label := strings.ToLower(button.Text)
		for _, cue := range cues {
			if strings.Contains(label, cue) {
				return button
			}
		}
	}
	t.Fatalf("no %s button among %+v", data, reply.buttons)
	return telegram.Button{}
}

func TestUXRouteOpensEventInPlaceWithSendFallback(t *testing.T) {
	const messageID int64 = 701
	edit := uxRouteCall{method: "edit", userID: contractOwner, msgID: messageID}
	send := uxRouteCall{method: "send", userID: contractOwner}
	for _, tc := range []struct {
		name  string
		msgID int64
		err   error
		want  []uxRouteCall
	}{
		{name: "editable", msgID: messageID, want: []uxRouteCall{edit}},
		{name: "edit rejected", msgID: messageID, err: errors.New("message cannot be edited"), want: []uxRouteCall{edit, send}},
		{name: "no message ID", want: []uxRouteCall{send}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newContractHarness(t)
			id := h.seed()
			wire := &uxRouteWire{contractWire: &h.wire, deliver: h.wire.Send, editErr: tc.err}
			h.bot = app.New(h.db, wire, &h.scan, contractUsername)

			reply := h.step(telegram.Update{UserID: contractOwner, MessageID: tc.msgID, Data: "open:" + id})
			wire.requireCalls(t, tc.want...)
			reply.contains(t, "Weekend Picnic")
			if len(reply.buttons) == 0 {
				t.Fatal("event screen has no actions")
			}
		})
	}
}

func TestUXRouteStaleEventOffersHomeWithoutEditing(t *testing.T) {
	previous := newContractHarness(t)
	staleOpen := "open:" + previous.seed()

	h := newContractHarness(t)
	wire := &uxRouteWire{contractWire: &h.wire, deliver: h.wire.Send}
	h.bot = app.New(h.db, wire, &h.scan, contractUsername)

	reply := h.step(telegram.Update{UserID: contractOwner, MessageID: 702, Data: staleOpen})
	wire.requireCalls(t, uxRouteCall{method: "send", userID: contractOwner})
	home := uxRouteButton(t, reply, "home", "home", "menu", "главн", "меню", "домой")
	if h.click(contractOwner, home.Data).text == "" {
		t.Fatal("Home did not open a screen")
	}
}

func TestUXRouteTextShortcutsSendNewScreens(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()
	wire := &uxRouteWire{contractWire: &h.wire, deliver: h.wire.Send}
	h.bot = app.New(h.db, wire, &h.scan, contractUsername)

	menu := h.step(telegram.Update{UserID: contractOwner, MessageID: 703, Text: "/menu"})
	wire.requireCalls(t, uxRouteCall{method: "send", userID: contractOwner})
	uxRouteButton(t, menu, "events", "my events", "events", "события")

	events := h.step(telegram.Update{UserID: contractOwner, MessageID: 704, Text: "/events"})
	wire.requireCalls(t, uxRouteCall{method: "send", userID: contractOwner})
	events.button(t, "open:"+id)
}

func TestUXRouteUnsolicitedPhotoOffersEventPicker(t *testing.T) {
	h := newContractHarness(t)
	id := h.seed()

	reply := h.photo("unsolicited-photo")
	events := uxRouteButton(t, reply, "events", "my events", "choose event", "pick event", "events", "выбрать событие", "события")
	h.click(contractOwner, events.Data).button(t, "open:"+id)
}
