// Package identity holds the agent's installation names and paths.
package identity

import (
	"os"
	"path/filepath"
)

const AgentName = "natr-agent"

// Following the running executable preserves its service, kernels, spool and rollback file.
func installation(executable string) (dir, binary, service string) {
	switch filepath.Base(executable) {
	case AgentName:
		return filepath.Dir(executable), executable, filepath.Base(executable)
	default:
		return "/etc/natr-agent", "/etc/natr-agent/natr-agent", AgentName
	}
}

func DataDir() string {
	executable, _ := os.Executable()
	dir, _, _ := installation(executable)
	return dir
}

func BinaryPath() string {
	executable, _ := os.Executable()
	_, binary, _ := installation(executable)
	return binary
}
