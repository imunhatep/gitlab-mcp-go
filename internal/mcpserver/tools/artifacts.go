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

// RegisterArtifacts adds the artifact listing/fetch read tools and returns
// the names of every tool registered. Both tools are read-only.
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
