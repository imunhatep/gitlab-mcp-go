package gitlabx

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestListJobArtifacts(t *testing.T) {
	archive := zipBytes(t, map[string]string{"report.txt": "ok", "coverage/index.html": "<html>"})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/5/artifacts")
		_, _ = w.Write(archive)
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	entries, truncated, err := svc.ListJobArtifacts(context.Background(), "group/repo", 5, 1<<20)
	require.NoError(t, err)
	assert.False(t, truncated)
	assert.Len(t, entries, 2)
}

func TestGetArtifactFileBinaryBase64(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/5/artifacts/bin/data")
		_, _ = w.Write([]byte{0xff, 0xfe, 0x00})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	fc, err := svc.GetArtifactFile(context.Background(), "group/repo", 5, "bin/data", 1<<20)
	require.NoError(t, err)
	assert.Equal(t, "base64", fc.Encoding)
}
