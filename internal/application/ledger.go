package application

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Identity identifies an already verified internal account. Callers must not
// construct it from unverified request data. The ledger resolves access separately.
type Identity struct {
	ID             int64
	Name, Language string
}

type CreateEvent struct {
	Title, Currency, RequestID string
}

type RecordExpense struct {
	EventID, RequestID, Currency, Snapshot string
	Draft                                  domain.ExpenseDraft
}

// Overview is an event summary for the current member. Amounts are in minor
// currency units, and transfers identify members by seat number.
type Overview struct {
	ID, Title, Currency, Snapshot string
	Total, Paid, Share, Balance   int64
	People                        int
	Owner                         bool
	Transfers                     []domain.Transfer
}

// Ledger provides event and expense operations for verified internal accounts.
type Ledger struct {
	repo    EventStore
	acl     access.Reader
	adminID int64
	rt      *coordination.Runtime
	now     func() time.Time
}

// NewLedger requires a coordination runtime. Share it with other operations
// that must serialize with the ledger for the same account.
func NewLedger(repo EventStore, acl access.Reader, adminID int64, rt *coordination.Runtime) *Ledger {
	return &Ledger{repo: repo, acl: acl, adminID: adminID, rt: rt, now: time.Now}
}

func (l *Ledger) admit(ctx context.Context, user Identity) (Actor, *coordination.Lease, error) {
	if user.ID <= 0 {
		return Actor{}, nil, ErrDenied
	}
	if l == nil || l.rt == nil {
		return Actor{}, nil, fmt.Errorf("ledger requires a coordination runtime: %w", ErrUnavailable)
	}
	if !hasDependency(l.repo) {
		return Actor{}, nil, fmt.Errorf("ledger requires an event store: %w", ErrUnavailable)
	}
	lease, err := l.rt.Users.Acquire(ctx, user.ID)
	if err != nil {
		return Actor{}, nil, err
	}
	actor, found, blocked, err := LookupActor(ctx, l.acl, l.adminID, Actor{
		ID: user.ID, Name: user.Name, Language: user.Language,
	})
	if err != nil || !found || blocked {
		lease.Release()
		if err == nil {
			err = ErrDenied
		}
		return Actor{}, nil, err
	}
	return actor, lease, nil
}

func (l *Ledger) Create(ctx context.Context, user Identity, cmd CreateEvent) (Overview, error) {
	actor, lease, err := l.admit(ctx, user)
	if err != nil {
		return Overview{}, err
	}
	defer lease.Release()

	if actor.Guest {
		return Overview{}, ErrDenied
	}
	if !ValidRequestID(cmd.RequestID) {
		return Overview{}, ErrInvalid
	}
	// The event ID is the durable create key, scoped to this actor.
	id := domain.Hash("ledger:event:" + strconv.FormatInt(actor.ID, 10) + ":" + cmd.RequestID)[:26]
	e, err := actor.Create(ctx, l.repo, id, cmd.Title, "", cmd.Currency, true)
	if err != nil {
		return Overview{}, err
	}
	if e.Title != strings.TrimSpace(cmd.Title) {
		return Overview{}, ErrInvalid
	}
	return ledgerOverview(actor, e), nil
}

func (l *Ledger) Open(ctx context.Context, user Identity, id string) (Overview, error) {
	actor, lease, err := l.admit(ctx, user)
	if err != nil {
		return Overview{}, err
	}
	defer lease.Release()

	e, err := actor.Open(ctx, l.repo, id)
	if err != nil {
		return Overview{}, err
	}
	return ledgerOverview(actor, e), nil
}

func (l *Ledger) List(ctx context.Context, user Identity) ([]Overview, error) {
	actor, lease, err := l.admit(ctx, user)
	if err != nil {
		return nil, err
	}
	defer lease.Release()

	events, err := actor.VisibleEvents(ctx, l.repo)
	if err != nil {
		return nil, err
	}
	out := make([]Overview, 0, len(events))
	for i := range events {
		if actor.CanAccess(&events[i], false) {
			out = append(out, ledgerOverview(actor, &events[i]))
		}
	}
	return out, nil
}

func (l *Ledger) Record(ctx context.Context, user Identity, cmd RecordExpense) (Overview, error) {
	actor, lease, err := l.admit(ctx, user)
	if err != nil {
		return Overview{}, err
	}
	defer lease.Release()

	if !ValidRequestID(cmd.RequestID) {
		return Overview{}, ErrInvalid
	}
	if cmd.Snapshot == "" {
		// Check access before returning a stale error for an event.
		if _, err := actor.Open(ctx, l.repo, cmd.EventID); err != nil {
			return Overview{}, err
		}
		return Overview{}, domain.ErrExpenseStale
	}
	if l.now == nil {
		return Overview{}, fmt.Errorf("ledger requires a clock to record expenses: %w", ErrUnavailable)
	}
	e, err := actor.Record(ctx, l.repo, cmd.EventID, Entry{
		Key:      "ledger:" + strconv.FormatInt(actor.ID, 10) + ":" + cmd.RequestID,
		Currency: cmd.Currency,
		Snapshot: cmd.Snapshot,
		Draft:    cmd.Draft,
		At:       l.now(),
	})
	if err != nil {
		return Overview{}, err
	}
	return ledgerOverview(actor, e), nil
}

// ledgerOverview projects an event already authorized for an active member.
func ledgerOverview(actor Actor, e *domain.Event) Overview {
	member, _ := e.MemberFor(actor.ID)
	summary := e.Summary()
	return Overview{
		ID:        e.ID,
		Title:     e.Title,
		Currency:  e.CurrencyCode(),
		Snapshot:  Snapshot(e),
		Total:     summary.Total,
		Paid:      summary.Paid[member.ID],
		Share:     summary.Shares[member.ID],
		Balance:   summary.Balance(member.ID),
		People:    summary.People,
		Owner:     actor.CanAccess(e, true),
		Transfers: summary.Transfers(),
	}
}
