package gitlabx

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// newTestService returns a Service whose client talks to the given handler.
func newTestService(t *testing.T, h http.Handler) (*Service, *httptest.Server) {
	t.Helper()
	ts := httptest.NewServer(h)
	cfg := &config.Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		MaxArtifactFileSize: 1 << 20,
	}
	svc, err := NewService(cfg)
	require.NoError(t, err)
	// Re-point the client at the stub while keeping the guard host.
	svc.client, err = gitlabClientForTest(ts.URL)
	require.NoError(t, err)
	return svc, ts
}

func TestGetFileDecodesAndTruncates(t *testing.T) {
	body := "hello world"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/projects/group%2Frepo/repository/files/README%2Emd")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"file_path": "README.md",
			"size":      len(body),
			"encoding":  "base64",
			"content":   base64.StdEncoding.EncodeToString([]byte(body)),
		})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetFile(context.Background(), "group/repo", "README.md", "main", 5)
	require.NoError(t, err)
	assert.True(t, got.Truncated)
	assert.Equal(t, "text", got.Encoding)
	assert.Equal(t, "hello", got.Content)
}

func TestGetFileBinaryBase64(t *testing.T) {
	raw := []byte{0xff, 0xfe, 0x00}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/projects/group%2Frepo/repository/files/bin%2Fdata")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"file_path": "bin/data",
			"size":      len(raw),
			"encoding":  "base64",
			"content":   base64.StdEncoding.EncodeToString(raw),
		})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetFile(context.Background(), "group/repo", "bin/data", "main", 1<<20)
	require.NoError(t, err)
	assert.Equal(t, "base64", got.Encoding)
	assert.Equal(t, base64.StdEncoding.EncodeToString(raw), got.Content)
}

func TestListGroupProjects(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "prod-ops%2Fterraform-projects")
		assert.Equal(t, "true", r.URL.Query().Get("include_subgroups"))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "name": "foo"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.ListGroupProjects(context.Background(), "prod-ops/terraform-projects", true, "", 1)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestListGroupProjectsExcludeSubgroups(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "prod-ops%2Fterraform-projects")
		assert.Equal(t, "false", r.URL.Query().Get("include_subgroups"))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "name": "foo"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.ListGroupProjects(context.Background(), "prod-ops/terraform-projects", false, "", 1)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestGetFileHostMismatch(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()
	_, err := svc.GetFile(context.Background(), "https://other.com/group/repo", "x", "main", 10)
	assert.ErrorIs(t, err, ErrHostMismatch)
}
