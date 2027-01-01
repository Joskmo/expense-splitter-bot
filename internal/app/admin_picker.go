package app

import (
	"context"
	"crypto/rand"
	"encoding/binary"
)

type adminUserPicker interface {
	PickUser(ctx context.Context, uid int64, requestID int32, prompt, label string) error
	RemovePicker(ctx context.Context, uid int64, text string) error
}

func (r request) adminPickTarget(d *adminDialog) error {
	picker, supported := r.tg.(adminUserPicker)
	if !supported || d.input == 0 {
		return r.stale()
	}
	m := r.adminMessages()
	var requestID int32
	for requestID == 0 || requestID == d.pickerRequestID {
		var data [4]byte
		rand.Read(data[:])
		requestID = int32(binary.BigEndian.Uint32(data[:]) & (1<<31 - 1))
	}
	d.pickerRequestID = requestID
	if picker.PickUser(r.ctx, r.u.UserID, requestID, m.pickerPrompt, m.choose) != nil {
		// A failed response can still mean Telegram received the message.
		r.adminClosePicker(d)
		return r.adminRetryTarget(d, m.pickerFailed)
	}
	return nil
}

func (r request) adminSharedTarget(d *adminDialog) error {
	s := r.u.Shared
	if d.input == 0 || d.pickerRequestID <= 0 || s.RequestID != d.pickerRequestID {
		return nil
	}
	// Consume the request even if Telegram did not return a usable target.
	r.adminClosePicker(d)
	return r.adminIdentifiedTarget(d, s.ID, s.Name, s.Username)
}

func (r request) adminClosePicker(d *adminDialog) {
	if d.pickerRequestID == 0 {
		return
	}
	d.pickerRequestID = 0
	if picker, ok := r.tg.(adminUserPicker); ok {
		// Ignore delivery errors: the old request must remain invalid even if the keyboard stays visible.
		_ = picker.RemovePicker(r.ctx, r.u.UserID, r.adminMessages().pickerClosed)
	}
}
