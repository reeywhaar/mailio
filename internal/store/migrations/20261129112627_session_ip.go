package migrations

// Where each admin session was last used from, shown beside its browser so a sign-in can be
// recognized by more than a user agent anybody can send.
var sessionIP = Migration{
	Name: "20261129112627_session_ip",
	Up: exec(`
ALTER TABLE sessions ADD COLUMN ip TEXT NOT NULL DEFAULT '';
`),
}
