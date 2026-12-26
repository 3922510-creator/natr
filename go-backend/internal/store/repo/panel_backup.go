package repo

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/security"
	"gorm.io/gorm"
)

const panelBackupFormat = "natr-panel-backup-v1"

var (
	ErrInvalidPanelBackup = errors.New("备份损坏或与此版本不兼容，请使用同版本 NATR 下载的备份文件")
	ErrPanelNotEmpty      = errors.New("只允许恢复到没有业务数据的新面板，现有数据未更改")
	ErrPanelBackupSecrets = errors.New("旧面板无法解密已有的两步验证凭据，未生成备份")
	ErrPanelRestoreAuth   = errors.New("登录已失效，请重新登录后再试")
)

// Stage on the data volume instead of buffering sensitive data in memory.
// On Linux the open descriptor remains usable after unlinking, even if paneld exits.
func (r *Repository) NewPanelBackupStagingFile() (*os.File, error) {
	if err := r.ensureReady(); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(r.dbPath), ".natr-backup-*")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(f.Name()); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

type backupHeader struct {
	Format string              `json:"format"`
	Schema int                 `json:"schema"`
	Tables map[string][]string `json:"tables"`
}

type PanelBackupReport struct {
	TelegramNeedsSetup bool
}

type backupBlob struct {
	Blob []byte `json:"blob"`
}

func backupIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func backupCatalog(tx *gorm.DB) (backupHeader, []string, error) {
	h := backupHeader{panelBackupFormat, currentSchemaVersion, make(map[string][]string)}
	var tables []string
	if err := tx.Raw(`SELECT name FROM main.sqlite_schema WHERE type = 'table' AND
		(name NOT GLOB 'sqlite_*' OR name = 'sqlite_sequence') AND name NOT IN ('schema_version', 'browser_session')
		ORDER BY (name = 'sqlite_sequence'), name`).Scan(&tables).Error; err != nil {
		return h, nil, err
	}
	for _, table := range tables {
		var cols []string
		if err := tx.Raw(`SELECT name FROM pragma_table_info(?) ORDER BY name`, table).Scan(&cols).Error; err != nil {
			return h, nil, err
		}
		if len(cols) == 0 {
			return h, nil, fmt.Errorf("no backup columns for %q", table)
		}
		h.Tables[table] = cols
	}
	return h, tables, nil
}

func backupColumnList(cols []string) string {
	quoted := make([]string, len(cols))
	for i, col := range cols {
		quoted[i] = backupIdent(col)
	}
	return strings.Join(quoted, ",")
}

// BackupPanel writes a consistent logical snapshot. It carries neither the
// installation's master key nor browser sessions. The exported data is sensitive.
func (r *Repository) BackupPanel(ctx context.Context, dst io.Writer, master string) (PanelBackupReport, error) {
	var report PanelBackupReport
	if err := r.ensureReady(); err != nil {
		return report, err
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		h, tables, err := backupCatalog(tx)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(dst)
		if err := enc.Encode(h); err != nil {
			return err
		}
		for _, table := range tables {
			if err := writeBackupTable(tx, enc, table, h.Tables[table], master, &report); err != nil {
				return err
			}
		}
		return nil
	})
	return report, err
}

func writeBackupTable(tx *gorm.DB, enc *json.Encoder, table string, cols []string, master string, report *PanelBackupReport) error {
	rows, err := tx.Raw("SELECT " + backupColumnList(cols) + " FROM main." + backupIdent(table)).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	values, args := make([]any, len(cols)), make([]any, len(cols))
	for i := range args {
		args[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(args...); err != nil {
			return err
		}
		if err := backupCredentials(table, cols, values, master, false); err != nil {
			if table != "telegram_settings" {
				return ErrPanelBackupSecrets // Never silently drop two-step verification.
			}
			token, enabled := slices.Index(cols, "encrypted_token"), slices.Index(cols, "enabled")
			if token < 0 || enabled < 0 {
				return ErrIncompatibleSchema
			}
			// This token already cannot be used on the source. Preserve the
			// channel's other settings, but require a new token on the target.
			values[token], values[enabled] = nil, false
			report.TelegramNeedsSetup = true
		}
		for i, v := range values {
			if b, ok := v.([]byte); ok {
				values[i] = backupBlob{b}
			}
		}
		if err := enc.Encode(values); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return enc.Encode(nil) // end of this table, including empty tables
}

// Nothing from the upload is executed as SQL. The local schema defines table
// and column names; uploaded rows are bound as values in one transaction.
func (r *Repository) RestorePanel(ctx context.Context, src io.Reader, master, sessionHash string) error {
	if err := r.ensureReady(); err != nil {
		return err
	}
	dec := json.NewDecoder(src)
	dec.UseNumber()
	var incoming backupHeader
	if err := dec.Decode(&incoming); err != nil || incoming.Format != panelBackupFormat || incoming.Schema != currentSchemaVersion {
		return ErrInvalidPanelBackup
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int64
		now := time.Now()
		var oldVersion int64
		result := tx.Raw(`SELECT s.version FROM browser_session AS s JOIN "user" AS u ON u.id = s.user_id
			WHERE s.hash = ? AND s.expires_at_ms > ? AND s.active_at_ms > ? AND s.role_id = 0
			AND u.role_id = 0 AND u.status = 1 AND u.must_change_password = 0 AND s.version = u.password_changed_at`, sessionHash, now.UnixMilli(), now.Add(-auth.AdminIdle).UnixMilli()).Scan(&oldVersion)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrPanelRestoreAuth
		}
		if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM node) OR EXISTS(SELECT 1 FROM node_uninstall)
			OR EXISTS(SELECT 1 FROM tunnel) OR EXISTS(SELECT 1 FROM forward)
			OR EXISTS(SELECT 1 FROM "user" WHERE id <> 1)`).Scan(&n).Error; err != nil {
			return err
		}
		if n != 0 {
			return ErrPanelNotEmpty
		}
		local, tables, err := backupCatalog(tx)
		if err != nil {
			return err
		}
		if len(local.Tables) != len(incoming.Tables) {
			return ErrInvalidPanelBackup
		}
		for _, table := range tables {
			if !slices.Equal(local.Tables[table], incoming.Tables[table]) {
				return ErrInvalidPanelBackup
			}
		}
		for _, table := range tables {
			if err := readBackupTable(tx, dec, table, local.Tables[table], master); err != nil {
				return err
			}
		}
		if dec.Decode(new(any)) != io.EOF {
			return ErrInvalidPanelBackup
		}
		if err := tx.Raw(`SELECT count(*) FROM "user" WHERE id = 1 AND role_id = 0 AND status = 1
			AND length(user) > 0 AND length(pwd) > 0`).Scan(&n).Error; err != nil {
			return err
		}
		if n != 1 {
			return ErrInvalidPanelBackup
		}
		// Invalidate an in-flight login or 2FA challenge verified against the
		// fresh destination account before the import, even for identical seed versions.
		version := time.Now().UnixMilli()
		if version == oldVersion {
			version++
		}
		if err := tx.Exec(`UPDATE "user" SET password_changed_at = ? WHERE id = 1`, version).Error; err != nil {
			return err
		}
		return tx.Exec(`DELETE FROM browser_session`).Error
	})
}

func readBackupTable(tx *gorm.DB, dec *json.Decoder, table string, cols []string, master string) error {
	name := "main." + backupIdent(table)
	if err := tx.Exec("DELETE FROM " + name).Error; err != nil {
		return err
	}
	query := "INSERT INTO " + name + " (" + backupColumnList(cols) + ") VALUES (?" + strings.Repeat(",?", len(cols)-1) + ")"
	// Database/sql binding also avoids GORM expanding a blob into a list.
	stmt, err := tx.Statement.ConnPool.PrepareContext(tx.Statement.Context, query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for {
		var row []any
		if err := dec.Decode(&row); err != nil {
			return ErrInvalidPanelBackup
		}
		if row == nil {
			return nil
		}
		if len(row) != len(cols) {
			return ErrInvalidPanelBackup
		}
		for i, v := range row {
			value, err := decodeBackupValue(v)
			if err != nil {
				return err
			}
			row[i] = value
		}
		if err := backupCredentials(table, cols, row, master, true); err != nil {
			return ErrInvalidPanelBackup
		}
		if _, err := stmt.ExecContext(tx.Statement.Context, row...); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, sql.ErrTxDone) {
				return err
			}
			return ErrInvalidPanelBackup
		}
	}
}

func decodeBackupValue(v any) (any, error) {
	switch v := v.(type) {
	case nil, string, bool:
		return v, nil
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n, nil
		}
		if strings.ContainsAny(string(v), ".eE") {
			if n, err := v.Float64(); err == nil {
				return n, nil
			}
		}
	case map[string]any:
		if s, ok := v["blob"].(string); ok && len(v) == 1 {
			if b, err := base64.StdEncoding.DecodeString(s); err == nil {
				return b, nil
			}
		}
	}
	return nil, ErrInvalidPanelBackup
}

func backupCredentials(table string, cols []string, row []any, master string, restore bool) error {
	var col string
	var open func([]byte) (string, error)
	var seal func(string) ([]byte, error)
	switch table {
	case "totp_factor":
		col = "encrypted_secret"
		idx := slices.Index(cols, "user_id")
		if idx < 0 {
			return ErrInvalidPanelBackup
		}
		uid, ok := row[idx].(int64)
		if !ok || uid <= 0 {
			return ErrInvalidPanelBackup
		}
		open = func(b []byte) (string, error) { return security.OpenFactor(master, uid, b) }
		seal = func(s string) ([]byte, error) { return security.SealFactor(master, uid, s) }
	case "telegram_settings":
		col = "encrypted_token"
		open = func(b []byte) (string, error) { return security.OpenTelegramToken(master, b) }
		seal = func(s string) ([]byte, error) { return security.SealTelegramToken(master, s) }
	default:
		return nil
	}
	idx := slices.Index(cols, col)
	if idx < 0 {
		return ErrInvalidPanelBackup
	}
	if row[idx] == nil && table == "telegram_settings" {
		return nil
	}
	var err error
	if restore {
		secret, ok := row[idx].(string)
		if !ok || secret == "" {
			return ErrInvalidPanelBackup
		}
		row[idx], err = seal(secret)
	} else {
		b, ok := row[idx].([]byte)
		if !ok {
			return ErrInvalidPanelBackup
		}
		if len(b) == 0 && table == "telegram_settings" {
			row[idx] = nil
			return nil
		}
		row[idx], err = open(b)
	}
	return err
}
