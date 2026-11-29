package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// An admin added by name has no password until they set one from the link, which lasts a day;
// after that they are locked out until another is made.
func TestAnInvitedAdminSetsTheirPasswordWithinADay(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	st.SetClock(func() time.Time { return now })
	a, token, err := st.InviteAdmin(ctx, "Anna")
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "anna" || a.HasPassword || !a.InvitationExpires.Equal(now.Add(24*time.Hour)) {
		t.Errorf("invited as %+v", a)
	}
	if _, _, err := st.InviteAdmin(ctx, "anna"); !errors.Is(err, ErrConflict) {
		t.Errorf("the name again: %v", err)
	}
	if _, err := st.AuthenticateAdmin(ctx, "anna", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("signed in without a password: %v", err)
	}

	now = now.Add(24 * time.Hour)
	if _, err := st.AcceptInvitation(ctx, token, pw); !errors.Is(err, ErrNotFound) {
		t.Errorf("accepted after a day: %v", err)
	}
	list, _ := st.Admins(ctx)
	if len(list) != 1 || list[0].HasPassword || list[0].Invited(now) {
		t.Errorf("not locked out: %+v", list)
	}

	token, _, err = st.ResetAdmin(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.AcceptInvitation(ctx, token, pw); err != nil || got.ID != a.ID {
		t.Fatalf("accepted the new one: %v, %v", got, err)
	}
	if _, err := st.AuthenticateAdmin(ctx, "anna", pw); err != nil {
		t.Errorf("the password set: %v", err)
	}
	if _, err := st.InvitationFor(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the link outlived its use: %v", err)
	}
}

// A reset takes the password away and signs the admin out at once; a second reset replaces the
// first link.
func TestAResetLocksAnAdminOutUntilTheyUseTheLink(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	a := admin(t, st, "anna")
	st.CreateSession(ctx, "cookie", a.ID, Client{})
	first, _, err := st.ResetAdmin(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AuthenticateAdmin(ctx, "anna", pw); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old password outlived the reset: %v", err)
	}
	if _, err := st.SessionByToken(ctx, "cookie"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the session outlived the reset: %v", err)
	}
	second, _, _ := st.ResetAdmin(ctx, a.ID)
	if _, err := st.AcceptInvitation(ctx, first, pw); !errors.Is(err, ErrNotFound) {
		t.Errorf("the replaced link: %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, second, "short"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a short password: %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, second, pw); err != nil {
		t.Errorf("the link was spent by a refusal: %v", err)
	}
	if _, _, err := st.ResetAdmin(ctx, "ad_nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("nobody: %v", err)
	}
}

// A revoked invitation's link is dead, and the admin stays, locked out.
func TestARevokedInvitationLeavesTheAdminLockedOut(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	a, token, _ := st.InviteAdmin(ctx, "anna")
	if err := st.RevokeInvitation(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RevokeInvitation(ctx, a.ID); !errors.Is(err, ErrNotFound) {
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
	st.InviteAdmin(ctx, "anna")
	if err := st.DeleteAdmin(ctx, me.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("deleting the only one with a password: %v", err)
	}

	st = openStore(t)
	st.InviteAdmin(ctx, "anna")
	if has, _ := st.HasAdmin(ctx); has {
		t.Error("an invited admin counts as somebody who can sign in")
	}
}

// An admin link given an invited name sets that admin's password and ends the invitation.
func TestAnAdminLinkEndsAnInvitation(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	a, token, _ := st.InviteAdmin(ctx, "anna")
	link, _, _ := st.CreateAdminLink(ctx)
	if got, err := st.UseAdminLink(ctx, link, "anna", pw); err != nil || got.ID != a.ID {
		t.Fatalf("admin link: %v, %v", got, err)
	}
	if _, err := st.InvitationFor(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the invitation outlived the password: %v", err)
	}
}
