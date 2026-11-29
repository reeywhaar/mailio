package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"mailio/internal/config"
	"mailio/internal/store"
)

// instance is the environment of an instance on an empty data directory, which it returns.
func instance(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.PublicURLEnv, "https://mail.example.org")
	t.Setenv(config.DataDirEnv, dir)
	t.Setenv(config.SecretKeyEnv, base64.StdEncoding.EncodeToString(make([]byte, 32)))
	return dir
}

// run is the command line given args, and what it printed: the link alone on stdout, so a shell
// can capture it.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := root()
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return strings.TrimSpace(out.String()), err
}

// invitationFor is whose live invitation a printed link is.
func invitationFor(t *testing.T, dir, link string) (string, error) {
	t.Helper()
	token, ok := strings.CutPrefix(link, "https://mail.example.org/password#")
	if !ok {
		t.Fatalf("not an invitation's link: %q", link)
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, err := st.InvitationFor(context.Background(), token)
	if err != nil {
		return "", err
	}
	return a.Name, nil
}

func TestAdminInvitePrintsTheNewAdminsLink(t *testing.T) {
	dir := instance(t)
	link, err := run(t, "admin", "invite", "Anna")
	if err != nil {
		t.Fatal(err)
	}
	if name, err := invitationFor(t, dir, link); err != nil || name != "anna" {
		t.Errorf("the link is for %q: %v", name, err)
	}
	if _, err := run(t, "admin", "invite", "anna"); !errors.Is(err, store.ErrConflict) {
		t.Errorf("the name again: %v", err)
	}
	if _, err := run(t, "admin", "invite"); err == nil {
		t.Error("no name")
	}
}

func TestAdminResetWithANamePrintsANewLinkForThatAdmin(t *testing.T) {
	dir := instance(t)
	first, _ := run(t, "admin", "invite", "anna")
	second, err := run(t, "admin", "reset", "anna")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invitationFor(t, dir, first); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the first link outlived the reset: %v", err)
	}
	if name, err := invitationFor(t, dir, second); err != nil || name != "anna" {
		t.Errorf("the new link is for %q: %v", name, err)
	}
	if _, err := run(t, "admin", "reset", "nobody"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("nobody: %v", err)
	}
}

func TestAdminResetWithoutANamePrintsAnAdminLink(t *testing.T) {
	instance(t)
	link, err := run(t, "admin", "reset")
	if err != nil || !strings.HasPrefix(link, "https://mail.example.org/admin/password#token=") {
		t.Errorf("printed %q: %v", link, err)
	}
}
