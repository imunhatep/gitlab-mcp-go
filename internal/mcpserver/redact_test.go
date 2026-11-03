package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

// TestListGroupProjectsRedactsRunnersToken drives list_group_projects against
// a stub GitLab that, like the real API for maintainers, returns each
// project's runner registration token. The token must not reach the model.
func TestListGroupProjectsRedactsRunnersToken(t *testing.T) {
	const secret = "GR1348941" + "fakeRunnerRegToken1"
	gl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"path_with_namespace":"team/app","runners_token":"` + secret + `",` +
			`"forked_from_project":{"id":2,"runners_token":"` + secret + `"}}]`))
	}))
	defer gl.Close()

	cfg := &config.Config{GitLabURL: gl.URL, GitLabToken: "tok", MaxArtifactFileSize: 1 << 20, ReadOnly: true}
	svc, err := gitlabx.NewService(cfg)
	require.NoError(t, err)

	req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_group_projects","arguments":{"group":"team"}}}`
	resp := New(cfg, svc).HandleMessage(context.Background(), json.RawMessage(req))
	out, err := json.Marshal(resp)
	require.NoError(t, err)

	assert.Contains(t, string(out), "team/app", "tool must have returned the project")
	assert.NotContains(t, string(out), secret)
	assert.Contains(t, string(out), "[REDACTED]")
}
