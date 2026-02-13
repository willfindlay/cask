package environ

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Config holds all environment-related configuration.
type Config struct {
	EnvVars      []string // KEY=VALUE pairs from --env flags
	EnvFile      string   // path to .env file
	NoDefaultEnv bool
	Home         string // HOME override (typically /tmp)
}

// defaultSafeVars are host env vars forwarded by default.
var defaultSafeVars = []string{
	"PATH",
	"USER",
	"LANG",
	"LC_ALL",
	"TERM",
	"SHELL",
	"HOSTNAME",
	"LOGNAME",
	"TZ",
}

// BuildArgs returns a flat slice of -e KEY=VALUE arguments for the container runtime.
// Merge order: defaults < env-file < --env flags (later wins).
func BuildArgs(cfg Config) ([]string, error) {
	env := make(map[string]string)

	// Default safe vars from host
	if !cfg.NoDefaultEnv {
		for _, key := range defaultSafeVars {
			if val, ok := os.LookupEnv(key); ok {
				env[key] = val
			}
		}
		// Forward XDG_* vars
		for _, e := range os.Environ() {
			if k, v, ok := strings.Cut(e, "="); ok && strings.HasPrefix(k, "XDG_") {
				env[k] = v
			}
		}
	}

	// HOME override
	env["HOME"] = cfg.Home

	// Env file
	if cfg.EnvFile != "" {
		fileEnv, err := parseEnvFile(cfg.EnvFile)
		if err != nil {
			return nil, err
		}
		for k, v := range fileEnv {
			env[k] = v
		}
	}

	// Explicit --env flags (highest priority)
	for _, e := range cfg.EnvVars {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			// Bare key: forward from host
			if val, exists := os.LookupEnv(k); exists {
				env[k] = val
			}
			continue
		}
		env[k] = v
	}

	// Build sorted args for determinism
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	args := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		args = append(args, "-e", k+"="+env[k])
	}
	return args, nil
}

// parseEnvFile reads a .env file and returns key-value pairs.
// Supports # comments, blank lines, and optional quoting.
func parseEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening env file: %w", err)
	}
	defer f.Close()

	env := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = unquote(v)
		env[k] = v
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading env file: %w", err)
	}
	return env, nil
}

// unquote removes surrounding single or double quotes.
func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
