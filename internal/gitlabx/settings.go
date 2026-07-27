package gitlabx

import (
	"context"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func (s *Service) GetProjectSettings(ctx context.Context, project string) (*gitlab.Project, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Projects.GetProject(pid, &gitlab.GetProjectOptions{}, gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) GetRepositorySettings(ctx context.Context, project string) ([]*gitlab.ProtectedBranch, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	b, _, err := s.client.ProtectedBranches.ListProtectedBranches(pid,
		&gitlab.ListProtectedBranchesOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return b, mapError(err)
}

// MergeRequestSettings is the MR-related subset of a project's configuration.
type MergeRequestSettings struct {
	MergeMethod                               string `json:"merge_method"`
	OnlyAllowMergeIfPipelineSucceeds          bool   `json:"only_allow_merge_if_pipeline_succeeds"`
	OnlyAllowMergeIfAllDiscussionsAreResolved bool   `json:"only_allow_merge_if_all_discussions_are_resolved"`
	SquashOption                              string `json:"squash_option"`
	// ApprovalsBeforeMerge is deprecated upstream (client-go marks
	// Project.ApprovalsBeforeMerge as "use Merge Request Approvals API
	// instead") but the field is still present and populated by GitLab, so
	// it is kept here for parity with the brief.
	ApprovalsBeforeMerge int `json:"approvals_before_merge"`
}

func (s *Service) GetMergeRequestSettings(ctx context.Context, project string) (*MergeRequestSettings, error) {
	p, err := s.GetProjectSettings(ctx, project)
	if err != nil {
		return nil, err
	}
	return &MergeRequestSettings{
		MergeMethod:                               string(p.MergeMethod),
		OnlyAllowMergeIfPipelineSucceeds:          p.OnlyAllowMergeIfPipelineSucceeds,
		OnlyAllowMergeIfAllDiscussionsAreResolved: p.OnlyAllowMergeIfAllDiscussionsAreResolved,
		SquashOption:                              string(p.SquashOption),
		ApprovalsBeforeMerge:                      int(p.ApprovalsBeforeMerge),
	}, nil
}

func (s *Service) ListProjectRunners(ctx context.Context, project string) ([]*gitlab.Runner, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	r, _, err := s.client.Runners.ListProjectRunners(pid,
		&gitlab.ListProjectRunnersOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return r, mapError(err)
}

// GetRunnerDetails looks up a runner by its global ID. Runners are not
// project-scoped resources in the GitLab API, so this does not call resolve.
func (s *Service) GetRunnerDetails(ctx context.Context, runnerID int) (*gitlab.RunnerDetails, error) {
	d, _, err := s.client.Runners.GetRunnerDetails(runnerID, gitlab.WithContext(ctx))
	return d, mapError(err)
}
