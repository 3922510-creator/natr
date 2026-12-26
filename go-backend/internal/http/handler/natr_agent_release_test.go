package handler

import (
	"strings"
	"testing"
)

func TestNATRSelfHostedAgentInstallerURL(t *testing.T) {
	digest := strings.Repeat("a", 64)
	root := "https://download.example/natr/"
	got, err := agentInstallerURL("agent-0.1.0", digest, root)
	if err != nil || got != root+"agent-0.1.0/install.sh" {
		t.Fatalf("unexpected artifact URL %q, %v", got, err)
	}
	for _, tc := range []struct{ tag, digest, root string }{
		{"latest", "", root},
		{"0.1.0", digest, root},
		{"agent-0.1.0", "", root},
		{"agent-0.1.0", digest, "http://download.example/natr"},
		{"agent-0.1.0", digest, "https://download.example/natr/../file"},
		{"agent-0.1.0", digest, "https://download.example/natr?bad=true"},
	} {
		if _, err := agentInstallerURL(tc.tag, tc.digest, tc.root); err == nil {
			t.Errorf("accepted invalid release: %+v", tc)
		}
	}
}
