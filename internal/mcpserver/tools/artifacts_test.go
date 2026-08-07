package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

type fakeArtifacts struct{}

func (fakeArtifacts) ListJobArtifacts(context.Context, string, int, int64) ([]gitlabx.ArtifactEntry, bool, error) {
	return nil, false, nil
}
func (fakeArtifacts) GetArtifactFile(context.Context, string, int, string, int64) (*gitlabx.FileContent, error) {
	return &gitlabx.FileContent{}, nil
}

func TestRegisterArtifactsNames(t *testing.T) {
	names := RegisterArtifacts(server.NewMCPServer("t", "0"), fakeArtifacts{}, &config.Config{MaxArtifactFileSize: 100})
	assert.ElementsMatch(t, []string{"list_job_artifacts", "get_artifact_file"}, names)
}
