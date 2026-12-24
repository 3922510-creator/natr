package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

var icmpStats = regexp.MustCompile(`(?m)([0-9]+) packets transmitted, ([0-9]+) (?:packets )?received`)
var icmpAverage = regexp.MustCompile(`(?m)(?:rtt|round-trip) [^=\n]+=[ \t]*[0-9.]+/([0-9.]+)/`)

func handleICMPPing(ctx context.Context, data any) (TcpPingResponse, error) {
	var req TcpPingRequest
	raw, err := json.Marshal(data)
	if err != nil || json.Unmarshal(raw, &req) != nil {
		return TcpPingResponse{}, errors.New("无效的 ICMP 探测参数")
	}
	ip := net.ParseIP(req.IP)
	if ip == nil || !ip.IsGlobalUnicast() {
		return TcpPingResponse{}, errors.New("ICMP 仅支持单播 IP")
	}
	count := req.Count
	if count < 1 || count > 4 {
		count = 3
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ping", "-n", "-c", strconv.Itoa(count), "-W", "1", "-w", "4", ip.String())
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return TcpPingResponse{}, errors.New("ICMP 探测超时或已取消")
	}
	result, ok := parseICMPReply(ip.String(), out)
	if !ok {
		if err != nil {
			return TcpPingResponse{}, errors.New("ICMP 探测无法执行，请检查 ping 程序和系统权限")
		}
		return TcpPingResponse{}, errors.New("无法解析 ICMP 探测结果")
	}
	return result, nil
}

func parseICMPReply(ip string, out []byte) (TcpPingResponse, bool) {
	result := TcpPingResponse{IP: ip, PacketLoss: 100, ErrorMessage: "IX 未响应 ICMP"}
	m := icmpStats.FindSubmatch(out)
	if len(m) != 3 {
		return result, false
	}
	sent, e1 := strconv.Atoi(string(m[1]))
	received, e2 := strconv.Atoi(string(m[2]))
	if e1 != nil || e2 != nil || sent <= 0 || received > sent {
		return result, false
	}
	if received == 0 {
		return result, true
	}
	avg := icmpAverage.FindSubmatch(out)
	if len(avg) != 2 {
		return result, false
	}
	rtt, err := strconv.ParseFloat(string(avg[1]), 64)
	if err != nil {
		return result, false
	}
	result.Success = true
	result.AverageTime = rtt
	result.PacketLoss = 100 * float64(sent-received) / float64(sent)
	result.ErrorMessage = ""
	return result, true
}
