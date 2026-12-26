package agent

import "os"

// InContainer reports whether the agent runs from the Docker image, which
// sets NATR_AGENT_CONTAINER=1. There is no systemd in the container.
func InContainer() bool {
	return os.Getenv("NATR_AGENT_CONTAINER") == "1"
}
