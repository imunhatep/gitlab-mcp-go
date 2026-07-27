package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func TestSearchProjectsGlobal(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "projects", r.URL.Query().Get("scope"))
		assert.Equal(t, "foo", r.URL.Query().Get("search"))
		assert.Contains(t, r.URL.EscapedPath(), "/search")
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "name": "foo"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.Search(context.Background(), "projects", "foo", "", "", "", 1)
	require.NoError(t, err)
	projects, ok := got.([]*gitlab.Project)
	require.True(t, ok)
	assert.Len(t, projects, 1)
}

func TestSearchBlobsByGroup(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "blobs", r.URL.Query().Get("scope"))
		assert.Equal(t, "needle", r.URL.Query().Get("search"))
		assert.Contains(t, r.URL.EscapedPath(), url.PathEscape("prod-ops/terraform-projects"))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"basename": "x"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.Search(context.Background(), "blobs", "needle", "prod-ops/terraform-projects", "", "", 1)
	require.NoError(t, err)
	blobs, ok := got.([]*gitlab.Blob)
	require.True(t, ok)
	assert.Len(t, blobs, 1)
}

func TestSearchIssuesByProject(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "issues", r.URL.Query().Get("scope"))
		assert.Contains(t, r.URL.EscapedPath(), "group%2Frepo")
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.Search(context.Background(), "issues", "bug", "", "group/repo", "", 1)
	require.NoError(t, err)
	issues, ok := got.([]*gitlab.Issue)
	require.True(t, ok)
	assert.Len(t, issues, 1)
}

func failIfCalled(t *testing.T) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("unexpected HTTP request")
	})
}

func TestSearchEmptyQuery(t *testing.T) {
	svc, ts := newTestService(t, failIfCalled(t))
	defer ts.Close()

	_, err := svc.Search(context.Background(), "projects", "", "", "", "", 1)
	assert.ErrorIs(t, err, ErrValidation)
}

func TestSearchProjectsScopeUnsupportedAtProjectLevel(t *testing.T) {
	svc, ts := newTestService(t, failIfCalled(t))
	defer ts.Close()

	_, err := svc.Search(context.Background(), "projects", "foo", "", "group/repo", "", 1)
	assert.ErrorIs(t, err, ErrValidation)
}

func TestSearchNotesRequiresProjectLevel(t *testing.T) {
	svc, ts := newTestService(t, failIfCalled(t))
	defer ts.Close()

	_, err := svc.Search(context.Background(), "notes", "foo", "", "", "", 1)
	assert.ErrorIs(t, err, ErrValidation)
}

func TestSearchSnippetTitlesUnsupportedAtGroupLevel(t *testing.T) {
	svc, ts := newTestService(t, failIfCalled(t))
	defer ts.Close()

	_, err := svc.Search(context.Background(), "snippet_titles", "foo", "prod-ops", "", "", 1)
	assert.ErrorIs(t, err, ErrValidation)
}

func TestSearchUnknownScope(t *testing.T) {
	svc, ts := newTestService(t, failIfCalled(t))
	defer ts.Close()

	_, err := svc.Search(context.Background(), "bogus", "foo", "", "", "", 1)
	assert.ErrorIs(t, err, ErrValidation)
}
