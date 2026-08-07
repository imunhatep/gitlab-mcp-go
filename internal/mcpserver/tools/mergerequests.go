package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// MergeRequestsBackend mirrors the gitlabx.Service merge-request methods.
// ListMergeRequests returns []*gitlab.BasicMergeRequest: the pinned client-go
// v1.46.0 ListProjectMergeRequests returns the "basic" shape, not the full
// *gitlab.MergeRequest (see internal/gitlabx/mergerequests.go).
type MergeRequestsBackend interface {
	ListMergeRequests(ctx context.Context, project, state string, page int) ([]*gitlab.BasicMergeRequest, error)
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

// RegisterMergeRequests adds merge-request read tools, plus review-write
// tools gated on !cfg.ReadOnly, and returns the names of every tool registered.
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
