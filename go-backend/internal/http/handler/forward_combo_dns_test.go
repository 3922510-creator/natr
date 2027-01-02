package handler

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go-backend/internal/kernel"
	"go-backend/internal/store/repo"
)

func TestComboDDNSRelayPreservedInPlanRenderEditAndDiagnosis(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	const host = "relay-ddns.example"
	a := seedRelayTargetNode(t, r, "entry-a", "198.51.100.7")
	b := seedRelayTargetNode(t, r, "entry-b", "198.51.100.9")
	relay := seedRelayTargetNode(t, r, "relay", host)
	if err := r.DB().Exec("UPDATE node SET status = 1, server_ip_v4 = '' WHERE id = ?", relay).Error; err != nil {
		t.Fatal(err)
	}
	entries := []int64{a, b}
	tunnel := seedTunnelForNftables(t, h, "ddns", a)
	if err := r.Transaction(func(tx *repo.Repository) error { return h.writeTunnelRelayTx(tx.DB(), tunnel, relay) }); err != nil {
		t.Fatal(err)
	}
	plan, err := h.planForwardCombo(entries, relay, 20000, "")
	if err != nil || len(plan) != 3 {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	wantHop := fmt.Sprintf("%s:%d", host, plan[2].Port)
	if plan[0].NextHop != wantHop || plan[1].NextHop != wantHop {
		t.Fatalf("next hop did not preserve hostname: %+v", plan)
	}
	id, err := r.CreateForwardTx(1, "admin", "combined", tunnel, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, nil, 0, "", 0, 0, 0, plan...)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range []int64{a, b, relay} {
		wantRemote, wantMeters := wantHop, 0
		if node == relay {
			wantRemote, wantMeters = "1.1.1.1:443", 1
		}
		endpoints, meters, err := h.realmNodeEndpoints(node, realmRenderOptions{requiredForwardID: id})
		if err != nil || len(endpoints) != 1 || !slices.Equal(endpoints[0].Remotes, []string{wantRemote}) || len(meters) != wantMeters {
			t.Fatalf("node %d endpoints=%+v meters=%+v error=%v", node, endpoints, meters, err)
		}
		rendered, err := kernel.RenderRealm(endpoints)
		if err != nil || len(rendered.Files) != 1 || !strings.Contains(rendered.Files[0].Content, fmt.Sprintf("remote = %q", wantRemote)) {
			t.Fatalf("node %d rendered=%+v error=%v", node, rendered, err)
		}
	}
	stored, err := h.listForwardPorts(id)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := h.planComboForwardEdit(entries, relay, 20002, "", false, false, false, stored)
	if err != nil || len(edited) != 3 || edited[0].Port != 20002 || edited[0].NextHop != wantHop || edited[1].NextHop != wantHop || edited[2] != plan[2] {
		t.Fatalf("edit did not preserve relay endpoint: %+v, %v", edited, err)
	}
	work, err := comboDiagnosisItems(stored, []diagnosisTarget{{IP: "RELAY-DDNS.EXAMPLE.", Port: 443}})
	if err != nil || len(work) != 3 || work[0].targetIP != host || work[0].targetPort != plan[2].Port || work[2].metadata["displayTarget"] != nil {
		t.Fatalf("forward diagnosis did not privately probe the relay: %+v, %v", work, err)
	}
	_, _, work, err = h.prepareTunnelDiagnosis(tunnel, 1, 0)
	if err != nil || len(work) != 2 || work[0].targetIP != host || work[0].targetPort != plan[2].Port {
		t.Fatalf("tunnel diagnosis did not use the stored hostname: %+v, %v", work, err)
	}
	start := h.buildDiagnosisStreamStartItems(work)
	if start[0]["displayIngress"] != "198.51.100.7:20000" || start[0]["displayTarget"] != nil {
		t.Fatalf("unexpected public first-hop diagnosis: %+v", start[0])
	}
}

func TestComboRelayHostSelectionAndPortValidation(t *testing.T) {
	for _, tc := range []struct{ primary, ipv4, want string }{
		{"relay.example.", "", "relay.example."},
		{"relay.example", "198.51.100.8", "198.51.100.8"},
		{"2001:db8::8", "", "2001:db8::8"},
		{"0.0.0.0", "", ""},
		{"https://relay.example", "", ""},
		{"relay.example:80", "", ""},
		{"relay..example", "", ""},
	} {
		if got := comboRelayHost(&nodeRecord{ServerIP: tc.primary, ServerIPv4: tc.ipv4}); got != tc.want {
			t.Errorf("comboRelayHost(%q, %q) = %q, want %q", tc.primary, tc.ipv4, got, tc.want)
		}
	}
	for _, nextHop := range []string{"relay.example:12346", "[relay.example]:12345", "relay.example/path:12345", "127.0.0.1:12345"} {
		if _, ok := comboNextHopHost(nextHop, 12345); ok {
			t.Errorf("invalid next hop accepted: %q", nextHop)
		}
	}
	if host, ok := comboNextHopHost("[2001:db8::8]:12345", 12345); !ok || host != "2001:db8::8" {
		t.Fatalf("IPv6 next hop rejected: %q, %v", host, ok)
	}
}
