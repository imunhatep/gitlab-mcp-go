package gitlabx

import (
	"fmt"
	"net/url"
	"strings"
)

// ResolveProject validates a caller-supplied project reference against the
// configured GitLab host and returns the "group/.../repo" path that the GitLab
// client accepts as a project identifier.
//
// Accepted forms: "group/repo", an https URL, or an "git@host:group/repo.git"
// SSH remote. A reference carrying a different host yields ErrHostMismatch.
func ResolveProject(configuredHost, project string) (string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return "", fmt.Errorf("%w: empty project reference", ErrValidation)
	}

	host, path, err := splitRef(project)
	if err != nil {
		return "", fmt.Errorf("%w: malformed project reference %q", ErrValidation, project)
	}
	if host != "" && !strings.EqualFold(host, configuredHost) {
		return "", fmt.Errorf("%w: %q targets %q, server is configured for %q",
			ErrHostMismatch, project, host, configuredHost)
	}

	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	if !strings.Contains(path, "/") {
		return "", fmt.Errorf("%w: %q is not a group/project path", ErrValidation, project)
	}
	return path, nil
}

// ResolveGroup validates a caller-supplied group reference against the
// configured GitLab host and returns the path that the GitLab client accepts
// as a group identifier.
//
// Unlike ResolveProject, a single path segment is valid here: top-level
// GitLab groups have no parent, so "prod-ops" (or a numeric group id such as
// "1282") is a legitimate group reference on its own. Accepted forms are a
// bare path, an https URL, or an "git@host:group/subgroup" SSH-style
// reference. A reference carrying a different host yields ErrHostMismatch.
func ResolveGroup(configuredHost, group string) (string, error) {
	group = strings.TrimSpace(group)
	if group == "" {
		return "", fmt.Errorf("%w: empty group reference", ErrValidation)
	}

	host, path, err := splitRef(group)
	if err != nil {
		return "", fmt.Errorf("%w: malformed group reference %q", ErrValidation, group)
	}
	if host != "" && !strings.EqualFold(host, configuredHost) {
		return "", fmt.Errorf("%w: %q targets %q, server is configured for %q",
			ErrHostMismatch, group, host, configuredHost)
	}

	path = strings.Trim(path, "/")
	if path == "" {
		return "", fmt.Errorf("%w: %q is not a valid group reference", ErrValidation, group)
	}
	return path, nil
}

// splitRef returns the host (if any) and the raw path portion of a reference.
//
// A ref beginning with "http://", "https://", or "git@" explicitly declares a
// host-bearing form; if it cannot be parsed into a host, splitRef returns an
// error rather than silently falling back to bare-path handling, so the
// caller's host guard fails closed instead of open.
func splitRef(ref string) (host, path string, err error) {
	switch {
	case strings.HasPrefix(ref, "http://"), strings.HasPrefix(ref, "https://"):
		u, err := url.Parse(ref)
		if err != nil {
			return "", "", fmt.Errorf("invalid URL %q: %w", ref, err)
		}
		return u.Hostname(), u.Path, nil
	case strings.HasPrefix(ref, "git@"):
		// git@host:group/repo.git
		rest := strings.TrimPrefix(ref, "git@")
		h, p, ok := strings.Cut(rest, ":")
		if !ok {
			return "", "", fmt.Errorf("invalid SSH reference %q: missing host separator", ref)
		}
		return h, p, nil
	default:
		return "", ref, nil
	}
}
