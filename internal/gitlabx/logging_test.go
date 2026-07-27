package gitlabx

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func captureTrace(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	oldLogger, oldLevel := log.Logger, zerolog.GlobalLevel()
	log.Logger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.TraceLevel)
	t.Cleanup(func() {
		log.Logger = oldLogger
		zerolog.SetGlobalLevel(oldLevel)
	})
	return &buf
}

func TestLoggingTransportCountsBytes(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello world")) // 11 bytes
	}))
	defer ts.Close()

	buf := captureTrace(t)
	client := newLoggingHTTPClient(0)

	resp, err := client.Get(ts.URL)
	require.NoError(t, err)
	_, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	out := buf.String()
	assert.Contains(t, out, "[gitlab] request")  // debug
	assert.Contains(t, out, "[gitlab] response") // info
	assert.Contains(t, out, `"resp_bytes":11`)   // measured size
	assert.Contains(t, out, `"status":200`)
	assert.Contains(t, out, `"elapsed"`)
}

func TestRedactHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Bearer secret-token")
	h.Set("Private-Token", "glpat-secret")
	h.Set("Accept", "application/json")

	out := redactHeaders(h)
	assert.Equal(t, "REDACTED", out.Get("Authorization"))
	assert.Equal(t, "REDACTED", out.Get("Private-Token"))
	assert.Equal(t, "application/json", out.Get("Accept"))
	// The original header is untouched.
	assert.Equal(t, "Bearer secret-token", h.Get("Authorization"))
}
