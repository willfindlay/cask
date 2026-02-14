# cask

Minimal container wrapper for CLI applications. No Dockerfile, no image builds, no configuration files.

Cask runs arbitrary commands in ephemeral containers using podman or docker. It auto-mounts system libraries, PATH directories, your working directory, and the command binary itself — everything needed to run the command as if it were native, but sandboxed.

## Install

```bash
go install github.com/willfindlay/cask@latest
```

Or build from source:

```bash
git clone https://github.com/willfindlay/cask.git
cd cask
go build -o cask .
```

## Quick Start

```bash
# Run a script in a container
cask python script.py

# Run a linter read-only
cask --readonly eslint .

# Run something with no network
cask --net none make build
```

## Ralph: Worry-Free Vibe Coding

The killer use case. A shell function that runs Claude Code in cask for fully autonomous, sandboxed coding:

```bash
ralph() {
  cask \
    --copy ~/.claude \
    --copy ~/.claude.json \
    --net host \
    claude --dangerously-skip-permissions \
      -p "/ralph-loop:ralph-loop \"$*\""
}
```

**What each flag does:**

- `--copy ~/.claude` — Copies Claude Code config, credentials, and state into the container. Writes (state files, memory, etc.) stay in the disposable copy and never touch the host.
- `--copy ~/.claude.json` — Copies MCP server configs and plugin settings; the disposable copy prevents container writes from affecting the host.
- `--net host` — Full network access for the Anthropic API.
- PWD is mounted read-write by default — Claude can edit your code and use git.
- PATH directories are mounted read-only by default — node, git, python, and other tools are available.
- HOME is a tmpfs with `~/.claude` overlaid — ephemeral scratch space that vanishes when the container exits.

**Usage:**

```bash
ralph "implement the login feature"
```

**What happens:**

1. Cask copies `~/.claude`, mounts the project, and launches Claude Code in a container
2. Claude Code starts the ralph-loop — an autonomous iteration loop
3. Claude works on the task, reading its own previous work each iteration
4. When done, the container exits; all state outside your project directory is gone

**Optional enhancements:**

```bash
ralph() {
  cask \
    --copy ~/.claude \
    --copy ~/.claude.json \
    --mount ~/.gitconfig \
    --mount ~/.ssh \
    --net host \
    --tty \
    claude --dangerously-skip-permissions \
      -p "/ralph-loop:ralph-loop \"$*\""
}
```

- `--mount ~/.gitconfig` — Git identity for commits
- `--mount ~/.ssh` — SSH keys for git remotes
- `--env SOME_VAR` — Forward additional environment variables
- `--tty` — Force TTY allocation when running from scripts

## More Examples

```bash
# Run an untrusted script safely
cask --readonly --net none ./untrusted.sh

# Isolated formatting
cask prettier --write .

# Network-isolated build
cask --net none make

# Forward environment variables
cask --env API_KEY curl https://api.example.com

# Mount additional config read-only
cask --mount ~/.npmrc npm install

# Mount a directory read-write
cask --mount-rw /data ./process.sh
```

## How It Works

- Uses an empty base image (`cask-empty`) imported from an empty tar archive — no pulling, no layers, no registry
- Auto-mounts system libraries (`/lib`, `/usr/lib`, etc.), PATH directories, PWD, and the command binary at their host paths
- Resolves symlinks on the command binary and working directory so mount paths always match the real filesystem
- Forwards safe environment variables by default: `PATH`, `USER`, `TERM`, `SHELL`, `TZ`, `LANG`, `XDG_*`, and others
- `--copy` creates a disposable temp copy of a host path, mounted at the original path — writes never reach the host
- Replaces itself with `syscall.Exec` so the container runtime gets native signal handling (Ctrl-C works correctly)

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--readonly` | `false` | Mount PWD read-only instead of read-write |
| `--no-pwd` | `false` | Don't mount PWD at all |
| `--mount PATH` | | Additional read-only mount (repeatable) |
| `--mount-rw PATH` | | Additional read-write mount (repeatable) |
| `--copy PATH` | | Copy host path to temp dir and mount read-write (repeatable) |
| `--no-system-mounts` | `false` | Don't mount system dirs (`/lib`, `/proc`, `/sys`, etc.) |
| `--no-path-mounts` | `false` | Don't mount PATH directories |
| `--env KEY=VALUE` | | Additional env var (repeatable); bare `KEY` forwards from host |
| `--env-file PATH` | | Load env vars from file |
| `--no-default-env` | `false` | Don't include default safe env vars |
| `--net MODE` | `bridge` | Network mode: `bridge`, `host`, `none` |
| `--runtime NAME` | auto | Force runtime: `docker` or `podman` |
| `--tty` | `false` | Force TTY allocation |
| `--no-tty` | `false` | Disable TTY allocation |

## Requirements

Requires [podman](https://podman.io/) or [docker](https://www.docker.com/) in PATH.
