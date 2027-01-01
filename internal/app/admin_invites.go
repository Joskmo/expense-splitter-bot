package app

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (r request) adminIssueInvite(target int64) error {
	if target < 0 || target == r.adminID {
		return r.stale()
	}
	var random [24]byte
	rand.Read(random[:])
	payload := access.Prefix + base64.RawURLEncoding.EncodeToString(random[:])
	expires := time.Now().UTC().Add(access.Lifetime)
	id, err := r.acl.AddInvite(r.ctx, domain.Hash(payload), target, expires)
	if err != nil {
		return r.storageError()
	}
	link := "https://t.me/" + strings.TrimPrefix(r.username, "@") + "?start=" + payload
	text := r.adminMessages().issued + "\n" + r.adminInviteDetails(access.Invite{ID: id, Target: target, Expires: expires})
	return r.show(nil, text+"\n\n"+link, r.adminBack())
}

func (r request) adminInviteList(page int) error {
	invites, err := r.acl.Invites(r.ctx, time.Now())
	if err != nil {
		return r.storageError()
	}
	m := r.adminMessages()
	last := max(0, len(invites)-1) / pageSize
	page = min(page, last)
	from, to, _ := pageBounds(len(invites), page)
	text := m.noLinks
	if len(invites) > 0 {
		text = fmt.Sprintf("%s · %d/%d", m.links, page+1, last+1)
	}
	d := &adminDialog{}
	rows := make([][]telegram.Button, 0, to-from+2)
	for _, inv := range invites[from:to] {
		text += "\n" + r.adminInviteDetails(inv)
		rows = append(rows, d.row(fmt.Sprintf("%s #%d", m.revoke, inv.ID), adminAction{kind: adminAskRevoke, id: inv.ID}))
	}
	rows = append(rows, r.adminPage(d, adminLinks, page, last), r.adminBack())
	return r.show(&dialogue{admin: d}, text, rows...)
}

func (r request) adminInviteDetails(inv access.Invite) string {
	m := r.adminMessages()
	target := m.anyUser
	if inv.Target != 0 {
		target = fmt.Sprintf("Telegram ID %d", inv.Target)
	}
	return fmt.Sprintf("#%d · %s · %s %s", inv.ID, target, m.expires, inv.Expires.UTC().Format("2006-01-02 15:04:05 UTC"))
}

func (r request) adminPendingInvite(id int64) (access.Invite, bool, error) {
	invites, err := r.acl.Invites(r.ctx, time.Now())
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

func (r request) adminConfirmRevoke(id int64) error {
	inv, found, err := r.adminPendingInvite(id)
	if err != nil {
		return r.storageError()
	}
	if !found {
		return r.show(nil, r.adminMessages().linkGone, r.adminBack())
	}
	return r.adminConfirm(r.adminMessages().confirmRevoke+"\n"+r.adminInviteDetails(inv), adminAction{kind: adminRevoke, id: id})
}

func (r request) adminRevokeInvite(id int64) error {
	_, pending, err := r.adminPendingInvite(id)
	if err != nil {
		return r.storageError()
	}
	m := r.adminMessages()
	if !pending {
		return r.show(nil, m.linkGone, r.adminBack())
	}
	revoked, err := r.acl.RevokeInvite(r.ctx, id)
	if err != nil {
		return r.storageError()
	}
	if !revoked {
		return r.show(nil, m.linkGone, r.adminBack())
	}
	return r.show(nil, fmt.Sprintf(m.revoked, id), r.adminBack())
}
