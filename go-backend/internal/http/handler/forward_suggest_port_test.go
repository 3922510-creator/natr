package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestSuggestForwardPort(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	a := seedRelayTargetNode(t, r, "entry-a", "198.51.100.7")
	b := seedRelayTargetNode(t, r, "entry-b", "198.51.100.8")
	tunnel := seedTunnelForNftables(t, h, "multi-entry", a)
	mustExec := func(query string, args ...any) {
		t.Helper()
		if err := r.DB().Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`UPDATE node SET port = '30000-30004' WHERE id = ?`, a)
	mustExec(`UPDATE node SET port = '30002-30006' WHERE id = ?`, b)
	mustExec(`INSERT INTO chain_tunnel(tunnel_id, chain_type, node_id, inx) VALUES(?, '1', ?, 2)`, tunnel, b)
	if _, err := r.CreateForwardTx(1, "admin", "occupied", tunnel, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, nil, 0, "", 0, 0, 0, forwardPortRecord{NodeID: b, Port: 30002}); err != nil {
		t.Fatal(err)
	}
	token := h.reserveForwardPorts(0, []forwardPortRecord{{NodeID: a, Port: 30003}})
	defer h.releaseForwardPorts(token)

	request := func(claims *auth.Claims) (int, int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/forward/suggest-port", strings.NewReader(fmt.Sprintf(`{"tunnelId":%d}`, tunnel)))
		if claims != nil {
			req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, *claims))
		}
		w := httptest.NewRecorder()
		h.forwardSuggestPort(w, req)
		var out struct {
			Code int
			Data struct{ Port int }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %q: %v", w.Body.String(), err)
		}
		return out.Code, out.Data.Port
	}
	admin := &auth.Claims{Sub: "1", RoleID: 0}
	for i := 0; i < 2; i++ {
		if code, port := request(admin); code != 0 || port != 30004 {
			t.Fatalf("suggestion %d: code=%d port=%d", i, code, port)
		}
	}
	for _, claims := range []*auth.Claims{nil, {Sub: "999", RoleID: 1}} {
		if code, port := request(claims); code == 0 || port != 0 {
			t.Fatalf("unauthorized suggestion: code=%d port=%d", code, port)
		}
	}
	mustExec(`UPDATE tunnel SET status = 0 WHERE id = ?`, tunnel)
	if code, port := request(admin); code == 0 || port != 0 {
		t.Fatalf("disabled tunnel: code=%d port=%d", code, port)
	}
}
