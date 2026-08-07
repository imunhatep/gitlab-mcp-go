package gitlabx

import (
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

// Service wraps the GitLab client with host-guarded project resolution.
type Service struct {
	client *gitlab.Client
	cfg    *config.Config
	host   string
}

// NewService constructs a GitLab client from configuration.
func NewService(cfg *config.Config) (*Service, error) {
	host, err := cfg.Host()
	if err != nil {
		return nil, err
	}
	opts := []gitlab.ClientOptionFunc{
		gitlab.WithBaseURL(cfg.GitLabURL),
		gitlab.WithHTTPClient(newLoggingHTTPClient(cfg.RequestTimeout)),
	}
	client, err := gitlab.NewClient(cfg.GitLabToken, opts...)
	if err != nil {
		return nil, err
	}
	return &Service{client: client, cfg: cfg, host: host}, nil
}

// resolve validates the project reference against the configured host and
// returns the "group/.../repo" path used as a GitLab project identifier.
func (s *Service) resolve(project string) (string, error) {
	return ResolveProject(s.host, project)
}

// resolveGroup validates the group reference against the configured host and
// returns the path used as a GitLab group identifier.
func (s *Service) resolveGroup(group string) (string, error) {
	return ResolveGroup(s.host, group)
}

// gitlabClientForTest builds a client pointed at an arbitrary base URL.
// Exported-for-test only within the package.
func gitlabClientForTest(baseURL string) (*gitlab.Client, error) {
	return gitlab.NewClient("tok", gitlab.WithBaseURL(baseURL))
}
