package agent

import "testing"

func TestICMPReply(t *testing.T) {
	got, ok := parseICMPReply("192.0.2.1", []byte("3 packets transmitted, 2 received, 33% packet loss\nrtt min/avg/max/mdev = 3.685/3.753/3.841/0.065 ms"))
	if !ok || !got.Success || got.AverageTime != 3.753 || got.PacketLoss < 33 || got.PacketLoss > 34 {
		t.Fatalf("unexpected: %+v %v", got, ok)
	}
	got, ok = parseICMPReply("192.0.2.1", []byte("3 packets transmitted, 0 received, 100% packet loss"))
	if !ok || got.Success || got.PacketLoss != 100 {
		t.Fatalf("unexpected: %+v %v", got, ok)
	}
}
