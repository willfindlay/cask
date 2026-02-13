package image

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

const Name = "cask-empty"

// Ensure creates the empty base image if it doesn't already exist.
func Ensure(runtimePath string) error {
	if exists(runtimePath) {
		return nil
	}
	return create(runtimePath)
}

func exists(runtimePath string) bool {
	cmd := exec.Command(runtimePath, "image", "inspect", Name)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run() == nil
}

func create(runtimePath string) error {
	// Create an empty tar archive and import it as an image
	tar := exec.Command("tar", "cv", "--files-from", "/dev/null")
	imp := exec.Command(runtimePath, "import", "-", Name)

	var tarErr bytes.Buffer
	tar.Stderr = &tarErr

	pipe, err := tar.StdoutPipe()
	if err != nil {
		return fmt.Errorf("creating pipe: %w", err)
	}
	imp.Stdin = pipe

	var impOut bytes.Buffer
	var impErr bytes.Buffer
	imp.Stdout = &impOut
	imp.Stderr = &impErr

	if err := tar.Start(); err != nil {
		return fmt.Errorf("starting tar: %w", err)
	}
	if err := imp.Start(); err != nil {
		return fmt.Errorf("starting import: %w", err)
	}
	if err := tar.Wait(); err != nil {
		return fmt.Errorf("tar failed: %w: %s", err, strings.TrimSpace(tarErr.String()))
	}
	if err := imp.Wait(); err != nil {
		return fmt.Errorf("import failed: %w: %s", err, strings.TrimSpace(impErr.String()))
	}
	return nil
}
