package repo

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/security"
	"go-backend/internal/store/model"
)

func openBackupTestPanel(t *testing.T, name string) (*Repository, string) {
	t.Helper()
	t.Setenv("NATR_INIT_ADMIN_USER", name)
	t.Setenv("NATR_INIT_ADMIN_PASSWORD", "initial-admin-pass")
	r, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	var user model.User
	if err := r.db.First(&user, 1).Error; err != nil {
		t.Fatal(err)
	}
	hash := name + "-session-hash"
	if err := r.CreateBrowserSession(&model.BrowserSession{UserID: user.ID, Hash: hash, DeviceID: name,
		Version: user.PasswordChangedAt, ActiveAtMs: time.Now().UnixMilli(), ExpiresAtMs: time.Now().Add(time.Hour).UnixMilli()}, ""); err != nil {
		t.Fatal(err)
	}
	return r, hash
}

func TestPanelBackupRoundTripAndRollback(t *testing.T) {
	ctx := context.Background()
	source, sourceSession := openBackupTestPanel(t, "old-admin")
	target, targetSession := openBackupTestPanel(t, "new-admin")
	const oldMaster = "original-key-never-exported"
	const newMaster = "destination-key-never-exported"
	const totp = "JBSWY3DPEHPK3PXP"
	const bot = "test-telegram-token"
	factor, err := security.SealFactor(oldMaster, 1, totp)
	if err != nil {
		t.Fatal(err)
	}
	token, err := security.SealTelegramToken(oldMaster, bot)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []any{
		&model.TOTPFactor{UserID: 1, EncryptedSecret: factor},
		&model.TelegramSettings{ID: 1, EncryptedToken: token},
		&model.Node{ID: 4201, Name: "migrated-node", Secret: "node-identity-test-only"},
		&model.StatisticsFlow{ID: 7101, UserID: 1, Flow: 1<<60 + 12345},
	} {
		if err := source.db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	var snapshot bytes.Buffer
	if report, err := source.BackupPanel(ctx, &snapshot, oldMaster); err != nil || report.TelegramNeedsSetup {
		t.Fatal(err)
	}
	for _, forbidden := range []string{oldMaster, sourceSession, targetSession} {
		if bytes.Contains(snapshot.Bytes(), []byte(forbidden)) {
			t.Fatalf("backup exposed installation-only value")
		}
	}
	if err := target.RestorePanel(ctx, bytes.NewReader(snapshot.Bytes()[:snapshot.Len()-8]), newMaster, targetSession); !errors.Is(err, ErrInvalidPanelBackup) {
		t.Fatalf("truncated backup should fail: %v", err)
	}
	var u model.User
	if err := target.db.First(&u, 1).Error; err != nil || u.User != "new-admin" {
		t.Fatalf("rollback lost destination account: %v", err)
	}
	if _, ok := target.BrowserClaims(targetSession); !ok {
		t.Fatal("failed restore revoked the destination session")
	}
	if err := target.RestorePanel(ctx, bytes.NewReader(snapshot.Bytes()), newMaster, targetSession); err != nil {
		t.Fatal(err)
	}
	if _, ok := target.BrowserClaims(targetSession); ok {
		t.Fatal("previous destination session still works")
	}
	if _, ok := target.BrowserClaims(sourceSession); ok {
		t.Fatal("source session was imported")
	}
	if err := target.db.First(&u, 1).Error; err != nil || u.User != "old-admin" {
		t.Fatalf("old account was not restored: %v", err)
	}
	var node model.Node
	if err := target.db.First(&node, 4201).Error; err != nil || node.Secret != "node-identity-test-only" {
		t.Fatalf("node identity was not restored: %v", err)
	}
	var stats model.StatisticsFlow
	if err := target.db.First(&stats, 7101).Error; err != nil || stats.Flow != 1<<60+12345 {
		t.Fatalf("traffic history lost integer precision: %v", err)
	}
	var restoredFactor model.TOTPFactor
	if err := target.db.First(&restoredFactor, 1).Error; err != nil {
		t.Fatal(err)
	}
	if got, err := security.OpenFactor(newMaster, 1, restoredFactor.EncryptedSecret); err != nil || got != totp {
		t.Fatalf("TOTP credential did not survive key change: %v", err)
	}
	var restoredTelegram model.TelegramSettings
	if err := target.db.First(&restoredTelegram, 1).Error; err != nil {
		t.Fatal(err)
	}
	if got, err := security.OpenTelegramToken(newMaster, restoredTelegram.EncryptedToken); err != nil || got != bot {
		t.Fatalf("Telegram credential did not survive key change: %v", err)
	}
	if err := source.RestorePanel(ctx, bytes.NewReader(snapshot.Bytes()), oldMaster, sourceSession); !errors.Is(err, ErrPanelNotEmpty) {
		t.Fatalf("restore allowed overwriting a panel with existing data: %v", err)
	}
	if _, err := source.BackupPanel(ctx, &bytes.Buffer{}, newMaster); !errors.Is(err, ErrPanelBackupSecrets) {
		t.Fatalf("export silently accepted unreadable TOTP credentials: %v", err)
	}

	stale, err := security.SealTelegramToken(newMaster, bot)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.db.Model(&model.TelegramSettings{}).Where("id = 1").Updates(map[string]any{"encrypted_token": stale, "enabled": true, "chat_id": "12345"}).Error; err != nil {
		t.Fatal(err)
	}
	snapshot.Reset()
	if report, err := source.BackupPanel(ctx, &snapshot, oldMaster); err != nil || !report.TelegramNeedsSetup {
		t.Fatalf("export with stale bot token needs an explicit notice, got %+v, %v", report, err)
	}
	other, otherSession := openBackupTestPanel(t, "another-admin")
	if err := other.RestorePanel(ctx, bytes.NewReader(snapshot.Bytes()), newMaster, otherSession); err != nil {
		t.Fatal(err)
	}
	if err := other.db.First(&restoredTelegram, 1).Error; err != nil || restoredTelegram.Enabled || len(restoredTelegram.EncryptedToken) != 0 || restoredTelegram.ChatID != "12345" {
		t.Fatalf("expected to retain channel settings while disabling notifications: %v", err)
	}
}
