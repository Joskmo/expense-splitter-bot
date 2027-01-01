package app

import (
	"context"
	"crypto/rand"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
)

type Repository interface {
	Create(context.Context, *domain.Event) error
	Get(context.Context, string) (*domain.Event, error)
	List(context.Context, int64) ([]domain.Event, error)
	Update(context.Context, string, func(*domain.Event) error) error
	Language(context.Context, int64) (string, error)
	SetLanguage(context.Context, int64, string) error
	ClaimEvent(ctx context.Context, token string, uid int64, name string, now time.Time, adminID int64) (*domain.Event, error)
}

type Messenger interface {
	Send(context.Context, int64, string, [][]telegram.Button) error
	Answer(context.Context, string) error
	Photo(context.Context, string) ([]byte, error)
}

type Scanner interface {
	Scan(context.Context, []byte) ([]domain.Item, error)
}

// Bot serializes chat updates and Mini App operations that access bot state.
type Bot struct {
	repo     Repository
	tg       Messenger
	scanner  Scanner
	username string
	adminID  int64
	acl      access.Store
	steps    map[int64]*dialogue

	mu            sync.Mutex
	miniURL       string
	miniScanSlots chan struct{}
	miniScanRates map[int64]miniScanRate
	miniCards     map[int64]miniCard
}

func New(repo Repository, tg Messenger, scanner Scanner, username string, adminID int64, acl access.Store) *Bot {
	if !hasAccessStore(acl) {
		acl = nil
	}
	return &Bot{repo: repo, tg: tg, scanner: scanner, username: username,
		adminID: adminID, acl: acl, steps: make(map[int64]*dialogue), miniCards: make(map[int64]miniCard)}
}

type step uint8

const (
	titleStep step = iota + 1
	inviteStep
	manualStep
	ttlStep
	spendStep
	photoStep
	receiptStep
	currencyStep
	receiptEditListStep
	receiptEditItemStep
	receiptEditNameStep
	receiptEditQuantityStep
	revisionAmountStep
	revisionCommentStep
)

type actionKind uint8

const (
	chooseSponsor actionKind = iota + 1
	reissueInvite
	askKick
	confirmKick
	saveReceipt
	cancelReceipt
)

type action struct {
	kind   actionKind
	member int
}

type dialogue struct {
	step         step
	eventID      string
	currency     string
	amount       int64
	sponsor      int
	receipt      *receipt
	revision     *revision
	receiptIndex int
	nonce        string
	actions      map[string]action
	admin        *adminDialog
}

// Actions belong to one displayed keyboard, not just to an event or user.
func (d *dialogue) button(label string, kind actionKind, member int) []telegram.Button {
	if d.actions == nil {
		d.nonce = rand.Text()
		d.actions = make(map[string]action)
	}
	data := "act:" + d.nonce + ":" + strconv.Itoa(len(d.actions))
	d.actions[data] = action{kind, member}
	return button(label, data)
}

type request struct {
	*Bot
	ctx           context.Context
	u             telegram.Update
	m             *messages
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
	errDenied  = errors.New("event access denied")
	errInput   = errors.New("event input rejected")
)

func (b *Bot) Handle(ctx context.Context, u telegram.Update) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	var answerErr error
	if u.CallbackID != "" && b.tg.Answer(ctx, u.CallbackID) != nil {
		answerErr = errAnswer
	}
	if u.UserID <= 0 {
		return answerErr
	}
	r := request{Bot: b, ctx: ctx, u: u, m: localized("", u.Language)}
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
	r.m = localized(lang, u.Language)
	return errors.Join(answerErr, r.route())
}

func (r request) route() error {
	if r.u.Shared != nil && r.u.Forward == nil && !r.isAdmin() {
		return nil
	}
	if allowed, err := r.admit(); !allowed || err != nil {
		return err
	}
	if r.u.CallbackID != "" {
		r.editMessageID = r.u.MessageID
	}
	if handled, err := r.adminRoute(); handled || err != nil {
		return err
	}
	if r.u.CallbackID != "" {
		return r.callback(r.u.Data)
	}
	if r.u.Data != "" {
		return nil
	}
	text := strings.TrimSpace(r.u.Text)
	if r.u.Forward == nil && strings.HasPrefix(text, "/") {
		return r.command(text)
	}
	d := r.steps[r.u.UserID]
	if r.u.PhotoID != "" {
		if d != nil && d.step == photoStep {
			return r.scanPhoto(d)
		}
		return r.unexpectedInput(true)
	}
	if r.u.Forward != nil {
		return nil
	}
	if r.u.Text != "" && d != nil {
		switch d.step {
		case titleStep:
			if r.guest {
				r.clear()
				return r.denied()
			}
			return r.createEvent(text)
		case inviteStep, manualStep:
			return r.addPerson(d, text)
		case ttlStep:
			return r.setDays(d.eventID, text)
		case currencyStep:
			return r.setCurrency(d.eventID, text)
		case spendStep:
			return r.manualExpense(d, text)
		case receiptStep:
			return r.excludeItems(d, text)
		case receiptEditNameStep, receiptEditQuantityStep, receiptEditAmountStep:
			return r.editReceiptText(d, r.u.Text)
		case revisionAmountStep, revisionCommentStep:
			return r.revisionManualText(d, text)
		}
	}
	if r.u.Text != "" {
		return r.unexpectedInput(false)
	}
	return nil
}

func (r request) command(text string) error {
	args := strings.Fields(text)
	command, ok := r.commandForBot(args[0])
	if !ok {
		return nil
	}
	switch command {
	case "/start":
		if len(args) == 1 {
			return r.home()
		}
		r.clear()
		return r.invalidInvite(true)
	case "/cancel", "/menu":
		return r.home()
	case "/events":
		return r.events(0)
	case "/settings":
		return r.settings()
	default:
		return r.unexpectedInput(false)
	}
}

func (r request) unexpectedInput(photo bool) error {
	d := r.steps[r.u.UserID]
	if r.isAdmin() && d != nil && d.admin != nil && d.admin.confirmingTarget {
		return r.say(r.adminMessages().targetPending)
	}
	if photo {
		return r.photoHelp()
	}
	return r.say(r.m.useMenu, r.homeButton())
}

func (r request) commandForBot(word string) (string, bool) {
	command, username, addressed := strings.Cut(word, "@")
	return command, !addressed || (username != "" && strings.EqualFold(username, r.username))
}

func (r request) callback(data string) error {
	if len(data) > 64 {
		return r.stale()
	}
	switch data {
	case "home":
		return r.home()
	case "new":
		if r.guest {
			r.clear()
			return r.denied()
		}
		return r.show(&dialogue{step: titleStep}, r.m.askTitle, r.homeButton())
	case "host_request":
		return r.requestHosting()
	case "events":
		return r.events(0)
	case "settings":
		return r.settings()
	case "lang:ru", "lang:en", "lang:auto":
		return r.setLanguage(strings.TrimPrefix(data, "lang:"))
	}
	verb, rest, _ := strings.Cut(data, ":")
	if verb == "act" {
		return r.privateAction(data)
	}
	if verb == "events" {
		if page, ok := pageNumber(rest); ok {
			return r.events(page)
		}
		return r.stale()
	}
	return r.eventAction(verb, rest)
}

func (r request) privateAction(data string) error {
	d := r.steps[r.u.UserID]
	if d == nil {
		return r.stale()
	}
	a, ok := d.actions[data]
	if !ok {
		if d.revision != nil {
			return r.revisionExpiredAction(d.eventID, d.revision.receiptsOnly)
		}
		if d.receipt != nil && d.receipt.revision != nil {
			return r.revisionExpiredAction(d.eventID, d.receipt.revision.receiptsOnly)
		}
		return r.stale()
	}
	if a.kind >= revOpen && a.kind <= revPurgeConfirm {
		return r.revisionAction(d, a)
	}
	switch a.kind {
	case chooseSponsor, reissueInvite, askKick, confirmKick, inspectMember:
		return r.personAction(d.eventID, a)
	case saveReceipt:
		return r.confirmReceipt(d)
	case cancelReceipt:
		return r.receiptAction(d, a)
	default:
		if a.kind >= 100 {
			return r.receiptAction(d, a)
		}
		return r.stale()
	}
}

func (r request) loadEvent(id string, owner bool) *domain.Event {
	e, err := r.repo.Get(r.ctx, id)
	if err != nil || e == nil || !r.canAccess(e, owner) {
		return nil
	}
	return e
}

func (r request) canAccess(e *domain.Event, owner bool) bool {
	if !r.allowsEvent(e.ID) || (owner && r.guest) {
		return false
	}
	_, active := e.MemberFor(r.u.UserID)
	return active && (!owner || e.Owner == r.u.UserID)
}

func (r request) updateEvent(id string, owner bool, mutate func(*domain.Event) error) error {
	return r.repo.Update(r.ctx, id, func(e *domain.Event) error {
		if !r.canAccess(e, owner) {
			return errDenied
		}
		return mutate(e)
	})
}

func (r request) clear() {
	d := r.steps[r.u.UserID]
	delete(r.steps, r.u.UserID)
	if d != nil && d.admin != nil {
		r.adminClosePicker(d.admin)
	}
}

func (r request) show(d *dialogue, text string, rows ...[]telegram.Button) error {
	r.clear()
	if err := r.say(text, rows...); err != nil {
		return err
	}
	if d != nil {
		r.steps[r.u.UserID] = d
	}
	return nil
}

func (r request) storageError() error {
	return errors.Join(errStorage, r.say(r.m.storageError, r.homeButton()))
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
