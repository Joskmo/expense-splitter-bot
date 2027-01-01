package miniapp

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (r request) miniWrite(in MiniInput) (string, error) {
	var chatDraft *telegram.Draft
	if in.Action == "save" && in.DraftID != "" {
		draft, ok := r.chatDraft(in.EventID, in.DraftID)
		if !ok {
			return "", MiniError("stale")
		}
		chatDraft = &draft
	}
	owner := in.Action == "addMember" || in.Action == "reissue" || in.Action == "kick" || in.Action == "settings"
	var invite string
	var savedAmount int64
	err := r.UpdateEvent(r.ctx, r.repo, in.EventID, owner, func(e *domain.Event) error {
		now := time.Now().UTC()
		switch in.Action {
		case "addMember", "reissue", "kick", "settings":
			var err error
			invite, err = r.miniWritePeople(e, in, now)
			return err
		case "manual":
			return r.miniWriteManual(e, in, now)
		case "save":
			var err error
			savedAmount, err = r.miniWriteSave(e, in, chatDraft, now)
			return err
		case "edit", "delete", "restore", "purge":
			return r.miniWriteChange(e, in, now)
		default:
			return MiniError("invalid")
		}
	})
	if err != nil {
		var code MiniError
		switch {
		case errors.As(err, &code):
			return "", code
		case errors.Is(err, application.ErrDenied), errors.Is(err, application.ErrNotFound):
			return "", MiniError("denied")
		default:
			return "", MiniError("unavailable")
		}
	}
	if chatDraft != nil {
		r.chat.Saved(r.ctx, r.Actor, r.lang, in.EventID, in.Currency, savedAmount)
	}
	return invite, nil
}

func (r request) miniWritePeople(e *domain.Event, in MiniInput, now time.Time) (string, error) {
	uid := r.ID
	switch in.Action {
	case "settings":
		if err := e.SetDays(uid, in.Days); err != nil {
			return "", MiniError("invalid")
		}
		if in.Currency != "" && len(e.Expenses) == 0 {
			if err := e.SetCurrency(uid, in.Currency); err != nil {
				return "", MiniError("currency")
			}
		}
		return "", nil
	case "kick":
		if err := e.Kick(uid, in.Member); err != nil {
			return "", MiniError("stale")
		}
		return "", nil
	}

	seat := in.Member
	if in.Action == "addMember" {
		var err error
		seat, err = e.Add(uid, in.Name, in.Sponsor)
		if err != nil {
			return "", MiniError("invalid")
		}
		if in.Sponsor != 0 {
			return "", nil
		}
	}
	username := strings.TrimPrefix(r.username, "@")
	if len(username) < 5 || len(username) > 32 || !application.ValidToken(username) || strings.Contains(username, "-") {
		return "", MiniError("unavailable")
	}
	token, err := e.Issue(uid, seat, now)
	if err != nil {
		return "", MiniError("stale")
	}
	return "https://t.me/" + username + "?start=" + token, nil
}

func (r request) miniWriteManual(e *domain.Event, in MiniInput, now time.Time) error {
	if err := miniWriteSnapshot(e, in); err != nil {
		return err
	}
	if !miniValidRequestID(in.RequestID) {
		return MiniError("invalid")
	}
	draft := domain.ExpenseDraft{Amount: in.Amount, Comment: strings.TrimSpace(in.Comment)}
	return miniWriteExpenseError(e.RecordDraft(r.ID, r.miniWriteKey(in.RequestID), draft, now))
}

func (r request) miniWriteChange(e *domain.Event, in MiniInput, now time.Time) error {
	x, err := r.miniWriteExpenseAt(e, in)
	if err != nil {
		return err
	}
	uid := r.ID
	switch in.Action {
	case "edit":
		if x.Deleted {
			return MiniError("stale")
		}
		if x.IsReceipt() {
			return MiniError("invalid")
		}
		if in.Currency != e.CurrencyCode() {
			return MiniError("currency")
		}
		draft := domain.ExpenseDraft{Amount: in.Amount, Comment: strings.TrimSpace(in.Comment)}
		return miniWriteExpenseError(e.Revise(uid, x.Key, in.Version, draft, now))
	case "delete", "restore":
		if x.Deleted == (in.Action == "delete") {
			return MiniError("stale")
		}
		return miniWriteExpenseError(e.SetDeleted(uid, x.Key, in.Version, in.Action == "delete", now))
	case "purge":
		return miniWriteExpenseError(e.PurgeReceipt(uid, x.Key, in.Version))
	default:
		return MiniError("invalid")
	}
}

func (r request) miniWriteExpenseAt(e *domain.Event, in MiniInput) (*domain.Expense, error) {
	i := slices.Index(e.ExpenseNumbers(), in.Number)
	if i < 0 {
		return nil, MiniError("stale")
	}
	x := &e.Expenses[i]
	if in.Action == "purge" {
		if !r.CanPurge(e, x) {
			return nil, MiniError("denied")
		}
	} else if !r.IsPayer(e, x) {
		return nil, MiniError("denied")
	}
	if in.Version != x.Version() {
		return nil, MiniError("stale")
	}
	return x, nil
}

func miniWriteSnapshot(e *domain.Event, in MiniInput) error {
	if in.Currency != e.CurrencyCode() {
		return MiniError("currency")
	}
	if in.Token == "" || in.Token != application.Snapshot(e) {
		return MiniError("stale")
	}
	return nil
}

func (r request) miniWriteKey(id string) string {
	return "mini:" + strconv.FormatInt(r.ID, 10) + ":" + id
}

func miniWriteExpenseError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrExpenseDenied):
		return MiniError("denied")
	case errors.Is(err, domain.ErrExpenseStale), errors.Is(err, domain.ErrDuplicate):
		return MiniError("stale")
	default:
		return MiniError("invalid")
	}
}
