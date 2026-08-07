package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
	"github.com/imunhatep/gitlab-mcp-go/internal/logcompact"
)

type PipelinesBackend interface {
	ListPipelines(ctx context.Context, project, ref, status string, page int) ([]*gitlab.PipelineInfo, error)
	GetPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)
	ListPipelineJobs(ctx context.Context, project string, pipelineID int) ([]*gitlab.Job, error)
	ListPipelineBridges(ctx context.Context, project string, pipelineID int) ([]*gitlab.Bridge, error)
	GetJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error)
	GetJobLog(ctx context.Context, project string, jobID int, maxBytes int64) (*gitlabx.JobLog, error)
	CompactJobLog(ctx context.Context, project string, jobID int, maxBytes int64, maxClusters int) (*logcompact.Summary, error)
	RetryPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)
	RetryJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error)
	CancelPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error)
}

// RegisterPipelines adds pipeline/job read tools, plus retry/cancel write
// tools gated on !cfg.ReadOnly, and returns the names of every tool registered.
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

	add(mcp.NewTool("list_pipeline_bridges",
		mcp.WithDescription("List a pipeline's bridge (trigger) jobs, i.e. the jobs that start downstream/child pipelines. Each bridge includes a downstream_pipeline reference whose id can be passed to get_pipeline or list_pipeline_jobs. These trigger jobs are NOT returned by list_pipeline_jobs."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("pipeline_id", mcp.Required(), mcp.Description("parent pipeline ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("pipeline_id")
		if err != nil {
			return errResult(err)
		}
		bridges, err := b.ListPipelineBridges(ctx, project, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(bridges)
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

	add(mcp.NewTool("get_job_log_compacted",
		mcp.WithDescription("Compact a job's trace into frequency-ranked log-line templates (drain3). Prefer this over get_job_log for large logs: it returns each distinct log pattern with a <*> wildcard template, a match count, and a sample line, instead of the raw text."),
		mcp.WithString("project", mcp.Required(), mcp.Description("git remote URL or group/repo path")),
		mcp.WithNumber("job_id", mcp.Required(), mcp.Description("job ID")),
		mcp.WithNumber("max_clusters", mcp.Description("max number of templates to return, ranked by count (default 100)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := req.RequireString("project")
		if err != nil {
			return errResult(err)
		}
		id, err := req.RequireInt("job_id")
		if err != nil {
			return errResult(err)
		}
		s, err := b.CompactJobLog(ctx, project, id, cfg.MaxLogScanBytes, req.GetInt("max_clusters", 100))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(s)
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
