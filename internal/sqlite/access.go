package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
)

var _ access.Store = (*Store)(nil)

func (s *Store) User(ctx context.Context, uid int64) (access.User, bool, error) {
	if uid <= 0 {
		return access.User{}, false, nil
	}
	var u access.User
	err := s.db.QueryRowContext(ctx, `SELECT user_id, name, blocked FROM access_users WHERE user_id = ?`, uid).
		Scan(&u.ID, &u.Name, &u.Blocked)
	if errors.Is(err, sql.ErrNoRows) {
		return access.User{}, false, nil
	}
	if err != nil {
		return access.User{}, false, err
	}
	return u, true, nil
}

func (s *Store) Users(ctx context.Context) ([]access.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, name, blocked FROM access_users ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []access.User
	for rows.Next() {
		var u access.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Blocked); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) SetUser(ctx context.Context, uid int64, blocked bool) error {
	if uid <= 0 {
		return errors.New("access user ID must be positive")
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO access_users (user_id, blocked) VALUES (?, ?)
			ON CONFLICT (user_id) DO UPDATE SET blocked = excluded.blocked`, uid, blocked)
		return err
	})
}

func (s *Store) AddInvite(ctx context.Context, hash string, target int64, expires time.Time) (int64, error) {
	if target < 0 {
		return 0, errors.New("access invite target must be zero or positive")
	}
	var id int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO access_invites (hash, target, expires_sec, expires_nsec) VALUES (?, ?, ?, ?)`,
			hash, target, expires.Unix(), expires.Nanosecond())
		if err != nil {
			return err
		}
		id, err = result.LastInsertId()
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) Invites(ctx context.Context, now time.Time) ([]access.Invite, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, target, expires_sec, expires_nsec FROM access_invites
		WHERE (expires_sec, expires_nsec) > (?, ?) ORDER BY id`, now.Unix(), now.Nanosecond())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var invites []access.Invite
	for rows.Next() {
		var invite access.Invite
		var sec, nsec int64
		if err := rows.Scan(&invite.ID, &invite.Target, &sec, &nsec); err != nil {
			return nil, err
		}
		invite.Expires = time.Unix(sec, nsec).UTC()
		invites = append(invites, invite)
	}
	return invites, rows.Err()
}

func (s *Store) RevokeInvite(ctx context.Context, id int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	var deleted int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `DELETE FROM access_invites WHERE id = ?`, id)
		if err != nil {
			return err
		}
		deleted, err = result.RowsAffected()
		return err
	})
	return err == nil && deleted == 1, err
}

func (s *Store) Redeem(ctx context.Context, hash string, uid int64, name string, now time.Time) (bool, error) {
	if uid <= 0 {
		return false, nil
	}
	var claimed int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `
			DELETE FROM access_invites
			WHERE hash = ? AND (target = 0 OR target = ?) AND (expires_sec, expires_nsec) > (?, ?)
			  AND NOT EXISTS (SELECT 1 FROM access_users WHERE user_id = ?)`,
			hash, uid, now.Unix(), now.Nanosecond(), uid)
		if err != nil {
			return err
		}
		claimed, err = result.RowsAffected()
		if err != nil || claimed == 0 {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO access_users (user_id, name, blocked) VALUES (?, ?, 0)`, uid, name)
		return err
	})
	return err == nil && claimed == 1, err
}
