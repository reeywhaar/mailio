package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"mailio/internal/store/migrations"
)

// An invitation for a name makes that admin when it is used, and not before.
func TestAnInvitationMakesItsAdminWhenUsed(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	me := admin(t, st, "misha")
	inv, token, err := st.Invite(ctx, me.ID, "Anna")
	if err != nil {
		t.Fatal(err)
	}
	if inv.Kind != KindInvitation || inv.Name != "anna" || inv.By != "misha" {
		t.Errorf("invited as %+v", inv)
	}
	if _, _, err := st.Invite(ctx, "", "anna"); !errors.Is(err, ErrConflict) {
		t.Errorf("the name invited again: %v", err)
	}
	if _, _, err := st.Invite(ctx, "", "misha"); !errors.Is(err, ErrConflict) {
		t.Errorf("a name an admin has: %v", err)
	}
	if list, _ := st.Admins(ctx); len(list) != 1 {
		t.Errorf("an admin before the link is used: %+v", list)
	}

	// A name typed on the page is not read: this one was chosen for them.
	a, err := st.AcceptInvitation(ctx, token, "somebody", pw)
	if err != nil || a.Name != "anna" {
		t.Fatalf("accepted as %+v: %v", a, err)
	}
	if _, err := st.AuthenticateAdmin(ctx, "anna", pw); err != nil {
		t.Errorf("the password set: %v", err)
	}
	if _, err := st.InvitationFor(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the link outlived its use: %v", err)
	}
}

// An invitation without a name takes the one its invitee chooses, which nobody may have.
func TestAnInvitationWithoutANameTakesTheInviteesChoice(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	admin(t, st, "misha")
	inv, token, err := st.Invite(ctx, "", "")
	if err != nil || inv.Name != "" || inv.By != "" {
		t.Fatalf("invited as %+v: %v", inv, err)
	}
	if _, err := st.AcceptInvitation(ctx, token, "", pw); !errors.Is(err, ErrInvalid) {
		t.Errorf("no name: %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, token, "misha", pw); !errors.Is(err, ErrConflict) {
		t.Errorf("a name taken: %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, token, "langdon", "short"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a short password: %v", err)
	}
	a, err := st.AcceptInvitation(ctx, token, "Langdon", pw)
	if err != nil || a.Name != "langdon" {
		t.Errorf("accepted after the refusals as %+v: %v", a, err)
	}
}

// An invitation lasts a day: then its link is dead, it leaves the list, and its name is free.
func TestAnInvitationLapsesAfterADay(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	st.SetClock(func() time.Time { return now })
	inv, token, _ := st.Invite(ctx, "", "anna")
	if !inv.ExpiresAt.Equal(now.Add(24 * time.Hour)) {
		t.Errorf("expires at %v", inv.ExpiresAt)
	}
	now = now.Add(24 * time.Hour)
	if _, err := st.AcceptInvitation(ctx, token, "", pw); !errors.Is(err, ErrNotFound) {
		t.Errorf("accepted after a day: %v", err)
	}
	if list, _ := st.Invitations(ctx); len(list) != 0 {
		t.Errorf("still listed: %+v", list)
	}
	if _, _, err := st.Invite(ctx, "", "anna"); err != nil {
		t.Errorf("the name again: %v", err)
	}
}

// A reset takes the password away and signs the admin out at once; a second reset replaces the
// first link, and using the link sets the password again.
func TestAResetLocksAnAdminOutUntilTheyUseTheLink(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	me := admin(t, st, "misha")
	a, _ := st.CreateAdmin(ctx, "anna", pw)
	st.CreateSession(ctx, "cookie", a.ID, Client{})
	inv, first, err := st.ResetAdmin(ctx, me.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Kind != KindReset || inv.Name != "anna" || inv.By != "misha" {
		t.Errorf("reset as %+v", inv)
	}
	if _, err := st.AuthenticateAdmin(ctx, "anna", pw); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old password outlived the reset: %v", err)
	}
	if _, err := st.SessionByToken(ctx, "cookie"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the session outlived the reset: %v", err)
	}
	_, second, _ := st.ResetAdmin(ctx, "", a.ID)
	if _, err := st.AcceptInvitation(ctx, first, "", pw); !errors.Is(err, ErrNotFound) {
		t.Errorf("the replaced link: %v", err)
	}
	if got, err := st.AcceptInvitation(ctx, second, "", "a new password"); err != nil || got.ID != a.ID {
		t.Fatalf("accepted as %+v: %v", got, err)
	}
	if _, err := st.AuthenticateAdmin(ctx, "anna", "a new password"); err != nil {
		t.Errorf("the new password: %v", err)
	}
	if _, _, err := st.ResetAdmin(ctx, "", "ad_nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("nobody: %v", err)
	}
}

// A revoked reset's link is dead, and the admin stays, locked out.
func TestARevokedResetLeavesTheAdminLockedOut(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	a := admin(t, st, "anna")
	inv, token, _ := st.ResetAdmin(ctx, "", a.ID)
	if err := st.RevokeInvitation(ctx, inv.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RevokeInvitation(ctx, inv.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked twice: %v", err)
	}
	if _, err := st.InvitationFor(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the link outlived the revoke: %v", err)
	}
	if got, err := st.AdminByID(ctx, a.ID); err != nil || got.HasPassword {
		t.Errorf("after the revoke: %+v, %v", got, err)
	}
}

// Locked-out admins are not who keeps the interface reachable: the last admin with a password
// stays, and only an admin with one stops serve printing an admin link.
func TestTheLastAdminWhoCanSignInStays(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	me := admin(t, st, "misha")
	anna, _ := st.CreateAdmin(ctx, "anna", pw)
	st.ResetAdmin(ctx, me.ID, anna.ID)
	if err := st.DeleteAdmin(ctx, me.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("deleting the only one with a password: %v", err)
	}
	st.ResetAdmin(ctx, anna.ID, me.ID)
	if has, _ := st.HasAdmin(ctx); has {
		t.Error("locked-out admins count as somebody who can sign in")
	}
}

// Deleting an admin ends the invitations they made, and an admin link given a reset admin's name
// ends the reset.
func TestInvitationsEndWithTheirAdmins(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	me := admin(t, st, "misha")
	anna, _ := st.CreateAdmin(ctx, "anna", pw)
	_, made, _ := st.Invite(ctx, anna.ID, "")
	if err := st.DeleteAdmin(ctx, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InvitationFor(ctx, made); !errors.Is(err, ErrNotFound) {
		t.Errorf("an invitation outlived who made it: %v", err)
	}

	boris, _ := st.CreateAdmin(ctx, "boris", pw)
	_, reset, _ := st.ResetAdmin(ctx, me.ID, boris.ID)
	link, _, _ := st.CreateAdminLink(ctx)
	if _, err := st.UseAdminLink(ctx, link, "boris", pw); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InvitationFor(ctx, reset); !errors.Is(err, ErrNotFound) {
		t.Errorf("the reset outlived the password: %v", err)
	}
}

// A link made before invitations stood apart was always an admin's, made without a password: it
// comes over as that admin's reset, and still works.
func TestAnEarlierLinkBecomesItsAdminsReset(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	raw, err := sql.Open("sqlite", filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunBefore(ctx, raw, "20261129123357_invitations"); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte("an earlier token"))
	expires := time.Now().Add(time.Hour).Unix()
	if _, err := raw.Exec(`INSERT INTO admins (id, name, password_hash, created_at) VALUES ('ad_01anna', 'anna', '', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO admin_invitations (admin_id, token_hash, created_at, expires_at) VALUES ('ad_01anna', ?, 0, ?)`,
		hash[:], expires); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("the database does not open: %v", err)
	}
	defer st.Close()
	inv, err := st.InvitationFor(ctx, "an earlier token")
	if err != nil || inv.Kind != KindReset || inv.Name != "anna" {
		t.Fatalf("came over as %+v: %v", inv, err)
	}
	if a, err := st.AcceptInvitation(ctx, "an earlier token", "", pw); err != nil || a.Name != "anna" {
		t.Errorf("accepted as %+v: %v", a, err)
	}
}
