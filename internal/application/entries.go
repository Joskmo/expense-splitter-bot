package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

// Entry is an expense draft with its write key and expected event state.
type Entry struct {
	Key, Currency, Snapshot string
	Draft                   domain.ExpenseDraft
	At                      time.Time

	// AllowCurrentRoster lets the trusted manual chat flow omit Snapshot.
	AllowCurrentRoster bool
}

func ValidRequestID(id string) bool {
	return len(id) >= 16 && ValidToken(id)
}

// Record posts an entry in an event write transaction. On a duplicate it
// returns the current event without committing a write.
func (a Actor) Record(ctx context.Context, repo EventStore, id string, entry Entry) (*domain.Event, error) {
	var event *domain.Event
	err := a.UpdateEvent(ctx, repo, id, false, func(e *domain.Event) error {
		err := a.Post(e, entry)
		if err == nil || errors.Is(err, domain.ErrDuplicate) {
			event = e
		}
		return err
	})
	if err != nil && !errors.Is(err, domain.ErrDuplicate) {
		return nil, err
	}
	return event, err
}

// Post records an entry on an event already loaded by UpdateEvent.
func (a Actor) Post(e *domain.Event, entry Entry) error {
	if !a.CanAccess(e, false) {
		return ErrDenied
	}
	if entry.Snapshot == "" && (!entry.AllowCurrentRoster || len(entry.Draft.Lines) != 0) {
		return domain.ErrExpenseStale
	}
	if e.CurrencyCode() != entry.Currency {
		return domain.ErrCurrencyMismatch
	}
	if entry.Snapshot != "" && entry.Snapshot != Snapshot(e) {
		return domain.ErrExpenseStale
	}
	entry.Draft.Comment = strings.TrimSpace(entry.Draft.Comment)
	err := e.RecordDraft(a.ID, entry.Key, entry.Draft, entry.At)
	switch {
	case err == nil, errors.Is(err, domain.ErrDuplicate):
		return err
	case errors.Is(err, domain.ErrExpenseDenied):
		return ErrDenied
	default:
		return ErrInvalid
	}
}
