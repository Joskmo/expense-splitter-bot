package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

func (s *Store) ClaimEvent(ctx context.Context, token string, uid int64, name string, now time.Time, adminID int64) (*domain.Event, error) {
	if token == "" || uid <= 0 {
		return nil, access.ErrInvalidInvite
	}
	var claimed *domain.Event
	err := s.write(ctx, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, `SELECT event_id FROM invites WHERE hash = ?`, domain.Hash(token)).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return access.ErrInvalidInvite
		}
		if err != nil {
			return err
		}
		e, err := scanEvent(tx.QueryRowContext(ctx, selectEvent, id))
		if err != nil {
			return err
		}
		if err := e.Claim(uid, token, now); err != nil {
			return access.ErrInvalidInvite
		}
		var newGuest, scope bool
		if uid != adminID {
			u, found, err := lookupAccessUser(ctx, tx, uid)
			if err != nil {
				return err
			}
			if u.Blocked {
				return access.ErrBlocked
			}
			newGuest, scope = !found, !found || u.Guest
			if newGuest {
				if err := requireAccessSlot(ctx, tx, adminID); err != nil {
					return err
				}
			}
		}
		if err := saveEvent(ctx, tx, id, &e); err != nil {
			return err
		}
		// Create the guest after saveEvent prunes guests without scope.
		if newGuest {
			if _, err := tx.ExecContext(ctx, `INSERT INTO access_users (user_id, name, blocked, guest) VALUES (?, ?, 0, 1)`, uid, name); err != nil {
				return err
			}
		}
		if scope {
			if _, err := tx.ExecContext(ctx, `INSERT INTO guest_events (user_id, event_id) VALUES (?, ?)`, uid, id); err != nil {
				return err
			}
		}
		claimed = &e
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}
