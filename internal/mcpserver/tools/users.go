package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

type UsersBackend interface {
	ListUsers(ctx context.Context, search string, page int) ([]*gitlab.User, error)
	GetCurrentUser(ctx context.Context) (*gitlab.User, error)
	GetUser(ctx context.Context, user string) (*gitlab.User, error)
	ListUserEvents(ctx context.Context, user, action string, page int) ([]*gitlab.ContributionEvent, error)
}

// RegisterUsers adds user discovery + activity tools and returns their names.
func RegisterUsers(s *server.MCPServer, b UsersBackend, _ *config.Config) []string {
	var names []string
	add := func(t mcp.Tool, h server.ToolHandlerFunc) {
		s.AddTool(t, h)
		names = append(names, t.Name)
	}

	add(mcp.NewTool("list_users",
		mcp.WithDescription("List GitLab users, optionally filtered by a name/username/email search substring."),
		mcp.WithString("search", mcp.Description("filter by name, username, or email substring")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		users, err := b.ListUsers(ctx, req.GetString("search", ""), optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(users)
	})

	add(mcp.NewTool("get_current_user",
		mcp.WithDescription("Get the user that the configured GitLab token authenticates as."),
	), func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		user, err := b.GetCurrentUser(ctx)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(user)
	})

	add(mcp.NewTool("get_user",
		mcp.WithDescription("Get a single GitLab user by numeric id or username."),
		mcp.WithString("user", mcp.Required(), mcp.Description("numeric user id or username, e.g. 42 or jane.doe")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		user, err := req.RequireString("user")
		if err != nil {
			return errResult(err)
		}
		u, err := b.GetUser(ctx, user)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(u)
	})

	add(mcp.NewTool("get_user_activity",
		mcp.WithDescription("List a user's contribution activity (GET /users/:id/events), most recent first. "+
			"Covers pushes, merge requests, issues, comments, and membership changes."),
		mcp.WithString("user", mcp.Required(), mcp.Description("numeric user id or username, e.g. 42 or jane.doe")),
		mcp.WithString("action", mcp.Description("filter by event type: created, updated, closed, reopened, "+
			"pushed, commented, merged, joined, left, destroyed")),
		mcp.WithNumber("page", mcp.Description("1-based page number")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		user, err := req.RequireString("user")
		if err != nil {
			return errResult(err)
		}
		events, err := b.ListUserEvents(ctx, user, req.GetString("action", ""), optPage(req))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(events)
	})

	return names
}
