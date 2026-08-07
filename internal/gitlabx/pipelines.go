package gitlabx

import (
	"context"
	"io"

	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/logcompact"
)

func (s *Service) ListPipelines(ctx context.Context, project, ref, status string, page int) ([]*gitlab.PipelineInfo, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListProjectPipelinesOptions{ListOptions: listOpts(page)}
	if ref != "" {
		opts.Ref = gitlab.Ptr(ref)
	}
	if status != "" {
		opts.Status = gitlab.Ptr(gitlab.BuildStateValue(status))
	}
	p, _, err := s.client.Pipelines.ListProjectPipelines(pid, opts, gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) GetPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Pipelines.GetPipeline(pid, int64(id), gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) ListPipelineJobs(ctx context.Context, project string, pipelineID int) ([]*gitlab.Job, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	jobs, _, err := s.client.Jobs.ListPipelineJobs(pid, int64(pipelineID),
		&gitlab.ListJobsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return jobs, mapError(err)
}

// ListPipelineBridges lists a pipeline's bridge (trigger) jobs. These are the
// jobs that spawn downstream/child pipelines and are NOT returned by
// ListPipelineJobs; each bridge carries a DownstreamPipeline reference whose ID
// can be fed back into GetPipeline / ListPipelineJobs to inspect the child.
func (s *Service) ListPipelineBridges(ctx context.Context, project string, pipelineID int) ([]*gitlab.Bridge, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	bridges, _, err := s.client.Jobs.ListPipelineBridges(pid, int64(pipelineID),
		&gitlab.ListJobsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}}, gitlab.WithContext(ctx))
	return bridges, mapError(err)
}

func (s *Service) GetJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	j, _, err := s.client.Jobs.GetJob(pid, int64(jobID), gitlab.WithContext(ctx))
	return j, mapError(err)
}

// JobLog is a possibly-truncated job trace.
type JobLog struct {
	Bytes     int    `json:"bytes"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

// GetJobLog fetches a job's trace log. The GitLab SDK's GetTraceFile buffers
// the full trace in memory before returning it (same memory profile as
// artifact downloads), so it must be read to completion; the returned
// content is then tail-truncated to maxBytes.
func (s *Service) GetJobLog(ctx context.Context, project string, jobID int, maxBytes int64) (*JobLog, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	reader, _, err := s.client.Jobs.GetTraceFile(pid, int64(jobID), gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	out := &JobLog{Bytes: len(data)}
	// Keep the tail — the end of a log is the most useful part.
	if int64(len(data)) > maxBytes {
		data = data[int64(len(data))-maxBytes:]
		out.Truncated = true
	}
	out.Content = string(data)
	return out, nil
}

// CompactJobLog fetches a job's trace and mines it into frequency-ranked
// log-line templates (drain3), a compact alternative to GetJobLog for large
// logs. maxBytes caps how much of the trace is mined (tail kept); maxClusters
// bounds the number of returned templates.
func (s *Service) CompactJobLog(ctx context.Context, project string, jobID int, maxBytes int64, maxClusters int) (*logcompact.Summary, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	reader, _, err := s.client.Jobs.GetTraceFile(pid, int64(jobID), gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	return logcompact.Compact(reader, logcompact.Options{MaxBytes: maxBytes, MaxClusters: maxClusters})
}

func (s *Service) RetryPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Pipelines.RetryPipelineBuild(pid, int64(id), gitlab.WithContext(ctx))
	return p, mapError(err)
}

func (s *Service) RetryJob(ctx context.Context, project string, jobID int) (*gitlab.Job, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	j, _, err := s.client.Jobs.RetryJob(pid, int64(jobID), gitlab.WithContext(ctx))
	return j, mapError(err)
}

func (s *Service) CancelPipeline(ctx context.Context, project string, id int) (*gitlab.Pipeline, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	p, _, err := s.client.Pipelines.CancelPipelineBuild(pid, int64(id), gitlab.WithContext(ctx))
	return p, mapError(err)
}
