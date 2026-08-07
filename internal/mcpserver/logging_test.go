package mcpserver

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syncBuffer is a bytes.Buffer safe for concurrent use: log lines are written
// from server goroutines while the test reads them.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureTrace redirects the global logger to a buffer at trace level for the
// duration of the test.
func captureTrace(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	oldLogger, oldLevel := log.Logger, zerolog.GlobalLevel()
	log.Logger = zerolog.New(buf)
	zerolog.SetGlobalLevel(zerolog.TraceLevel)
	t.Cleanup(func() {
		log.Logger = oldLogger
		zerolog.SetGlobalLevel(oldLevel)
	})
	return buf
}

func TestContentSizeSumsToolText(t *testing.T) {
	res := mcp.NewToolResultText("hello world") // 11 bytes
	assert.Equal(t, 11, contentSize(res))

	// Non-tool results fall back to their JSON encoding.
	assert.Equal(t, len(`{"a":1}`), contentSize(struct {
		A int `json:"a"`
	}{A: 1}))
}

func TestMCPLoggerResponseLine(t *testing.T) {
	buf := captureTrace(t)

	l := &mcpLogger{}
	req := &mcp.CallToolRequest{}
	req.Params.Name = "get_job_log_compacted"
	result := mcp.NewToolResultText("some log content")

	l.onBefore(context.Background(), 1, mcp.MethodToolsCall, req)
	l.onSuccess(context.Background(), 1, mcp.MethodToolsCall, req, result)

	out := buf.String()
	// info response line carries method, tool name and the content size.
	assert.Contains(t, out, "[mcp] response")
	assert.Contains(t, out, `"tool":"get_job_log_compacted"`)
	assert.Contains(t, out, `"resp_bytes":16`) // len("some log content")
	assert.Contains(t, out, `"elapsed"`)
	// debug request line and trace payload line are present at trace level.
	assert.Contains(t, out, "[mcp] request")
	assert.Contains(t, out, "[mcp] response content")
}

func TestMCPLoggerErrorLine(t *testing.T) {
	buf := captureTrace(t)
	l := &mcpLogger{}
	l.onError(context.Background(), 2, mcp.MethodToolsCall, nil, assert.AnError)
	assert.Contains(t, buf.String(), "[mcp] error")
}

func TestLogHTTPRequestResponse(t *testing.T) {
	buf := captureTrace(t)

	// A handler that flushes so we also confirm the wrapper preserves Flush.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		assert.Equal(t, `{"jsonrpc":"2.0"}`, string(body), "body must reach the handler intact")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	})

	ts := httptest.NewServer(logHTTP("streamable-http", inner))
	defer ts.Close()

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer super-secret")
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()

	// Close waits for in-flight handlers, so the response log line — emitted
	// after the inner handler returns — is guaranteed to be in the buffer.
	ts.Close()

	out := buf.String()
	// request (debug) + response (info) tagged with the transport.
	assert.Contains(t, out, `"transport":"streamable-http"`)
	assert.Contains(t, out, `"http_method":"POST"`)
	assert.Contains(t, out, `"path":"/mcp"`)
	assert.Contains(t, out, `"remote":"203.0.113.7"`) // first X-Forwarded-For hop
	assert.Contains(t, out, `"status":200`)
	assert.Contains(t, out, `"resp_bytes":4`) // "pong"
	// trace detail: body captured, credentials redacted.
	assert.Contains(t, out, `[mcp] http request detail`)
	assert.Contains(t, out, `{\"jsonrpc\":\"2.0\"}`)
	assert.Contains(t, out, "REDACTED")
	assert.NotContains(t, out, "super-secret")
}
