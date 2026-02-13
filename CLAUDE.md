# cask

Minimal container wrapper for CLI applications. Runs arbitrary commands in ephemeral containers using podman or docker.

## Commands

```bash
# Build
go build -o cask .

# Build with version
go build -ldflags="-X github.com/willfindlay/cask/cmd.version=0.1.0" -o cask .

# Vet
go vet ./...

# Format
goimports -w . || gofmt -w .

# Test
go test ./...
```

## Architecture

```
main.go              → entry point, calls cmd.Execute()
cmd/root.go          → cobra command, flags, orchestration
internal/runtime/    → auto-detect podman/docker
internal/image/      → ensure empty base image exists
internal/mount/      → build -v and --tmpfs args
internal/environ/    → build -e args, .env parsing
internal/run/        → exec container, TTY detect, exit codes
```

## Key Design Decisions

- **scratch image**: Uses an imported empty image (`cask-empty`) since `scratch` is reserved for Dockerfiles
- **SetInterspersed(false)**: Stops cobra flag parsing at first non-flag token for clean pass-through
- **Same-path mounts**: Everything mounted at its host path inside the container
- **HOME=real home**: HOME matches the host user's home directory (tmpfs) so mounted configs are found at expected paths
- **Symlink resolution**: Command binaries and PWD are resolved through symlinks to ensure mount paths match
- **StringArrayVar**: Used instead of StringSliceVar to avoid comma splitting in flag values
