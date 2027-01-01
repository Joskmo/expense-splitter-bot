package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"

	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/domain"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	const options = "_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on&_txlock=immediate"
	var dsn string
	switch path {
	case "":
		return nil, errors.New("SQLite database path is required")
	case ":memory:":
		dsn = "file::memory:?" + options
	default:
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		u := url.URL{Scheme: "file", Path: absolute, RawQuery: options}
		dsn = u.String()
	}
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize SQLite store: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Create(ctx context.Context, e *domain.Event) error {
	if e == nil {
		return errors.New("event is required")
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO events (id, data) VALUES (?, ?)`, e.ID, data); err != nil {
			return err
		}
		return insertLookups(ctx, tx, e)
	})
}

const selectEvent = `SELECT data FROM events WHERE id = ?`

func (s *Store) Get(ctx context.Context, id string) (*domain.Event, error) {
	e, err := scanEvent(s.db.QueryRowContext(ctx, selectEvent, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.Join(application.ErrNotFound, err)
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *Store) List(ctx context.Context, uid int64) ([]domain.Event, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.data FROM memberships AS m JOIN events AS e ON e.id = m.event_id
		WHERE m.user_id = ? ORDER BY e.seq DESC`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []domain.Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// Update holds the write transaction while mutate runs. The callback must not call Store methods.
func (s *Store) Update(ctx context.Context, id string, mutate func(*domain.Event) error) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		e, err := scanEvent(tx.QueryRowContext(ctx, selectEvent, id))
		if errors.Is(err, sql.ErrNoRows) {
			return errors.Join(application.ErrNotFound, err)
		}
		if err != nil {
			return err
		}
		if err := mutate(&e); err != nil {
			return err
		}
		return saveEvent(ctx, tx, id, &e)
	})
}

func saveEvent(ctx context.Context, tx *sql.Tx, id string, e *domain.Event) error {
	if e.ID != id {
		return errors.New("event ID cannot change")
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE events SET data = ? WHERE id = ?`, data, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memberships WHERE event_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invites WHERE event_id = ?`, id); err != nil {
		return err
	}
	if err := insertLookups(ctx, tx, e); err != nil {
		return err
	}
	return pruneGuestScopes(ctx, tx, id)
}

func (s *Store) Language(ctx context.Context, uid int64) (string, error) {
	var lang string
	err := s.db.QueryRowContext(ctx, `SELECT lang FROM languages WHERE user_id = ?`, uid).Scan(&lang)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return lang, err
}

func (s *Store) SetLanguage(ctx context.Context, uid int64, lang string) error {
	switch lang {
	case "":
		_, err := s.db.ExecContext(ctx, `DELETE FROM languages WHERE user_id = ?`, uid)
		return err
	case "ru", "en":
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO languages (user_id, lang) VALUES (?, ?)
			ON CONFLICT (user_id) DO UPDATE SET lang = excluded.lang`, uid, lang)
		return err
	default:
		return fmt.Errorf("unsupported language %q", lang)
	}
}

// FindInvite looks up an active pending seat; Event.Claim checks expiry.
func (s *Store) FindInvite(ctx context.Context, hash string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT event_id FROM invites WHERE hash = ?`, hash).Scan(&id)
	return id, err
}

func (s *Store) write(ctx context.Context, apply func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func scanEvent(row interface{ Scan(...any) error }) (domain.Event, error) {
	var e domain.Event
	var data []byte
	if err := row.Scan(&data); err != nil {
		return e, err
	}
	err := json.Unmarshal(data, &e)
	return e, err
}

func insertLookups(ctx context.Context, tx *sql.Tx, e *domain.Event) error {
	for _, m := range e.Members {
		if !m.Active {
			continue
		}
		if m.UserID != 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO memberships (event_id, user_id) VALUES (?, ?)`, e.ID, m.UserID); err != nil {
				return err
			}
		} else if m.Sponsor == 0 && m.InviteHash != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO invites (hash, event_id) VALUES (?, ?)`, m.InviteHash, e.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
