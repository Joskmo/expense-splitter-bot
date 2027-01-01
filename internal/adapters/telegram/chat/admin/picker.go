package admin

import (
	"context"
	"crypto/rand"
	"encoding/binary"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
)

// Picker is the optional Telegram reply-keyboard delivery port.
type Picker interface {
	PickUser(ctx context.Context, uid int64, requestID int32, prompt, label string) error
	RemovePicker(ctx context.Context, uid int64, text string) error
}

func (f flow) pickTarget(d *Dialog) error {
	if f.Picker == nil || d.input == 0 {
		return f.Stale()
	}
	m := messages(f.m)
	var requestID int32
	for requestID == 0 || requestID == d.pickerRequestID {
		var data [4]byte
		rand.Read(data[:])
		requestID = int32(binary.BigEndian.Uint32(data[:]) & (1<<31 - 1))
	}
	d.pickerRequestID = requestID
	if f.Picker.PickUser(f.ctx, f.u.UserID, requestID, m.PickerPrompt, m.Choose) != nil {
		// A failed response can still mean Telegram received the message.
		d.ClosePicker(f.ctx, f.u.UserID, f.m, f.Picker)
		return f.retryTarget(d, m.PickerFailed)
	}
	return nil
}

func (f flow) sharedTarget(d *Dialog) error {
	s := f.u.Shared
	if d.input == 0 || d.pickerRequestID <= 0 || s.RequestID != d.pickerRequestID {
		return nil
	}
	// Consume the request even if Telegram did not return a usable target.
	d.ClosePicker(f.ctx, f.u.UserID, f.m, f.Picker)
	return f.identifiedTarget(d, s.ID, s.Name, s.Username)
}

// ClosePicker invalidates the current picker before removing its reply keyboard.
func (d *Dialog) ClosePicker(ctx context.Context, uid int64, m *i18n.Messages, picker Picker) {
	if d.pickerRequestID == 0 {
		return
	}
	d.pickerRequestID = 0
	if picker != nil {
		// The request stays invalid even if the keyboard could not be removed.
		_ = picker.RemovePicker(ctx, uid, messages(m).PickerClosed)
	}
}
