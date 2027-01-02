package handler

import (
	"net"
	"strconv"
	"strings"
)

func validComboNodes(entries []int64, relayID int64) bool {
	if len(entries) == 0 || relayID <= 0 {
		return false
	}
	seen := make(map[int64]bool, len(entries))
	for _, entry := range entries {
		if entry <= 0 || entry == relayID || seen[entry] {
			return false
		}
		seen[entry] = true
	}
	return true
}

// Must run under the same port lock as single-hop allocation.
func (h *Handler) planForwardCombo(entries []int64, relayID int64, entryPort int, inIP string) ([]forwardPortRecord, error) {
	if !validComboNodes(entries, relayID) {
		return nil, newForwardActionDeniedError("组合转发需要至少一个入口节点，中转节点不能兼作入口")
	}
	relay, err := h.repo.GetNodeRecord(relayID)
	if err != nil || relay == nil || relay.Status != 1 {
		return nil, newForwardActionDeniedError("中转节点不存在或未启用")
	}
	host := comboRelayHost(relay)
	if host == "" {
		return nil, newForwardActionDeniedError("中转节点必须配置有效的 IP 地址或域名")
	}
	relayPort := h.pickCommonPort([]int64{relayID})
	if relayPort <= 0 {
		return nil, newForwardActionDeniedError("中转节点没有可用端口")
	}
	if err := h.validateForwardPortOnEntryNodes([]int64{relayID}, relayPort, 0); err != nil {
		return nil, err
	}
	// Store the hostname, not a DNS answer from the panel. Realm resolves it
	// on each ingress for new TCP connections and UDP sessions.
	nextHop := net.JoinHostPort(host, strconv.Itoa(relayPort))
	ports := make([]forwardPortRecord, 0, len(entries)+1)
	for _, entry := range entries {
		ports = append(ports, forwardPortRecord{NodeID: entry, Port: entryPort, InIP: inIP, NextHop: nextHop})
	}
	return append(ports, forwardPortRecord{NodeID: relayID, Port: relayPort, Relay: true}), nil
}

// An edit inside a tunnel keeps the installed relay listener and next hop.
// When migrating to a different relay, allocate a complete new plan.
func (h *Handler) planComboForwardEdit(entries []int64, relayID int64, port int, inIP string, hasInIP, preservePorts, tunnelChanged bool, oldPorts []forwardPortRecord) ([]forwardPortRecord, error) {
	oldEntries, relay, host, ok := comboPortPlan(oldPorts)
	if !ok || relay.NodeID != relayID {
		if !tunnelChanged {
			return nil, newForwardActionDeniedError("组合转发端口映射不完整")
		}
		return h.planForwardCombo(entries, relayID, port, inIP)
	}
	if !validComboNodes(entries, relayID) || (!tunnelChanged && len(oldEntries) != len(entries)) {
		return nil, newForwardActionDeniedError("组合转发入口已变更，请刷新后重试")
	}
	byNode := make(map[int64]forwardPortRecord, len(oldEntries))
	for _, item := range oldPorts {
		if !item.Relay {
			byNode[item.NodeID] = item
		}
	}
	nextHop := net.JoinHostPort(host, strconv.Itoa(relay.Port))
	plan := make([]forwardPortRecord, 0, len(entries)+1)
	for _, entry := range entries {
		previous, found := byNode[entry]
		if !tunnelChanged && !found {
			return nil, newForwardActionDeniedError("组合转发入口已变更，请刷新后重试")
		}
		item := forwardPortRecord{NodeID: entry, Port: port, InIP: inIP, NextHop: nextHop}
		if !tunnelChanged {
			item.NextHop = previous.NextHop
			if !hasInIP {
				item.InIP = previous.InIP
			}
			if preservePorts {
				item.Port = previous.Port
			}
		}
		plan = append(plan, item)
	}
	return append(plan, relay), nil
}

// comboPortPlan checks that all entries feed the same dedicated relay listener.
func comboPortPlan(ports []forwardPortRecord) ([]int64, forwardPortRecord, string, bool) {
	var relay forwardPortRecord
	var entries []int64
	var nextHop string
	for _, p := range ports {
		if p.Port <= 0 || p.NodeID <= 0 {
			return nil, relay, "", false
		}
		if p.Relay {
			if relay.NodeID != 0 {
				return nil, relay, "", false
			}
			relay = p
			continue
		}
		if p.NextHop == "" || (nextHop != "" && p.NextHop != nextHop) {
			return nil, relay, "", false
		}
		nextHop = p.NextHop
		entries = append(entries, p.NodeID)
	}
	host, ok := comboNextHopHost(nextHop, relay.Port)
	return entries, relay, host, ok && validComboNodes(entries, relay.NodeID)
}

func comboNextHopHost(nextHop string, relayPort int) (string, bool) {
	host, _, err := net.SplitHostPort(nextHop)
	if err != nil || !validComboRelayHost(host) || relayPort < 1 || relayPort > 65535 ||
		nextHop != net.JoinHostPort(host, strconv.Itoa(relayPort)) {
		return "", false
	}
	return host, true
}

func isComboForward(ports []forwardPortRecord) bool {
	for _, p := range ports {
		if p.Relay {
			return true
		}
	}
	return false
}

func forwardDeployNodeIDs(ports []forwardPortRecord) []int64 {
	ids := make([]int64, 0, len(ports))
	for _, p := range ports {
		if p.Relay {
			ids = append(ids, p.NodeID)
		}
	}
	return uniqueInt64s(append(ids, forwardPortNodeIDs(ports)...))
}

func comboRelayHost(relay *nodeRecord) string {
	if relay == nil {
		return ""
	}
	if ip := net.ParseIP(strings.TrimSpace(relay.ServerIPv4)); ip != nil {
		if ip.IsGlobalUnicast() {
			return ip.String()
		}
		return ""
	}
	host := strings.TrimSpace(relay.ServerIP)
	if !validComboRelayHost(host) {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}

func validComboRelayHost(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsGlobalUnicast()
	}
	return isValidNodeHostname(host)
}
