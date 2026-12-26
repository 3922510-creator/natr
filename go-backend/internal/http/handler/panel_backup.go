package handler

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/store/repo"
)

const panelBackupLimit = 128 << 20

var errPanelBackupTooLarge = errors.New("备份文件不能超过 128 MiB")

type panelBackupWriter struct {
	w    io.Writer
	left int64
}

func (w *panelBackupWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, errPanelBackupTooLarge
	}
	n, err := w.w.Write(p)
	w.left -= int64(n)
	return n, err
}

func (h *Handler) beginPanelBackup(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !isAdminRequest(r) {
		response.WriteJSONStatus(w, http.StatusForbidden, response.Err(403, "权限不足"))
		return false
	}
	if !h.panelBackupMu.TryLock() {
		response.WriteJSONStatus(w, http.StatusConflict, response.Err(409, "已有备份或恢复正在进行，请稍后再试"))
		return false
	}
	return true
}

func (h *Handler) downloadPanelBackup(w http.ResponseWriter, r *http.Request) {
	if !h.beginPanelBackup(w, r) {
		return
	}
	defer h.panelBackupMu.Unlock()
	f, err := h.repo.NewPanelBackupStagingFile()
	if err != nil {
		writeInternalError(w, "panel-backup/staging", err)
		return
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	out := &panelBackupWriter{w: f, left: panelBackupLimit}
	report, err := h.repo.BackupPanel(ctx, out, h.jwtSecret)
	if err != nil {
		switch {
		case errors.Is(err, errPanelBackupTooLarge), errors.Is(err, repo.ErrPanelBackupSecrets):
			response.WriteJSONStatus(w, http.StatusUnprocessableEntity, response.Err(422, err.Error()))
		default:
			writeInternalError(w, "panel-backup/download", err)
		}
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		writeInternalError(w, "panel-backup/seek", err)
		return
	}
	name := "natr-" + time.Now().UTC().Format("20060102-150405Z") + ".natr-backup"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Length", strconv.FormatInt(panelBackupLimit-out.left, 10))
	if report.TelegramNeedsSetup {
		w.Header().Set("X-NATR-Backup-Notice", "telegram-needs-setup")
	}
	_, _ = io.Copy(w, f)
}

func (h *Handler) restorePanelBackup(w http.ResponseWriter, r *http.Request) {
	if !h.beginPanelBackup(w, r) {
		return
	}
	defer h.panelBackupMu.Unlock()
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/octet-stream" || r.Header.Get("X-NATR-Restore") != "confirm" {
		response.WriteJSONStatus(w, http.StatusBadRequest, response.Err(400, "请选择 NATR 备份文件并确认恢复"))
		return
	}
	if r.ContentLength > panelBackupLimit {
		response.WriteJSONStatus(w, http.StatusRequestEntityTooLarge, response.Err(413, errPanelBackupTooLarge.Error()))
		return
	}
	f, err := h.repo.NewPanelBackupStagingFile()
	if err != nil {
		writeInternalError(w, "panel-restore/staging", err)
		return
	}
	defer f.Close()
	// Extend the normal 30-second request deadline only for this bounded,
	// authenticated upload. The transaction has a separate two-minute limit.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(2 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, panelBackupLimit)
	defer r.Body.Close()
	if _, err := io.Copy(f, r.Body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.WriteJSONStatus(w, http.StatusRequestEntityTooLarge, response.Err(413, errPanelBackupTooLarge.Error()))
		} else {
			writeInternalError(w, "panel-restore/upload", err)
		}
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		writeInternalError(w, "panel-restore/seek", err)
		return
	}
	claims, _ := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := h.repo.RestorePanel(ctx, f, h.jwtSecret, claims.SessionHash); err != nil {
		switch {
		case errors.Is(err, repo.ErrInvalidPanelBackup):
			response.WriteJSONStatus(w, http.StatusUnprocessableEntity, response.Err(422, err.Error()))
		case errors.Is(err, repo.ErrPanelNotEmpty):
			response.WriteJSONStatus(w, http.StatusConflict, response.Err(409, err.Error()))
		case errors.Is(err, repo.ErrPanelRestoreAuth):
			response.WriteJSONStatus(w, http.StatusUnauthorized, response.Err(401, err.Error()))
		default:
			writeInternalError(w, "panel-restore/apply", err)
		}
		return
	}
	setBrowserCookie(w, "", 0)
	response.WriteJSON(w, response.OKEmpty())
}
