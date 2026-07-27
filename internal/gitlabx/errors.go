package gitlabx

import (
	"errors"
	"fmt"
	"net/http"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// Sentinel domain errors returned by the service layer.
var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrHostMismatch = errors.New("project host does not match configured GITLAB_URL")
	ErrValidation   = errors.New("invalid argument")
)

// mapError converts a GitLab API error into a domain sentinel, preserving the
// original message for context.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	var resp *gitlab.ErrorResponse
	if errors.As(err, &resp) && resp.Response != nil {
		switch resp.Response.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: %s", ErrNotFound, err)
		case http.StatusUnauthorized:
			return fmt.Errorf("%w: %s", ErrUnauthorized, err)
		case http.StatusForbidden:
			return fmt.Errorf("%w: %s", ErrForbidden, err)
		}
	}
	return err
}
