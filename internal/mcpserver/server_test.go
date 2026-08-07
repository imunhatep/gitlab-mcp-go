package mcpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

func TestHealthzAndBuild(t *testing.T) {
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		Listen:              "127.0.0.1:0",
		MaxArtifactFileSize: 1 << 20,
	}
	svc, err := gitlabx.NewService(cfg)
	require.NoError(t, err)

	// New must build without panicking.
	require.NotNil(t, New(cfg, svc))

	// /healthz returns 200 through the real mux wiring used by Run.
	ts := httptest.NewServer(newMux(cfg, svc))
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "ok", string(body))
}
