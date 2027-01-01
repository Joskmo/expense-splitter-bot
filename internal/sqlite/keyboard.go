package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

// ActiveKeyboard returns the active keyboard's message ID, or zero if none is stored.
func (s *Store) ActiveKeyboard(ctx context.Context, uid int64) (int64, error) {
	if uid <= 0 {
		return 0, errors.New("keyboard chat ID must be positive")
	}
	var mid int64
	err := s.db.QueryRowContext(ctx, `SELECT message_id FROM active_keyboards WHERE chat_id = ?`, uid).Scan(&mid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return mid, err
}

// SetActiveKeyboard replaces the active keyboard's message ID, or forgets it if mid is zero.
func (s *Store) SetActiveKeyboard(ctx context.Context, uid, mid int64) error {
	if uid <= 0 {
		return errors.New("keyboard chat ID must be positive")
	}
	if mid < 0 {
		return errors.New("keyboard message ID must not be negative")
	}
	if mid == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM active_keyboards WHERE chat_id = ?`, uid)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO active_keyboards (chat_id, message_id) VALUES (?, ?)
		ON CONFLICT (chat_id) DO UPDATE SET message_id = excluded.message_id`, uid, mid)
	return err
}
