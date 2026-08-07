package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
	"github.com/imunhatep/gitlab-mcp-go/internal/logcompact"
)

type fakePipelines struct{}

func (fakePipelines) ListPipelines(context.Context, string, string, string, int) ([]*gitlab.PipelineInfo, error) {
	return nil, nil
}
func (fakePipelines) GetPipeline(context.Context, string, int) (*gitlab.Pipeline, error) {
	return nil, nil
}
func (fakePipelines) ListPipelineJobs(context.Context, string, int) ([]*gitlab.Job, error) {
	return nil, nil
}
func (fakePipelines) ListPipelineBridges(context.Context, string, int) ([]*gitlab.Bridge, error) {
	return nil, nil
}
func (fakePipelines) GetJob(context.Context, string, int) (*gitlab.Job, error) { return nil, nil }
func (fakePipelines) GetJobLog(context.Context, string, int, int64) (*gitlabx.JobLog, error) {
	return nil, nil
}
func (fakePipelines) CompactJobLog(context.Context, string, int, int64, int) (*logcompact.Summary, error) {
	return nil, nil
}
func (fakePipelines) RetryPipeline(context.Context, string, int) (*gitlab.Pipeline, error) {
	return nil, nil
}
func (fakePipelines) RetryJob(context.Context, string, int) (*gitlab.Job, error) { return nil, nil }
func (fakePipelines) CancelPipeline(context.Context, string, int) (*gitlab.Pipeline, error) {
	return nil, nil
}

func TestRegisterPipelinesReadOnlyGating(t *testing.T) {
	ro := RegisterPipelines(server.NewMCPServer("t", "0"), fakePipelines{}, &config.Config{ReadOnly: true})
	assert.NotContains(t, ro, "retry_pipeline")
	assert.NotContains(t, ro, "retry_job")
	assert.NotContains(t, ro, "cancel_pipeline")
	assert.Contains(t, ro, "list_pipelines")
	assert.Contains(t, ro, "get_pipeline")
	assert.Contains(t, ro, "list_pipeline_jobs")
	assert.Contains(t, ro, "list_pipeline_bridges")
	assert.Contains(t, ro, "get_job")
	assert.Contains(t, ro, "get_job_log")
	assert.Contains(t, ro, "get_job_log_compacted")

	rw := RegisterPipelines(server.NewMCPServer("t", "0"), fakePipelines{}, &config.Config{ReadOnly: false})
	assert.Contains(t, rw, "retry_pipeline")
	assert.Contains(t, rw, "retry_job")
	assert.Contains(t, rw, "cancel_pipeline")
}
