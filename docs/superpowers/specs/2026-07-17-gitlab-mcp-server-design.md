# GitLab MCP Server — Design

**Date:** 2026-07-17
**Status:** Approved

## Purpose

An MCP (Model Context Protocol) server that lets Claude Code communicate with a
GitLab instance: read project code, read CI pipelines/jobs/job logs, download
(fetch) artifacts, list and evaluate merge requests, review MRs, and read
settings for runners, repository, and merge requests. The server can also write
to GitLab (MR comments/approvals, create/update MRs, retry/cancel pipelines and
jobs).

The server authenticates to GitLab using `GITLAB_TOKEN` and targets the instance
at `GITLAB_URL`. Because the server is transport-decoupled from the caller, the
MCP caller (Claude Code) supplies the target `project` on each project-scoped
tool call. The server enforces that the project's host matches the configured
`GITLAB_URL` host — the safety guard that ties "the local repo Claude is working
in" to "the GitLab this server is allowed to talk to".

## Key Decisions

| Decision | Choice | Rationale |
|---|---|---|
| Transport | Streamable HTTP | Chosen by user; server runs as a standalone HTTP service. Code is layered so stdio can be added later without touching the service/tool layers. |
| MCP SDK | `github.com/mark3labs/mcp-go` | Chosen by user; ergonomic, mature community SDK. |
| GitLab client | `gitlab.com/gitlab-org/api/client-go` | Official, actively maintained successor to the deprecated `xanzy/go-gitlab`. |
| CLI | `github.com/urfave/cli/v3` | Chosen by user. |
| Logging | `github.com/rs/zerolog` | Chosen by user; matches `ci-pipeline-template` convention. |
| Access | Read + broad writes | Chosen by user. Write tools guarded and gated behind `--read-only`. |
| Project resolution | Caller-supplied `project` arg + `list_projects`/`list_groups` discovery | HTTP server has no access to the caller's local git repo. |
| Artifacts | List files + fetch a single file (size-capped) | Avoids shipping large zips through MCP responses. |

## Organizational Conventions (from `ci-pipeline-template`)

This project mirrors the structure and conventions of
`github.com/imunhatep/terraform-projects/ci-pipeline-template`, with two
deliberate deviations that the user specified: **urfave/cli v3** (the template
uses v2) and the **official GitLab client** (the template uses the deprecated
`xanzy/go-gitlab`).

- **Thin `cmd/<bin>/main.go`**: builds the app via `internal.NewApp()`, assigns
  `app.Commands` referencing `command.XxxCommand{}.Command()`, runs it, and logs
  the returned error at the top level (`log.Error().Err(err).Msg("[gitlab-mcp]")`).
- **`internal/application.go`**: `NewApp()` configures the root command
  (Name/Usage/UsageText/Description), a global `--verbose/-v` flag, and a
  `Before` hook that calls `SetLogLevel(...)`. `SetLogLevel` uses
  `zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.DateTime}` and maps an
  int verbosity to a zerolog global level (0=Fatal … 5+=Trace, default 3=Info).
- **`internal/command/*.go`**: one file per command; each is a
  `type XxxCommand struct{}` exposing `Command() *cli.Command` (flags defined
  inline) plus a private `run...` action method.
- **Error handling**: action methods return `error`; the service and tool layers
  wrap errors with context; `main` logs at the top. Messages are `[tag]`-prefixed.

### urfave/cli v3 API notes (deviation from the v2 template)

- The root is a `*cli.Command`, run via `rootCmd.Run(ctx, os.Args)`.
- Action signature: `func(ctx context.Context, cmd *cli.Command) error`.
- `Before` signature: `func(ctx context.Context, cmd *cli.Command) (context.Context, error)`.
- Flag values read via `cmd.String("name")`, `cmd.Int("name")`, `cmd.Bool("name")`.
- Environment sources via `Sources: cli.EnvVars("GITLAB_URL")`.

## Architecture

Three layers, each independently testable:

1. **CLI / transport layer** (`cmd/`, `internal/application.go`,
   `internal/command/`, `internal/mcpserver/server.go`): parses flags/env, builds
   the mcp-go server, registers tools, mounts the streamable HTTP endpoint.
2. **Tools layer** (`internal/mcpserver/tools/`): maps MCP tool calls to service
   calls; parses/validates tool arguments; formats results for the model. Owns no
   GitLab logic beyond calling the service.
3. **GitLab service layer** (`internal/gitlabx/`): wraps the official GitLab
   client, owns the project resolver + host-match guard, and maps SDK errors to
   typed domain errors. Testable without MCP.

### Directory Layout

```
gitlab-mcp-go/
├── cmd/gitlab-mcp/main.go            # thin entrypoint → internal.NewApp() + commands
├── internal/
│   ├── application.go                # NewApp() root cmd, global --verbose, Before→SetLogLevel, SetLogLevel()
│   ├── command/
│   │   ├── serve.go                  # ServeCommand — runs the MCP HTTP server (main command)
│   │   └── version.go                # VersionCommand
│   ├── config/
│   │   └── config.go                 # Config struct + Load/Validate (from *cli.Command)
│   ├── gitlabx/
│   │   ├── client.go                 # client construction from Config
│   │   ├── resolver.go               # parse project ref (ssh/https URL or group/repo) + host-match guard
│   │   ├── errors.go                 # typed domain errors + SDK error mapping
│   │   ├── projects.go               # groups/projects discovery + code/tree/search
│   │   ├── pipelines.go              # pipelines/jobs/logs + retry/cancel
│   │   ├── mergerequests.go          # MR read + review writes
│   │   ├── artifacts.go              # list artifact files + fetch single file
│   │   └── settings.go               # project/repository/MR/runner settings
│   └── mcpserver/
│       ├── server.go                 # build mcp-go server, register tools, mount streamable HTTP, /healthz
│       └── tools/
│           ├── projects.go
│           ├── code.go
│           ├── pipelines.go
│           ├── mergerequests.go
│           ├── artifacts.go
│           └── settings.go
├── go.mod / go.sum
├── Makefile
├── README.md
├── .gitignore
└── docs/superpowers/specs/2026-07-17-gitlab-mcp-server-design.md
```

## Configuration

`internal/config.Config` is populated from the `serve` command's flags, each with
an environment source.

| Flag | Env | Default | Purpose |
|---|---|---|---|
| `--gitlab-url` | `GITLAB_URL` | (required) | Base URL of the GitLab instance, e.g. `https://gitlab.example.com`. |
| `--gitlab-token` | `GITLAB_TOKEN` | (required) | API token with the required scopes (read+write for full functionality). |
| `--listen` | `GITLAB_MCP_LISTEN` | `127.0.0.1:8080` | HTTP listen address. Loopback-only by default for safety. |
| `--request-timeout` | `GITLAB_MCP_REQUEST_TIMEOUT` | `30s` | Per-GitLab-request timeout. |
| `--max-artifact-file-size` | `GITLAB_MCP_MAX_ARTIFACT_FILE_SIZE` | `5MiB` | Cap on bytes returned by `get_artifact_file` / `get_file_contents`. |
| `--read-only` | `GITLAB_MCP_READ_ONLY` | `false` | When true, write tools are not registered. |
| `--verbose/-v` | `GITLAB_MCP_VERBOSE` | `3` | Global log verbosity (0=Fatal … 5+=Trace). |

`Validate()` fails fast when `GITLAB_URL` or `GITLAB_TOKEN` is missing, or when
`GITLAB_URL` is not a parseable absolute URL. The token is never logged.

MCP endpoint mounted at `/mcp`; a `/healthz` endpoint returns 200 for liveness.

## Project Resolution & Host Guard

`gitlabx/resolver.go` exposes a function that accepts a `project` string in any of:

- SSH remote: `git@gitlab.example.com:group/subgroup/repo.git`
- HTTPS remote: `https://gitlab.example.com/group/subgroup/repo(.git)`
- Bare path: `group/subgroup/repo`

Behavior:

1. Extract the host (if the input carries one). For bare paths, no host is
   present and the configured host is assumed.
2. If a host is present it **must** case-insensitively equal the host of
   `GITLAB_URL` (port ignored). A mismatch returns a `HostMismatch` domain error
   with a clear message — this is the guard that prevents the server from acting
   on repositories that belong to a different GitLab instance.
3. Normalize the input to the URL-encoded `group/subgroup/repo` path that the
   GitLab client accepts as a project identifier (`.git` suffix stripped).

This guard runs on **every** project-scoped tool call — reads and writes alike.

## Tools

Project-scoped tools take a `project` argument (URL or path). All results are
formatted as concise, model-friendly text/JSON.

**Discovery**
- `list_groups` — list groups (search, membership filters, pagination).
- `list_projects` — list projects (search, group filter, membership, pagination).

**Code**
- `get_file_contents` — file contents at a path and ref (size-capped).
- `list_repository_tree` — tree listing at a path/ref (recursive optional).
- `search_project_code` — project-scoped code search.

**Pipelines / Jobs** (writes marked ✎)
- `list_pipelines` — pipelines with filters (ref, status, source).
- `get_pipeline` — pipeline details.
- `list_pipeline_jobs` — jobs of a pipeline.
- `get_job` — job details.
- `get_job_log` — job trace/log (size-capped, tail option).
- ✎ `retry_pipeline`, ✎ `retry_job`, ✎ `cancel_pipeline`.

**Artifacts**
- `list_job_artifacts` — list files inside a job's artifact archive.
- `get_artifact_file` — fetch one artifact file; returned as text, or base64 if
  binary; enforced by `--max-artifact-file-size`.

**Merge Requests** (writes marked ✎)
- `list_merge_requests` — MRs with filters (state, author, labels, target).
- `get_merge_request` — MR details.
- `get_merge_request_changes` — MR diffs/changes.
- `get_merge_request_discussions` — discussion threads/notes.
- `get_merge_request_approvals` — approval state/rules.
- ✎ `create_merge_request_note`, ✎ `approve_merge_request`,
  ✎ `unapprove_merge_request`, ✎ `create_merge_request`,
  ✎ `update_merge_request`.

**Settings**
- `get_project_settings` — general project settings.
- `get_repository_settings` — branches / protected branches.
- `get_merge_request_settings` — project MR configuration.
- `list_project_runners` — runners registered for the project.
- `get_runner_details` — details for a specific runner.

Write tools (✎) are registered only when `--read-only` is `false`.

## Error Handling & Logging

- `gitlabx/errors.go` defines typed domain errors: `NotFound`, `Unauthorized`,
  `Forbidden`, `HostMismatch`, `Validation`, and a generic wrapped error. The
  service layer maps GitLab SDK/HTTP errors (404/401/403/…) onto these.
- Tool handlers convert domain errors into MCP error results (`isError`) with a
  readable message; full detail is logged via zerolog at the appropriate level.
- Each tool invocation logs a line with the tool name and target project (never
  the token) at Info/Debug.
- zerolog is configured once in `SetLogLevel` (console writer to stderr).

## Testing

- `gitlabx/resolver` — table tests over every ref format and host-match
  accept/reject case.
- `config` — Load/Validate: flag-vs-env precedence, missing-required failures,
  bad URL rejection.
- `gitlabx` service — tested against `httptest` GitLab API stubs behind a narrow
  interface.
- `mcpserver/tools` — invoke registered handlers with a fake service; assert
  output formatting, argument validation, and that write tools are absent under
  `--read-only`.

## Out of Scope (YAGNI)

- stdio transport (structure allows adding it later without service/tool changes).
- Reading the caller's local git repo from disk (caller passes `project`).
- Returning whole artifact archives as base64.
- Broad write operations beyond those listed (e.g. merging MRs, editing pipeline
  schedules) — can be added later following the same tool pattern.
