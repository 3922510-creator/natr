package handler

import (
	"testing"
	"time"

	"go-backend/internal/store/repo"
)

func TestDirectForwardDiagnosisUsesAssignedEntry(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	entry := seedRelayTargetNode(t, r, "assigned entry", "198.51.100.7")
	other := seedRelayTargetNode(t, r, "tunnel entry", "198.51.100.8")
	tunnel := seedTunnelForNftables(t, h, "direct", other)
	id, err := r.CreateForwardTx(1, "admin", "direct", tunnel, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, nil, 0, "", 0, 0, 0,
		forwardPortRecord{NodeID: entry, Port: 21496})
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.GetForwardRecord(id)
	if err != nil || f == nil {
		t.Fatalf("load forward: %v", err)
	}
	_, work, err := h.prepareForwardDiagnosis(f)
	if err != nil || len(work) != 1 {
		t.Fatalf("prepare diagnosis: %+v, %v", work, err)
	}
	item := work[0]
	if item.fromNodeID != entry || item.targetIP != "1.1.1.1" || item.targetPort != 443 {
		t.Fatalf("wrong probe endpoints: %+v", item)
	}
	for _, result := range []map[string]interface{}{
		h.buildDiagnosisStreamStartItems(work)[0],
		newDiagnosisTimeoutItem(item, "timeout"),
	} {
		if got := result["displayIngress"]; got != "198.51.100.7:21496" {
			t.Fatalf("wrong advertised listener: %v", got)
		}
	}
}
