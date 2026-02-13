package mount

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Config holds all mount-related configuration.
type Config struct {
	PWDPath        string
	Readonly       bool
	NoPWD          bool
	ExtraMounts    []string // read-only
	ExtraMountsRW  []string // read-write
	ExtraCopy      []string // copy to temp, mount read-write
	NoSystemMounts bool
	NoPathMounts   bool
	CommandPath    string // resolved binary path, mounted read-only
}

// systemDirs are host directories mounted read-only for basic functionality.
var systemDirs = []string{
	"/lib",
	"/lib64",
	"/usr/lib",
	"/usr/lib64",
	"/etc/ld.so.cache",
	"/etc/ssl",
	"/etc/pki",
	"/etc/passwd",
	"/etc/group",
	"/etc/nsswitch.conf",
	// /etc/resolv.conf and /etc/hosts left to the container runtime —
	// Docker/Podman generate correct DNS and host entries per network mode.
}

// BuildArgs returns the -v and --tmpfs arguments for the container runtime.
func BuildArgs(cfg Config) ([]string, error) {
	// map[path] -> "ro" or "rw", used for deduplication
	mounts := make(map[string]string)

	// System mounts
	if !cfg.NoSystemMounts {
		for _, dir := range systemDirs {
			if exists(dir) {
				mounts[dir] = "ro"
			}
		}
	}

	// PATH mounts
	if !cfg.NoPathMounts {
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if dir == "" {
				continue
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				continue
			}
			// Resolve symlinks so mount paths match real filesystem paths
			if real, err := filepath.EvalSymlinks(abs); err == nil {
				abs = real
			}
			if exists(abs) {
				if _, ok := mounts[abs]; !ok {
					mounts[abs] = "ro"
				}
			}
		}
	}

	// PWD
	if !cfg.NoPWD && cfg.PWDPath != "" {
		mode := "rw"
		if cfg.Readonly {
			mode = "ro"
		}
		mounts[cfg.PWDPath] = mode
	}

	// Command binary — mount the resolved binary's parent directory read-only
	// so symlinked binaries outside PATH dirs are accessible
	if cfg.CommandPath != "" {
		dir := filepath.Dir(cfg.CommandPath)
		if _, ok := mounts[dir]; !ok {
			mounts[dir] = "ro"
		}
	}

	// Extra read-only mounts
	for _, m := range cfg.ExtraMounts {
		abs, err := resolveMount(m)
		if err != nil {
			return nil, err
		}
		mounts[abs] = "ro"
	}

	// Extra read-write mounts (explicit flags override implicit)
	for _, m := range cfg.ExtraMountsRW {
		abs, err := resolveMount(m)
		if err != nil {
			return nil, err
		}
		mounts[abs] = "rw"
	}

	// Build sorted args for determinism
	paths := make([]string, 0, len(mounts))
	for p := range mounts {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var args []string
	for _, p := range paths {
		args = append(args, "-v", fmt.Sprintf("%s:%s:%s", p, p, mounts[p]))
	}

	// Copy mounts: copy host path to temp dir, mount the copy read-write.
	// Appended after regular mounts so later -v args at the same container
	// path override earlier ones (copy takes precedence over --mount).
	for _, m := range cfg.ExtraCopy {
		abs, err := resolveMount(m)
		if err != nil {
			return nil, err
		}
		tmpPath, err := copyToTemp(abs)
		if err != nil {
			return nil, fmt.Errorf("copying %s: %w", abs, err)
		}
		args = append(args, "-v", fmt.Sprintf("%s:%s:rw", tmpPath, abs))
	}

	// tmpfs for /tmp and HOME
	args = append(args, "--tmpfs", "/tmp")
	if h := HomeDir(); h != "/tmp" {
		args = append(args, "--tmpfs", h)
	}

	return args, nil
}

func resolveMount(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("mount path must be absolute: %s", path)
	}
	if !exists(path) {
		return "", fmt.Errorf("mount path does not exist: %s", path)
	}
	return filepath.Clean(path), nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// copyToTemp copies hostPath into a new temp directory and returns the path
// to the copy. The temp dir persists until reboot (can't clean up after
// syscall.Exec replaces this process).
func copyToTemp(hostPath string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "cask-copy-")
	if err != nil {
		return "", err
	}
	dst := filepath.Join(tmpDir, filepath.Base(hostPath))
	cmd := exec.Command("cp", "-a", hostPath, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s: %w", strings.TrimSpace(string(out)), err)
	}
	return dst, nil
}

// DevMounts returns -v args for /dev/null, /dev/zero, /dev/urandom, and /dev/tty
// when system mounts are enabled. These are needed for many CLI tools.
func DevMounts(noSystemMounts bool) []string {
	if noSystemMounts {
		return nil
	}
	devs := []string{"/dev/null", "/dev/zero", "/dev/urandom", "/dev/random"}
	var args []string
	for _, d := range devs {
		if exists(d) {
			args = append(args, "-v", fmt.Sprintf("%s:%s:rw", d, d))
		}
	}
	// /dev/tty may not exist in non-TTY contexts, mount if available
	if exists("/dev/tty") {
		args = append(args, "-v", "/dev/tty:/dev/tty:rw")
	}
	return args
}

// HomeDir returns a suitable HOME value for the container.
// Uses the real home directory so mounted configs are found at expected paths.
// Falls back to /tmp if the home directory can't be determined.
func HomeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "/tmp"
}

// Workdir returns a suitable --workdir value.
// If PWD is mounted, use it; otherwise use HOME.
func Workdir(cfg Config) string {
	if !cfg.NoPWD && cfg.PWDPath != "" {
		return cfg.PWDPath
	}
	return HomeDir()
}

// Hostname returns a hostname to use in the container. We derive it from
// the wrapped command name to give a useful prompt context.
func Hostname(command string) string {
	base := filepath.Base(command)
	// Sanitize: hostnames allow alphanumeric and hyphens
	var sb strings.Builder
	for _, c := range base {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
			sb.WriteRune(c)
		}
	}
	h := sb.String()
	if h == "" {
		return "cask"
	}
	return h
}
