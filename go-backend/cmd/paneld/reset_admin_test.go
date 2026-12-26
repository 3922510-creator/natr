package main

import (
	"path/filepath"
	"strings"
	"testing"

	"go-backend/internal/security"
	"go-backend/internal/store/repo"
)

func TestResetAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.db")
	if err := resetAdmin(path, strings.NewReader("operator\nexample-passphrase\n")); err == nil {
		t.Fatal("accepted nonexistent database")
	}
	r, err := repo.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	before, err := r.GetUserByID(1)
	if err != nil || before == nil {
		t.Fatal("missing fixture admin", err)
	}
	if err := resetAdmin(path, strings.NewReader("operator\nshort\n")); err == nil {
		t.Fatal("accepted invalid password")
	}
	if err := resetAdmin(path, strings.NewReader("operator\nexample-passphrase\n")); err != nil {
		t.Fatal(err)
	}
	after, err := r.GetUserByID(1)
	if err != nil || after == nil || after.User != "operator" || after.PasswordChangedAt <= before.PasswordChangedAt || !security.VerifyPassword(after.Pwd, "example-passphrase") {
		t.Fatal("administrator reset did not take effect", err)
	}
	if err := resetAdmin(path, strings.NewReader("\nanother-passphrase\n")); err != nil {
		t.Fatal(err)
	}
	after, err = r.GetUserByID(1)
	if err != nil || after == nil || after.User != "operator" || !security.VerifyPassword(after.Pwd, "another-passphrase") {
		t.Fatal("password-only reset did not take effect", err)
	}
}
