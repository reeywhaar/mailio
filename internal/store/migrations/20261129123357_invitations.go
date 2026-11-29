package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"mailio/internal/ids"
)

// Invitations apart from admins: one may be for a name, or for whoever opens it to choose, and
// makes its admin when it is used; or it is a reset, for an admin who exists. admin_id is a
// reset's admin, and by_admin_id who made it, null from the command line; deleting either ends it.
//
// An earlier link was always for an admin who existed, made without a password, so each one
// comes over as that admin's reset.
var invitations = Migration{
	Name: "20261129123357_invitations",
	Up: func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
CREATE TABLE invitations (
  id          TEXT PRIMARY KEY,
  token_hash  BLOB NOT NULL UNIQUE,
  name        TEXT NOT NULL DEFAULT '',
  admin_id    TEXT UNIQUE REFERENCES admins (id) ON DELETE CASCADE,
  by_admin_id TEXT REFERENCES admins (id) ON DELETE CASCADE,
  created_at  INTEGER NOT NULL,
  expires_at  INTEGER NOT NULL
);
CREATE UNIQUE INDEX invitations_name ON invitations (name) WHERE name <> '';
`); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT admin_id, token_hash, created_at, expires_at FROM admin_invitations`)
		if err != nil {
			return err
		}
		type old struct {
			adminID          string
			hash             []byte
			created, expires int64
		}
		var moved []old
		for rows.Next() {
			var o old
			if err := rows.Scan(&o.adminID, &o.hash, &o.created, &o.expires); err != nil {
				rows.Close()
				return err
			}
			moved = append(moved, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, o := range moved {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO invitations (id, token_hash, admin_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
				ids.New(ids.Invitation, o.created*1000), o.hash, o.adminID, o.created, o.expires); err != nil {
				return fmt.Errorf("move %s's link: %w", o.adminID, err)
			}
		}
		_, err = tx.ExecContext(ctx, `DROP TABLE admin_invitations`)
		return err
	},
}
