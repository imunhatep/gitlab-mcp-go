package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMergeRequestSettings(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/projects/group%2Frepo")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":                                    1,
			"merge_method":                          "ff",
			"only_allow_merge_if_pipeline_succeeds": true,
			"only_allow_merge_if_all_discussions_are_resolved": false,
			"squash_option":          "default_on",
			"approvals_before_merge": 2,
		})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetMergeRequestSettings(context.Background(), "group/repo")
	require.NoError(t, err)
	assert.Equal(t, "ff", got.MergeMethod)
	assert.True(t, got.OnlyAllowMergeIfPipelineSucceeds)
	assert.False(t, got.OnlyAllowMergeIfAllDiscussionsAreResolved)
	assert.Equal(t, "default_on", got.SquashOption)
	assert.Equal(t, 2, got.ApprovalsBeforeMerge)
}
