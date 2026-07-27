package gitlabx

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetJobLogTailTruncates(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/7/trace")
		_, _ = w.Write([]byte("0123456789"))
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	log, err := svc.GetJobLog(context.Background(), "group/repo", 7, 4)
	require.NoError(t, err)
	assert.True(t, log.Truncated)
	assert.Equal(t, "6789", log.Content) // tail kept
	assert.Equal(t, 10, log.Bytes)
}

func TestCompactJobLog(t *testing.T) {
	var body strings.Builder
	for i := range 50 {
		fmt.Fprintf(&body, "Downloading dep-%d\n", i)
	}
	body.WriteString("ERROR: something broke\n")

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/jobs/7/trace")
		_, _ = w.Write([]byte(body.String()))
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	s, err := svc.CompactJobLog(context.Background(), "group/repo", 7, 1<<20, 100)
	require.NoError(t, err)
	assert.Equal(t, 51, s.TotalLines)
	require.NotEmpty(t, s.Clusters)
	// The 50 download lines collapse into the top-ranked template.
	assert.Equal(t, 50, s.Clusters[0].Count)
	assert.Contains(t, s.Clusters[0].Template, "Downloading")
}

func TestCompactJobLogHostMismatch(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()
	_, err := svc.CompactJobLog(context.Background(), "https://other.com/g/r", 1, 1<<20, 100)
	assert.ErrorIs(t, err, ErrHostMismatch)
}

func TestListPipelineBridgesReturnsDownstream(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/pipelines/42/bridges")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"name":"trigger-child","status":"success",
			"downstream_pipeline":{"id":99,"status":"running","web_url":"https://x/y/-/pipelines/99"}}]`))
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	bridges, err := svc.ListPipelineBridges(context.Background(), "group/repo", 42)
	require.NoError(t, err)
	require.Len(t, bridges, 1)
	assert.Equal(t, "trigger-child", bridges[0].Name)
	require.NotNil(t, bridges[0].DownstreamPipeline)
	assert.Equal(t, int64(99), bridges[0].DownstreamPipeline.ID)
}

func TestGetPipelineHostMismatch(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()
	_, err := svc.GetPipeline(context.Background(), "https://other.com/g/r", 1)
	assert.ErrorIs(t, err, ErrHostMismatch)
}
