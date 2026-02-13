package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/willfindlay/cask/internal/environ"
	"github.com/willfindlay/cask/internal/image"
	"github.com/willfindlay/cask/internal/mount"
	"github.com/willfindlay/cask/internal/run"
	"github.com/willfindlay/cask/internal/runtime"
)

var version = "dev"

type exitError struct {
	code int
}

func (e *exitError) Error() string {
	return "exit code " + strconv.Itoa(e.code)
}

// flags
var (
	flagReadonly       bool
	flagNoPWD          bool
	flagMounts         []string
	flagMountsRW       []string
	flagNoSystemMounts bool
	flagNoPathMounts   bool
	flagEnv            []string
	flagEnvFile        string
	flagNoDefaultEnv   bool
	flagNet            string
	flagRuntime        string
	flagTTY            bool
	flagNoTTY          bool
)

var rootCmd = &cobra.Command{
	Use:           "cask [flags] <command> [command-args...]",
	Short:         "Run CLI applications in ephemeral containers",
	Version:       version,
	SilenceUsage:  true,
	SilenceErrors: true,
	Args:          cobra.MinimumNArgs(1),
	RunE:          runCommand,
}

func init() {
	f := rootCmd.Flags()
	f.SetInterspersed(false)

	f.BoolVar(&flagReadonly, "readonly", false, "Mount PWD read-only instead of read-write")
	f.BoolVar(&flagNoPWD, "no-pwd", false, "Don't mount PWD at all")
	f.StringArrayVar(&flagMounts, "mount", nil, "Additional read-only mount (repeatable)")
	f.StringArrayVar(&flagMountsRW, "mount-rw", nil, "Additional read-write mount (repeatable)")
	f.BoolVar(&flagNoSystemMounts, "no-system-mounts", false, "Don't mount system dirs (/lib, /proc, /sys, etc.)")
	f.BoolVar(&flagNoPathMounts, "no-path-mounts", false, "Don't mount PATH directories")
	f.StringArrayVar(&flagEnv, "env", nil, "Additional KEY=VALUE env var (repeatable)")
	f.StringVar(&flagEnvFile, "env-file", "", "Load env vars from file")
	f.BoolVar(&flagNoDefaultEnv, "no-default-env", false, "Don't include default safe env vars")
	f.StringVar(&flagNet, "net", "bridge", "Network mode: bridge, host, none")
	f.StringVar(&flagRuntime, "runtime", "", "Force runtime: docker or podman")
	f.BoolVar(&flagTTY, "tty", false, "Force TTY allocation")
	f.BoolVar(&flagNoTTY, "no-tty", false, "Disable TTY allocation")
}

func runCommand(_ *cobra.Command, args []string) error {
	// Detect runtime
	rt, err := runtime.Detect(flagRuntime)
	if err != nil {
		return err
	}

	// Ensure empty base image exists
	if err := image.Ensure(rt); err != nil {
		return fmt.Errorf("preparing base image: %w", err)
	}

	// Resolve the command binary, following symlinks to get the real path
	cmdPath, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("command not found: %s", args[0])
	}
	cmdPath, err = filepath.EvalSymlinks(cmdPath)
	if err != nil {
		return fmt.Errorf("resolving command path: %w", err)
	}

	// Get PWD, resolving symlinks so it matches the mount path
	pwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}
	pwd, err = filepath.EvalSymlinks(pwd)
	if err != nil {
		return fmt.Errorf("resolving working directory: %w", err)
	}

	// Build mount args
	mountCfg := mount.Config{
		PWDPath:        pwd,
		Readonly:       flagReadonly,
		NoPWD:          flagNoPWD,
		ExtraMounts:    flagMounts,
		ExtraMountsRW:  flagMountsRW,
		NoSystemMounts: flagNoSystemMounts,
		NoPathMounts:   flagNoPathMounts,
		CommandPath:    cmdPath,
	}
	mountArgs, err := mount.BuildArgs(mountCfg)
	if err != nil {
		return err
	}

	// Build env args
	envCfg := environ.Config{
		EnvVars:      flagEnv,
		EnvFile:      flagEnvFile,
		NoDefaultEnv: flagNoDefaultEnv,
		Home:         mount.HomeDir(),
	}
	envArgs, err := environ.BuildArgs(envCfg)
	if err != nil {
		return err
	}

	// Get UID/GID
	uid := os.Getuid()
	gid := os.Getgid()

	// Assemble container args
	containerArgs := []string{"run", "--rm"}

	// TTY: explicit flags override auto-detection
	tty := run.IsTTY()
	if flagTTY {
		tty = true
	} else if flagNoTTY {
		tty = false
	}
	if tty {
		containerArgs = append(containerArgs, "-i", "-t")
	} else {
		containerArgs = append(containerArgs, "-i")
	}

	// Network
	containerArgs = append(containerArgs, "--net="+flagNet)

	// User
	containerArgs = append(containerArgs, fmt.Sprintf("--user=%d:%d", uid, gid))

	// Hostname
	containerArgs = append(containerArgs, "--hostname="+mount.Hostname(args[0]))

	// Workdir
	containerArgs = append(containerArgs, "--workdir="+mount.Workdir(mountCfg))

	// Mounts
	containerArgs = append(containerArgs, mountArgs...)
	containerArgs = append(containerArgs, mount.DevMounts(flagNoSystemMounts)...)

	// Env
	containerArgs = append(containerArgs, envArgs...)

	// Image
	containerArgs = append(containerArgs, image.Name)

	// Command and its args
	containerArgs = append(containerArgs, cmdPath)
	containerArgs = append(containerArgs, args[1:]...)

	// Run
	code, err := run.Container(rt, containerArgs)
	if err != nil {
		return err
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		if e, ok := err.(*exitError); ok {
			os.Exit(e.code)
		}
		fmt.Fprintf(os.Stderr, "cask: %s\n", err)
		os.Exit(1)
	}
}
