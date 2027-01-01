package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (a Actor) VisibleEvents(ctx context.Context, repo Repository) ([]domain.Event, error) {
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
func (a Actor) UpdateEvent(ctx context.Context, repo Repository, id string, owner bool, mutate func(*domain.Event) error) error {
	return repo.Update(ctx, id, func(e *domain.Event) error {
		if !a.CanAccess(e, owner) {
			return ErrDenied
		}
		return mutate(e)
	})
}

func NewEvent(id, title string, a Actor, fallbackName, code string) (*domain.Event, error) {
	name := strings.TrimSpace(a.Name)
	if name == "" {
		name = fallbackName
	}
	if runes := []rune(name); len(runes) > 48 {
		name = strings.TrimSpace(string(runes[:48]))
	}
	e, err := domain.NewEvent(id, title, a.ID, name)
	if err != nil {
		return nil, err
	}
	if err := e.SetCurrency(a.ID, code); err != nil {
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
