package gitlabx

import (
	"context"
	"fmt"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// searchFn performs a single search request for one level of one scope.
type searchFn func() (any, *gitlab.Response, error)

// Search dispatches to the GitLab Search API. The search level is chosen from
// the caller-supplied group/project: project scoping takes precedence over
// group scoping, and with neither the search runs globally.
func (s *Service) Search(ctx context.Context, scope, query, group, project, ref string, page int) (any, error) {
	if query == "" {
		return nil, fmt.Errorf("%w: search query is required", ErrValidation)
	}

	opts := &gitlab.SearchOptions{ListOptions: listOpts(page)}
	if ref != "" {
		opts.Ref = gitlab.Ptr(ref)
	}

	level := "global"
	var gid, pid string
	var err error
	switch {
	case project != "":
		level = "project"
		pid, err = s.resolve(project)
	case group != "":
		level = "group"
		gid, err = s.resolveGroup(group)
	}
	if err != nil {
		return nil, err
	}

	wctx := gitlab.WithContext(ctx)
	byLevel := map[string]searchFn{}

	switch scope {
	case "projects":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.Projects(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) { return s.client.Search.ProjectsByGroup(gid, query, opts, wctx) }
	case "blobs":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.Blobs(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) { return s.client.Search.BlobsByGroup(gid, query, opts, wctx) }
		byLevel["project"] = func() (any, *gitlab.Response, error) { return s.client.Search.BlobsByProject(pid, query, opts, wctx) }
	case "commits":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.Commits(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) { return s.client.Search.CommitsByGroup(gid, query, opts, wctx) }
		byLevel["project"] = func() (any, *gitlab.Response, error) { return s.client.Search.CommitsByProject(pid, query, opts, wctx) }
	case "issues":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.Issues(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) { return s.client.Search.IssuesByGroup(gid, query, opts, wctx) }
		byLevel["project"] = func() (any, *gitlab.Response, error) { return s.client.Search.IssuesByProject(pid, query, opts, wctx) }
	case "merge_requests":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.MergeRequests(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) {
			return s.client.Search.MergeRequestsByGroup(gid, query, opts, wctx)
		}
		byLevel["project"] = func() (any, *gitlab.Response, error) {
			return s.client.Search.MergeRequestsByProject(pid, query, opts, wctx)
		}
	case "milestones":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.Milestones(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) {
			return s.client.Search.MilestonesByGroup(gid, query, opts, wctx)
		}
		byLevel["project"] = func() (any, *gitlab.Response, error) {
			return s.client.Search.MilestonesByProject(pid, query, opts, wctx)
		}
	case "users":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.Users(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) { return s.client.Search.UsersByGroup(gid, query, opts, wctx) }
		byLevel["project"] = func() (any, *gitlab.Response, error) { return s.client.Search.UsersByProject(pid, query, opts, wctx) }
	case "wiki_blobs":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.WikiBlobs(query, opts, wctx) }
		byLevel["group"] = func() (any, *gitlab.Response, error) { return s.client.Search.WikiBlobsByGroup(gid, query, opts, wctx) }
		byLevel["project"] = func() (any, *gitlab.Response, error) {
			return s.client.Search.WikiBlobsByProject(pid, query, opts, wctx)
		}
	case "snippet_titles":
		byLevel["global"] = func() (any, *gitlab.Response, error) { return s.client.Search.SnippetTitles(query, opts, wctx) }
	case "notes":
		byLevel["project"] = func() (any, *gitlab.Response, error) { return s.client.Search.NotesByProject(pid, query, opts, wctx) }
	default:
		return nil, fmt.Errorf("%w: unknown search scope %q (valid: projects, blobs, issues, merge_requests, commits, milestones, wiki_blobs, users, snippet_titles, notes)", ErrValidation, scope)
	}

	f, ok := byLevel[level]
	if !ok {
		return nil, fmt.Errorf("%w: scope %q does not support %s-level search", ErrValidation, scope, level)
	}
	res, _, err := f()
	return res, mapError(err)
}
