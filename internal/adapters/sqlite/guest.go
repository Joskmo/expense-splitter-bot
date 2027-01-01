package sqlite

import (
	"context"
	"database/sql"
)

func (s *Store) GuestEvents(ctx context.Context, uid int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.event_id FROM guest_events AS g JOIN access_users AS u ON u.user_id = g.user_id
		WHERE g.user_id = ? AND u.guest = 1 ORDER BY g.event_id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) RequestHost(ctx context.Context, uid int64) (bool, error) {
	return s.changeGuest(ctx, `UPDATE access_users SET requested = 1
		WHERE user_id = ? AND guest = 1 AND blocked = 0 AND requested = 0`, uid)
}

const upgradeGuest = `UPDATE access_users SET guest = 0, requested = 0
	WHERE user_id = ? AND guest = 1 AND blocked = 0`

func (s *Store) PromoteGuest(ctx context.Context, uid int64) (bool, error) {
	return s.changeGuest(ctx, upgradeGuest+` AND requested = 1`, uid)
}

func (s *Store) changeGuest(ctx context.Context, query string, uid int64) (bool, error) {
	var changed int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, query, uid)
		if err != nil {
			return err
		}
		changed, err = result.RowsAffected()
		return err
	})
	return err == nil && changed == 1, err
}

// Remove only explicit grants whose seats are no longer in the rebuilt memberships.
func pruneGuestScopes(ctx context.Context, tx *sql.Tx, eventID string) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM guest_events WHERE event_id = ? AND NOT EXISTS (
			SELECT 1 FROM memberships AS m WHERE m.event_id = guest_events.event_id AND m.user_id = guest_events.user_id
		)`, eventID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		DELETE FROM access_users WHERE guest = 1 AND blocked = 0 AND NOT EXISTS (
			SELECT 1 FROM guest_events WHERE user_id = access_users.user_id
		)`)
	return err
}
