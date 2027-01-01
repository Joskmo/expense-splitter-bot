package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

var _ access.Store = (*Store)(nil)

const accessUserColumns = `user_id, name, blocked, guest, requested`

func (s *Store) User(ctx context.Context, uid int64) (access.User, bool, error) {
	if uid <= 0 {
		return access.User{}, false, nil
	}
	return lookupAccessUser(ctx, s.db, uid)
}

func lookupAccessUser(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, uid int64) (access.User, bool, error) {
	var u access.User
	err := q.QueryRowContext(ctx, `SELECT `+accessUserColumns+` FROM access_users WHERE user_id = ?`, uid).
		Scan(&u.ID, &u.Name, &u.Blocked, &u.Guest, &u.Requested)
	if errors.Is(err, sql.ErrNoRows) {
		return access.User{}, false, nil
	}
	if err != nil {
		return access.User{}, false, err
	}
	return u, true, nil
}

func (s *Store) Users(ctx context.Context) ([]access.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+accessUserColumns+` FROM access_users ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []access.User
	for rows.Next() {
		var u access.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Blocked, &u.Guest, &u.Requested); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) SetUser(ctx context.Context, uid int64, blocked bool, adminID int64) error {
	if uid <= 0 {
		return errors.New("access user ID must be positive")
	}
	if uid == adminID {
		return nil // The configured admin has implicit access.
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if blocked {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO access_users (user_id, blocked) VALUES (?, 1)
				ON CONFLICT (user_id) DO UPDATE SET blocked = 1, requested = 0`, uid)
			return err
		}
		u, found, err := lookupAccessUser(ctx, tx, uid)
		if err != nil || (found && !u.Blocked) {
			return err
		}
		if u.Guest {
			var hasScope bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM guest_events WHERE user_id = ?)`, uid).Scan(&hasScope); err != nil {
				return err
			}
			if !hasScope {
				_, err := tx.ExecContext(ctx, `DELETE FROM access_users WHERE user_id = ?`, uid)
				return err
			}
		}
		if err := requireAccessSlot(ctx, tx, adminID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO access_users (user_id, blocked) VALUES (?, 0)
			ON CONFLICT (user_id) DO UPDATE SET blocked = 0`, uid)
		return err
	})
}

// requireAccessSlot is for an eligible account not already occupying a slot.
func requireAccessSlot(ctx context.Context, tx *sql.Tx, adminID int64) error {
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM access_users WHERE blocked = 0 AND user_id <> ?`, adminID).Scan(&active); err != nil {
		return err
	}
	if active >= access.MaxUsers-1 { // One slot belongs to the configured admin.
		return access.ErrFull
	}
	return nil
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

func (s *Store) Redeem(ctx context.Context, hash string, uid int64, name string, now time.Time, adminID int64) (bool, error) {
	if uid <= 0 || uid == adminID {
		return false, nil
	}
	var claimed bool
	err := s.write(ctx, func(tx *sql.Tx) error {
		u, found, err := lookupAccessUser(ctx, tx, uid)
		if err != nil || (found && (u.Blocked || !u.Guest)) {
			return err
		}
		var inviteID int64
		err = tx.QueryRowContext(ctx, `
			SELECT id FROM access_invites
			WHERE hash = ? AND (target = 0 OR target = ?) AND (expires_sec, expires_nsec) > (?, ?)`,
			hash, uid, now.Unix(), now.Nanosecond()).Scan(&inviteID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if found {
			if _, err := tx.ExecContext(ctx, upgradeGuest, uid); err != nil {
				return err
			}
		} else {
			if err := requireAccessSlot(ctx, tx, adminID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO access_users (user_id, name, blocked) VALUES (?, ?, 0)`, uid, name); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM access_invites WHERE id = ?`, inviteID); err != nil {
			return err
		}
		claimed = true
		return nil
	})
	return err == nil && claimed, err
}
