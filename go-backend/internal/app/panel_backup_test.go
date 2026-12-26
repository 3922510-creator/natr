package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/config"
	"go-backend/internal/store/model"
)

func TestPanelBackupRoutes(t *testing.T) {
	const origin = "https://natr.example"
	makePanel := func(name string) (*App, *http.Cookie) {
		t.Helper()
		t.Setenv("NATR_INIT_ADMIN_USER", name)
		t.Setenv("NATR_INIT_ADMIN_PASSWORD", "initial-admin-pass")
		a, err := New(config.Config{DBPath: filepath.Join(t.TempDir(), "panel.db"), JWTSecret: name + "-private-key"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = a.repo.Close() })
		state, err := a.repo.GetUserAuthState(1)
		if err != nil {
			t.Fatal(err)
		}
		cookie := &http.Cookie{Name: auth.BrowserCookie, Value: auth.OpaqueID()}
		if err := a.repo.CreateBrowserSession(&model.BrowserSession{
			Hash: auth.SessionDigest(cookie.Value, a.cfg.JWTSecret), DeviceID: name,
			UserID: 1, Version: state.PasswordChangedAt, ActiveAtMs: time.Now().UnixMilli(), ExpiresAtMs: time.Now().Add(time.Hour).UnixMilli(),
		}, ""); err != nil {
			t.Fatal(err)
		}
		return a, cookie
	}
	call := func(a *App, cookie *http.Cookie, action, requestOrigin string, body []byte, confirm bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, origin+"/api/v1/config/backup/"+action, bytes.NewReader(body))
		req.Header.Set("Origin", requestOrigin)
		req.Header.Set(auth.BrowserHeader, "1")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if confirm {
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("X-NATR-Restore", "confirm")
		}
		w := httptest.NewRecorder()
		a.server.Handler.ServeHTTP(w, req)
		return w
	}
	oldPanel, oldCookie := makePanel("old-panel-admin")
	newPanel, newCookie := makePanel("new-panel-admin")
	if w := call(oldPanel, nil, "download", origin, nil, false); !strings.Contains(w.Body.String(), `"code":401`) {
		t.Fatal("download allowed without a browser session")
	}
	if w := call(oldPanel, oldCookie, "download", "https://wrong.example", nil, false); w.Code != http.StatusForbidden {
		t.Fatal("download allowed from an untrusted origin")
	}
	w := call(oldPanel, oldCookie, "download", origin, nil, false)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Disposition"), ".natr-backup") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("backup response not served as an uncached file: status %d", w.Code)
	}
	body := w.Body.Bytes()
	if w := call(newPanel, newCookie, "restore", origin, body, false); w.Code != http.StatusBadRequest {
		t.Fatal("restore did not require confirmation")
	}
	w = call(newPanel, newCookie, "restore", origin, body, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":0`) {
		t.Fatalf("restore status %d: %s", w.Code, w.Body.String())
	}
	if cookies := w.Result().Cookies(); len(cookies) != 1 || cookies[0].Name != auth.BrowserCookie || cookies[0].MaxAge >= 0 {
		t.Fatal("restore did not clear the destination login cookie")
	}
	if w := call(newPanel, newCookie, "download", origin, nil, false); !strings.Contains(w.Body.String(), `"code":401`) {
		t.Fatal("restore did not revoke the previous session")
	}
}
