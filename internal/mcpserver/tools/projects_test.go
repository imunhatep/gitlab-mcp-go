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

type fakeProjects struct{ gotProject, gotPath string }

func (f *fakeProjects) ListGroups(context.Context, string, int) ([]*gitlab.Group, error) {
	return nil, nil
}
func (f *fakeProjects) ListProjects(context.Context, string, int) ([]*gitlab.Project, error) {
	return nil, nil
}
func (f *fakeProjects) ListGroupProjects(context.Context, string, bool, string, int) ([]*gitlab.Project, error) {
	return nil, nil
}
func (f *fakeProjects) GetFile(_ context.Context, project, path, _ string, _ int64) (*gitlabx.FileContent, error) {
	f.gotProject, f.gotPath = project, path
	return &gitlabx.FileContent{Path: path, Content: "x"}, nil
}
func (f *fakeProjects) ListTree(context.Context, string, string, string, bool) ([]*gitlab.TreeNode, error) {
	return nil, nil
}

func TestRegisterProjectsNames(t *testing.T) {
	s := server.NewMCPServer("t", "0")
	names := RegisterProjects(s, &fakeProjects{}, &config.Config{MaxArtifactFileSize: 100})
	assert.ElementsMatch(t, []string{
		"list_groups", "list_projects", "list_group_projects", "get_file_contents",
		"list_repository_tree",
	}, names)
}
