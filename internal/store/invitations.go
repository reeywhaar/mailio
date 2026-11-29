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

// errInvitationDead is the one refusal for an invitation used, revoked, replaced, expired or never
// made, for the reason errLinkDead is one.
var errInvitationDead = NotFound("That invitation has been used, revoked or has expired. Ask an admin for a new one.")

// InviteAdmin adds an admin by name, without a password, and returns the token of the link they
// set one from.
func (s *Store) InviteAdmin(ctx context.Context, name string) (*Admin, string, error) {
	name, err := AdminName(name)
	if err != nil {
		return nil, "", err
	}
	now := s.Now()
	a := &Admin{ID: ids.New(ids.Admin, now.UnixMilli()), Name: name, CreatedAt: now}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", fmt.Errorf("invite admin: %w", err)
	}
	defer tx.Rollback()
	if err := insertAdmin(ctx, tx, a, ""); err != nil {
		return nil, "", err
	}
	token, expires, err := invite(ctx, tx, a.ID, now)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", fmt.Errorf("invite admin: %w", err)
	}
	s.changed()
	a.InvitationExpires = expires
	return a, token, nil
}

// ResetAdmin takes an admin's password away, signs them out everywhere, and returns the token of
// a new link to set another from, replacing any earlier one. Until they use it they are locked
// out, and after it lapses too.
func (s *Store) ResetAdmin(ctx context.Context, id string) (string, time.Time, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("reset admin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE admins SET password_hash = '' WHERE id = ?`, id)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("reset admin: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", time.Time{}, NotFound("There is no such admin.")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, id); err != nil {
		return "", time.Time{}, fmt.Errorf("reset admin: %w", err)
	}
	token, expires, err := invite(ctx, tx, id, s.Now())
	if err != nil {
		return "", time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", time.Time{}, fmt.Errorf("reset admin: %w", err)
	}
	s.changed()
	return token, expires, nil
}

// invite makes an admin's one invitation, replacing an earlier one. The token is readable exactly
// once: only its hash is kept, so a lost link is replaced rather than recovered.
func invite(ctx context.Context, tx *sql.Tx, adminID string, now time.Time) (string, time.Time, error) {
	token, err := Secret()
	if err != nil {
		return "", time.Time{}, err
	}
	expires := now.Add(InvitationLifetime)
	if _, err := tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO admin_invitations (admin_id, token_hash, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		adminID, hashToken(token), unix(now), unix(expires)); err != nil {
		return "", time.Time{}, fmt.Errorf("invite admin: %w", err)
	}
	return token, expires, nil
}

// InvitationFor returns the admin a live invitation is for, which tells the page whose it is
// before somebody types a password into it.
func (s *Store) InvitationFor(ctx context.Context, token string) (*Admin, error) {
	return invitedAdmin(ctx, s.reader, token, s.Now())
}

func invitedAdmin(ctx context.Context, db queryer, token string, now time.Time) (*Admin, error) {
	a, err := adminWhere(ctx, db,
		`id = (SELECT admin_id FROM admin_invitations WHERE token_hash = ? AND expires_at > ?)`,
		hashToken(token), unix(now))
	if errors.Is(err, ErrNotFound) {
		return nil, errInvitationDead
	}
	return a, err
}

// AcceptInvitation spends an invitation on a password and returns the admin who now has it.
//
// The password is checked before the invitation is touched, so a short one leaves it unspent. The
// spend is a guarded delete in the same transaction as the password, so two requests racing on
// one link set one password.
func (s *Store) AcceptInvitation(ctx context.Context, token, password string) (*Admin, error) {
	if _, err := s.InvitationFor(ctx, token); err != nil {
		return nil, err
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
	a, err := invitedAdmin(ctx, tx, token, now)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx,
		`DELETE FROM admin_invitations WHERE token_hash = ? AND expires_at > ?`, hashToken(token), unix(now))
	if err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errInvitationDead
	}
	if err := setAdminPassword(ctx, tx, a.ID, hash, ""); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}
	s.changed()
	a.HasPassword, a.InvitationExpires = true, time.Time{}
	return a, nil
}

// RevokeInvitation kills an admin's invitation. They stay without a password, locked out, until
// another is made or they are deleted.
func (s *Store) RevokeInvitation(ctx context.Context, adminID string) error {
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM admin_invitations WHERE admin_id = ? AND expires_at > ?`, adminID, unix(s.Now()))
	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("That admin has no invitation.")
	}
	return nil
}

// SweepInvitations collects invitations nobody used.
func (s *Store) SweepInvitations(ctx context.Context) (int64, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM admin_invitations WHERE expires_at <= ?`, unix(s.Now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
