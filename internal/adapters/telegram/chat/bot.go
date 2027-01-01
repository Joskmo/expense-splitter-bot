package chat

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
)

type Messenger interface {
	Send(context.Context, int64, string, [][]telegram.Button) error
	Answer(context.Context, string) error
	Photo(context.Context, string) ([]byte, error)
}

// Bot runs chat updates on keyed lanes shared with the Mini App.
type Bot struct {
	repo     application.Repository
	tg       Messenger
	scanner  application.Scanner
	username string
	adminID  int64
	acl      access.Store
	runtime  *coordination.Runtime

	sessions sync.Map // user ID -> session
	miniURL  atomic.Pointer[string]
}

func New(repo application.Repository, tg Messenger, scanner application.Scanner, username string, adminID int64, acl access.Store, rt *coordination.Runtime) *Bot {
	if !application.HasAccessStore(acl) {
		acl = nil
	}
	return &Bot{repo: repo, tg: tg, scanner: scanner, username: username,
		adminID: adminID, acl: acl, runtime: rt}
}

type request struct {
	*Bot
	ctx           context.Context
	u             telegram.Update
	lease         *coordination.Lease
	miniURL       string
	m             *i18n.Messages
	card          miniCard
	editMessageID int64
	guest         bool
	hostRequested bool
	scopes        map[string]bool
}

var (
	errSend    = errors.New("send Telegram response failed")
	errAnswer  = errors.New("answer Telegram callback failed")
	errStorage = errors.New("event storage operation failed")
	errDenied  = application.ErrDenied
	errInput   = errors.New("event input rejected")
)

func (b *Bot) Handle(ctx context.Context, u telegram.Update) error {
	var lease *coordination.Lease
	if u.UserID > 0 {
		chatLease, err := b.runtime.Chats.Acquire(ctx, u.UserID)
		if err != nil {
			return err
		}
		defer chatLease.Release()
		lease, err = b.runtime.Users.Acquire(ctx, u.UserID)
		if err != nil {
			return err
		}
		defer lease.Release()
	}

	var answerErr error
	if u.CallbackID != "" && b.tg.Answer(ctx, u.CallbackID) != nil {
		answerErr = errAnswer
	}
	if u.UserID <= 0 {
		return answerErr
	}

	r := request{Bot: b, ctx: ctx, u: u, lease: lease,
		miniURL: b.miniOrigin(), m: i18n.Localized("", u.Language)}
	if b.acl == nil || b.adminID <= 0 || b.adminID > maxAccessAdminID {
		return errors.Join(answerErr, r.accessError())
	}
	if r.staleKeyboardCallback() {
		return answerErr
	}
	lang, err := b.repo.Language(ctx, u.UserID)
	if err != nil {
		return errors.Join(answerErr, r.accessError())
	}
	r.m = i18n.Localized(lang, u.Language)
	return errors.Join(answerErr, r.route())
}

func (r request) storageError() error {
	return errors.Join(errStorage, r.say(r.m.StorageError, r.homeButton()))
}

func (r request) writeFailure(err error, id, invalid string) error {
	switch {
	case errors.Is(err, errDenied):
		r.clear()
		return r.denied()
	case errors.Is(err, errInput):
		return r.sayNew(invalid, r.backButton(id))
	default:
		return r.storageError()
	}
}

func button(label, data string) []telegram.Button {
	return []telegram.Button{{Text: label, Data: data}}
}
