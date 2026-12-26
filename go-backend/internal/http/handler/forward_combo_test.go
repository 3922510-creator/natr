package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestComboForwardRenderAndAdvertise(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	entry := seedRelayTargetNode(t, r, "entry", "198.51.100.7")
	relay := seedRelayTargetNode(t, r, "relay", "198.51.100.8")
	if err := r.DB().Exec("UPDATE node SET status = 1 WHERE id = ?", relay).Error; err != nil {
		t.Fatal(err)
	}
	tunnel := seedTunnelForNftables(t, h, "combo", entry)
	hops, err := h.planForwardCombo([]int64{entry}, relay, 20000, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := forwardDeployNodeIDs(hops); len(got) != 2 || got[0] != relay || got[1] != entry {
		t.Fatalf("deploy order = %v", got)
	}
	if _, err := h.planForwardCombo([]int64{entry}, entry, 20000, ""); err == nil {
		t.Fatal("cycle accepted")
	}
	id, err := r.CreateForwardTx(1, "admin", "combined", tunnel, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, nil, 0, "", 0, 0, 0, hops...)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		node   int64
		remote string
		meters int
	}{{entry, hops[0].NextHop, 0}, {relay, "1.1.1.1:443", 1}} {
		endpoints, ports, err := h.realmNodeEndpoints(tc.node, realmRenderOptions{requiredForwardID: id})
		if err != nil || len(endpoints) != 1 || len(endpoints[0].Remotes) != 1 || endpoints[0].Remotes[0] != tc.remote || len(ports) != tc.meters {
			t.Fatalf("node %d endpoints=%+v meters=%+v error=%v", tc.node, endpoints, ports, err)
		}
	}
	f, err := r.GetForwardRecord(id)
	if err != nil || f == nil {
		t.Fatalf("forward: %v", err)
	}
	assertHops := func(work []diagnosisWorkItem) {
		t.Helper()
		if len(work) != 2 || work[0].fromNodeID != entry || work[0].targetIP != "198.51.100.8" || work[0].targetPort != hops[1].Port || work[0].metadata["hopKind"] != "internal" || work[1].fromNodeID != relay || work[1].targetIP != "1.1.1.1" || work[1].targetPort != 443 {
			t.Fatalf("diagnosis did not follow installed hops: %+v", work)
		}
	}
	_, work, err := h.prepareForwardDiagnosis(f)
	if err != nil {
		t.Fatal(err)
	}
	assertHops(work)
	assertPrivateResults := func(items []diagnosisWorkItem) {
		t.Helper()
		check := func(item map[string]interface{}, kind interface{}) {
			t.Helper()
			for key := range item {
				switch key {
				case "description", "hopKind", "averageTime", "packetLoss", "success", "diagnosing", "message", "displayTarget", "displayIngress":
				default:
					t.Errorf("private field in diagnosis: %s", key)
				}
			}
			want := "入口 → 中转"
			var wantTarget, wantIngress interface{}
			switch kind {
			case "internal":
				wantIngress = "198.51.100.7:20000"
			case "exit":
				want, wantTarget = "中转 → 落地", "1.1.1.1"
			case "cf":
				want, wantTarget = "中转 → CF", "www.cloudflare.com"
			}
			if item["displayTarget"] != wantTarget {
				t.Errorf("unexpected public target for %s: %v", want, item["displayTarget"])
			}
			if item["displayIngress"] != wantIngress {
				t.Errorf("unexpected ingress address for %s: %v", want, item["displayIngress"])
			}
			if item["description"] != want {
				t.Errorf("unexpected public label: %v", item["description"])
			}
			encoded, err := json.Marshal(item)
			if err != nil || bytes.Contains(encoded, []byte("198.51.100.8")) || bytes.Contains(encoded, []byte(fmt.Sprint(hops[1].Port))) {
				t.Errorf("private endpoint leaked in diagnosis result")
			}
		}
		for i, item := range h.buildDiagnosisStreamStartItems(items) {
			check(item, items[i].metadata["hopKind"])
		}
		for _, item := range items {
			check(newDiagnosisTimeoutItem(item, diagnosisCommandTimeoutMsg), item.metadata["hopKind"])
			check(h.executeDiagnosisWorkItem(context.Background(), item, diagnosisExecOptions{}), item.metadata["hopKind"])
		}
		recorder := httptest.NewRecorder()
		if err := h.streamDiagnosisRuntime(context.Background(), nil, recorder, nil, items); err != nil {
			t.Fatal(err)
		}
		stream := recorder.Body.String()
		for _, private := range []string{"198.51.100.8", `"targetIp"`, `"targetPort"`, `"sourcePort"`, `"relay"`, `"nodeId"`, `"nodeName"`} {
			if strings.Contains(stream, private) {
				t.Errorf("private field or endpoint leaked in diagnosis stream: %s", private)
			}
		}
	}
	assertPrivateResults(work)
	landingWork, err := comboDiagnosisItems(hops, []diagnosisTarget{{IP: "example.org", Port: 8443}, {IP: "::ffff:198.51.100.8", Port: 8443}})
	if err != nil {
		t.Fatal(err)
	}
	landingItems := h.buildDiagnosisStreamStartItems(landingWork)
	if len(landingItems) != 3 || landingItems[1]["displayTarget"] != "example.org" || landingItems[2]["displayTarget"] != nil {
		t.Fatalf("expected a public domain but not the IX IP: %+v", landingItems)
	}
	if err := r.Transaction(func(tx *repo.Repository) error { return h.writeTunnelRelayTx(tx.DB(), tunnel, relay) }); err != nil {
		t.Fatal(err)
	}
	_, kind, work, err := h.prepareTunnelDiagnosis(tunnel, 1, 0)
	if err != nil || kind != "组合隧道" {
		t.Fatalf("tunnel diagnosis: %q %v", kind, err)
	}
	if len(work) != 2 || work[0].fromNodeID != entry || work[0].targetIP != "198.51.100.8" || work[0].targetPort != hops[1].Port || work[0].metadata["hopKind"] != "internal" || work[1].fromNodeID != relay || work[1].targetIP != "www.cloudflare.com" || work[1].targetPort != 443 || work[1].metadata["hopKind"] != "cf" {
		t.Fatalf("tunnel diagnosis must probe entry → relay and relay → CF: %+v", work)
	}
	assertPrivateResults(work)
	if endpoints, err := r.ListComboDiagnosisEndpoints(tunnel, entry, relay, 2); err != nil || len(endpoints) != 0 {
		t.Fatalf("another user's endpoint leaked: %+v, %v", endpoints, err)
	}
	empty := seedTunnelForNftables(t, h, "empty combo", entry)
	if err := r.Transaction(func(tx *repo.Repository) error { return h.writeTunnelRelayTx(tx.DB(), empty, relay) }); err != nil {
		t.Fatal(err)
	}
	assertNoEndpoint := func(tunnelID int64) {
		t.Helper()
		_, _, items, err := h.prepareTunnelDiagnosis(tunnelID, 1, 0)
		if err == nil || !strings.Contains(err.Error(), "没有可用的中转 TCP 转发端口") || len(items) != 0 {
			t.Fatalf("expected no TCP listener: %+v, %v", items, err)
		}
	}
	assertNoEndpoint(empty)
	items, err := r.ListForwards(0)
	if err != nil || len(items) != 1 || items[0]["inPort"] != int64(20000) || items[0]["relayNodeId"] != relay {
		t.Fatalf("unexpected listing: %+v, %v", items, err)
	}
	if err := r.ReplaceForwardPorts(id, nil); err == nil {
		t.Fatal("ordinary mutation removed two-hop graph")
	}
	edit := func(fields string) bool {
		t.Helper()
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"id":%d,"remoteAddr":"8.8.8.8:443"%s}`, id, fields)
		h.forwardUpdate(w, withAdminClaims(httptest.NewRequest("POST", "/api/v1/forward/update", strings.NewReader(body))))
		var out struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Code == 0
	}
	if edit(`,"inPort":20009`) {
		t.Fatal("landing edit changed entry port")
	}
	if edit("") {
		t.Fatal("active landing edit unexpectedly succeeded while relay offline")
	}
	if f, err := r.GetForwardRecord(id); err != nil || f.RemoteAddr != "1.1.1.1:443" {
		t.Fatalf("offline rollback did not restore old landing: %+v %v", f, err)
	}
	if err := r.DB().Model(&model.Forward{}).Where("id = ?", id).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	assertNoEndpoint(tunnel)
	if !edit("") {
		t.Fatal("paused landing edit was not saved")
	}
	if f, err := r.GetForwardRecord(id); err != nil || f.RemoteAddr != "8.8.8.8:443" || f.Status != 0 {
		t.Fatalf("saved landing invalid: %+v %v", f, err)
	}
	if after, err := h.listForwardPorts(id); err != nil || len(after) != 2 || after[0] != hops[0] || after[1] != hops[1] {
		t.Fatalf("mapping changed: %+v %v", after, err)
	}
	second, err := h.planForwardCombo([]int64{entry}, relay, 20001, "")
	if err != nil || second[1].Port == hops[1].Port {
		t.Fatalf("separate rule must use a different relay port: %v %v", second, err)
	}
}

func TestComboForwardDualEntry(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	a := seedRelayTargetNode(t, r, "entry-a", "198.51.100.7")
	b := seedRelayTargetNode(t, r, "entry-b", "198.51.100.9")
	relay := seedRelayTargetNode(t, r, "relay", "198.51.100.8")
	if err := r.DB().Model(&model.Node{}).Where("id IN ?", []int64{a, b, relay}).Update("status", 1).Error; err != nil {
		t.Fatal(err)
	}
	create := func(second int64) int {
		t.Helper()
		body := fmt.Sprintf(`{"name":"dual-entry","type":1,"inNodeId":[{"nodeId":%d,"chainType":1},{"nodeId":%d,"chainType":1}],"relayNodeId":%d}`, a, second, relay)
		w := httptest.NewRecorder()
		h.tunnelCreate(w, withAdminClaims(httptest.NewRequest("POST", "/api/v1/tunnel/create", strings.NewReader(body))))
		var out struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Code
	}
	if create(relay) == 0 || create(b) != 0 {
		t.Fatal("tunnel create must accept two distinct entries and reject using the relay as an entry")
	}
	var tunnel model.Tunnel
	if err := r.DB().Where("name = ?", "dual-entry").First(&tunnel).Error; err != nil {
		t.Fatal(err)
	}
	entries, err := h.tunnelEntryNodeIDs(tunnel.ID)
	if err != nil || len(entries) != 2 || !validComboNodes(entries, relay) {
		t.Fatalf("entries = %v, err = %v", entries, err)
	}
	hops, err := h.planForwardCombo(entries, relay, 20000, "")
	if err != nil || len(hops) != 3 || hops[0].NextHop == "" || hops[0].NextHop != hops[1].NextHop || !hops[2].Relay {
		t.Fatalf("shared relay port plan = %+v, err = %v", hops, err)
	}
	if got := forwardDeployNodeIDs(hops); len(got) != 3 || got[0] != relay || got[1] != entries[0] || got[2] != entries[1] {
		t.Fatalf("deploy order = %v", got)
	}
	id, err := r.CreateForwardTx(1, "admin", "dual", tunnel.ID, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, nil, 0, "", 0, 0, 0, hops...)
	if err != nil {
		t.Fatal(err)
	}
	for i, hop := range hops {
		meters, target := 0, hop.NextHop
		if hop.Relay {
			meters, target = 1, "1.1.1.1:443"
		}
		endpoints, ports, err := h.realmNodeEndpoints(hop.NodeID, realmRenderOptions{requiredForwardID: id})
		if err != nil || len(endpoints) != 1 || len(endpoints[0].Remotes) != 1 || endpoints[0].Remotes[0] != target || len(ports) != meters {
			t.Fatalf("hop %d endpoints=%+v meters=%+v err=%v", i, endpoints, ports, err)
		}
	}
	f, err := h.getForwardRecord(id)
	if err != nil {
		t.Fatal(err)
	}
	assertIngressAddresses := func(work []diagnosisWorkItem) {
		t.Helper()
		items := h.buildDiagnosisStreamStartItems(work)
		for i, item := range items {
			wantAddress := map[int64]string{a: "198.51.100.7:20000", b: "198.51.100.9:20000"}[work[i].fromNodeID]
			for _, result := range []map[string]interface{}{
				item,
				newDiagnosisTimeoutItem(work[i], "诊断超时"),
			} {
				address, hasAddress := result["displayIngress"]
				if hasAddress != (wantAddress != "") || (hasAddress && address != wantAddress) {
					t.Fatalf("hop %d: want ingress address %q, got %+v", i, wantAddress, result)
				}
				for _, field := range []string{"nodeName", "nodeId", "targetIp", "targetPort"} {
					if _, ok := result[field]; ok {
						t.Fatalf("hop %d: private field %q in %+v", i, field, result)
					}
				}
			}
		}
	}
	_, work, err := h.prepareForwardDiagnosis(f)
	if err != nil || len(work) != 3 || work[0].targetPort != hops[2].Port || work[1].targetPort != hops[2].Port || work[2].fromNodeID != relay {
		t.Fatalf("forward diagnosis = %+v, err = %v", work, err)
	}
	assertIngressAddresses(work)
	_, _, work, err = h.prepareTunnelDiagnosis(tunnel.ID, 1, 0)
	if err != nil || len(work) != 3 || work[0].fromNodeID != entries[0] || work[1].fromNodeID != entries[1] || work[2].fromNodeID != relay {
		t.Fatalf("tunnel diagnosis = %+v, err = %v", work, err)
	}
	assertIngressAddresses(work)
	items := h.buildDiagnosisStreamStartItems(work)
	if items[0]["description"] != "入口 1 → 中转" || items[1]["description"] != "入口 2 → 中转" {
		t.Fatalf("diagnosis labels = %+v", items)
	}
	if err := r.DB().Model(&model.Forward{}).Where("id = ?", id).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	body := fmt.Sprintf(`{"id":%d,"remoteAddr":"8.8.8.8:443"}`, id)
	h.forwardUpdate(w, withAdminClaims(httptest.NewRequest("POST", "/api/v1/forward/update", strings.NewReader(body))))
	f, err = h.getForwardRecord(id)
	if err != nil || f.RemoteAddr != "8.8.8.8:443" {
		t.Fatalf("landing update: %s, err=%v", w.Body.String(), err)
	}
}

func TestComboForwardTwoTenantSyntheticAccounting(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	entry := seedRelayTargetNode(t, r, "entry", "198.51.100.7")
	relay := seedRelayTargetNode(t, r, "relay", "198.51.100.8")
	db := r.DB()
	mustWriteFixture(t, db.Exec("UPDATE node SET status = 1 WHERE id = ?", relay).Error)
	tunnel := seedTunnelForNftables(t, h, "combo", entry)
	// Match production: double-direction billing at a 1.0 multiplier.
	mustWriteFixture(t, db.Exec("UPDATE tunnel SET flow = 2, traffic_ratio = 1 WHERE id = ?", tunnel).Error)
	now := time.Now()
	for _, node := range []int64{entry, relay} {
		mustWriteFixture(t, db.Create(&model.NodeKernel{NodeID: node, KernelType: "realm"}).Error)
	}
	var ids []int64
	for i, name := range []string{"tenant-a", "tenant-b"} {
		uid := int64(i + 2)
		mustWriteFixture(t, db.Create(&model.User{ID: uid, User: name, Pwd: "test", RoleID: 1, ExpTime: now.AddDate(0, 1, 0).UnixMilli(), Flow: 10, Num: 5, CreatedTime: now.UnixMilli(), Status: 1}).Error)
		mustWriteFixture(t, db.Create(&model.UserTunnel{UserID: uid, TunnelID: tunnel, Flow: 10, Num: 5, ExpTime: now.AddDate(0, 1, 0).UnixMilli(), Status: 1}).Error)
		hops, err := h.planForwardCombo([]int64{entry}, relay, 20000+i, "")
		mustWriteFixture(t, err)
		id, err := r.CreateForwardTx(uid, name, name, tunnel, "192.0.2.10:443", "round", now.UnixMilli(), 0, nil, 0, "", 0, 0, 0, hops...)
		mustWriteFixture(t, err)
		ids = append(ids, id)
	}

	// Both nodes observe A's same synthetic traffic; only IX bills it.
	// Replaying the same cumulative sample must not change the result.
	for _, node := range []int64{entry, relay} {
		for _, bytes := range []int64{100, 1100, 1100} {
			_, err := h.applyRealmCountersTx(node, "test-epoch", []agentKernelCounter{auditCounter(ids[0], bytes)}, now)
			mustWriteFixture(t, err)
		}
		if node == entry {
			var rule model.Forward
			mustWriteFixture(t, db.First(&rule, ids[0]).Error)
			if rule.RawInFlow != 0 || rule.InFlow != 0 {
				t.Fatalf("entry should not bill: raw=%d billed=%d", rule.RawInFlow, rule.InFlow)
			}
		}
	}
	for i, id := range ids {
		uid := int64(i + 2)
		items, err := r.ListForwards(uid)
		mustWriteFixture(t, err)
		if len(items) != 1 || items[0]["id"] != id {
			t.Fatalf("tenant %d did not see exactly its own rule: %+v", uid, items)
		}
		var user model.User
		var grant model.UserTunnel
		mustWriteFixture(t, db.First(&user, uid).Error)
		mustWriteFixture(t, db.Where("user_id = ? AND tunnel_id = ?", uid, tunnel).First(&grant).Error)
		var raw, billed int64
		if i == 0 {
			raw, billed = 1000, 2000
		}
		if items[0]["rawInFlow"] != raw || items[0]["inFlow"] != billed || user.InFlow != billed || grant.InFlow != billed {
			t.Errorf("tenant %d: raw=%v rule=%v account=%d grant=%d; want raw=%d billed=%d", uid, items[0]["rawInFlow"], items[0]["inFlow"], user.InFlow, grant.InFlow, raw, billed)
		}
	}
	mustWriteFixture(t, r.DeleteForwardCascade(ids[0]))
	mustWriteFixture(t, r.DeleteTunnelCascade(tunnel))
	for _, node := range []int64{entry, relay} {
		rows, err := r.PendingForwardCleanups(node)
		mustWriteFixture(t, err)
		if len(rows) != 2 {
			t.Fatalf("node %d: want both cleanup requests, got %+v", node, rows)
		}
		for i, row := range rows {
			wantOwner := int64(0)
			if node == relay {
				wantOwner = int64(i + 2)
			}
			if row.ForwardID != ids[i] || row.PreviousUserID != wantOwner {
				t.Errorf("node %d: unexpected settlement ownership: %+v, want owner %d", node, row, wantOwner)
			}
		}
	}
	// A late entry report cannot bill after deletion; IX settles its final 100 bytes once.
	for _, tc := range []struct{ node, bytes int64 }{{entry, 1200}, {entry, 1300}, {relay, 1200}, {relay, 1200}} {
		_, err := h.applyRealmCountersTx(tc.node, "test-epoch", []agentKernelCounter{auditCounter(ids[0], tc.bytes)}, now)
		mustWriteFixture(t, err)
	}
	var owner model.User
	mustWriteFixture(t, db.First(&owner, 2).Error)
	if owner.InFlow != 2200 {
		t.Errorf("final accounting = %d, want 2200", owner.InFlow)
	}
}

func TestComboForwardEditPortsAndTunnel(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	entry := seedRelayTargetNode(t, r, "entry", "198.51.100.7")
	relay := seedRelayTargetNode(t, r, "relay", "198.51.100.8")
	nextEntry := seedRelayTargetNode(t, r, "next-entry", "198.51.100.9")
	nextRelay := seedRelayTargetNode(t, r, "next-relay", "198.51.100.10")
	mustWriteFixture(t, r.DB().Exec("UPDATE node SET status = 1, port = '20000-30010'").Error)
	comboTunnel := func(name string, entry, relay int64) int64 {
		id := seedTunnelForNftables(t, h, name, entry)
		mustWriteFixture(t, r.Transaction(func(tx *repo.Repository) error { return h.writeTunnelRelayTx(tx.DB(), id, relay) }))
		return id
	}
	source := comboTunnel("source", entry, relay)
	dest := comboTunnel("destination", nextEntry, nextRelay)
	direct := seedTunnelForNftables(t, h, "direct", nextEntry)
	ports, err := h.planForwardCombo([]int64{entry}, relay, 25000, "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.CreateForwardTx(1, "admin", "before", source, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, nil, 0, "", 0, 0, 0, ports...)
	mustWriteFixture(t, err)
	mustWriteFixture(t, r.DB().Model(&model.Forward{}).Where("id = ?", id).Update("status", 0).Error)
	edit := func(fields string, wantOK bool) {
		t.Helper()
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"id":%d,%s}`, id, fields)
		h.forwardUpdate(w, withAdminClaims(httptest.NewRequest("POST", "/api/v1/forward/update", strings.NewReader(body))))
		var reply struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || (reply.Code == 0) != wantOK {
			t.Fatalf("update %s: %s (%v)", fields, w.Body.String(), err)
		}
	}
	loadPorts := func() []forwardPortRecord {
		t.Helper()
		plan, err := h.listForwardPorts(id)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	edit(`"name":"edited","inPort":25001,"inIp":"198.51.100.7"`, true)
	want := slices.Clone(ports)
	want[0].Port, want[0].InIP = 25001, "198.51.100.7"
	if got := loadPorts(); !slices.Equal(got, want) {
		t.Fatalf("entry edit must retain the same relay plan: %+v", got)
	}
	_, err = r.CreateForwardTx(1, "admin", "occupied", source, "1.1.1.1:443", "round", time.Now().UnixMilli(), 0, []int64{entry}, 25009, "", 0, 0, 0)
	mustWriteFixture(t, err)
	edit(`"inPort":25009`, false)
	if got := loadPorts(); !slices.Equal(got, want) {
		t.Fatalf("conflicting edit changed the installed plan: %+v", got)
	}
	// A live rule must not keep a partially deployed plan when a node rejects it.
	mustWriteFixture(t, r.DB().Model(&model.Forward{}).Where("id = ?", id).Update("status", 1).Error)
	edit(fmt.Sprintf(`"name":"must roll back","tunnelId":%d,"inPort":25002`, dest), false)
	f, err := h.getForwardRecord(id)
	if err != nil || f.TunnelID != source || f.Name != "edited" || !slices.Equal(loadPorts(), want) {
		t.Fatalf("active migration did not restore original tunnel and full plan: %+v, %v", f, err)
	}
	mustWriteFixture(t, r.DB().Model(&model.Forward{}).Where("id = ?", id).Update("status", 0).Error)
	edit(fmt.Sprintf(`"tunnelId":%d`, dest), true)
	moved := loadPorts()
	entries, rp, host, ok := comboPortPlan(moved)
	if !ok || !slices.Equal(entries, []int64{nextEntry}) || rp.NodeID != nextRelay || host != "198.51.100.10" || moved[0].Port != 25001 || moved[0].InIP != "" {
		t.Fatalf("invalid migrated combo plan: %+v", moved)
	}
	edit(fmt.Sprintf(`"tunnelId":%d,"inPort":25003`, direct), true)
	if got := loadPorts(); !slices.Equal(got, []forwardPortRecord{{NodeID: nextEntry, Port: 25003}}) {
		t.Fatalf("old relay remains after migration to direct: %+v", got)
	}
	edit(fmt.Sprintf(`"tunnelId":%d,"inPort":25004`, dest), true)
	if got := loadPorts(); !isComboForward(got) || got[0].Port != 25004 {
		t.Fatalf("migration from direct must allocate a combo plan: %+v", got)
	}
}

func TestComboForwardCreateRollsBackWhenRelayOffline(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	entry := seedRelayTargetNode(t, r, "entry", "198.51.100.7")
	relay := seedRelayTargetNode(t, r, "relay", "198.51.100.8")
	if err := r.DB().Exec("UPDATE node SET status = 1, port = '20000-30010' WHERE id IN (?, ?)", entry, relay).Error; err != nil {
		t.Fatal(err)
	}
	tunnel := seedTunnelForNftables(t, h, "combo", entry)
	if err := r.Transaction(func(tx *repo.Repository) error { return h.writeTunnelRelayTx(tx.DB(), tunnel, relay) }); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"name":"offline","tunnelId":%d,"inPort":20000,"remoteAddr":"1.1.1.1:443"}`, tunnel)
	w := httptest.NewRecorder()
	h.forwardCreate(w, withAdminClaims(httptest.NewRequest("POST", "/api/v1/forward/create", bytes.NewBufferString(body))))
	var reply struct {
		Code int
		Msg  string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.Code == 0 {
		t.Fatalf("expected offline failure: %s: %v", w.Body, err)
	}
	for _, q := range []string{"SELECT COUNT(*) FROM forward", "SELECT COUNT(*) FROM forward_port"} {
		var n int
		if err := r.DB().Raw(q).Scan(&n).Error; err != nil || n != 0 {
			t.Fatalf("rollback incomplete for %s: %d %v", q, n, err)
		}
	}
}

func TestComboForwardTenantMustHaveGrantAndCanReachRelayValidation(t *testing.T) {
	r, err := repo.Open(t.TempDir() + "/panel.db")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := New(r, "test")
	entry := seedRelayTargetNode(t, r, "entry", "198.51.100.7")
	relay := seedRelayTargetNode(t, r, "relay", "198.51.100.8")
	if err := r.DB().Exec("UPDATE node SET status=1 WHERE id=?", entry).Error; err != nil {
		t.Fatal(err)
	}
	tunnel := seedTunnelForNftables(t, h, "combo", entry)
	if err := r.Transaction(func(tx *repo.Repository) error { return h.writeTunnelRelayTx(tx.DB(), tunnel, relay) }); err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.User{ID: 2, User: "tenant", Pwd: "fixture", RoleID: 1, Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	request := func(extra string) string {
		w := httptest.NewRecorder()
		raw := fmt.Sprintf(`{"name":"tenant test","tunnelId":%d,"inPort":30000,"remoteAddr":"1.1.1.1:443"%s}`, tunnel, extra)
		req := httptest.NewRequest("POST", "/api/v1/forward/create", strings.NewReader(raw))
		req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: "2", User: "tenant", RoleID: 1}))
		h.forwardCreate(w, req)
		var out struct {
			Code int
			Msg  string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Code == 0 {
			t.Fatalf("expected rejected test request: %s (%v)", w.Body, err)
		}
		return out.Msg
	}
	if msg := request(""); !strings.Contains(msg, "权限") && !strings.Contains(msg, "授权") {
		t.Fatalf("ungranted tenant reached relay: %s", msg)
	}
	if err := r.DB().Create(&model.UserTunnel{UserID: 2, TunnelID: tunnel, Status: 1, Num: 2}).Error; err != nil {
		t.Fatal(err)
	}
	if msg := request(""); !strings.Contains(msg, "中转节点不存在或未启用") {
		t.Fatalf("granted tenant did not reach the selected relay: %s", msg)
	}
	if msg := request(`,"proxyProtocolSend":1`); !strings.Contains(msg, "PROXY Protocol") {
		t.Fatalf("unsupported protocol was not rejected: %s", msg)
	}
}
