package gitlabx

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveProject(t *testing.T) {
	const host = "gitlab.example.com"
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{"bare path", "group/repo", "group/repo", nil},
		{"nested path", "group/sub/repo", "group/sub/repo", nil},
		{"https url", "https://gitlab.example.com/group/repo", "group/repo", nil},
		{"https url .git", "https://gitlab.example.com/group/repo.git", "group/repo", nil},
		{"ssh url", "git@gitlab.example.com:group/sub/repo.git", "group/sub/repo", nil},
		{"host case-insensitive", "https://GitLab.Example.com/group/repo", "group/repo", nil},
		{"url with port", "https://gitlab.example.com:8443/group/repo", "group/repo", nil},
		{"wrong host https", "https://gitlab.other.com/group/repo", "", ErrHostMismatch},
		{"wrong host ssh", "git@gitlab.other.com:group/repo.git", "", ErrHostMismatch},
		{"empty", "", "", ErrValidation},
		{"no namespace", "repo", "", ErrValidation},
		{"malformed url invalid port", "https://gitlab.example.com:port/group/repo", "", ErrValidation},
		{"malformed ssh no colon", "git@gitlab.other.com/group/repo", "", ErrValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveProject(host, tt.input)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.True(t, errors.Is(err, tt.wantErr), "got %v", err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolveGroup(t *testing.T) {
	const host = "gitlab.example.com"
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{"subgroup path", "prod-ops/terraform-projects", "prod-ops/terraform-projects", nil},
		{"top-level group", "prod-ops", "prod-ops", nil},
		{"numeric id", "1282", "1282", nil},
		{"https url matching host", "https://gitlab.example.com/prod-ops/terraform-projects", "prod-ops/terraform-projects", nil},
		{"wrong host https", "https://other.com/prod-ops", "", ErrHostMismatch},
		{"empty", "", "", ErrValidation},
		{"whitespace", "   ", "", ErrValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveGroup(host, tt.input)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.True(t, errors.Is(err, tt.wantErr), "got %v", err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestResolveGroup_AllowsSingleSegment explicitly documents the key
// difference from ResolveProject: a single-segment, top-level group path
// (no "/") is valid for groups, since top-level GitLab groups have no parent.
func TestResolveGroup_AllowsSingleSegment(t *testing.T) {
	got, err := ResolveGroup("gitlab.example.com", "prod-ops")
	require.NoError(t, err)
	assert.Equal(t, "prod-ops", got)
}
