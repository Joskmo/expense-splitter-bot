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

func (s *Store) migrate(ctx context.Context) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
			return err
		}
		switch version {
		case 0:
			_, err := tx.ExecContext(ctx, schemaV1)
			return err
		case 1:
			return nil
		default:
			return fmt.Errorf("unsupported schema version %d", version)
		}
	})
}
