package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"mailio/internal/ids"
)

// InvitationLifetime is how long an invitation's link is good for. Single use either way.
const InvitationLifetime = 24 * time.Hour

// What an invitation is for.
const (
	// KindInvitation lets somebody in as a new admin, under its name, or one they choose when it
	// has none.
	KindInvitation = "invitation"
	// KindReset sets the password of an admin who exists, which the reset took away.
	KindReset = "reset"
)

// Invitation is a link somebody sets an admin's password from, as a list shows it: never its
// token.
type Invitation struct {
	ID   string
	Kind string
	// Name is who it is for: a reset's admin, or the name an invitation was made for. Empty when
	// the invitee chooses.
	Name string
	// AdminID is a reset's admin.
	AdminID string
	// By is the name of the admin who made it, empty from the command line.
	By        string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// errInvitationDead is the one refusal for an invitation used, revoked, replaced, expired or never
// made, for the reason errLinkDead is one.
var errInvitationDead = NotFound("That invitation has been used, revoked or has expired. Ask an admin for a new one.")

const invitationColumns = `i.id, i.name, coalesce(i.admin_id, ''), coalesce(a.name, ''), coalesce(b.name, ''),
	i.created_at, i.expires_at
	FROM invitations i
	LEFT JOIN admins a ON a.id = i.admin_id
	LEFT JOIN admins b ON b.id = i.by_admin_id`

func scanInvitation(row interface{ Scan(...any) error }) (*Invitation, error) {
	var (
		inv              Invitation
		resetOf          string
		created, expires int64
	)
	if err := row.Scan(&inv.ID, &inv.Name, &inv.AdminID, &resetOf, &inv.By, &created, &expires); err != nil {
		return nil, err
	}
	inv.Kind = KindInvitation
	if inv.AdminID != "" {
		inv.Kind, inv.Name = KindReset, resetOf
	}
	inv.CreatedAt, inv.ExpiresAt = fromUnix(created), fromUnix(expires)
	return &inv, nil
}

// Invite makes a link letting somebody in as an admin, under name, or "" for one they choose, and
// returns its token, readable exactly once: only its hash is kept, so a lost link is revoked and
// made again rather than recovered. by is the admin making it, "" from the command line.
func (s *Store) Invite(ctx context.Context, by, name string) (*Invitation, string, error) {
	if name != "" {
		var err error
		if name, err = AdminName(name); err != nil {
			return nil, "", err
		}
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", fmt.Errorf("invite: %w", err)
	}
	defer tx.Rollback()
	now := s.Now()
	// A lapsed invitation holds its name until the hourly sweep; asking again is what frees it.
	if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE expires_at <= ?`, unix(now)); err != nil {
		return nil, "", fmt.Errorf("invite: %w", err)
	}
	if name != "" {
		if _, err := adminWhere(ctx, tx, "name = ?", name); err == nil {
			return nil, "", Conflict("There is already an admin called %s.", name)
		} else if !errors.Is(err, ErrNotFound) {
			return nil, "", err
		}
	}
	id, token, err := insertInvitation(ctx, tx, name, "", by, now)
	if isUnique(err) {
		return nil, "", Conflict("%s is invited already. Revoke that invitation for a new link.", name)
	}
	if err != nil {
		return nil, "", err
	}
	inv, err := invitationWhere(ctx, tx, "i.id = ?", id)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", fmt.Errorf("invite: %w", err)
	}
	return inv, token, nil
}

// ResetAdmin takes an admin's password away, signs them out everywhere, and makes a link to set
// another from, replacing an earlier one. Until they use it they are locked out, and after it
// lapses too. by is the admin resetting, "" from the command line.
func (s *Store) ResetAdmin(ctx context.Context, by, id string) (*Invitation, string, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", fmt.Errorf("reset admin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE admins SET password_hash = '' WHERE id = ?`, id)
	if err != nil {
		return nil, "", fmt.Errorf("reset admin: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, "", NotFound("There is no such admin.")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, id); err != nil {
		return nil, "", fmt.Errorf("reset admin: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE admin_id = ?`, id); err != nil {
		return nil, "", fmt.Errorf("reset admin: %w", err)
	}
	invID, token, err := insertInvitation(ctx, tx, "", id, by, s.Now())
	if err != nil {
		return nil, "", err
	}
	inv, err := invitationWhere(ctx, tx, "i.id = ?", invID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", fmt.Errorf("reset admin: %w", err)
	}
	s.changed()
	return inv, token, nil
}

func insertInvitation(ctx context.Context, tx *sql.Tx, name, adminID, by string, now time.Time) (string, string, error) {
	token, err := Secret()
	if err != nil {
		return "", "", err
	}
	id := ids.New(ids.Invitation, now.UnixMilli())
	_, err = tx.ExecContext(ctx,
		`INSERT INTO invitations (id, token_hash, name, admin_id, by_admin_id, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, hashToken(token), name, orNull(adminID), orNull(by), unix(now), unix(now.Add(InvitationLifetime)))
	if err != nil {
		return "", "", fmt.Errorf("invite: %w", err)
	}
	return id, token, nil
}

func invitationWhere(ctx context.Context, db queryer, where string, args ...any) (*Invitation, error) {
	inv, err := scanInvitation(db.QueryRowContext(ctx, `SELECT `+invitationColumns+` WHERE `+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errInvitationDead
	}
	if err != nil {
		return nil, fmt.Errorf("invitation: %w", err)
	}
	return inv, nil
}

// Invitations are the links that still work, newest first.
func (s *Store) Invitations(ctx context.Context) ([]Invitation, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT `+invitationColumns+` WHERE i.expires_at > ? ORDER BY i.created_at DESC, i.id DESC`, unix(s.Now()))
	if err != nil {
		return nil, fmt.Errorf("invitations: %w", err)
	}
	defer rows.Close()
	var out []Invitation
	for rows.Next() {
		inv, err := scanInvitation(rows)
		if err != nil {
			return nil, fmt.Errorf("invitations: %w", err)
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

// InvitationFor is the live invitation a token is, which tells the page what it is for before
// somebody types a password into it.
func (s *Store) InvitationFor(ctx context.Context, token string) (*Invitation, error) {
	return invitationWhere(ctx, s.reader, "i.token_hash = ? AND i.expires_at > ?", hashToken(token), unix(s.Now()))
}

// AcceptInvitation spends an invitation on a password, and on a name when it is for whoever opens
// it to choose, and returns the admin who now has the password: a new one from an invitation, the
// one a reset is for.
//
// The name and password are checked before the invitation is touched, so a typo leaves it unspent.
// The spend is a guarded delete in the same transaction as the admin, so two requests racing on
// one link make one admin.
func (s *Store) AcceptInvitation(ctx context.Context, token, name, password string) (*Admin, error) {
	inv, err := s.InvitationFor(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv.Kind == KindInvitation && inv.Name == "" {
		if name, err = AdminName(name); err != nil {
			return nil, err
		}
	} else {
		name = inv.Name
	}
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}
	defer tx.Rollback()
	now := s.Now()
	res, err := tx.ExecContext(ctx,
		`DELETE FROM invitations WHERE token_hash = ? AND expires_at > ?`, hashToken(token), unix(now))
	if err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errInvitationDead
	}
	var a *Admin
	if inv.Kind == KindReset {
		if err := setAdminPassword(ctx, tx, inv.AdminID, hash, ""); err != nil {
			return nil, err
		}
		if a, err = adminWhere(ctx, tx, "id = ?", inv.AdminID); err != nil {
			return nil, err
		}
	} else {
		a = &Admin{ID: ids.New(ids.Admin, now.UnixMilli()), Name: name, CreatedAt: now, HasPassword: true}
		if err := insertAdmin(ctx, tx, a, hash); err != nil {
			if errors.Is(err, ErrConflict) {
				return nil, Conflict("There is already an admin called %s. Choose another name.", name)
			}
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}
	s.changed()
	return a, nil
}

// RevokeInvitation kills a link. A reset's admin stays without a password, locked out, until
// another is made.
func (s *Store) RevokeInvitation(ctx context.Context, id string) error {
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM invitations WHERE id = ? AND expires_at > ?`, id, unix(s.Now()))
	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("There is no such invitation.")
	}
	return nil
}

// SweepInvitations collects invitations nobody used.
func (s *Store) SweepInvitations(ctx context.Context) (int64, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM invitations WHERE expires_at <= ?`, unix(s.Now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
