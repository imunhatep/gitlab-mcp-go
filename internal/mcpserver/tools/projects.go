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
	ListGroupProjects(ctx context.Context, group string, includeSubgroups bool, search string, page int) ([]*gitlab.Project, error)
	GetFile(ctx context.Context, project, path, ref string, maxBytes int64) (*gitlabx.FileContent, error)
	ListTree(ctx context.Context, project, path, ref string, recursive bool) ([]*gitlab.TreeNode, error)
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

	add(mcp.NewTool("list_group_projects",
		mcp.WithDescription("List the projects belonging to a GitLab group (GET /groups/:id/projects). "+
			"Use this to enumerate a group's projects; use `search` for filtered queries."),
		mcp.WithString("group", mcp.Required(), mcp.Description("group id or full path, e.g. prod-ops/terraform-projects")),
		mcp.WithBoolean("include_subgroups", mcp.Description("also include projects from subgroups (default true)")),
		mcp.WithString("search", mcp.Description("filter by project name/path substring")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		group, err := req.RequireString("group")
		if err != nil {
			return errResult(err)
		}
		includeSub := req.GetBool("include_subgroups", true)
		projects, err := b.ListGroupProjects(ctx, group, includeSub, req.GetString("search", ""), optPage(req))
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

	return names
}
