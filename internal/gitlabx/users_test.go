package gitlabx

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListUsers(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/users")
		assert.Equal(t, "jane", r.URL.Query().Get("search"))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 7, "username": "jane.doe"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.ListUsers(context.Background(), "jane", 1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "jane.doe", got[0].Username)
}

func TestGetCurrentUser(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.EscapedPath(), "/user")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "username": "bot"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetCurrentUser(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "bot", got.Username)
}

func TestGetUserByID(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v4/users/42", r.URL.EscapedPath())
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "username": "jane.doe"})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetUser(context.Background(), "42")
	require.NoError(t, err)
	assert.Equal(t, int64(42), got.ID)
}

func TestGetUserByUsername(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/api/v4/users":
			assert.Equal(t, "jane.doe", r.URL.Query().Get("username"))
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 42, "username": "jane.doe"}})
		case "/api/v4/users/42":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "username": "jane.doe"})
		default:
			t.Fatalf("unexpected path %s", r.URL.EscapedPath())
		}
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.GetUser(context.Background(), "@jane.doe")
	require.NoError(t, err)
	assert.Equal(t, int64(42), got.ID)
}

func TestGetUserUnknownUsername(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	_, err := svc.GetUser(context.Background(), "ghost")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestListUserEvents(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v4/users/42/events", r.URL.EscapedPath())
		assert.Equal(t, "pushed", r.URL.Query().Get("action"))
		assert.Equal(t, "desc", r.URL.Query().Get("sort"))
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "action_name": "pushed to"}})
	})
	svc, ts := newTestService(t, h)
	defer ts.Close()

	got, err := svc.ListUserEvents(context.Background(), "42", "pushed", 1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "pushed to", got[0].ActionName)
}

func TestResolveUserIDEmpty(t *testing.T) {
	svc, ts := newTestService(t, http.NotFoundHandler())
	defer ts.Close()

	_, err := svc.GetUser(context.Background(), "   ")
	assert.ErrorIs(t, err, ErrValidation)
}
