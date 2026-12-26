package repo

import (
	"database/sql"
	"net"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

type ComboDiagnosisEndpoint struct {
	NextHop   string
	Port      int
	EntryPort int
	EntryIP   string
}

// ListComboDiagnosisEndpoints returns active IX listeners from the installed port plan.
// A nonzero userID limits diagnosis to that user's forwarding rules.
func (r *Repository) ListComboDiagnosisEndpoints(tunnelID, entryID, relayID, userID int64) ([]ComboDiagnosisEndpoint, error) {
	if err := r.ensureReady(); err != nil {
		return nil, err
	}
	query := r.db.Table("forward AS f").
		Select("entry.next_hop, ix.port, entry.port AS entry_port, COALESCE(entry.in_ip, '') AS entry_ip").
		Joins("JOIN forward_port AS entry ON entry.forward_id = f.id AND entry.node_id = ? AND entry.relay = 0", entryID).
		Joins("JOIN forward_port AS ix ON ix.forward_id = f.id AND ix.node_id = ? AND ix.relay = 1", relayID).
		Where("f.tunnel_id = ? AND f.status = 1 AND f.pause_pending = 0 AND f.resume_pending = 0 AND entry.next_hop <> ''", tunnelID)
	if userID != 0 {
		query = query.Where("f.user_id = ?", userID)
	}
	var endpoints []ComboDiagnosisEndpoint
	err := query.Order("f.id, ix.port").Scan(&endpoints).Error
	return endpoints, err
}

// DiagnosisIngressAddresses resolves only the selected ingress ports and uses
// the same advertised address and IP-family preference as the rule list.
func (r *Repository) DiagnosisIngressAddresses(tunnelID int64, ports []model.ForwardPortRecord) (map[int64]string, error) {
	if err := r.ensureReady(); err != nil {
		return nil, err
	}
	var tunnel model.Tunnel
	if err := r.db.Select("ip_preference").Where("id = ?", tunnelID).Take(&tunnel).Error; err != nil {
		return nil, err
	}
	addresses := make(map[int64]string, len(ports))
	for _, p := range ports {
		if p.Relay || p.Port <= 0 {
			continue
		}
		node, err := r.GetNodeRecord(p.NodeID)
		if err != nil {
			return nil, err
		}
		if node == nil {
			continue
		}
		addresses[p.NodeID], _ = resolveForwardIngress([]forwardIngressRow{{
			Port: sql.NullInt64{Int64: int64(p.Port), Valid: true}, InIP: sql.NullString{String: p.InIP, Valid: p.InIP != ""},
			ServerIP: sql.NullString{String: node.ServerIP}, ServerIPV4: sql.NullString{String: node.ServerIPv4}, ServerIPV6: sql.NullString{String: node.ServerIPv6},
		}}, strings.TrimSpace(tunnel.IPPreference))
	}
	return addresses, nil
}

// ListForwards scopes the query before loading ingress data. Zero selects the admin view.
func (r *Repository) ListForwards(userID int64) ([]map[string]interface{}, error) {
	if err := r.ensureReady(); err != nil {
		return nil, err
	}

	type fwdRow struct {
		ID                   int64
		UserID               int64
		UserName             string
		Name                 string
		TunnelID             int64
		TunnelName           string
		TrafficRatio         float64
		IPPreference         string
		RemoteAddr           string
		Strategy             string
		InFlow               int64
		OutFlow              int64
		RawInFlow            int64
		RawOutFlow           int64
		CreatedTime          int64
		UpdatedTime          int64
		Status               int
		Inx                  int
		ProxyProtocol        int
		ProxyProtocolReceive int
		ProxyProtocolSend    int
	}

	var rows []fwdRow
	query := r.db.Model(&model.Forward{})
	if userID != 0 {
		query = query.Where("forward.user_id = ?", userID)
	}
	err := query.
		Select(`forward.id, forward.user_id, COALESCE(NULLIF("user"."user", ''), forward.user_name) AS user_name, forward.name, forward.tunnel_id, COALESCE(tunnel.name, '') AS tunnel_name, COALESCE(tunnel.ip_preference, '') AS ip_preference, COALESCE(tunnel.traffic_ratio, 1.0) AS traffic_ratio, forward.remote_addr, COALESCE(forward.strategy, 'round') AS strategy, forward.in_flow, forward.out_flow, forward.raw_in_flow, forward.raw_out_flow, forward.created_time, forward.updated_time, forward.status, forward.inx, forward.proxy_protocol, forward.proxy_protocol_receive, forward.proxy_protocol_send`).
		Joins("LEFT JOIN tunnel ON tunnel.id = forward.tunnel_id").
		Joins(`LEFT JOIN "user" ON "user".id = forward.user_id`).
		Order("forward.inx ASC, forward.id ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	ingress, err := loadForwardIngress(r.db, ids)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		proxyProtocolReceive, proxyProtocolSend := NormalizeForwardProxyProtocol(row.ProxyProtocol, row.ProxyProtocolReceive, row.ProxyProtocolSend)
		var entries []forwardIngressRow
		var relayNodeID int64
		for _, port := range ingress[row.ID] {
			if port.Relay {
				relayNodeID = port.NodeID
			} else {
				entries = append(entries, port)
			}
		}
		inIP, inPort := resolveForwardIngress(entries, strings.TrimSpace(row.IPPreference))
		item := map[string]interface{}{
			"id": row.ID, "userId": row.UserID, "userName": row.UserName,
			"name": row.Name, "tunnelId": row.TunnelID, "tunnelName": row.TunnelName,
			"tunnelTrafficRatio": row.TrafficRatio,
			"inIp":               nullableForwardIngress(inIP), "inPort": nullableInt64(inPort),
			"remoteAddr": row.RemoteAddr, "strategy": row.Strategy,
			"inFlow": row.InFlow, "outFlow": row.OutFlow,
			"rawInFlow": row.RawInFlow, "rawOutFlow": row.RawOutFlow,
			"createdTime": row.CreatedTime, "updatedTime": row.UpdatedTime, "status": row.Status, "inx": int64(row.Inx),
			"proxyProtocol":        row.ProxyProtocol,
			"proxyProtocolReceive": proxyProtocolReceive,
			"proxyProtocolSend":    proxyProtocolSend,
		}
		// inIp is the advertised address list, not the configured bind address.
		item["listenIp"] = ""
		if len(entries) == 1 {
			item["listenIp"] = strings.TrimSpace(entries[0].InIP.String)
		}
		if relayNodeID > 0 {
			item["relayNodeId"] = relayNodeID
		}
		items = append(items, item)
	}
	return items, nil
}

// ─── Helper Functions ────────────────────────────────────────────────

type forwardIngressRow struct {
	ForwardID, NodeID                      int64
	Relay                                  bool
	Port                                   sql.NullInt64
	ServerIP, ServerIPV4, ServerIPV6, InIP sql.NullString
}

func loadForwardIngress(db *gorm.DB, ids []int64) (map[int64][]forwardIngressRow, error) {
	grouped := make(map[int64][]forwardIngressRow, len(ids))
	for len(ids) > 0 {
		n := min(len(ids), 500)
		var rows []forwardIngressRow
		err := db.Model(&model.ForwardPort{}).
			Select("forward_port.forward_id, forward_port.node_id, forward_port.relay, forward_port.port, node.server_ip, node.server_ip_v4, node.server_ip_v6, forward_port.in_ip").
			Joins("LEFT JOIN node ON node.id = forward_port.node_id").
			Where("forward_port.forward_id IN ?", ids[:n]).
			Order("forward_port.id ASC").Find(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			grouped[row.ForwardID] = append(grouped[row.ForwardID], row)
		}
		ids = ids[n:]
	}
	return grouped, nil
}

func resolveForwardIngress(fpRows []forwardIngressRow, ipPref string) (string, sql.NullInt64) {
	var inPort sql.NullInt64
	entries := make([]string, 0, len(fpRows))
	seenPairs := make(map[string]struct{})

	firstNonEmpty := func(vals ...string) string {
		for _, v := range vals {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				return trimmed
			}
		}
		return ""
	}

	for _, row := range fpRows {
		if !row.Port.Valid {
			continue
		}
		if !inPort.Valid {
			inPort = row.Port
		}
		var ip string
		if row.InIP.Valid && strings.TrimSpace(row.InIP.String) != "" {
			ip = strings.TrimSpace(row.InIP.String)
		} else {
			switch ipPref {
			case "v6":
				ip = firstNonEmpty(row.ServerIPV6.String, row.ServerIP.String, row.ServerIPV4.String)
			case "v4":
				ip = firstNonEmpty(row.ServerIPV4.String, row.ServerIP.String, row.ServerIPV6.String)
			default:
				ip = firstNonEmpty(row.ServerIP.String, row.ServerIPV4.String, row.ServerIPV6.String)
			}
		}

		if ip != "" {
			pair := formatForwardIngressAddress(ip, row.Port.Int64)
			if _, ok := seenPairs[pair]; !ok {
				seenPairs[pair] = struct{}{}
				entries = append(entries, pair)
			}
		}
	}

	return strings.Join(entries, ","), inPort
}

func formatForwardIngressAddress(host string, port int64) string {
	host = strings.TrimSpace(host)
	if host == "" || port <= 0 {
		return ""
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	return net.JoinHostPort(host, strconv.FormatInt(port, 10))
}

func nullableForwardIngress(v string) interface{} {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return v
}
