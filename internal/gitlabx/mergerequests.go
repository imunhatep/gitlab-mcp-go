package gitlabx

import (
	"context"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// ListMergeRequests returns []*gitlab.BasicMergeRequest: the pinned
// client-go v1.46.0 ListProjectMergeRequests returns the "basic" shape, not
// the full *gitlab.MergeRequest.
func (s *Service) ListMergeRequests(ctx context.Context, project, state string, page int) ([]*gitlab.BasicMergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListProjectMergeRequestsOptions{ListOptions: listOpts(page)}
	if state != "" {
		opts.State = gitlab.Ptr(state)
	}
	mrs, _, err := s.client.MergeRequests.ListProjectMergeRequests(pid, opts, gitlab.WithContext(ctx))
	return mrs, mapError(err)
}

func (s *Service) GetMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	mr, _, err := s.client.MergeRequests.GetMergeRequest(pid, int64(iid), nil, gitlab.WithContext(ctx))
	return mr, mapError(err)
}

func (s *Service) GetMergeRequestChanges(ctx context.Context, project string, iid int) ([]*gitlab.MergeRequestDiff, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	diffs, _, err := s.client.MergeRequests.ListMergeRequestDiffs(pid, int64(iid),
		&gitlab.ListMergeRequestDiffsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return diffs, mapError(err)
}

func (s *Service) GetMergeRequestDiscussions(ctx context.Context, project string, iid int) ([]*gitlab.Discussion, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	d, _, err := s.client.Discussions.ListMergeRequestDiscussions(pid, int64(iid),
		&gitlab.ListMergeRequestDiscussionsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return d, mapError(err)
}

func (s *Service) GetMergeRequestApprovals(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	a, _, err := s.client.MergeRequestApprovals.GetConfiguration(pid, int64(iid), gitlab.WithContext(ctx))
	return a, mapError(err)
}

func (s *Service) CreateMergeRequestNote(ctx context.Context, project string, iid int, body string) (*gitlab.Note, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	n, _, err := s.client.Notes.CreateMergeRequestNote(pid, int64(iid),
		&gitlab.CreateMergeRequestNoteOptions{Body: gitlab.Ptr(body)}, gitlab.WithContext(ctx))
	return n, mapError(err)
}

func (s *Service) ApproveMergeRequest(ctx context.Context, project string, iid int) (*gitlab.MergeRequestApprovals, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	a, _, err := s.client.MergeRequestApprovals.ApproveMergeRequest(pid, int64(iid),
		&gitlab.ApproveMergeRequestOptions{}, gitlab.WithContext(ctx))
	return a, mapError(err)
}

func (s *Service) UnapproveMergeRequest(ctx context.Context, project string, iid int) error {
	pid, err := s.resolve(project)
	if err != nil {
		return err
	}
	_, err = s.client.MergeRequestApprovals.UnapproveMergeRequest(pid, int64(iid), gitlab.WithContext(ctx))
	return mapError(err)
}

func (s *Service) CreateMergeRequest(ctx context.Context, project, source, target, title, description string) (*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.CreateMergeRequestOptions{
		SourceBranch: gitlab.Ptr(source),
		TargetBranch: gitlab.Ptr(target),
		Title:        gitlab.Ptr(title),
	}
	if description != "" {
		opts.Description = gitlab.Ptr(description)
	}
	mr, _, err := s.client.MergeRequests.CreateMergeRequest(pid, opts, gitlab.WithContext(ctx))
	return mr, mapError(err)
}

func (s *Service) UpdateMergeRequest(ctx context.Context, project string, iid int, title, description, stateEvent string) (*gitlab.MergeRequest, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.UpdateMergeRequestOptions{}
	if title != "" {
		opts.Title = gitlab.Ptr(title)
	}
	if description != "" {
		opts.Description = gitlab.Ptr(description)
	}
	if stateEvent != "" {
		opts.StateEvent = gitlab.Ptr(stateEvent)
	}
	mr, _, err := s.client.MergeRequests.UpdateMergeRequest(pid, int64(iid), opts, gitlab.WithContext(ctx))
	return mr, mapError(err)
}
