package run

import (
	"os"
	"syscall"
)

// Container replaces the current process with the container runtime.
// It uses syscall.Exec so the runtime gets native signal handling (Ctrl-C works).
// On success, this function does not return.
func Container(runtimePath string, args []string) error {
	argv := append([]string{runtimePath}, args...)
	return syscall.Exec(runtimePath, argv, os.Environ())
}

// IsTTY returns true if stdin is a terminal.
func IsTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
