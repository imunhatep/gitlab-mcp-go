package mcpserver

import (
	"bufio"
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

// TestToolsListOverSSE boots the full mux (as returned by newMux, the same
// wiring Run uses) behind an httptest server and drives the legacy HTTP+SSE
// transport exactly as a client that only speaks SSE would:
//
//  1. open the GET /sse event stream and read the initial "endpoint" event,
//     which carries the session-scoped /message URL;
//  2. POST initialize and tools/list to that URL (each returns 202 Accepted);
//  3. read the JSON-RPC responses back off the SSE stream.
//
// It asserts the same read-only behavioral guarantees as the Streamable HTTP
// test: read tools are exposed, write tools are omitted.
func TestToolsListOverSSE(t *testing.T) {
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		MaxArtifactFileSize: 1 << 20,
		ReadOnly:            true,
	}
	svc, err := gitlabx.NewService(cfg)
	require.NoError(t, err)

	ts := httptest.NewServer(newMux(cfg, svc))
	defer ts.Close()

	// t.Context() is cancelled during test cleanup, which unblocks the SSE
	// reader goroutine and closes the streaming request.
	ctx := t.Context()

	// Open the SSE stream. It stays open for the lifetime of the session and
	// delivers both the endpoint handshake and every JSON-RPC response.
	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/sse", nil)
	require.NoError(t, err)
	sseReq.Header.Set("Accept", "text/event-stream")
	sseResp, err := http.DefaultClient.Do(sseReq)
	require.NoError(t, err)
	defer sseResp.Body.Close()
	require.Equal(t, http.StatusOK, sseResp.StatusCode)

	// Fan the "data:" payload of each SSE event out to a channel so the test
	// can wait for specific JSON-RPC responses without blocking on the read.
	events := make(chan string, 16)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(sseResp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for scanner.Scan() {
			line := scanner.Text()
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				select {
				case events <- strings.TrimSpace(data):
				case <-ctx.Done():
					return
				}
			}
		}
		_ = scanner.Err() // stream closes on cleanup; nothing actionable here
	}()

	// First event is the endpoint handshake: a relative path to POST messages
	// to (e.g. "/message?sessionId=..."), resolved against the test server.
	endpoint := waitForEvent(t, events, func(s string) bool {
		return strings.Contains(s, "/message")
	})
	require.Contains(t, endpoint, "sessionId=", "endpoint event must carry a session ID")
	messageURL := ts.URL + endpoint

	post := func(body string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, messageURL, bytes.NewBufferString(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		// The SSE transport acknowledges POSTs with 202 and streams the real
		// response over the /sse channel opened above.
		require.Equal(t, http.StatusAccepted, resp.StatusCode)
	}

	post(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{` +
		`"protocolVersion":"2024-11-05","capabilities":{},` +
		`"clientInfo":{"name":"integration-test","version":"0.0.1"}}}`)
	waitForEvent(t, events, func(s string) bool {
		return strings.Contains(s, `"id":0`)
	})

	post(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	out := waitForEvent(t, events, func(s string) bool {
		return strings.Contains(s, `"id":1`)
	})

	// Same behavioral guarantees as the Streamable HTTP path: read tools are
	// present over the wire...
	assert.Contains(t, out, "get_merge_request")
	assert.Contains(t, out, "search")
	assert.Contains(t, out, "list_group_projects")
	// ...and write tools must be absent in read-only mode.
	assert.False(t, strings.Contains(out, "approve_merge_request"))
}

// waitForEvent returns the first SSE payload satisfying match, failing the
// test if the stream closes or a timeout elapses first.
func waitForEvent(t *testing.T, events <-chan string, match func(string) bool) string {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatal("SSE stream closed before a matching event arrived")
			}
			if match(ev) {
				return ev
			}
		case <-timeout:
			t.Fatal("timed out waiting for SSE event")
		}
	}
}
