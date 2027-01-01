package chat

import (
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/chat/admin"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

func (r request) adminDialog() *admin.Dialog {
	if d := r.dialog(); d != nil {
		return d.admin
	}
	return nil
}

func (r request) adminRoute() (bool, error) {
	picker, _ := r.tg.(admin.Picker)
	h := admin.Handler{
		AdminID:  r.adminID,
		Username: r.username,
		ACL:      r.acl,
		AcquireUser: func(id int64) (func(), error) {
			lease, err := r.runtime.Users.Acquire(r.ctx, id)
			if err != nil {
				return nil, err
			}
			return lease.Release, nil
		},
		Invalidate: r.Invalidate,
		Delivery: admin.Delivery{
			Show: r.showAdmin, Say: r.say, Clear: r.clear,
			Denied: r.denied, Stale: r.stale, StorageError: r.storageError,
			HomeButton: r.homeButton, Picker: picker,
		},
	}
	return h.Handle(r.ctx, r.u, r.adminDialog(), r.m)
}

func (r request) showAdmin(d *admin.Dialog, text string, rows ...[]telegram.Button) error {
	if d == nil {
		return r.show(nil, text, rows...)
	}
	return r.show(&dialogue{admin: d}, text, rows...)
}

func (r request) adminPendingTarget() string {
	if !r.isAdmin() {
		return ""
	}
	return r.adminDialog().PendingTarget(r.m)
}

func (r request) adminClosePicker(d *admin.Dialog) {
	picker, _ := r.tg.(admin.Picker)
	d.ClosePicker(r.ctx, r.u.UserID, r.m, picker)
}
