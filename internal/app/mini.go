package app

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

func (b *Bot) Mini(ctx context.Context, u MiniUser, in MiniInput) (MiniOutput, error) {
	if in.Action == "scan" {
		return b.miniScanAction(ctx, u, in)
	}
	if !b.mu.TryLock() {
		return MiniOutput{}, MiniError("busy")
	}
	defer b.mu.Unlock()

	r, err := b.miniRequest(ctx, u)
	if err != nil {
		return MiniOutput{}, err
	}
	switch in.Action {
	case "adminList", "adminApprove", "adminBlock", "adminRestore":
		return r.miniAdmin(in)
	case "list":
		return r.miniOutput(nil)
	case "create":
		e, err := r.miniCreate(in)
		if err != nil {
			return MiniOutput{}, err
		}
		return r.miniOutput(e)
	}

	switch in.Action {
	case "open", "draft", "addMember", "reissue", "kick", "settings", "manual", "save", "edit", "delete", "restore", "purge":
	default:
		return MiniOutput{}, MiniError("invalid")
	}
	e, err := r.miniLoad(in.EventID)
	if err != nil {
		return MiniOutput{}, err
	}
	var draft *MiniDraft
	var invite string
	switch in.Action {
	case "open":
	case "draft":
		draft, err = r.miniDraft(e, in)
	default:
		invite, err = r.miniWrite(in)
		if err == nil {
			e, err = r.miniLoad(in.EventID)
			if err == nil && (in.Action != "save" || in.DraftID == "") {
				// Build the Mini response before the best-effort edit, still under b.mu.
				defer r.refreshMiniCard(e, in)
			}
		}
	}
	if err != nil {
		return MiniOutput{}, miniPublicError(err)
	}
	out, err := r.miniOutput(e)
	if err != nil {
		return MiniOutput{}, err
	}
	out.Draft, out.Invite, out.Saved = draft, invite, in.Action == "save"
	return out, nil
}

// miniRequest admits only existing users, without chat, invitations or dialogue changes.
func (b *Bot) miniRequest(ctx context.Context, u MiniUser) (request, error) {
	r := request{Bot: b, ctx: ctx, u: telegram.Update{UserID: u.ID, Name: u.Name, Language: u.Language}}
	if u.ID <= 0 || u.ID > maxAccessAdminID {
		return request{}, MiniError("auth")
	}
	if b.acl == nil || b.adminID <= 0 || b.adminID > maxAccessAdminID {
		return request{}, MiniError("unavailable")
	}
	if !r.isAdmin() {
		user, found, err := r.acl.User(ctx, u.ID)
		if err != nil {
			return request{}, MiniError("unavailable")
		}
		if !found || user.Blocked {
			return request{}, MiniError("denied")
		}
		if user.Guest {
			ids, err := r.acl.GuestEvents(ctx, u.ID)
			if err != nil {
				return request{}, MiniError("unavailable")
			}
			r.guest, r.hostRequested = true, user.Requested
			r.scopes = make(map[string]bool, len(ids))
			for _, id := range ids {
				r.scopes[id] = true
			}
		}
	}
	lang, err := r.repo.Language(ctx, u.ID)
	if err != nil {
		return request{}, MiniError("unavailable")
	}
	r.m = localized(lang, u.Language)
	return r, nil
}

func (r request) miniLoad(id string) (*domain.Event, error) {
	if id == "" {
		return nil, MiniError("invalid")
	}
	if !r.allowsEvent(id) {
		return nil, MiniError("denied")
	}
	e, err := r.repo.Get(r.ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, MiniError("unavailable")
	}
	if err != nil || e == nil || e.ID != id || !r.canAccess(e, false) {
		return nil, MiniError("denied")
	}
	return e, nil
}

func (r request) miniOutput(e *domain.Event) (MiniOutput, error) {
	events, err := r.visibleEvents()
	if err != nil {
		return MiniOutput{}, MiniError("unavailable")
	}
	out := MiniOutput{
		Language:          "en",
		CanCreate:         !r.guest,
		Admin:             r.isAdmin(),
		Events:            make([]MiniSummary, 0, len(events)),
		SuggestedCurrency: domain.CurrencyForLanguage(r.u.Language),
	}
	if r.m == &ru {
		out.Language = "ru"
	}
	for i := range events {
		if r.canAccess(&events[i], false) {
			out.Events = append(out.Events, r.miniSummary(&events[i]))
		}
	}
	if e != nil {
		out.Event = r.miniEvent(e)
	}
	return out, nil
}

func (r request) miniCreate(in MiniInput) (*domain.Event, error) {
	if r.guest {
		return nil, MiniError("denied")
	}
	if !miniValidRequestID(in.RequestID) {
		return nil, MiniError("invalid")
	}
	// The event ID itself is the durable create key, scoped to this actor.
	id := domain.Hash("mini:event:" + strconv.FormatInt(r.u.UserID, 10) + ":" + in.RequestID)[:26]
	existing, err := r.repo.Get(r.ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, MiniError("unavailable")
	}
	if existing != nil {
		if existing.ID != id || !r.canAccess(existing, true) {
			return nil, MiniError("denied")
		}
		return existing, nil
	}

	name := strings.TrimSpace(r.u.Name)
	if name == "" {
		name = r.m.owner
	}
	if runes := []rune(name); len(runes) > 48 {
		name = strings.TrimSpace(string(runes[:48]))
	}
	e, err := domain.NewEvent(id, in.Title, r.u.UserID, name)
	if err != nil {
		return nil, MiniError("invalid")
	}
	if err := e.SetCurrency(r.u.UserID, in.Currency); err != nil {
		return nil, MiniError("currency")
	}
	if err := r.repo.Create(r.ctx, e); err != nil {
		return nil, MiniError("unavailable")
	}
	return e, nil
}

func miniValidRequestID(id string) bool {
	if len(id) < 16 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func miniPublicError(err error) MiniError {
	var code MiniError
	if errors.As(err, &code) {
		switch code {
		case "auth", "denied", "stale", "invalid", "busy", "quota", "unreadable", "currency", "unavailable", "limited":
			return code
		}
	}
	return MiniError("unavailable")
}
