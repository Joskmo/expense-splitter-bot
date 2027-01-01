package chat

import (
	"crypto/rand"
	"strconv"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/chat/admin"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
)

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
	admin        *admin.Dialog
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

// A session is accessed only while holding its user's Users lease.
// A user with neither a dialogue nor a card has no entry.
type session struct {
	dialogue *dialogue
	card     miniCard
}

func (r request) session() session {
	value, _ := r.sessions.Load(r.u.UserID)
	s, _ := value.(session)
	return s
}

func (r request) storeSession(s session) {
	if s == (session{}) {
		r.sessions.Delete(r.u.UserID)
		return
	}
	r.sessions.Store(r.u.UserID, s)
}

func (r request) dialog() *dialogue { return r.session().dialogue }

func (r request) setDialog(d *dialogue) {
	s := r.session()
	s.dialogue = d
	r.storeSession(s)
}

func (r request) storedCard() miniCard { return r.session().card }

func (r request) storeCard(card miniCard) {
	s := r.session()
	s.card = card
	r.storeSession(s)
}

// Invalidate discards chat state while the caller holds the target's Users lease.
func (b *Bot) Invalidate(uid int64) { b.sessions.Delete(uid) }

func (r request) clear() {
	d := r.dialog()
	r.setDialog(nil)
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
		r.setDialog(d)
	}
	return nil
}
