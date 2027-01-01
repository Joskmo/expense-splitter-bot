package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type EventSpec struct {
	ID, Title, FallbackName, Currency string
	ReuseExisting                     bool
}

// Create adds an event for an already authorized host. With ReuseExisting, the
// ID is a durable create key and an existing event is returned only to its owner.
func (a Actor) Create(ctx context.Context, repo EventStore, spec EventSpec) (*domain.Event, error) {
	if a.Guest {
		return nil, ErrDenied
	}
	if !ValidToken(spec.ID) {
		return nil, ErrInvalid
	}
	if spec.ReuseExisting {
		existing, err := repo.Get(ctx, spec.ID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		if existing != nil {
			if existing.ID != spec.ID || !a.CanAccess(existing, true) {
				return nil, ErrDenied
			}
			return existing, nil
		}
	}
	e, err := newEvent(a, spec)
	switch {
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return nil, err
	case err != nil:
		return nil, ErrInvalid
	}
	if err := repo.Create(ctx, e); err != nil {
		return nil, err
	}
	return e, nil
}

func (a Actor) Open(ctx context.Context, repo EventStore, id string) (*domain.Event, error) {
	if id == "" {
		return nil, ErrInvalid
	}
	if !a.AllowsEvent(id) {
		return nil, ErrDenied
	}
	e, err := repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrDenied
		}
		return nil, err
	}
	if e == nil || e.ID != id || !a.CanAccess(e, false) {
		return nil, ErrDenied
	}
	return e, nil
}

func (a Actor) VisibleEvents(ctx context.Context, repo EventStore) ([]domain.Event, error) {
	events, err := repo.List(ctx, a.ID)
	if err != nil || !a.Guest {
		return events, err
	}
	var visible []domain.Event
	for _, event := range events {
		if a.AllowsEvent(event.ID) {
			visible = append(visible, event)
		}
	}
	return visible, nil
}

// UpdateEvent checks access on the event loaded in the write transaction.
func (a Actor) UpdateEvent(ctx context.Context, repo EventStore, id string, owner bool, mutate func(*domain.Event) error) error {
	if id == "" {
		return ErrInvalid
	}
	err := repo.Update(ctx, id, func(e *domain.Event) error {
		if e == nil || e.ID != id || !a.CanAccess(e, owner) {
			return ErrDenied
		}
		return mutate(e)
	})
	if errors.Is(err, ErrNotFound) {
		return ErrDenied
	}
	return err
}

func newEvent(a Actor, spec EventSpec) (*domain.Event, error) {
	name := strings.TrimSpace(a.Name)
	if name == "" {
		name = spec.FallbackName
	}
	if runes := []rune(name); len(runes) > 48 {
		name = strings.TrimSpace(string(runes[:48]))
	}
	e, err := domain.NewEvent(spec.ID, spec.Title, a.ID, name)
	if err != nil {
		return nil, err
	}
	if err := e.SetCurrency(a.ID, spec.Currency); err != nil {
		return nil, domain.ErrCurrencyMismatch
	}
	return e, nil
}

func Snapshot(e *domain.Event) string {
	var roster strings.Builder
	roster.WriteString(e.CurrencyCode())
	for _, m := range e.Members {
		fmt.Fprintf(&roster, ";%d:%t:%d", m.ID, m.Active, m.Sponsor)
	}
	return domain.Hash(roster.String())
}
