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
