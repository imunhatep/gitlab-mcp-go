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
				Value:   "127.0.0.1:3030",
				Sources: cli.EnvVars("GITLAB_MCP_LISTEN"),
			},
			&cli.DurationFlag{
				Name:    "request-timeout",
				Usage:   "per-request timeout to GitLab",
				Value:   30 * time.Second,
				Sources: cli.EnvVars("GITLAB_MCP_REQUEST_TIMEOUT"),
			},
			&cli.Int64Flag{
				Name:    "max-artifact-file-size",
				Usage:   "max bytes returned for a fetched file/artifact",
				Value:   5 << 20,
				Sources: cli.EnvVars("GITLAB_MCP_MAX_ARTIFACT_FILE_SIZE"),
			},
			&cli.Int64Flag{
				Name:    "max-log-scan-bytes",
				Usage:   "max bytes of a job trace mined by get_job_log_compacted (tail kept)",
				Value:   10 << 20,
				Sources: cli.EnvVars("GITLAB_MCP_MAX_LOG_SCAN_BYTES"),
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
