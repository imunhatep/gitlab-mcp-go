package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// SearchBackend is satisfied by *gitlabx.Service.
type SearchBackend interface {
	Search(ctx context.Context, scope, query, group, project, ref string, page int) (any, error)
}

// RegisterSearch adds the unified search tool and returns its name.
func RegisterSearch(s *server.MCPServer, b SearchBackend, cfg *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	add(mcp.NewTool("search",
		mcp.WithDescription("Search the GitLab instance using the GitLab Search API. "+
			"Valid scopes: projects, blobs, issues, merge_requests, commits, milestones, "+
			"wiki_blobs, users, snippet_titles, notes. With no group/project the search runs "+
			"globally across the whole instance; with group set it is scoped to that group "+
			"(and its subgroups); with project set it is scoped to that project. Some scopes "+
			"only support certain levels: projects supports global/group only, snippet_titles "+
			"supports global only, and notes supports project only."),
		mcp.WithString("scope", mcp.Required(), mcp.Description(
			"what to search: projects | blobs | issues | merge_requests | commits | "+
				"milestones | wiki_blobs | users | snippet_titles | notes")),
		mcp.WithString("query", mcp.Required(), mcp.Description("search term (required by the GitLab API)")),
		mcp.WithString("group", mcp.Description("limit to a group: id or full path, e.g. prod-ops/terraform-projects")),
		mcp.WithString("project", mcp.Description("limit to a project: id or group/repo path (takes precedence over group)")),
		mcp.WithString("ref", mcp.Description("branch/tag/commit, for blobs and commits scopes")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		scope, err := req.RequireString("scope")
		if err != nil {
			return errResult(err)
		}
		query, err := req.RequireString("query")
		if err != nil {
			return errResult(err)
		}
		group := req.GetString("group", "")
		project := req.GetString("project", "")
		ref := req.GetString("ref", "")
		result, err := b.Search(ctx, scope, query, group, project, ref, optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(result)
	})

	return names
}
