package run

import (
	"errors"
	"os"
	"os/exec"
)

// Container executes the container runtime with the given args.
// It returns the container's exit code and any error.
func Container(runtimePath string, args []string) (int, error) {
	cmd := exec.Command(runtimePath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, err
}

// IsTTY returns true if stdin is a terminal.
func IsTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
