package sqlite

import (
	"context"
	"database/sql"
	"fmt"
)

const schemaV1 = `
CREATE TABLE events (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    data BLOB NOT NULL
);
CREATE TABLE memberships (
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL,
    PRIMARY KEY (event_id, user_id)
);
CREATE INDEX memberships_user ON memberships(user_id);
CREATE TABLE invites (
    hash TEXT NOT NULL PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE
);
CREATE INDEX invites_event ON invites(event_id);
CREATE TABLE languages (
    user_id INTEGER PRIMARY KEY,
    lang TEXT NOT NULL
);
PRAGMA user_version = 1;
`

const schemaV2 = `
CREATE TABLE access_users (
    user_id INTEGER PRIMARY KEY CHECK (user_id > 0),
    name TEXT NOT NULL DEFAULT '',
    blocked INTEGER NOT NULL CHECK (blocked IN (0, 1))
);
CREATE TABLE access_invites (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    hash TEXT NOT NULL UNIQUE,
    target INTEGER NOT NULL CHECK (target >= 0),
    expires_sec INTEGER NOT NULL,
    expires_nsec INTEGER NOT NULL
);
PRAGMA user_version = 2;
`

const schemaV3 = `
ALTER TABLE access_users ADD COLUMN guest INTEGER NOT NULL DEFAULT 0 CHECK (guest IN (0, 1));
ALTER TABLE access_users ADD COLUMN requested INTEGER NOT NULL DEFAULT 0 CHECK (requested IN (0, 1));
CREATE TABLE guest_events (
    user_id INTEGER NOT NULL REFERENCES access_users(user_id) ON DELETE CASCADE,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, event_id)
);
CREATE INDEX guest_events_event ON guest_events(event_id);
PRAGMA user_version = 3;
`

const schemaV4 = `
CREATE TABLE active_keyboards (
    chat_id INTEGER PRIMARY KEY CHECK (chat_id > 0),
    message_id INTEGER NOT NULL CHECK (message_id > 0)
);
PRAGMA user_version = 4;
`

func (s *Store) migrate(ctx context.Context) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
			return err
		}
		switch version {
		case 0:
			if _, err := tx.ExecContext(ctx, schemaV1); err != nil {
				return err
			}
			fallthrough
		case 1:
			if _, err := tx.ExecContext(ctx, schemaV2); err != nil {
				return err
			}
			fallthrough
		case 2:
			if _, err := tx.ExecContext(ctx, schemaV3); err != nil {
				return err
			}
			fallthrough
		case 3:
			_, err := tx.ExecContext(ctx, schemaV4)
			return err
		case 4:
			return nil
		default:
			return fmt.Errorf("unsupported schema version %d", version)
		}
	})
}
