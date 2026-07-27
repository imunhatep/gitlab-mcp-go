package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func base() *Config {
	return &Config{
		GitLabURL:           "https://gitlab.example.com",
		GitLabToken:         "tok",
		Listen:              "127.0.0.1:8080",
		RequestTimeout:      30 * time.Second,
		MaxArtifactFileSize: 5 << 20,
		MaxLogScanBytes:     10 << 20,
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"ok", func(*Config) {}, ""},
		{"missing url", func(c *Config) { c.GitLabURL = "" }, "GITLAB_URL"},
		{"missing token", func(c *Config) { c.GitLabToken = "" }, "GITLAB_TOKEN"},
		{"relative url", func(c *Config) { c.GitLabURL = "gitlab.example.com" }, "absolute"},
		{"bad size", func(c *Config) { c.MaxArtifactFileSize = 0 }, "max-artifact-file-size"},
		{"bad log scan size", func(c *Config) { c.MaxLogScanBytes = 0 }, "max-log-scan-bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := base()
			tt.mutate(c)
			err := c.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestHost(t *testing.T) {
	c := base()
	c.GitLabURL = "https://GitLab.Example.com:443/path"
	h, err := c.Host()
	require.NoError(t, err)
	assert.Equal(t, "gitlab.example.com", h)
}
