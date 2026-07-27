package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMergeRequest(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/projects/group%2Frepo/merge_requests/3")
		_ = json.NewEncoder(w).Encode(map[string]any{"iid": 3, "title": "Fix"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	mr, err := svc.GetMergeRequest(context.Background(), "group/repo", 3)
	require.NoError(t, err)
	assert.EqualValues(t, 3, mr.IID)
}

func TestCreateMergeRequestNotePostsBody(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.Path, "/merge_requests/3/notes")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 99, "body": "lgtm"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	n, err := svc.CreateMergeRequestNote(context.Background(), "group/repo", 3, "lgtm")
	require.NoError(t, err)
	assert.Equal(t, "lgtm", n.Body)
}

func TestListMergeRequestsSetsState(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/projects/group%2Frepo/merge_requests")
		assert.Equal(t, "opened", r.URL.Query().Get("state"))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"iid": 1, "title": "A"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	mrs, err := svc.ListMergeRequests(context.Background(), "group/repo", "opened", 1)
	require.NoError(t, err)
	require.Len(t, mrs, 1)
	assert.EqualValues(t, 1, mrs[0].IID)
}

func TestUnapproveMergeRequestHostMismatch(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()
	err := svc.UnapproveMergeRequest(context.Background(), "https://other.com/g/r", 1)
	assert.ErrorIs(t, err, ErrHostMismatch)
}

func TestCreateMergeRequestPostsBranches(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.EscapedPath(), "/projects/group%2Frepo/merge_requests")
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "feature", body["source_branch"])
		assert.Equal(t, "main", body["target_branch"])
		_ = json.NewEncoder(w).Encode(map[string]any{"iid": 5, "title": "New MR"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	mr, err := svc.CreateMergeRequest(context.Background(), "group/repo", "feature", "main", "New MR", "")
	require.NoError(t, err)
	assert.EqualValues(t, 5, mr.IID)
}
