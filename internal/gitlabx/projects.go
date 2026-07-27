package gitlabx

import (
	"context"
	"encoding/base64"
	"fmt"
	"unicode/utf8"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const defaultPerPage = 20

func listOpts(page int) gitlab.ListOptions {
	if page < 1 {
		page = 1
	}
	return gitlab.ListOptions{Page: int64(page), PerPage: defaultPerPage}
}

func (s *Service) ListGroups(ctx context.Context, search string, page int) ([]*gitlab.Group, error) {
	opts := &gitlab.ListGroupsOptions{ListOptions: listOpts(page)}
	if search != "" {
		opts.Search = gitlab.Ptr(search)
	}
	groups, _, err := s.client.Groups.ListGroups(opts, gitlab.WithContext(ctx))
	return groups, mapError(err)
}

func (s *Service) ListProjects(ctx context.Context, search string, page int) ([]*gitlab.Project, error) {
	opts := &gitlab.ListProjectsOptions{
		ListOptions: listOpts(page),
		Membership:  gitlab.Ptr(true),
	}
	if search != "" {
		opts.Search = gitlab.Ptr(search)
	}
	projects, _, err := s.client.Projects.ListProjects(opts, gitlab.WithContext(ctx))
	return projects, mapError(err)
}

// ListGroupProjects enumerates the projects belonging to a group via
// GET /groups/:id/projects.
func (s *Service) ListGroupProjects(ctx context.Context, group string, includeSubgroups bool, search string, page int) ([]*gitlab.Project, error) {
	gid, err := s.resolveGroup(group)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListGroupProjectsOptions{ListOptions: listOpts(page)}
	opts.IncludeSubGroups = gitlab.Ptr(includeSubgroups)
	if search != "" {
		opts.Search = gitlab.Ptr(search)
	}
	projects, _, err := s.client.Groups.ListGroupProjects(gid, opts, gitlab.WithContext(ctx))
	return projects, mapError(err)
}

// FileContent is a decoded, possibly-truncated repository file.
type FileContent struct {
	Path      string `json:"path"`
	Ref       string `json:"ref"`
	Encoding  string `json:"encoding"`
	Size      int    `json:"size"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

func (s *Service) GetFile(ctx context.Context, project, path, ref string, maxBytes int64) (*FileContent, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		ref = "HEAD"
	}
	f, _, err := s.client.RepositoryFiles.GetFile(pid, path,
		&gitlab.GetFileOptions{Ref: gitlab.Ptr(ref)}, gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	raw, decErr := base64.StdEncoding.DecodeString(f.Content)
	if decErr != nil {
		return nil, fmt.Errorf("%w: decode %s: %v", ErrValidation, path, decErr)
	}
	out := &FileContent{Path: f.FilePath, Ref: ref, Size: int(f.Size)}
	if int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
		out.Truncated = true
	}
	if utf8.Valid(raw) {
		out.Encoding = "text"
		out.Content = string(raw)
	} else {
		out.Encoding = "base64"
		out.Content = base64.StdEncoding.EncodeToString(raw)
	}
	return out, nil
}

func (s *Service) ListTree(ctx context.Context, project, path, ref string, recursive bool) ([]*gitlab.TreeNode, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListTreeOptions{
		ListOptions: gitlab.ListOptions{PerPage: 100},
		Recursive:   gitlab.Ptr(recursive),
	}
	if path != "" {
		opts.Path = gitlab.Ptr(path)
	}
	if ref != "" {
		opts.Ref = gitlab.Ptr(ref)
	}
	nodes, _, err := s.client.Repositories.ListTree(pid, opts, gitlab.WithContext(ctx))
	return nodes, mapError(err)
}
