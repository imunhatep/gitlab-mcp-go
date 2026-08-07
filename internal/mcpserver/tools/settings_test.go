package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type fakeSettings struct{}

func (fakeSettings) GetProjectSettings(context.Context, string) (*gitlab.Project, error) {
	return nil, nil
}
func (fakeSettings) GetRepositorySettings(context.Context, string) ([]*gitlab.ProtectedBranch, error) {
	return nil, nil
}
func (fakeSettings) GetMergeRequestSettings(context.Context, string) (*gitlabx.MergeRequestSettings, error) {
	return nil, nil
}
func (fakeSettings) ListProjectRunners(context.Context, string) ([]*gitlab.Runner, error) {
	return nil, nil
}
func (fakeSettings) GetRunnerDetails(context.Context, int) (*gitlab.RunnerDetails, error) {
	return nil, nil
}

func TestRegisterSettingsNames(t *testing.T) {
	names := RegisterSettings(server.NewMCPServer("t", "0"), fakeSettings{}, &config.Config{})
	assert.ElementsMatch(t, []string{
		"get_project_settings", "get_repository_settings",
		"get_merge_request_settings", "list_project_runners", "get_runner_details",
	}, names)
}
