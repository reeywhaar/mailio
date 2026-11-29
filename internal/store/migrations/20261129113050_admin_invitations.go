package migrations

// An admin's link to set their own password, made when they are added or their password is reset.
// One per admin, and only the token's hash is kept, as for an admin link.
var adminInvitations = Migration{
	Name: "20261129113050_admin_invitations",
	Up: exec(`
CREATE TABLE admin_invitations (
  admin_id   TEXT PRIMARY KEY REFERENCES admins (id) ON DELETE CASCADE,
  token_hash BLOB NOT NULL UNIQUE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
`),
}
