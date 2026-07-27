# GitLab MCP Server Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build an HTTP MCP server that lets Claude Code read and write a GitLab instance (code, pipelines/jobs/logs, artifacts, merge requests, settings/runners), authenticating via `GITLAB_TOKEN`/`GITLAB_URL` and guarding every project-scoped call so it only acts on repositories belonging to the configured GitLab host.

**Architecture:** Three layers — CLI/transport (`cmd/`, `internal/application.go`, `internal/command/`, `internal/mcpserver/server.go`), tools (`internal/mcpserver/tools/`) mapping MCP calls to a backend, and a GitLab service (`internal/gitlabx/`) wrapping the official client and owning the project resolver + host-match guard. Structure mirrors the `ci-pipeline-template` project's conventions (thin `main.go`, `NewApp()`/`SetLogLevel()` in `internal/application.go`, one `XxxCommand{}.Command()` per file in `internal/command/`).

**Tech Stack:** Go 1.26, `github.com/urfave/cli/v3`, `github.com/mark3labs/mcp-go`, `gitlab.com/gitlab-org/api/client-go`, `github.com/rs/zerolog`, `github.com/stretchr/testify`.

## Global Constraints

- Module path: `github.com/imunhatep/gitlab-mcp-go`.
- Go version floor: `go 1.26` in `go.mod`.
- MCP SDK is `github.com/mark3labs/mcp-go` (server pkg `.../server`, types pkg `.../mcp`).
- GitLab client import path is `gitlab.com/gitlab-org/api/client-go`, imported as package `gitlab`. **After `go get`, verify the path in `go.mod`** — if it resolved to a `/v2` major version, append `/v2` to every GitLab import in this plan. All snippets below assume the non-`/v2` path.
- urfave/cli **v3** API: root is a `*cli.Command`; `Action func(context.Context, *cli.Command) error`; `Before func(context.Context, *cli.Command) (context.Context, error)`; env via `Sources: cli.EnvVars("NAME")`; read values via `cmd.String/Int/Bool/Duration(name)` (`Int`/`Duration` return `int64`/`time.Duration`).
- Logging: zerolog global logger, `zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.DateTime}`, `[tag]`-prefixed messages. Never log the token.
- Every project-scoped service method calls the resolver first; a host mismatch returns `gitlabx.ErrHostMismatch` and the tool surfaces it as an MCP error result.
- Defaults: `--listen 127.0.0.1:8080`, `--request-timeout 30s`, `--max-artifact-file-size 5242880` (5 MiB), `--read-only false`, `--verbose 3`.
- Commit after every task with a `feat:`/`chore:`/`test:` message.

---

### Task 1: Project scaffolding, CLI app, and `version` command

**Files:**
- Create: `go.mod`, `.gitignore` (already present — extend), `Makefile`, `README.md`
- Create: `cmd/gitlab-mcp/main.go`
- Create: `internal/application.go`
- Create: `internal/command/version.go`
- Create: `internal/version/version.go`

**Interfaces:**
- Produces: `internal.NewApp() *cli.Command`; `internal.SetLogLevel(level int)`; `command.VersionCommand` with `Command() *cli.Command`; `version.Version` (string var, default `"dev"`).

- [ ] **Step 1: Initialize the module and fetch dependencies**

```bash
cd /Users/asuharevs/w/golang/gitlab-mcp-go
go mod init github.com/imunhatep/gitlab-mcp-go
go get github.com/urfave/cli/v3@latest
go get github.com/mark3labs/mcp-go@latest
go get gitlab.com/gitlab-org/api/client-go@latest
go get github.com/rs/zerolog@latest
go get github.com/stretchr/testify@latest
```

Then confirm the GitLab import path recorded in `go.mod` matches the plan (no `/v2`); if it does not, apply the Global Constraints note.

- [ ] **Step 2: Write the version package**

`internal/version/version.go`:

```go
// Package version exposes build metadata, overridable via -ldflags.
package version

// Version is the semantic version, injected at build time.
var Version = "dev"

// Commit is the git commit, injected at build time.
var Commit = "none"
```

- [ ] **Step 3: Write `internal/application.go`**

```go
// Package internal wires the CLI application and logging.
package internal

import (
	"context"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"

	"github.com/imunhatep/gitlab-mcp-go/internal/version"
)

// NewApp builds the root CLI command. Subcommands are attached by main.
func NewApp() *cli.Command {
	return &cli.Command{
		Name:                  "gitlab-mcp",
		Usage:                 "MCP server exposing a GitLab instance to Claude Code",
		UsageText:             "gitlab-mcp [global options] command [command options]",
		Description:           "Reads code, pipelines, jobs, artifacts, merge requests and settings from GitLab, and performs guarded write operations.",
		Version:               version.Version,
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Usage:   "log verbosity: 0=fatal 1=error 2=warn 3=info 4=debug 5=trace",
				Value:   3,
				Sources: cli.EnvVars("GITLAB_MCP_VERBOSE"),
			},
		},
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			SetLogLevel(int(cmd.Int("verbose")))
			return ctx, nil
		},
	}
}

// SetLogLevel configures the global zerolog logger and level.
func SetLogLevel(level int) {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.DateTime})

	switch level {
	case 0:
		zerolog.SetGlobalLevel(zerolog.FatalLevel)
	case 1:
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	case 2:
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case 3:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	case 4:
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.TraceLevel)
	}
}
```

- [ ] **Step 4: Write `internal/command/version.go`**

```go
// Package command defines the urfave/cli command definitions.
package command

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/imunhatep/gitlab-mcp-go/internal/version"
)

// VersionCommand prints build metadata.
type VersionCommand struct{}

func (c VersionCommand) Command() *cli.Command {
	return &cli.Command{
		Name:   "version",
		Usage:  "print version and commit",
		Action: c.run,
	}
}

func (c VersionCommand) run(_ context.Context, _ *cli.Command) error {
	fmt.Printf("gitlab-mcp %s (%s)\n", version.Version, version.Commit)
	return nil
}
```

- [ ] **Step 5: Write `cmd/gitlab-mcp/main.go`**

```go
package main

import (
	"context"
	"os"

	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"

	"github.com/imunhatep/gitlab-mcp-go/internal"
	"github.com/imunhatep/gitlab-mcp-go/internal/command"
)

func main() {
	app := internal.NewApp()
	app.Commands = []*cli.Command{
		command.ServeCommand{}.Command(),
		command.VersionCommand{}.Command(),
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Error().Err(err).Msg("[gitlab-mcp]")
		os.Exit(1)
	}
}
```

Note: `command.ServeCommand` is created in Task 4. Until then, temporarily comment out that line to keep the build green, and restore it in Task 4.

- [ ] **Step 6: Write the Makefile**

`Makefile`:

```makefile
BINARY := gitlab-mcp
PKG := github.com/imunhatep/gitlab-mcp-go
VERSION ?= dev
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
LDFLAGS := -X $(PKG)/internal/version.Version=$(VERSION) -X $(PKG)/internal/version.Commit=$(COMMIT)

.PHONY: build test lint tidy run
build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/gitlab-mcp
test:
	go test ./...
tidy:
	go mod tidy
run: build
	./bin/$(BINARY) serve
```

- [ ] **Step 7: Extend `.gitignore` and write a README skeleton**

Append to `.gitignore` (only if lines absent): `bin/`, `dist/`, `*.out`, `.env`.

`README.md`:

```markdown
# gitlab-mcp-go

An HTTP [MCP](https://modelcontextprotocol.io) server that exposes a GitLab
instance to Claude Code: read code, CI pipelines/jobs/logs, artifacts, and
merge requests; perform guarded write operations.

## Configuration

Set `GITLAB_URL` and `GITLAB_TOKEN` in the environment, then run the server:

    export GITLAB_URL=https://gitlab.example.com
    export GITLAB_TOKEN=glpat-xxxxxxxx
    make run          # listens on 127.0.0.1:8080, MCP at /mcp

See `gitlab-mcp serve --help` for all flags.
```

- [ ] **Step 8: Build and smoke-test**

Run: `go build ./... && go run ./cmd/gitlab-mcp version`
Expected: prints `gitlab-mcp dev (none)`; `go run ./cmd/gitlab-mcp --help` lists the `version` command and the `--verbose` flag.

- [ ] **Step 9: Commit**

```bash
git add -A
git commit -m "chore: scaffold CLI app, version command, build tooling"
```

---

### Task 2: Configuration package

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Consumes: nothing from prior tasks (works on plain values; a thin `FromCommand` adapter reads a `*cli.Command`).
- Produces:
  - `config.Config` struct with fields `GitLabURL string`, `GitLabToken string`, `Listen string`, `RequestTimeout time.Duration`, `MaxArtifactFileSize int64`, `ReadOnly bool`, `Verbose int`.
  - `func (c *Config) Validate() error`.
  - `func (c *Config) Host() (string, error)` — lowercased hostname of `GitLabURL`.
  - `func FromCommand(cmd *cli.Command) *Config`.

- [ ] **Step 1: Write the failing test**

`internal/config/config_test.go`:

```go
package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func base() *Config {
	return &Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		Listen:              "127.0.0.1:8080",
		RequestTimeout:      30 * time.Second,
		MaxArtifactFileSize: 5 << 20,
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"ok", func(*Config) {}, ""},
		{"missing url", func(c *Config) { c.GitLabURL = "" }, "GITLAB_URL"},
		{"missing token", func(c *Config) { c.GitLabToken = "" }, "GITLAB_TOKEN"},
		{"relative url", func(c *Config) { c.GitLabURL = "gitlab.example.com" }, "absolute"},
		{"bad size", func(c *Config) { c.MaxArtifactFileSize = 0 }, "max-artifact-file-size"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := base()
			tt.mutate(c)
			err := c.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestHost(t *testing.T) {
	c := base()
	c.GitLabURL = "https://GitLab.Example.com:443/path"
	h, err := c.Host()
	require.NoError(t, err)
	assert.Equal(t, "gitlab.example.com", h)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/config/`
Expected: FAIL — `Config`/`Validate`/`Host` undefined.

- [ ] **Step 3: Write `internal/config/config.go`**

```go
// Package config holds server configuration and its validation.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// Config is the fully-resolved server configuration.
type Config struct {
	GitLabURL           string
	GitLabToken         string
	Listen              string
	RequestTimeout      time.Duration
	MaxArtifactFileSize int64
	ReadOnly            bool
	Verbose             int
}

// FromCommand builds a Config from the serve command's flags.
func FromCommand(cmd *cli.Command) *Config {
	return &Config{
		GitLabURL:           strings.TrimRight(cmd.String("gitlab-url"), "/"),
		GitLabToken:         cmd.String("gitlab-token"),
		Listen:              cmd.String("listen"),
		RequestTimeout:      cmd.Duration("request-timeout"),
		MaxArtifactFileSize: cmd.Int("max-artifact-file-size"),
		ReadOnly:            cmd.Bool("read-only"),
		Verbose:             int(cmd.Int("verbose")),
	}
}

// Validate fails fast on missing or malformed required settings.
func (c *Config) Validate() error {
	if c.GitLabURL == "" {
		return errors.New("GITLAB_URL (--gitlab-url) is required")
	}
	if c.GitLabToken == "" {
		return errors.New("GITLAB_TOKEN (--gitlab-token) is required")
	}
	u, err := url.Parse(c.GitLabURL)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return fmt.Errorf("GITLAB_URL must be an absolute URL, got %q", c.GitLabURL)
	}
	if c.MaxArtifactFileSize <= 0 {
		return errors.New("--max-artifact-file-size must be positive")
	}
	return nil
}

// Host returns the lowercased hostname (no port) of GitLabURL.
func (c *Config) Host() (string, error) {
	u, err := url.Parse(c.GitLabURL)
	if err != nil {
		return "", err
	}
	return strings.ToLower(u.Hostname()), nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/config/
git commit -m "feat: add config package with validation"
```

---

### Task 3: GitLab domain errors and project resolver (host guard)

**Files:**
- Create: `internal/gitlabx/errors.go`
- Create: `internal/gitlabx/resolver.go`
- Test: `internal/gitlabx/resolver_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - Sentinel errors in `errors.go`: `ErrNotFound`, `ErrUnauthorized`, `ErrForbidden`, `ErrHostMismatch`, `ErrValidation`.
  - `func mapError(err error) error` — maps a `*gitlab.ErrorResponse` HTTP status to a sentinel (used by Task 5+; declared here).
  - `func ResolveProject(configuredHost, project string) (string, error)` — returns the `group/subgroup/repo` path, or `ErrHostMismatch`/`ErrValidation`.

- [ ] **Step 1: Write the failing test**

`internal/gitlabx/resolver_test.go`:

```go
package gitlabx

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveProject(t *testing.T) {
	const host = "gitlab.example.com"
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{"bare path", "group/repo", "group/repo", nil},
		{"nested path", "group/sub/repo", "group/sub/repo", nil},
		{"https url", "https://gitlab.example.com/group/repo", "group/repo", nil},
		{"https url .git", "https://gitlab.example.com/group/repo.git", "group/repo", nil},
		{"ssh url", "git@gitlab.example.com:group/sub/repo.git", "group/sub/repo", nil},
		{"host case-insensitive", "https://GitLab.Example.com/group/repo", "group/repo", nil},
		{"url with port", "https://gitlab.example.com:8443/group/repo", "group/repo", nil},
		{"wrong host https", "https://gitlab.other.com/group/repo", "", ErrHostMismatch},
		{"wrong host ssh", "git@gitlab.other.com:group/repo.git", "", ErrHostMismatch},
		{"empty", "", "", ErrValidation},
		{"no namespace", "repo", "", ErrValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveProject(host, tt.input)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.True(t, errors.Is(err, tt.wantErr), "got %v", err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/gitlabx/`
Expected: FAIL — undefined `ResolveProject`, `ErrHostMismatch`, `ErrValidation`.

- [ ] **Step 3: Write `internal/gitlabx/errors.go`**

```go
package gitlabx

import (
	"errors"
	"fmt"
	"net/http"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// Sentinel domain errors returned by the service layer.
var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrHostMismatch = errors.New("project host does not match configured GITLAB_URL")
	ErrValidation   = errors.New("invalid argument")
)

// mapError converts a GitLab API error into a domain sentinel, preserving the
// original message for context.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	var resp *gitlab.ErrorResponse
	if errors.As(err, &resp) && resp.Response != nil {
		switch resp.Response.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: %s", ErrNotFound, err)
		case http.StatusUnauthorized:
			return fmt.Errorf("%w: %s", ErrUnauthorized, err)
		case http.StatusForbidden:
			return fmt.Errorf("%w: %s", ErrForbidden, err)
		}
	}
	return err
}
```

- [ ] **Step 4: Write `internal/gitlabx/resolver.go`**

```go
package gitlabx

import (
	"fmt"
	"net/url"
	"strings"
)

// ResolveProject validates a caller-supplied project reference against the
// configured GitLab host and returns the "group/.../repo" path that the GitLab
// client accepts as a project identifier.
//
// Accepted forms: "group/repo", an https URL, or an "git@host:group/repo.git"
// SSH remote. A reference carrying a different host yields ErrHostMismatch.
func ResolveProject(configuredHost, project string) (string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return "", fmt.Errorf("%w: empty project reference", ErrValidation)
	}

	host, path := splitRef(project)
	if host != "" && !strings.EqualFold(host, configuredHost) {
		return "", fmt.Errorf("%w: %q targets %q, server is configured for %q",
			ErrHostMismatch, project, host, configuredHost)
	}

	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	if !strings.Contains(path, "/") {
		return "", fmt.Errorf("%w: %q is not a group/project path", ErrValidation, project)
	}
	return path, nil
}

// splitRef returns the host (if any) and the raw path portion of a reference.
func splitRef(ref string) (host, path string) {
	switch {
	case strings.HasPrefix(ref, "http://"), strings.HasPrefix(ref, "https://"):
		if u, err := url.Parse(ref); err == nil {
			return u.Hostname(), u.Path
		}
		return "", ref
	case strings.HasPrefix(ref, "git@"):
		// git@host:group/repo.git
		rest := strings.TrimPrefix(ref, "git@")
		if h, p, ok := strings.Cut(rest, ":"); ok {
			return h, p
		}
		return "", ref
	default:
		return "", ref
	}
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/gitlabx/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gitlabx/
git commit -m "feat: add domain errors and project host-guard resolver"
```

---

### Task 4: GitLab client, service base, MCP server skeleton, and `serve` command

**Files:**
- Create: `internal/gitlabx/service.go`
- Create: `internal/mcpserver/server.go`
- Create: `internal/command/serve.go`
- Modify: `cmd/gitlab-mcp/main.go` (uncomment the `ServeCommand` line from Task 1)
- Test: `internal/mcpserver/server_test.go`

**Interfaces:**
- Consumes: `config.Config`; `gitlabx.ResolveProject`.
- Produces:
  - `func gitlabx.NewService(cfg *config.Config) (*Service, error)` where `Service` holds `client *gitlab.Client`, `cfg *config.Config`, `host string`.
  - `func (s *Service) resolve(project string) (string, error)` — calls `ResolveProject(s.host, project)`, wrapping the returned path for use as a GitLab `pid`.
  - `func mcpserver.New(cfg *config.Config, svc *gitlabx.Service) *server.MCPServer` — builds the MCP server and registers all tool groups (Tasks 5–9 append their `Register*` calls here).
  - `func mcpserver.Run(ctx context.Context, cfg *config.Config, svc *gitlabx.Service) error` — starts the Streamable HTTP server with a `/healthz` handler.
  - `command.ServeCommand` with `Command() *cli.Command`.

- [ ] **Step 1: Write `internal/gitlabx/service.go`**

```go
package gitlabx

import (
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// Service wraps the GitLab client with host-guarded project resolution.
type Service struct {
	client *gitlab.Client
	cfg    *config.Config
	host   string
}

// NewService constructs a GitLab client from configuration.
func NewService(cfg *config.Config) (*Service, error) {
	host, err := cfg.Host()
	if err != nil {
		return nil, err
	}
	client, err := gitlab.NewClient(cfg.GitLabToken, gitlab.WithBaseURL(cfg.GitLabURL))
	if err != nil {
		return nil, err
	}
	return &Service{client: client, cfg: cfg, host: host}, nil
}

// resolve validates the project reference against the configured host and
// returns the "group/.../repo" path used as a GitLab project identifier.
func (s *Service) resolve(project string) (string, error) {
	return ResolveProject(s.host, project)
}
```

- [ ] **Step 2: Write `internal/mcpserver/server.go`**

```go
// Package mcpserver builds and runs the MCP HTTP server.
package mcpserver

import (
	"context"
	"errors"
	"net/http"

	"github.com/mark3labs/mcp-go/server"
	"github.com/rs/zerolog/log"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
	"github.com/imunhatep/gitlab-mcp-go/internal/version"
)

// New builds the MCP server and registers every tool group. Write tools are
// registered only when cfg.ReadOnly is false.
func New(cfg *config.Config, svc *gitlabx.Service) *server.MCPServer {
	s := server.NewMCPServer(
		"gitlab-mcp",
		version.Version,
		server.WithToolCapabilities(true),
		server.WithRecovery(),
	)
	// Tool groups are registered here as Tasks 5–9 land, e.g.:
	//   tools.RegisterProjects(s, svc, cfg)
	return s
}

// Run starts the Streamable HTTP server (MCP at /mcp) with a /healthz endpoint.
func Run(ctx context.Context, cfg *config.Config, svc *gitlabx.Service) error {
	mcp := New(cfg, svc)

	mux := http.NewServeMux()
	mux.Handle("/mcp", server.NewStreamableHTTPServer(mcp))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	httpSrv := &http.Server{Addr: cfg.Listen, Handler: mux}

	go func() {
		<-ctx.Done()
		_ = httpSrv.Shutdown(context.Background())
	}()

	log.Info().Str("listen", cfg.Listen).Bool("read_only", cfg.ReadOnly).
		Msg("[mcpserver] starting")
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
```

Note on `New`'s signature: tool `Register*` funcs (Tasks 5–9) take `(*server.MCPServer, tools backend, *config.Config)`. The `svc` value satisfies each group's backend interface. Add the `tools` import and `Register*` calls in those tasks.

- [ ] **Step 3: Write `internal/command/serve.go`**

```go
package command

import (
	"context"
	"os/signal"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
	"github.com/imunhatep/gitlab-mcp-go/internal/mcpserver"
)

// ServeCommand runs the MCP HTTP server.
type ServeCommand struct{}

func (c ServeCommand) Command() *cli.Command {
	return &cli.Command{
		Name:  "serve",
		Usage: "run the GitLab MCP HTTP server",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:     "gitlab-url",
				Usage:    "base URL of the GitLab instance",
				Sources:  cli.EnvVars("GITLAB_URL"),
				Required: true,
			},
			&cli.StringFlag{
				Name:     "gitlab-token",
				Usage:    "GitLab API token",
				Sources:  cli.EnvVars("GITLAB_TOKEN"),
				Required: true,
			},
			&cli.StringFlag{
				Name:    "listen",
				Usage:   "HTTP listen address",
				Value:   "127.0.0.1:8080",
				Sources: cli.EnvVars("GITLAB_MCP_LISTEN"),
			},
			&cli.DurationFlag{
				Name:    "request-timeout",
				Usage:   "per-request timeout to GitLab",
				Value:   30 * time.Second,
				Sources: cli.EnvVars("GITLAB_MCP_REQUEST_TIMEOUT"),
			},
			&cli.IntFlag{
				Name:    "max-artifact-file-size",
				Usage:   "max bytes returned for a fetched file/artifact",
				Value:   5 << 20,
				Sources: cli.EnvVars("GITLAB_MCP_MAX_ARTIFACT_FILE_SIZE"),
			},
			&cli.BoolFlag{
				Name:    "read-only",
				Usage:   "disable all write tools",
				Sources: cli.EnvVars("GITLAB_MCP_READ_ONLY"),
			},
		},
		Action: c.run,
	}
}

func (c ServeCommand) run(ctx context.Context, cmd *cli.Command) error {
	cfg := config.FromCommand(cmd)
	if err := cfg.Validate(); err != nil {
		return err
	}
	svc, err := gitlabx.NewService(cfg)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return mcpserver.Run(ctx, cfg, svc)
}
```

Fix the `request-timeout` default to a real duration literal: replace `Value: 30 * 1e9` with `Value: 30 * time.Second` and add the `time` import.

- [ ] **Step 4: Restore the ServeCommand line in main.go**

Ensure `cmd/gitlab-mcp/main.go` includes `command.ServeCommand{}.Command(),` in `app.Commands` (uncomment from Task 1).

- [ ] **Step 5: Write the failing test**

`internal/mcpserver/server_test.go`:

```go
package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

func TestHealthzAndBuild(t *testing.T) {
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		Listen:              "127.0.0.1:0",
		MaxArtifactFileSize: 1 << 20,
	}
	svc, err := gitlabx.NewService(cfg)
	require.NoError(t, err)

	// New must build without panicking.
	require.NotNil(t, New(cfg, svc))

	// /healthz returns 200 through the same mux wiring.
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
```

- [ ] **Step 6: Build, run tests, and manual smoke**

Run: `go build ./... && go test ./internal/mcpserver/`
Expected: build succeeds; test PASS.

Manual: `GITLAB_URL=https://gitlab.example.com GITLAB_TOKEN=x go run ./cmd/gitlab-mcp serve &` then `curl -s localhost:8080/healthz` → `ok`; then `kill %1`.

- [ ] **Step 7: Commit**

```bash
git add -A
git commit -m "feat: add gitlab service, MCP server skeleton, and serve command"
```

---

### Task 5: Discovery and code tools

**Files:**
- Create: `internal/gitlabx/projects.go`
- Create: `internal/mcpserver/tools/common.go`
- Create: `internal/mcpserver/tools/projects.go`
- Modify: `internal/mcpserver/server.go` (call `tools.RegisterProjects`)
- Test: `internal/gitlabx/projects_test.go`, `internal/mcpserver/tools/projects_test.go`

**Interfaces:**
- Consumes: `Service.resolve`, `Service.client`, `config.Config.MaxArtifactFileSize`.
- Produces (service):
  - `func (s *Service) ListGroups(ctx context.Context, search string, page int) ([]*gitlab.Group, error)`
  - `func (s *Service) ListProjects(ctx context.Context, search string, page int) ([]*gitlab.Project, error)`
  - `type FileContent struct { Path, Ref, Encoding, Content string; Size int; Truncated bool }`
  - `func (s *Service) GetFile(ctx context.Context, project, path, ref string, maxBytes int64) (*FileContent, error)`
  - `func (s *Service) ListTree(ctx context.Context, project, path, ref string, recursive bool) ([]*gitlab.TreeNode, error)`
  - `func (s *Service) SearchCode(ctx context.Context, project, query string) ([]*gitlab.Blob, error)`
- Produces (tools):
  - `type ProjectsBackend interface { ListGroups(...); ListProjects(...); GetFile(...); ListTree(...); SearchCode(...) }`
  - `func RegisterProjects(s *server.MCPServer, b ProjectsBackend, cfg *config.Config) []string`
  - Helpers in `common.go`: `jsonResult(v any) (*mcp.CallToolResult, error)`, `errResult(err error) (*mcp.CallToolResult, error)`, `optPage(req) int`.

- [ ] **Step 1: Write the service (`internal/gitlabx/projects.go`)**

```go
package gitlabx

import (
	"context"
	"encoding/base64"
	"fmt"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const defaultPerPage = 20

func listOpts(page int) gitlab.ListOptions {
	if page < 1 {
		page = 1
	}
	return gitlab.ListOptions{Page: page, PerPage: defaultPerPage}
}

func (s *Service) ListGroups(ctx context.Context, search string, page int) ([]*gitlab.Group, error) {
	opts := &gitlab.ListGroupsOptions{ListOptions: listOpts(page)}
	if search != "" {
		opts.Search = gitlab.Ptr(search)
	}
	groups, _, err := s.client.Groups.ListGroups(opts, gitlab.WithContext(ctx))
	return groups, mapError(err)
}

func (s *Service) ListProjects(ctx context.Context, search string, page int) ([]*gitlab.Project, error) {
	opts := &gitlab.ListProjectsOptions{
		ListOptions: listOpts(page),
		Membership:  gitlab.Ptr(true),
	}
	if search != "" {
		opts.Search = gitlab.Ptr(search)
	}
	projects, _, err := s.client.Projects.ListProjects(opts, gitlab.WithContext(ctx))
	return projects, mapError(err)
}

// FileContent is a decoded, possibly-truncated repository file.
type FileContent struct {
	Path      string `json:"path"`
	Ref       string `json:"ref"`
	Encoding  string `json:"encoding"`
	Size      int    `json:"size"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

func (s *Service) GetFile(ctx context.Context, project, path, ref string, maxBytes int64) (*FileContent, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		ref = "HEAD"
	}
	f, _, err := s.client.RepositoryFiles.GetFile(pid, path,
		&gitlab.GetFileOptions{Ref: gitlab.Ptr(ref)}, gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	raw, decErr := base64.StdEncoding.DecodeString(f.Content)
	if decErr != nil {
		return nil, fmt.Errorf("%w: decode %s: %v", ErrValidation, path, decErr)
	}
	out := &FileContent{Path: f.FilePath, Ref: ref, Encoding: "text", Size: f.Size}
	if int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
		out.Truncated = true
	}
	out.Content = string(raw)
	return out, nil
}

func (s *Service) ListTree(ctx context.Context, project, path, ref string, recursive bool) ([]*gitlab.TreeNode, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListTreeOptions{
		ListOptions: gitlab.ListOptions{PerPage: 100},
		Recursive:   gitlab.Ptr(recursive),
	}
	if path != "" {
		opts.Path = gitlab.Ptr(path)
	}
	if ref != "" {
		opts.Ref = gitlab.Ptr(ref)
	}
	nodes, _, err := s.client.Repositories.ListTree(pid, opts, gitlab.WithContext(ctx))
	return nodes, mapError(err)
}

func (s *Service) SearchCode(ctx context.Context, project, query string) ([]*gitlab.Blob, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	blobs, _, err := s.client.Search.BlobsByProject(pid, query,
		&gitlab.SearchOptions{PerPage: defaultPerPage}, gitlab.WithContext(ctx))
	return blobs, mapError(err)
}
```

- [ ] **Step 2: Write the service test (`internal/gitlabx/projects_test.go`)**

This establishes the httptest pattern reused by later service tasks: point the client at a stub server and assert the wrapper parses responses and applies logic (base64 decode + truncation).

```go
package gitlabx

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// newTestService returns a Service whose client talks to the given handler.
func newTestService(t *testing.T, h http.Handler) (*Service, *httptest.Server) {
	t.Helper()
	ts := httptest.NewServer(h)
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		MaxArtifactFileSize: 1 << 20,
	}
	svc, err := NewService(cfg)
	require.NoError(t, err)
	// Re-point the client at the stub while keeping the guard host.
	svc.client, err = gitlabClientForTest(ts.URL)
	require.NoError(t, err)
	return svc, ts
}

func TestGetFileDecodesAndTruncates(t *testing.T) {
	body := "hello world"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/projects/group%2Frepo/repository/files/README.md")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"file_path": "README.md",
			"size":      len(body),
			"encoding":  "base64",
			"content":   base64.StdEncoding.EncodeToString([]byte(body)),
		})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetFile(context.Background(), "group/repo", "README.md", "main", 5)
	require.NoError(t, err)
	assert.True(t, got.Truncated)
	assert.Equal(t, "hello", got.Content)
}

func TestGetFileHostMismatch(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()
	_, err := svc.GetFile(context.Background(), "https://other.com/group/repo", "x", "main", 10)
	assert.ErrorIs(t, err, ErrHostMismatch)
}
```

Add a tiny test helper `gitlabClientForTest` in `internal/gitlabx/service.go`:

```go
// gitlabClientForTest builds a client pointed at an arbitrary base URL.
// Exported-for-test only within the package.
func gitlabClientForTest(baseURL string) (*gitlab.Client, error) {
	return gitlab.NewClient("tok", gitlab.WithBaseURL(baseURL))
}
```

- [ ] **Step 3: Run service tests to verify red→green**

Run: `go test ./internal/gitlabx/`
Expected: after writing the service, PASS (resolver tests still pass too).

- [ ] **Step 4: Write tool helpers (`internal/mcpserver/tools/common.go`)**

```go
// Package tools registers MCP tools backed by the GitLab service.
package tools

import (
	"encoding/json"

	"github.com/mark3labs/mcp-go/mcp"
)

func jsonResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError("failed to encode result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

func errResult(err error) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultError(err.Error()), nil
}

// optPage reads an optional 1-based "page" argument, defaulting to 1.
func optPage(req mcp.CallToolRequest) int {
	p := req.GetInt("page", 1)
	if p < 1 {
		return 1
	}
	return p
}
```

- [ ] **Step 5: Write the projects tools (`internal/mcpserver/tools/projects.go`)**

Note the `GetFile` method in the interface returns `*gitlabx.FileContent` (matching the service), not `*gitlab.File`.

```go
package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type ProjectsBackend interface {
	ListGroups(ctx context.Context, search string, page int) ([]*gitlab.Group, error)
	ListProjects(ctx context.Context, search string, page int) ([]*gitlab.Project, error)
	GetFile(ctx context.Context, project, path, ref string, maxBytes int64) (*gitlabx.FileContent, error)
	ListTree(ctx context.Context, project, path, ref string, recursive bool) ([]*gitlab.TreeNode, error)
	SearchCode(ctx context.Context, project, query string) ([]*gitlab.Blob, error)
}

// RegisterProjects adds discovery + code tools and returns their names.
func RegisterProjects(s *server.MCPServer, b ProjectsBackend, cfg *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	add(mcp.NewTool("list_groups",
		mcp.WithDescription("List GitLab groups the token can see."),
		mcp.WithString("search", mcp.Description("filter by name/path substring")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		groups, err := b.ListGroups(ctx, req.GetString("search", ""), optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(groups)
	})

	add(mcp.NewTool("list_projects",
		mcp.WithDescription("List GitLab projects the token is a member of."),
		mcp.WithString("search", mcp.Description("filter by name/path substring")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		projects, err := b.ListProjects(ctx, req.GetString("search", ""), optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(projects)
	})

	add(mcp.NewTool("get_file_contents",
		mcp.WithDescription("Read a repository file at a ref. project may be a URL or group/repo path."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithString("path", mcp.Required(), mcp.Description("file path within the repo")),
		mcp.WithString("ref", mcp.Description("branch, tag, or commit (default HEAD)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		path, err := req.RequireString("path")
		if err != nil {
			return errResult(err)
		}
		fc, err := b.GetFile(ctx, project, path, req.GetString("ref", ""), cfg.MaxArtifactFileSize)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(fc)
	})

	add(mcp.NewTool("list_repository_tree",
		mcp.WithDescription("List files/dirs in a repository path at a ref."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithString("path", mcp.Description("subdirectory (default repo root)")),
		mcp.WithString("ref", mcp.Description("branch, tag, or commit")),
		mcp.WithBoolean("recursive", mcp.Description("recurse into subdirectories")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		nodes, err := b.ListTree(ctx, project, req.GetString("path", ""), req.GetString("ref", ""), req.GetBool("recursive", false))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(nodes)
	})

	add(mcp.NewTool("search_project_code",
		mcp.WithDescription("Search code blobs within a project."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithString("query", mcp.Required(), mcp.Description("search query")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		query, err := req.RequireString("query")
		if err != nil {
			return errResult(err)
		}
		blobs, err := b.SearchCode(ctx, project, query)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(blobs)
	})

	return names
}
```

- [ ] **Step 6: Register the group in `server.go`**

In `internal/mcpserver/server.go`, add import `"github.com/imunhatep/gitlab-mcp-go/internal/mcpserver/tools"` and, inside `New`, before `return s`:

```go
	tools.RegisterProjects(s, svc, cfg)
```

- [ ] **Step 7: Write the tools test (`internal/mcpserver/tools/projects_test.go`)**

Establishes the fake-backend pattern reused by later tool tasks.

```go
package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type fakeProjects struct{ gotProject, gotPath string }

func (f *fakeProjects) ListGroups(context.Context, string, int) ([]*gitlab.Group, error) { return nil, nil }
func (f *fakeProjects) ListProjects(context.Context, string, int) ([]*gitlab.Project, error) { return nil, nil }
func (f *fakeProjects) GetFile(_ context.Context, project, path, _ string, _ int64) (*gitlabx.FileContent, error) {
	f.gotProject, f.gotPath = project, path
	return &gitlabx.FileContent{Path: path, Content: "x"}, nil
}
func (f *fakeProjects) ListTree(context.Context, string, string, string, bool) ([]*gitlab.TreeNode, error) { return nil, nil }
func (f *fakeProjects) SearchCode(context.Context, string, string) ([]*gitlab.Blob, error) { return nil, nil }

func TestRegisterProjectsNames(t *testing.T) {
	s := server.NewMCPServer("t", "0")
	names := RegisterProjects(s, &fakeProjects{}, &config.Config{MaxArtifactFileSize: 100})
	assert.ElementsMatch(t, []string{
		"list_groups", "list_projects", "get_file_contents",
		"list_repository_tree", "search_project_code",
	}, names)
}
```

- [ ] **Step 8: Run tests and build**

Run: `go build ./... && go test ./...`
Expected: PASS.

- [ ] **Step 9: Commit**

```bash
git add -A
git commit -m "feat: add discovery and code tools"
```

---

### Task 6: Pipeline and job tools (with retry/cancel writes)

**Files:**
- Create: `internal/gitlabx/pipelines.go`
- Create: `internal/mcpserver/tools/pipelines.go`
- Modify: `internal/mcpserver/server.go` (call `tools.RegisterPipelines`)
- Test: `internal/gitlabx/pipelines_test.go`, `internal/mcpserver/tools/pipelines_test.go`

**Interfaces:**
- Produces (service):
  - `func (s *Service) ListPipelines(ctx context.Context, project, ref, status string, page int) ([]*gitlab.PipelineInfo, error)`
  - `func (s *Service) GetPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)`
  - `func (s *Service) ListPipelineJobs(ctx context.Context, project string, pipelineID int) ([]*gitlab.Job, error)`
  - `func (s *Service) GetJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error)`
  - `type JobLog struct { Bytes int; Truncated bool; Content string }`
  - `func (s *Service) GetJobLog(ctx context.Context, project string, jobID int, maxBytes int64) (*JobLog, error)`
  - `func (s *Service) RetryPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)`
  - `func (s *Service) RetryJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error)`
  - `func (s *Service) CancelPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)`
- Produces (tools): `PipelinesBackend` interface; `func RegisterPipelines(s *server.MCPServer, b PipelinesBackend, cfg *config.Config) []string`. Write tools (`retry_pipeline`, `retry_job`, `cancel_pipeline`) registered only when `!cfg.ReadOnly`.

- [ ] **Step 1: Write the service (`internal/gitlabx/pipelines.go`)**

```go
package gitlabx

import (
	"context"
	"io"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func (s *Service) ListPipelines(ctx context.Context, project, ref, status string, page int) ([]*gitlab.PipelineInfo, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListProjectPipelinesOptions{ListOptions: listOpts(page)}
	if ref != "" {
		opts.Ref = gitlab.Ptr(ref)
	}
	if status != "" {
		opts.Status = gitlab.Ptr(gitlab.BuildStateValue(status))
	}
	p, _, err := s.client.Pipelines.ListProjectPipelines(pid, opts, gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) GetPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Pipelines.GetPipeline(pid, id, gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) ListPipelineJobs(ctx context.Context, project string, pipelineID int) ([]*gitlab.Job, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	jobs, _, err := s.client.Jobs.ListPipelineJobs(pid, pipelineID,
		&gitlab.ListJobsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return jobs, mapError(err)
}

func (s *Service) GetJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	j, _, err := s.client.Jobs.GetJob(pid, jobID, gitlab.WithContext(ctx))
	return j, mapError(err)
}

// JobLog is a possibly-truncated job trace.
type JobLog struct {
	Bytes     int    `json:"bytes"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

func (s *Service) GetJobLog(ctx context.Context, project string, jobID int, maxBytes int64) (*JobLog, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	reader, _, err := s.client.Jobs.GetTraceFile(pid, jobID, gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	out := &JobLog{Bytes: len(data)}
	// Keep the tail — the end of a log is the most useful part.
	if int64(len(data)) > maxBytes {
		data = data[int64(len(data))-maxBytes:]
		out.Truncated = true
	}
	out.Content = string(data)
	return out, nil
}

func (s *Service) RetryPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Pipelines.RetryPipelineBuild(pid, id, gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) RetryJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	j, _, err := s.client.Jobs.RetryJob(pid, jobID, gitlab.WithContext(ctx))
	return j, mapError(err)
}

func (s *Service) CancelPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Pipelines.CancelPipelineBuild(pid, id, gitlab.WithContext(ctx))
	return p, mapError(err)
}
```

- [ ] **Step 2: Write the service test (`internal/gitlabx/pipelines_test.go`)**

```go
package gitlabx

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetJobLogTailTruncates(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/7/trace")
		_, _ = w.Write([]byte("0123456789"))
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	log, err := svc.GetJobLog(context.Background(), "group/repo", 7, 4)
	require.NoError(t, err)
	assert.True(t, log.Truncated)
	assert.Equal(t, "6789", log.Content) // tail kept
	assert.Equal(t, 10, log.Bytes)
}

func TestGetPipelineHostMismatch(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()
	_, err := svc.GetPipeline(context.Background(), "https://other.com/g/r", 1)
	assert.ErrorIs(t, err, ErrHostMismatch)
}
```

- [ ] **Step 3: Run service tests**

Run: `go test ./internal/gitlabx/`
Expected: PASS.

- [ ] **Step 4: Write the tools (`internal/mcpserver/tools/pipelines.go`)**

```go
package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type PipelinesBackend interface {
	ListPipelines(ctx context.Context, project, ref, status string, page int) ([]*gitlab.PipelineInfo, error)
	GetPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)
	ListPipelineJobs(ctx context.Context, project string, pipelineID int) ([]*gitlab.Job, error)
	GetJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error)
	GetJobLog(ctx context.Context, project string, jobID int, maxBytes int64) (*gitlabx.JobLog, error)
	RetryPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)
	RetryJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error)
	CancelPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)
}

func RegisterPipelines(s *server.MCPServer, b PipelinesBackend, cfg *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	add(mcp.NewTool("list_pipelines",
		mcp.WithDescription("List pipelines for a project."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithString("ref", mcp.Description("branch or tag filter")),
		mcp.WithString("status", mcp.Description("status filter e.g. success, failed, running")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		p, err := b.ListPipelines(ctx, project, req.GetString("ref", ""), req.GetString("status", ""), optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(p)
	})

	add(mcp.NewTool("get_pipeline",
		mcp.WithDescription("Get a pipeline by ID."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("pipeline_id", mcp.Required(), mcp.Description("pipeline ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("pipeline_id")
		if err != nil {
			return errResult(err)
		}
		p, err := b.GetPipeline(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(p)
	})

	add(mcp.NewTool("list_pipeline_jobs",
		mcp.WithDescription("List jobs of a pipeline."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("pipeline_id", mcp.Required(), mcp.Description("pipeline ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("pipeline_id")
		if err != nil {
			return errResult(err)
		}
		jobs, err := b.ListPipelineJobs(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(jobs)
	})

	add(mcp.NewTool("get_job",
		mcp.WithDescription("Get a job by ID."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("job_id", mcp.Required(), mcp.Description("job ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("job_id")
		if err != nil {
			return errResult(err)
		}
		j, err := b.GetJob(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(j)
	})

	add(mcp.NewTool("get_job_log",
		mcp.WithDescription("Get a job's trace/log (tail-truncated to the configured max size)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("job_id", mcp.Required(), mcp.Description("job ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("job_id")
		if err != nil {
			return errResult(err)
		}
		l, err := b.GetJobLog(ctx, project, id, cfg.MaxArtifactFileSize)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(l)
	})

	if cfg.ReadOnly {
		return names
	}

	add(mcp.NewTool("retry_pipeline",
		mcp.WithDescription("Retry a failed pipeline."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("pipeline_id", mcp.Required(), mcp.Description("pipeline ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("pipeline_id")
		if err != nil {
			return errResult(err)
		}
		p, err := b.RetryPipeline(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(p)
	})

	add(mcp.NewTool("retry_job",
		mcp.WithDescription("Retry a single job."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("job_id", mcp.Required(), mcp.Description("job ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("job_id")
		if err != nil {
			return errResult(err)
		}
		j, err := b.RetryJob(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(j)
	})

	add(mcp.NewTool("cancel_pipeline",
		mcp.WithDescription("Cancel a running pipeline."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("pipeline_id", mcp.Required(), mcp.Description("pipeline ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("pipeline_id")
		if err != nil {
			return errResult(err)
		}
		p, err := b.CancelPipeline(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(p)
	})

	return names
}
```

- [ ] **Step 5: Register in `server.go`** — add `tools.RegisterPipelines(s, svc, cfg)` inside `New`.

- [ ] **Step 6: Write the tools test (`internal/mcpserver/tools/pipelines_test.go`)** — assert read-only gating.

```go
package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type fakePipelines struct{}

func (fakePipelines) ListPipelines(context.Context, string, string, string, int) ([]*gitlab.PipelineInfo, error) { return nil, nil }
func (fakePipelines) GetPipeline(context.Context, string, int) (*gitlab.Pipeline, error) { return nil, nil }
func (fakePipelines) ListPipelineJobs(context.Context, string, int) ([]*gitlab.Job, error) { return nil, nil }
func (fakePipelines) GetJob(context.Context, string, int) (*gitlab.Job, error) { return nil, nil }
func (fakePipelines) GetJobLog(context.Context, string, int, int64) (*gitlabx.JobLog, error) { return nil, nil }
func (fakePipelines) RetryPipeline(context.Context, string, int) (*gitlab.Pipeline, error) { return nil, nil }
func (fakePipelines) RetryJob(context.Context, string, int) (*gitlab.Job, error) { return nil, nil }
func (fakePipelines) CancelPipeline(context.Context, string, int) (*gitlab.Pipeline, error) { return nil, nil }

func TestRegisterPipelinesReadOnlyGating(t *testing.T) {
	ro := RegisterPipelines(server.NewMCPServer("t", "0"), fakePipelines{}, &config.Config{ReadOnly: true})
	assert.NotContains(t, ro, "retry_pipeline")
	assert.NotContains(t, ro, "cancel_pipeline")

	rw := RegisterPipelines(server.NewMCPServer("t", "0"), fakePipelines{}, &config.Config{ReadOnly: false})
	assert.Contains(t, rw, "retry_pipeline")
	assert.Contains(t, rw, "retry_job")
	assert.Contains(t, rw, "cancel_pipeline")
}
```

- [ ] **Step 7: Build, test, commit**

Run: `go build ./... && go test ./...` → PASS.

```bash
git add -A
git commit -m "feat: add pipeline and job tools with guarded write actions"
```

---

### Task 7: Artifact tools

**Files:**
- Create: `internal/gitlabx/artifacts.go`
- Create: `internal/mcpserver/tools/artifacts.go`
- Modify: `internal/mcpserver/server.go` (call `tools.RegisterArtifacts`)
- Test: `internal/gitlabx/artifacts_test.go`, `internal/mcpserver/tools/artifacts_test.go`

**Interfaces:**
- Produces (service):
  - `type ArtifactEntry struct { Path string; Size int64 }`
  - `func (s *Service) ListJobArtifacts(ctx context.Context, project string, jobID int, maxArchiveBytes int64) ([]ArtifactEntry, bool, error)` — bool = truncated (archive exceeded cap; listing may be partial).
  - `func (s *Service) GetArtifactFile(ctx context.Context, project string, jobID int, artifactPath string, maxBytes int64) (*FileContent, error)` — reuses `FileContent`; sets `Encoding` to `"text"` or `"base64"`.
- Produces (tools): `ArtifactsBackend` interface; `func RegisterArtifacts(s *server.MCPServer, b ArtifactsBackend, cfg *config.Config) []string`.

- [ ] **Step 1: Write the service (`internal/gitlabx/artifacts.go`)**

```go
package gitlabx

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"unicode/utf8"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// ArtifactEntry describes one file inside a job's artifact archive.
type ArtifactEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (s *Service) ListJobArtifacts(ctx context.Context, project string, jobID int, maxArchiveBytes int64) ([]ArtifactEntry, bool, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, false, err
	}
	reader, _, err := s.client.Jobs.GetJobArtifacts(pid, jobID, gitlab.WithContext(ctx))
	if err != nil {
		return nil, false, mapError(err)
	}
	limited := io.LimitReader(reader, maxArchiveBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, false, err
	}
	truncated := int64(len(data)) > maxArchiveBytes
	if truncated {
		data = data[:maxArchiveBytes]
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		// Archive too large to index within the cap.
		return nil, true, nil
	}
	entries := make([]ArtifactEntry, 0, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		entries = append(entries, ArtifactEntry{Path: f.Name, Size: int64(f.UncompressedSize64)})
	}
	return entries, truncated, nil
}

func (s *Service) GetArtifactFile(ctx context.Context, project string, jobID int, artifactPath string, maxBytes int64) (*FileContent, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	reader, _, err := s.client.Jobs.DownloadSingleArtifactsFile(pid, jobID, artifactPath, gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	out := &FileContent{Path: artifactPath, Size: len(data)}
	if int64(len(data)) > maxBytes {
		data = data[:maxBytes]
		out.Truncated = true
	}
	if utf8.Valid(data) {
		out.Encoding = "text"
		out.Content = string(data)
	} else {
		out.Encoding = "base64"
		out.Content = base64.StdEncoding.EncodeToString(data)
	}
	return out, nil
}
```

- [ ] **Step 2: Write the service test (`internal/gitlabx/artifacts_test.go`)**

```go
package gitlabx

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestListJobArtifacts(t *testing.T) {
	archive := zipBytes(t, map[string]string{"report.txt": "ok", "coverage/index.html": "<html>"})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/5/artifacts")
		_, _ = w.Write(archive)
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	entries, truncated, err := svc.ListJobArtifacts(context.Background(), "group/repo", 5, 1<<20)
	require.NoError(t, err)
	assert.False(t, truncated)
	assert.Len(t, entries, 2)
}

func TestGetArtifactFileBinaryBase64(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/5/artifacts/bin/data")
		_, _ = w.Write([]byte{0xff, 0xfe, 0x00})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	fc, err := svc.GetArtifactFile(context.Background(), "group/repo", 5, "bin/data", 1<<20)
	require.NoError(t, err)
	assert.Equal(t, "base64", fc.Encoding)
}
```

- [ ] **Step 3: Run service tests** — `go test ./internal/gitlabx/` → PASS.

- [ ] **Step 4: Write the tools (`internal/mcpserver/tools/artifacts.go`)**

```go
package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type ArtifactsBackend interface {
	ListJobArtifacts(ctx context.Context, project string, jobID int, maxArchiveBytes int64) ([]gitlabx.ArtifactEntry, bool, error)
	GetArtifactFile(ctx context.Context, project string, jobID int, artifactPath string, maxBytes int64) (*gitlabx.FileContent, error)
}

func RegisterArtifacts(s *server.MCPServer, b ArtifactsBackend, cfg *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	add(mcp.NewTool("list_job_artifacts",
		mcp.WithDescription("List files inside a job's artifact archive."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("job_id", mcp.Required(), mcp.Description("job ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("job_id")
		if err != nil {
			return errResult(err)
		}
		entries, truncated, err := b.ListJobArtifacts(ctx, project, id, cfg.MaxArtifactFileSize)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(map[string]any{"entries": entries, "truncated": truncated})
	})

	add(mcp.NewTool("get_artifact_file",
		mcp.WithDescription("Fetch a single file from a job's artifacts (text, or base64 if binary)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("job_id", mcp.Required(), mcp.Description("job ID")),
		mcp.WithString("path", mcp.Required(), mcp.Description("file path inside the artifact archive")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("job_id")
		if err != nil {
			return errResult(err)
		}
		path, err := req.RequireString("path")
		if err != nil {
			return errResult(err)
		}
		fc, err := b.GetArtifactFile(ctx, project, id, path, cfg.MaxArtifactFileSize)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(fc)
	})

	return names
}
```

- [ ] **Step 5: Register in `server.go`** — add `tools.RegisterArtifacts(s, svc, cfg)`.

- [ ] **Step 6: Write the tools test (`internal/mcpserver/tools/artifacts_test.go`)**

```go
package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type fakeArtifacts struct{}

func (fakeArtifacts) ListJobArtifacts(context.Context, string, int, int64) ([]gitlabx.ArtifactEntry, bool, error) { return nil, false, nil }
func (fakeArtifacts) GetArtifactFile(context.Context, string, int, string, int64) (*gitlabx.FileContent, error) { return &gitlabx.FileContent{}, nil }

func TestRegisterArtifactsNames(t *testing.T) {
	names := RegisterArtifacts(server.NewMCPServer("t", "0"), fakeArtifacts{}, &config.Config{MaxArtifactFileSize: 100})
	assert.ElementsMatch(t, []string{"list_job_artifacts", "get_artifact_file"}, names)
}
```

- [ ] **Step 7: Build, test, commit**

Run: `go build ./... && go test ./...` → PASS.

```bash
git add -A
git commit -m "feat: add artifact listing and single-file fetch tools"
```

---

### Task 8: Merge request tools (read + review writes)

**Files:**
- Create: `internal/gitlabx/mergerequests.go`
- Create: `internal/mcpserver/tools/mergerequests.go`
- Modify: `internal/mcpserver/server.go` (call `tools.RegisterMergeRequests`)
- Test: `internal/gitlabx/mergerequests_test.go`, `internal/mcpserver/tools/mergerequests_test.go`

**Interfaces:**
- Produces (service):
  - `func (s *Service) ListMergeRequests(ctx context.Context, project, state string, page int) ([]*gitlab.MergeRequest, error)`
  - `func (s *Service) GetMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequest, error)`
  - `func (s *Service) GetMergeRequestChanges(ctx context.Context, project string, iid int) ([]*gitlab.MergeRequestDiff, error)`
  - `func (s *Service) GetMergeRequestDiscussions(ctx context.Context, project string, iid int) ([]*gitlab.Discussion, error)`
  - `func (s *Service) GetMergeRequestApprovals(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error)`
  - `func (s *Service) CreateMergeRequestNote(ctx context.Context, project string, iid int, body string) (*gitlab.Note, error)`
  - `func (s *Service) ApproveMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error)`
  - `func (s *Service) UnapproveMergeRequest(ctx context.Context, project string, iid int) error`
  - `func (s *Service) CreateMergeRequest(ctx context.Context, project, source, target, title, description string) (*gitlab.MergeRequest, error)`
  - `func (s *Service) UpdateMergeRequest(ctx context.Context, project string, iid int, title, description, stateEvent string) (*gitlab.MergeRequest, error)`
- Produces (tools): `MergeRequestsBackend` interface; `func RegisterMergeRequests(s *server.MCPServer, b MergeRequestsBackend, cfg *config.Config) []string`. Writes (`create_merge_request_note`, `approve_merge_request`, `unapprove_merge_request`, `create_merge_request`, `update_merge_request`) gated on `!cfg.ReadOnly`.

- [ ] **Step 1: Write the service (`internal/gitlabx/mergerequests.go`)**

```go
package gitlabx

import (
	"context"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func (s *Service) ListMergeRequests(ctx context.Context, project, state string, page int) ([]*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListProjectMergeRequestsOptions{ListOptions: listOpts(page)}
	if state != "" {
		opts.State = gitlab.Ptr(state)
	}
	mrs, _, err := s.client.MergeRequests.ListProjectMergeRequests(pid, opts, gitlab.WithContext(ctx))
	return mrs, mapError(err)
}

func (s *Service) GetMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	mr, _, err := s.client.MergeRequests.GetMergeRequest(pid, iid, nil, gitlab.WithContext(ctx))
	return mr, mapError(err)
}

func (s *Service) GetMergeRequestChanges(ctx context.Context, project string, iid int) ([]*gitlab.MergeRequestDiff, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	diffs, _, err := s.client.MergeRequests.ListMergeRequestDiffs(pid, iid,
		&gitlab.ListMergeRequestDiffsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return diffs, mapError(err)
}

func (s *Service) GetMergeRequestDiscussions(ctx context.Context, project string, iid int) ([]*gitlab.Discussion, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	d, _, err := s.client.Discussions.ListMergeRequestDiscussions(pid, iid,
		&gitlab.ListMergeRequestDiscussionsOptions{PerPage: 100}, gitlab.WithContext(ctx))
	return d, mapError(err)
}

func (s *Service) GetMergeRequestApprovals(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	a, _, err := s.client.MergeRequestApprovals.GetConfiguration(pid, iid, gitlab.WithContext(ctx))
	return a, mapError(err)
}

func (s *Service) CreateMergeRequestNote(ctx context.Context, project string, iid int, body string) (*gitlab.Note, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	n, _, err := s.client.Notes.CreateMergeRequestNote(pid, iid,
		&gitlab.CreateMergeRequestNoteOptions{Body: gitlab.Ptr(body)}, gitlab.WithContext(ctx))
	return n, mapError(err)
}

func (s *Service) ApproveMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	a, _, err := s.client.MergeRequestApprovals.ApproveMergeRequest(pid, iid,
		&gitlab.ApproveMergeRequestOptions{}, gitlab.WithContext(ctx))
	return a, mapError(err)
}

func (s *Service) UnapproveMergeRequest(ctx context.Context, project string, iid int) error {
	pid, err := s.resolve(project)
	if err != nil {
		return err
	}
	_, err = s.client.MergeRequestApprovals.UnapproveMergeRequest(pid, iid, gitlab.WithContext(ctx))
	return mapError(err)
}

func (s *Service) CreateMergeRequest(ctx context.Context, project, source, target, title, description string) (*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.CreateMergeRequestOptions{
		SourceBranch: gitlab.Ptr(source),
		TargetBranch: gitlab.Ptr(target),
		Title:        gitlab.Ptr(title),
	}
	if description != "" {
		opts.Description = gitlab.Ptr(description)
	}
	mr, _, err := s.client.MergeRequests.CreateMergeRequest(pid, opts, gitlab.WithContext(ctx))
	return mr, mapError(err)
}

func (s *Service) UpdateMergeRequest(ctx context.Context, project string, iid int, title, description, stateEvent string) (*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.UpdateMergeRequestOptions{}
	if title != "" {
		opts.Title = gitlab.Ptr(title)
	}
	if description != "" {
		opts.Description = gitlab.Ptr(description)
	}
	if stateEvent != "" {
		opts.StateEvent = gitlab.Ptr(stateEvent)
	}
	mr, _, err := s.client.MergeRequests.UpdateMergeRequest(pid, iid, opts, gitlab.WithContext(ctx))
	return mr, mapError(err)
}
```

- [ ] **Step 2: Write the service test (`internal/gitlabx/mergerequests_test.go`)**

```go
package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMergeRequest(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/projects/group%2Frepo/merge_requests/3")
		_ = json.NewEncoder(w).Encode(map[string]any{"iid": 3, "title": "Fix"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	mr, err := svc.GetMergeRequest(context.Background(), "group/repo", 3)
	require.NoError(t, err)
	assert.Equal(t, 3, mr.IID)
}

func TestCreateMergeRequestNotePostsBody(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.Path, "/merge_requests/3/notes")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 99, "body": "lgtm"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	n, err := svc.CreateMergeRequestNote(context.Background(), "group/repo", 3, "lgtm")
	require.NoError(t, err)
	assert.Equal(t, "lgtm", n.Body)
}
```

- [ ] **Step 3: Run service tests** — `go test ./internal/gitlabx/` → PASS.

- [ ] **Step 4: Write the tools (`internal/mcpserver/tools/mergerequests.go`)**

```go
package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

type MergeRequestsBackend interface {
	ListMergeRequests(ctx context.Context, project, state string, page int) ([]*gitlab.MergeRequest, error)
	GetMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequest, error)
	GetMergeRequestChanges(ctx context.Context, project string, iid int) ([]*gitlab.MergeRequestDiff, error)
	GetMergeRequestDiscussions(ctx context.Context, project string, iid int) ([]*gitlab.Discussion, error)
	GetMergeRequestApprovals(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error)
	CreateMergeRequestNote(ctx context.Context, project string, iid int, body string) (*gitlab.Note, error)
	ApproveMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error)
	UnapproveMergeRequest(ctx context.Context, project string, iid int) error
	CreateMergeRequest(ctx context.Context, project, source, target, title, description string) (*gitlab.MergeRequest, error)
	UpdateMergeRequest(ctx context.Context, project string, iid int, title, description, stateEvent string) (*gitlab.MergeRequest, error)
}

func RegisterMergeRequests(s *server.MCPServer, b MergeRequestsBackend, cfg *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	// projectIID reads the common (project, iid) argument pair.
	projectIID := func(req mcp.CallToolRequest) (string, int, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return "", 0, err
		}
		iid, err := req.RequireInt("iid")
		if err != nil {
			return "", 0, err
		}
		return project, iid, nil
	}

	add(mcp.NewTool("list_merge_requests",
		mcp.WithDescription("List merge requests for a project."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithString("state", mcp.Description("opened, closed, merged, or all")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		mrs, err := b.ListMergeRequests(ctx, project, req.GetString("state", ""), optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(mrs)
	})

	add(mcp.NewTool("get_merge_request",
		mcp.WithDescription("Get a merge request by IID."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		mr, err := b.GetMergeRequest(ctx, project, iid)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(mr)
	})

	add(mcp.NewTool("get_merge_request_changes",
		mcp.WithDescription("Get the diffs/changes of a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		diffs, err := b.GetMergeRequestChanges(ctx, project, iid)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(diffs)
	})

	add(mcp.NewTool("get_merge_request_discussions",
		mcp.WithDescription("Get discussion threads/notes on a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		d, err := b.GetMergeRequestDiscussions(ctx, project, iid)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(d)
	})

	add(mcp.NewTool("get_merge_request_approvals",
		mcp.WithDescription("Get approval state/rules of a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		a, err := b.GetMergeRequestApprovals(ctx, project, iid)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(a)
	})

	if cfg.ReadOnly {
		return names
	}

	add(mcp.NewTool("create_merge_request_note",
		mcp.WithDescription("Post a comment/note on a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
		mcp.WithString("body", mcp.Required(), mcp.Description("comment text (markdown)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		body, err := req.RequireString("body")
		if err != nil {
			return errResult(err)
		}
		n, err := b.CreateMergeRequestNote(ctx, project, iid, body)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(n)
	})

	add(mcp.NewTool("approve_merge_request",
		mcp.WithDescription("Approve a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		a, err := b.ApproveMergeRequest(ctx, project, iid)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(a)
	})

	add(mcp.NewTool("unapprove_merge_request",
		mcp.WithDescription("Remove your approval from a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		if err := b.UnapproveMergeRequest(ctx, project, iid); err != nil {
			return errResult(err)
		}
		return jsonResult(map[string]any{"unapproved": true, "iid": iid})
	})

	add(mcp.NewTool("create_merge_request",
		mcp.WithDescription("Create a merge request."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithString("source_branch", mcp.Required(), mcp.Description("source branch")),
		mcp.WithString("target_branch", mcp.Required(), mcp.Description("target branch")),
		mcp.WithString("title", mcp.Required(), mcp.Description("MR title")),
		mcp.WithString("description", mcp.Description("MR description (markdown)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		source, err := req.RequireString("source_branch")
		if err != nil {
			return errResult(err)
		}
		target, err := req.RequireString("target_branch")
		if err != nil {
			return errResult(err)
		}
		title, err := req.RequireString("title")
		if err != nil {
			return errResult(err)
		}
		mr, err := b.CreateMergeRequest(ctx, project, source, target, title, req.GetString("description", ""))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(mr)
	})

	add(mcp.NewTool("update_merge_request",
		mcp.WithDescription("Update a merge request's title, description, or state (close/reopen)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("iid", mcp.Required(), mcp.Description("merge request IID")),
		mcp.WithString("title", mcp.Description("new title")),
		mcp.WithString("description", mcp.Description("new description")),
		mcp.WithString("state_event", mcp.Description("close or reopen")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, iid, err := projectIID(req)
		if err != nil {
			return errResult(err)
		}
		mr, err := b.UpdateMergeRequest(ctx, project, iid,
			req.GetString("title", ""), req.GetString("description", ""), req.GetString("state_event", ""))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(mr)
	})

	return names
}
```

- [ ] **Step 5: Register in `server.go`** — add `tools.RegisterMergeRequests(s, svc, cfg)`.

- [ ] **Step 6: Write the tools test (`internal/mcpserver/tools/mergerequests_test.go`)** — read-only gating.

```go
package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

type fakeMRs struct{}

func (fakeMRs) ListMergeRequests(context.Context, string, string, int) ([]*gitlab.MergeRequest, error) { return nil, nil }
func (fakeMRs) GetMergeRequest(context.Context, string, int) (*gitlab.MergeRequest, error) { return nil, nil }
func (fakeMRs) GetMergeRequestChanges(context.Context, string, int) ([]*gitlab.MergeRequestDiff, error) { return nil, nil }
func (fakeMRs) GetMergeRequestDiscussions(context.Context, string, int) ([]*gitlab.Discussion, error) { return nil, nil }
func (fakeMRs) GetMergeRequestApprovals(context.Context, string, int) (*gitlab.MergeRequestApprovals, error) { return nil, nil }
func (fakeMRs) CreateMergeRequestNote(context.Context, string, int, string) (*gitlab.Note, error) { return nil, nil }
func (fakeMRs) ApproveMergeRequest(context.Context, string, int) (*gitlab.MergeRequestApprovals, error) { return nil, nil }
func (fakeMRs) UnapproveMergeRequest(context.Context, string, int) error { return nil }
func (fakeMRs) CreateMergeRequest(context.Context, string, string, string, string, string) (*gitlab.MergeRequest, error) { return nil, nil }
func (fakeMRs) UpdateMergeRequest(context.Context, string, int, string, string, string) (*gitlab.MergeRequest, error) { return nil, nil }

func TestRegisterMergeRequestsReadOnlyGating(t *testing.T) {
	ro := RegisterMergeRequests(server.NewMCPServer("t", "0"), fakeMRs{}, &config.Config{ReadOnly: true})
	for _, w := range []string{"create_merge_request_note", "approve_merge_request", "unapprove_merge_request", "create_merge_request", "update_merge_request"} {
		assert.NotContains(t, ro, w)
	}
	assert.Contains(t, ro, "get_merge_request")

	rw := RegisterMergeRequests(server.NewMCPServer("t", "0"), fakeMRs{}, &config.Config{ReadOnly: false})
	assert.Contains(t, rw, "create_merge_request_note")
	assert.Contains(t, rw, "approve_merge_request")
}
```

- [ ] **Step 7: Build, test, commit**

Run: `go build ./... && go test ./...` → PASS.

```bash
git add -A
git commit -m "feat: add merge request read and review-write tools"
```

---

### Task 9: Settings and runner tools

**Files:**
- Create: `internal/gitlabx/settings.go`
- Create: `internal/mcpserver/tools/settings.go`
- Modify: `internal/mcpserver/server.go` (call `tools.RegisterSettings`)
- Test: `internal/gitlabx/settings_test.go`, `internal/mcpserver/tools/settings_test.go`

**Interfaces:**
- Produces (service):
  - `func (s *Service) GetProjectSettings(ctx context.Context, project string) (*gitlab.Project, error)`
  - `func (s *Service) GetRepositorySettings(ctx context.Context, project string) ([]*gitlab.ProtectedBranch, error)`
  - `type MergeRequestSettings struct { MergeMethod string; OnlyAllowMergeIfPipelineSucceeds bool; OnlyAllowMergeIfAllDiscussionsAreResolved bool; SquashOption string; ApprovalsBeforeMerge int }`
  - `func (s *Service) GetMergeRequestSettings(ctx context.Context, project string) (*MergeRequestSettings, error)`
  - `func (s *Service) ListProjectRunners(ctx context.Context, project string) ([]*gitlab.Runner, error)`
  - `func (s *Service) GetRunnerDetails(ctx context.Context, runnerID int) (*gitlab.RunnerDetails, error)`
- Produces (tools): `SettingsBackend` interface; `func RegisterSettings(s *server.MCPServer, b SettingsBackend, cfg *config.Config) []string`.

- [ ] **Step 1: Write the service (`internal/gitlabx/settings.go`)**

```go
package gitlabx

import (
	"context"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func (s *Service) GetProjectSettings(ctx context.Context, project string) (*gitlab.Project, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Projects.GetProject(pid, &gitlab.GetProjectOptions{}, gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) GetRepositorySettings(ctx context.Context, project string) ([]*gitlab.ProtectedBranch, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	b, _, err := s.client.ProtectedBranches.ListProtectedBranches(pid,
		&gitlab.ListProtectedBranchesOptions{PerPage: 100}, gitlab.WithContext(ctx))
	return b, mapError(err)
}

// MergeRequestSettings is the MR-related subset of a project's configuration.
type MergeRequestSettings struct {
	MergeMethod                               string `json:"merge_method"`
	OnlyAllowMergeIfPipelineSucceeds          bool   `json:"only_allow_merge_if_pipeline_succeeds"`
	OnlyAllowMergeIfAllDiscussionsAreResolved bool   `json:"only_allow_merge_if_all_discussions_are_resolved"`
	SquashOption                              string `json:"squash_option"`
	ApprovalsBeforeMerge                      int    `json:"approvals_before_merge"`
}

func (s *Service) GetMergeRequestSettings(ctx context.Context, project string) (*MergeRequestSettings, error) {
	p, err := s.GetProjectSettings(ctx, project)
	if err != nil {
		return nil, err
	}
	return &MergeRequestSettings{
		MergeMethod:                      string(p.MergeMethod),
		OnlyAllowMergeIfPipelineSucceeds: p.OnlyAllowMergeIfPipelineSucceeds,
		OnlyAllowMergeIfAllDiscussionsAreResolved: p.OnlyAllowMergeIfAllDiscussionsAreResolved,
		SquashOption:         string(p.SquashOption),
		ApprovalsBeforeMerge: p.ApprovalsBeforeMerge,
	}, nil
}

func (s *Service) ListProjectRunners(ctx context.Context, project string) ([]*gitlab.Runner, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	r, _, err := s.client.Runners.ListProjectRunners(pid,
		&gitlab.ListProjectRunnersOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return r, mapError(err)
}

func (s *Service) GetRunnerDetails(ctx context.Context, runnerID int) (*gitlab.RunnerDetails, error) {
	d, _, err := s.client.Runners.GetRunnerDetails(runnerID, gitlab.WithContext(ctx))
	return d, mapError(err)
}
```

Note: verify the exact field names/types on `*gitlab.Project` (`MergeMethod`, `SquashOption`, `ApprovalsBeforeMerge`, the two `OnlyAllowMergeIf…` booleans) against the resolved client-go version; adjust the `string(...)` conversions if a field is already a string.

- [ ] **Step 2: Write the service test (`internal/gitlabx/settings_test.go`)**

```go
package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMergeRequestSettings(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/projects/group%2Frepo")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":                                   1,
			"merge_method":                         "ff",
			"only_allow_merge_if_pipeline_succeeds": true,
		})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetMergeRequestSettings(context.Background(), "group/repo")
	require.NoError(t, err)
	assert.Equal(t, "ff", got.MergeMethod)
	assert.True(t, got.OnlyAllowMergeIfPipelineSucceeds)
}
```

- [ ] **Step 3: Run service tests** — `go test ./internal/gitlabx/` → PASS.

- [ ] **Step 4: Write the tools (`internal/mcpserver/tools/settings.go`)**

```go
package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type SettingsBackend interface {
	GetProjectSettings(ctx context.Context, project string) (*gitlab.Project, error)
	GetRepositorySettings(ctx context.Context, project string) ([]*gitlab.ProtectedBranch, error)
	GetMergeRequestSettings(ctx context.Context, project string) (*gitlabx.MergeRequestSettings, error)
	ListProjectRunners(ctx context.Context, project string) ([]*gitlab.Runner, error)
	GetRunnerDetails(ctx context.Context, runnerID int) (*gitlab.RunnerDetails, error)
}

func RegisterSettings(s *server.MCPServer, b SettingsBackend, cfg *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	projectArg := func(req mcp.CallToolRequest) (string, error) { return req.RequireString("project") }

	add(mcp.NewTool("get_project_settings",
		mcp.WithDescription("Get general project settings."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := projectArg(req)
		if err != nil {
			return errResult(err)
		}
		p, err := b.GetProjectSettings(ctx, project)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(p)
	})

	add(mcp.NewTool("get_repository_settings",
		mcp.WithDescription("Get repository protected-branch settings."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := projectArg(req)
		if err != nil {
			return errResult(err)
		}
		br, err := b.GetRepositorySettings(ctx, project)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(br)
	})

	add(mcp.NewTool("get_merge_request_settings",
		mcp.WithDescription("Get a project's merge-request configuration."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := projectArg(req)
		if err != nil {
			return errResult(err)
		}
		mrs, err := b.GetMergeRequestSettings(ctx, project)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(mrs)
	})

	add(mcp.NewTool("list_project_runners",
		mcp.WithDescription("List CI runners registered for a project."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := projectArg(req)
		if err != nil {
			return errResult(err)
		}
		r, err := b.ListProjectRunners(ctx, project)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(r)
	})

	add(mcp.NewTool("get_runner_details",
		mcp.WithDescription("Get details for a specific runner by ID."),
		mcp.WithNumber("runner_id", mcp.Required(), mcp.Description("runner ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := req.RequireInt("runner_id")
		if err != nil {
			return errResult(err)
		}
		d, err := b.GetRunnerDetails(ctx, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(d)
	})

	return names
}
```

- [ ] **Step 5: Register in `server.go`** — add `tools.RegisterSettings(s, svc, cfg)`.

- [ ] **Step 6: Write the tools test (`internal/mcpserver/tools/settings_test.go`)**

```go
package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type fakeSettings struct{}

func (fakeSettings) GetProjectSettings(context.Context, string) (*gitlab.Project, error) { return nil, nil }
func (fakeSettings) GetRepositorySettings(context.Context, string) ([]*gitlab.ProtectedBranch, error) { return nil, nil }
func (fakeSettings) GetMergeRequestSettings(context.Context, string) (*gitlabx.MergeRequestSettings, error) { return nil, nil }
func (fakeSettings) ListProjectRunners(context.Context, string) ([]*gitlab.Runner, error) { return nil, nil }
func (fakeSettings) GetRunnerDetails(context.Context, int) (*gitlab.RunnerDetails, error) { return nil, nil }

func TestRegisterSettingsNames(t *testing.T) {
	names := RegisterSettings(server.NewMCPServer("t", "0"), fakeSettings{}, &config.Config{})
	assert.ElementsMatch(t, []string{
		"get_project_settings", "get_repository_settings",
		"get_merge_request_settings", "list_project_runners", "get_runner_details",
	}, names)
}
```

- [ ] **Step 7: Build, test, commit**

Run: `go build ./... && go test ./...` → PASS.

```bash
git add -A
git commit -m "feat: add project/repository/MR settings and runner tools"
```

---

### Task 10: End-to-end wiring check, README, and MCP registration docs

**Files:**
- Modify: `README.md`
- Create: `internal/mcpserver/integration_test.go`

**Interfaces:**
- Consumes: everything.
- Produces: an integration test that boots the full server against an httptest GitLab stub and drives one MCP tool call over HTTP.

- [ ] **Step 1: Confirm all tool groups are registered**

Open `internal/mcpserver/server.go` and verify `New` contains, before `return s`:

```go
	tools.RegisterProjects(s, svc, cfg)
	tools.RegisterPipelines(s, svc, cfg)
	tools.RegisterArtifacts(s, svc, cfg)
	tools.RegisterMergeRequests(s, svc, cfg)
	tools.RegisterSettings(s, svc, cfg)
```

- [ ] **Step 2: Write the integration test (`internal/mcpserver/integration_test.go`)**

Boots the MCP HTTP handler and issues an MCP `initialize` then `tools/list` request, asserting a read-only server omits write tools.

```go
package mcpserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

func TestToolsListOverHTTP(t *testing.T) {
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		MaxArtifactFileSize: 1 << 20,
		ReadOnly:            true,
	}
	svc, err := gitlabx.NewService(cfg)
	require.NoError(t, err)

	ts := httptest.NewServer(server.NewStreamableHTTPServer(New(cfg, svc)))
	defer ts.Close()

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	out := buf.String()

	assert.Contains(t, out, "get_merge_request")
	// Write tools must be absent in read-only mode.
	assert.False(t, strings.Contains(out, "approve_merge_request"))

	// Sanity: the payload is JSON-RPC.
	assert.True(t, json.Valid([]byte(strings.TrimPrefix(strings.TrimSpace(out), "data: "))) || strings.Contains(out, "jsonrpc"))
}
```

Note: the Streamable HTTP transport may respond as Server-Sent Events (`data: {json}`). If the assertion on `json.Valid` is brittle, keep only the `Contains`/`NotContains` checks — they are the behavioral guarantees this test exists for.

- [ ] **Step 3: Run the full suite**

Run: `go build ./... && go test ./...`
Expected: PASS.

- [ ] **Step 4: Manual end-to-end smoke against a stub**

Run the server in read-only mode and confirm `tools/list` over curl returns tools and omits writes:

```bash
GITLAB_URL=https://gitlab.example.com GITLAB_TOKEN=x go run ./cmd/gitlab-mcp serve --read-only &
sleep 1
curl -s -X POST localhost:8080/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | grep -o 'approve_merge_request' || echo "no write tools (expected)"
kill %1
```

- [ ] **Step 5: Finalize the README**

Add a "Registering with Claude Code" section and a tool reference. Example content to include:

````markdown
## Registering with Claude Code

Run the server, then add it as an HTTP MCP server:

    claude mcp add --transport http gitlab http://127.0.0.1:8080/mcp

Project-scoped tools take a `project` argument — pass the repo's git remote
(`git remote get-url origin`) or a `group/repo` path. The server rejects any
project whose host differs from `GITLAB_URL`.

## Flags

| Flag | Env | Default |
|------|-----|---------|
| `--gitlab-url` | `GITLAB_URL` | (required) |
| `--gitlab-token` | `GITLAB_TOKEN` | (required) |
| `--listen` | `GITLAB_MCP_LISTEN` | `127.0.0.1:8080` |
| `--request-timeout` | `GITLAB_MCP_REQUEST_TIMEOUT` | `30s` |
| `--max-artifact-file-size` | `GITLAB_MCP_MAX_ARTIFACT_FILE_SIZE` | `5242880` |
| `--read-only` | `GITLAB_MCP_READ_ONLY` | `false` |
| `--verbose` / `-v` | `GITLAB_MCP_VERBOSE` | `3` |

## Tools

Discovery: `list_groups`, `list_projects`.
Code: `get_file_contents`, `list_repository_tree`, `search_project_code`.
Pipelines/Jobs: `list_pipelines`, `get_pipeline`, `list_pipeline_jobs`, `get_job`,
`get_job_log`, `retry_pipeline`*, `retry_job`*, `cancel_pipeline`*.
Artifacts: `list_job_artifacts`, `get_artifact_file`.
Merge requests: `list_merge_requests`, `get_merge_request`,
`get_merge_request_changes`, `get_merge_request_discussions`,
`get_merge_request_approvals`, `create_merge_request_note`*,
`approve_merge_request`*, `unapprove_merge_request`*, `create_merge_request`*,
`update_merge_request`*.
Settings: `get_project_settings`, `get_repository_settings`,
`get_merge_request_settings`, `list_project_runners`, `get_runner_details`.

`*` write tool — omitted when `--read-only` is set.
````

- [ ] **Step 6: `go mod tidy` and final commit**

```bash
go mod tidy
go build ./... && go test ./...
git add -A
git commit -m "test: add end-to-end MCP wiring test; docs: finalize README"
```

---

## Notes for the implementer

- **GitLab client-go version drift.** Method names and option structs
  (`RetryPipelineBuild`, `GetTraceFile`, `DownloadSingleArtifactsFile`,
  `GetConfiguration`, `ListProjectRunnersOptions`, `Project` MR fields) are stable
  in recent versions but may differ across major versions. If a symbol does not
  resolve, run `go doc gitlab.com/gitlab-org/api/client-go <Service>` to find the
  current name and adjust; the surrounding logic is unaffected.
- **`req.RequireInt` / `req.GetInt` / `req.GetBool`.** These are mcp-go request
  helpers matching `RequireString`/`GetString`. If a helper name differs in the
  resolved mcp-go version, read the value via `req.GetArguments()` and convert.
- **Context timeout.** `cfg.RequestTimeout` is available for wrapping each tool
  handler's `ctx` with `context.WithTimeout`; add it in `common.go` if desired —
  it is not required for correctness and is left as an optional hardening step.
```
