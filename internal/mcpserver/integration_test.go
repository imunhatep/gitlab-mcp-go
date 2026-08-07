package mcpserver

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

// TestToolsListOverHTTP boots the full MCP HTTP handler (as returned by
// server.NewStreamableHTTPServer(New(cfg, svc))) behind an httptest server
// and issues a raw JSON-RPC tools/list request over HTTP, exactly as a real
// MCP client would. It asserts that a read-only server exposes read tools
// but omits write tools.
func TestToolsListOverHTTP(t *testing.T) {
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		MaxArtifactFileSize: 1 << 20,
		ReadOnly:            true,
	}
	svc, err := gitlabx.NewService(cfg)
	require.NoError(t, err)

	ts := httptest.NewServer(server.NewStreamableHTTPServer(New(cfg, svc)))
	defer ts.Close()

	client := &http.Client{Timeout: 10 * time.Second}

	// The Streamable HTTP transport is stateful: a client must first call
	// "initialize" to obtain an Mcp-Session-Id, then present that session ID
	// on subsequent requests (including tools/list). This mirrors what a real
	// MCP client (e.g. Claude Code) does when it connects.
	initBody := `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{` +
		`"protocolVersion":"2024-11-05","capabilities":{},` +
		`"clientInfo":{"name":"integration-test","version":"0.0.1"}}}`
	initReq, err := http.NewRequest(http.MethodPost, ts.URL, bytes.NewBufferString(initBody))
	require.NoError(t, err)
	initReq.Header.Set("Content-Type", "application/json")
	initReq.Header.Set("Accept", "application/json, text/event-stream")
	initResp, err := client.Do(initReq)
	require.NoError(t, err)
	defer initResp.Body.Close()
	initOut := new(bytes.Buffer)
	_, _ = initOut.ReadFrom(initResp.Body)
	require.Equal(t, http.StatusOK, initResp.StatusCode, "initialize response body: %s", initOut.String())

	sessionID := initResp.Header.Get("Mcp-Session-Id")
	require.NotEmpty(t, sessionID, "server must return a session ID from initialize")

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req, err := http.NewRequest(http.MethodPost, ts.URL, bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Session-Id", sessionID)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	out := buf.String()

	require.Equal(t, http.StatusOK, resp.StatusCode, "response body: %s", out)

	// Behavioral guarantees this test exists for: a read tool is present...
	assert.Contains(t, out, "get_merge_request")
	// ...the search/discovery read tools are exposed over the wire...
	assert.Contains(t, out, "search")
	assert.Contains(t, out, "list_group_projects")
	// ...and write tools must be absent in read-only mode.
	assert.False(t, strings.Contains(out, "approve_merge_request"))
}
