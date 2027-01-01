package admin

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (f flow) issueInvite(target int64) error {
	if target < 0 || target == f.AdminID {
		return f.Stale()
	}
	var random [24]byte
	rand.Read(random[:])
	payload := access.Prefix + base64.RawURLEncoding.EncodeToString(random[:])
	expires := time.Now().UTC().Add(access.Lifetime)
	id, err := f.ACL.AddInvite(f.ctx, domain.Hash(payload), target, expires)
	if err != nil {
		return f.StorageError()
	}
	link := "https://t.me/" + strings.TrimPrefix(f.Username, "@") + "?start=" + payload
	text := messages(f.m).Issued + "\n" + f.inviteDetails(access.Invite{ID: id, Target: target, Expires: expires})
	return f.Show(nil, text+"\n\n"+link, f.back())
}

func (f flow) inviteList(page int) error {
	invites, err := f.ACL.Invites(f.ctx, time.Now())
	if err != nil {
		return f.StorageError()
	}
	m := messages(f.m)
	page, last, from, to := pageBounds(len(invites), page)
	text := m.NoLinks
	if len(invites) > 0 {
		text = fmt.Sprintf("%s · %d/%d", m.Links, page+1, last+1)
	}
	d := &Dialog{}
	rows := make([][]telegram.Button, 0, to-from+2)
	for _, inv := range invites[from:to] {
		text += "\n" + f.inviteDetails(inv)
		rows = append(rows, d.row(fmt.Sprintf("%s #%d", m.Revoke, inv.ID), action{kind: actionAskRevoke, id: inv.ID}))
	}
	rows = append(rows, f.page(d, actionLinks, page, last), f.back())
	return f.Show(d, text, rows...)
}

func (f flow) inviteDetails(inv access.Invite) string {
	m := messages(f.m)
	target := m.AnyUser
	if inv.Target != 0 {
		target = fmt.Sprintf("Telegram ID %d", inv.Target)
	}
	return fmt.Sprintf("#%d · %s · %s %s", inv.ID, target, m.Expires, inv.Expires.UTC().Format("2006-01-02 15:04:05 UTC"))
}

func (f flow) pendingInvite(id int64) (access.Invite, bool, error) {
	invites, err := f.ACL.Invites(f.ctx, time.Now())
	if err != nil {
		return access.Invite{}, false, err
	}
	for _, inv := range invites {
		if inv.ID == id {
			return inv, true, nil
		}
	}
	return access.Invite{}, false, nil
}

func (f flow) confirmRevoke(id int64) error {
	inv, found, err := f.pendingInvite(id)
	if err != nil {
		return f.StorageError()
	}
	if !found {
		return f.Show(nil, messages(f.m).LinkGone, f.back())
	}
	return f.confirm(&Dialog{}, messages(f.m).ConfirmRevoke+"\n"+f.inviteDetails(inv), action{kind: actionRevoke, id: id})
}

func (f flow) revokeInvite(id int64) error {
	_, pending, err := f.pendingInvite(id)
	if err != nil {
		return f.StorageError()
	}
	m := messages(f.m)
	if !pending {
		return f.Show(nil, m.LinkGone, f.back())
	}
	revoked, err := f.ACL.RevokeInvite(f.ctx, id)
	if err != nil {
		return f.StorageError()
	}
	if !revoked {
		return f.Show(nil, m.LinkGone, f.back())
	}
	return f.Show(nil, fmt.Sprintf(m.Revoked, id), f.back())
}
