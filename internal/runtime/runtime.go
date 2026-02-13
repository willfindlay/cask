package runtime

import (
	"fmt"
	"os/exec"
)

var runtimes = []string{"podman", "docker"}

// Detect returns the path to a container runtime binary.
// If forced is non-empty, it validates and returns that specific runtime.
// Otherwise, it tries podman first, then docker.
func Detect(forced string) (string, error) {
	if forced != "" {
		path, err := exec.LookPath(forced)
		if err != nil {
			return "", fmt.Errorf("runtime %q not found: %w", forced, err)
		}
		return path, nil
	}
	for _, name := range runtimes {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("no container runtime found (tried %v)", runtimes)
}
