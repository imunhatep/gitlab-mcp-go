package gitlabx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// TestRequestTimeoutIsApplied guards that cfg.RequestTimeout is wired into the
// GitLab client's HTTP timeout (it was previously parsed but never applied).
func TestRequestTimeoutIsApplied(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slow.Close()

	cfg := &config.Config{
		GitLabURL:      slow.URL,
		GitLabToken:    "tok",
		RequestTimeout: 50 * time.Millisecond,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	start := time.Now()
	_, _, err = svc.client.Projects.ListProjects(nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected a timeout error, got nil")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "timeout") &&
		!strings.Contains(strings.ToLower(err.Error()), "deadline") &&
		!strings.Contains(err.Error(), "Client.Timeout") {
		t.Fatalf("expected timeout error, got: %v", err)
	}
	if elapsed > 400*time.Millisecond {
		t.Fatalf("timeout did not fire promptly, took %s", elapsed)
	}
	t.Logf("OK: request errored after %s with: %v", elapsed, err)
}
