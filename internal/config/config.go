// Package config holds server configuration and its validation.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// Config is the fully-resolved server configuration.
type Config struct {
	GitLabURL           string
	GitLabToken         string
	Listen              string
	RequestTimeout      time.Duration
	MaxArtifactFileSize int64
	MaxLogScanBytes     int64
	ReadOnly            bool
	Verbose             int
}

// FromCommand builds a Config from the serve command's flags.
func FromCommand(cmd *cli.Command) *Config {
	return &Config{
		GitLabURL:           strings.TrimRight(cmd.String("gitlab-url"), "/"),
		GitLabToken:         cmd.String("gitlab-token"),
		Listen:              cmd.String("listen"),
		RequestTimeout:      cmd.Duration("request-timeout"),
		MaxArtifactFileSize: cmd.Int64("max-artifact-file-size"),
		MaxLogScanBytes:     cmd.Int64("max-log-scan-bytes"),
		ReadOnly:            cmd.Bool("read-only"),
		Verbose:             cmd.Int("verbose"),
	}
}

// Validate fails fast on missing or malformed required settings.
func (c *Config) Validate() error {
	if c.GitLabURL == "" {
		return errors.New("GITLAB_URL (--gitlab-url) is required")
	}
	if c.GitLabToken == "" {
		return errors.New("GITLAB_TOKEN (--gitlab-token) is required")
	}
	u, err := url.Parse(c.GitLabURL)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return fmt.Errorf("GITLAB_URL must be an absolute URL, got %q", c.GitLabURL)
	}
	if c.MaxArtifactFileSize <= 0 {
		return errors.New("--max-artifact-file-size must be positive")
	}
	if c.MaxLogScanBytes <= 0 {
		return errors.New("--max-log-scan-bytes must be positive")
	}
	return nil
}

// Host returns the lowercased hostname (no port) of GitLabURL.
func (c *Config) Host() (string, error) {
	u, err := url.Parse(c.GitLabURL)
	if err != nil {
		return "", err
	}
	return strings.ToLower(u.Hostname()), nil
}
