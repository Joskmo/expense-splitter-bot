package miniapp

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Chat bridges Mini App actions to the actor's current chat session.
// Calls are made while holding the applicable Users lane.
type Chat interface {
	Draft(uid int64, eventID, nonce string) (telegram.Draft, bool)
	Saved(ctx context.Context, a application.Actor, lang, eventID, currency string, amount int64)
	Refresh(ctx context.Context, a application.Actor, lang string, e *domain.Event, action string, number int)
	Invalidate(uid int64)
}

type Service struct {
	repo     application.Repository
	scanner  application.Scanner
	username string
	adminID  int64
	acl      access.Store
	runtime  *coordination.Runtime
	chat     Chat

	rateMu sync.Mutex
	rates  map[int64]scanRate
}

func New(repo application.Repository, scanner application.Scanner, username string, adminID int64, acl access.Store, rt *coordination.Runtime, chat Chat) *Service {
	return &Service{repo: repo, scanner: scanner, username: username, adminID: adminID, acl: acl, runtime: rt, chat: chat}
}

type request struct {
	*Service
	application.Actor
	ctx  context.Context
	m    *i18n.Messages
	lang string
}

func (r request) isAdmin() bool { return r.ID == r.adminID }

func (s *Service) Mini(ctx context.Context, u MiniUser, in MiniInput) (MiniOutput, error) {
	if in.Action == "scan" {
		return s.scanAction(ctx, u, in)
	}
	lease, ok := s.runtime.Users.Try(u.ID)
	if !ok {
		return MiniOutput{}, MiniError("busy")
	}
	defer lease.Release()

	r, err := s.admit(ctx, u)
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
			if err == nil && r.chat != nil && (in.Action != "save" || in.DraftID == "") {
				// Build the response before the best-effort chat edit, still in the user lane.
				defer r.chat.Refresh(r.ctx, r.Actor, r.lang, e, in.Action, in.Number)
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

// admit checks existing access without changing chat state or redeeming invites.
func (s *Service) admit(ctx context.Context, u MiniUser) (request, error) {
	if u.ID <= 0 || u.ID > application.MaxAdminID {
		return request{}, MiniError("auth")
	}
	a := application.Actor{ID: u.ID, Name: u.Name, Language: u.Language}
	a, found, blocked, err := application.LookupActor(ctx, s.acl, s.adminID, a)
	if err != nil {
		return request{}, MiniError("unavailable")
	}
	if !found || blocked {
		return request{}, MiniError("denied")
	}
	override, err := s.repo.Language(ctx, a.ID)
	if err != nil {
		return request{}, MiniError("unavailable")
	}
	m := i18n.Localized(override, a.Language)
	lang := "en"
	if m == &i18n.RU {
		lang = "ru"
	}
	return request{Service: s, Actor: a, ctx: ctx, m: m, lang: lang}, nil
}

func (r request) miniLoad(id string) (*domain.Event, error) {
	e, err := r.Actor.Open(r.ctx, r.repo, id)
	if err != nil {
		return nil, miniActorError(err)
	}
	return e, nil
}

func (r request) miniOutput(e *domain.Event) (MiniOutput, error) {
	events, err := r.VisibleEvents(r.ctx, r.repo)
	if err != nil {
		return MiniOutput{}, MiniError("unavailable")
	}
	out := MiniOutput{
		Language:          r.lang,
		CanCreate:         !r.Guest,
		Admin:             r.isAdmin(),
		Events:            make([]MiniSummary, 0, len(events)),
		SuggestedCurrency: domain.CurrencyForLanguage(r.Language),
	}
	for i := range events {
		if r.CanAccess(&events[i], false) {
			out.Events = append(out.Events, r.miniSummary(&events[i]))
		}
	}
	if e != nil {
		out.Event = r.miniEvent(e)
	}
	return out, nil
}

func (r request) miniCreate(in MiniInput) (*domain.Event, error) {
	if r.Guest {
		return nil, MiniError("denied")
	}
	if !application.ValidRequestID(in.RequestID) {
		return nil, MiniError("invalid")
	}
	// The event ID itself is the durable create key, scoped to this actor.
	id := domain.Hash("mini:event:" + strconv.FormatInt(r.ID, 10) + ":" + in.RequestID)[:26]
	e, err := r.Actor.Create(r.ctx, r.repo, application.EventSpec{
		ID:            id,
		Title:         in.Title,
		FallbackName:  r.m.Owner,
		Currency:      in.Currency,
		ReuseExisting: true,
	})
	if err != nil {
		return nil, miniActorError(err)
	}
	return e, nil
}

func miniActorError(err error) MiniError {
	switch {
	case errors.Is(err, application.ErrDenied):
		return MiniError("denied")
	case errors.Is(err, application.ErrInvalid):
		return MiniError("invalid")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return MiniError("currency")
	case errors.Is(err, domain.ErrExpenseStale), errors.Is(err, domain.ErrDuplicate):
		return MiniError("stale")
	default:
		return miniPublicError(err)
	}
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
