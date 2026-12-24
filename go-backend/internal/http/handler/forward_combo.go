package handler

import (
	"net"
	"strconv"
	"strings"
)

// Must run under the same port lock as single-hop allocation.
func (h *Handler) planForwardCombo(entries []int64, relayID int64, entryPort int, inIP string) ([]forwardPortRecord, error) {
	if len(entries) != 1 || entries[0] == relayID {
		return nil, newForwardActionDeniedError("组合转发需要一个入口节点和一个不同的中转节点")
	}
	relay, err := h.repo.GetNodeRecord(relayID)
	if err != nil || relay == nil || relay.Status != 1 {
		return nil, newForwardActionDeniedError("中转节点不存在或未启用")
	}
	ip := comboRelayAddress(relay)
	if ip == nil {
		return nil, newForwardActionDeniedError("中转节点必须配置可达的 IP 地址")
	}
	relayPort := h.pickCommonPort([]int64{relayID})
	if relayPort <= 0 {
		return nil, newForwardActionDeniedError("中转节点没有可用端口")
	}
	if err := h.validateForwardPortOnEntryNodes([]int64{relayID}, relayPort, 0); err != nil {
		return nil, err
	}
	return []forwardPortRecord{
		{NodeID: entries[0], Port: entryPort, InIP: inIP, NextHop: net.JoinHostPort(ip.String(), strconv.Itoa(relayPort))},
		{NodeID: relayID, Port: relayPort, Relay: true},
	}, nil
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

func comboRelayAddress(relay *nodeRecord) net.IP {
	if relay == nil {
		return nil
	}
	ip := net.ParseIP(strings.TrimSpace(relay.ServerIPv4))
	if ip == nil {
		ip = net.ParseIP(strings.TrimSpace(relay.ServerIP))
	}
	if ip == nil || !ip.IsGlobalUnicast() {
		return nil
	}
	return ip
}
