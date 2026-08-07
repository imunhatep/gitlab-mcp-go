package gitlabx

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// ListUsers lists GitLab users, optionally filtered by a name/username/email
// search substring.
func (s *Service) ListUsers(ctx context.Context, search string, page int) ([]*gitlab.User, error) {
	opts := &gitlab.ListUsersOptions{ListOptions: listOpts(page)}
	if search != "" {
		opts.Search = gitlab.Ptr(search)
	}
	users, _, err := s.client.Users.ListUsers(opts, gitlab.WithContext(ctx))
	return users, mapError(err)
}

// GetCurrentUser returns the user the configured token authenticates as.
func (s *Service) GetCurrentUser(ctx context.Context) (*gitlab.User, error) {
	user, _, err := s.client.Users.CurrentUser(gitlab.WithContext(ctx))
	return user, mapError(err)
}

// GetUser returns a single user by numeric id or username.
func (s *Service) GetUser(ctx context.Context, user string) (*gitlab.User, error) {
	id, err := s.resolveUserID(ctx, user)
	if err != nil {
		return nil, err
	}
	u, _, err := s.client.Users.GetUser(id, gitlab.GetUsersOptions{}, gitlab.WithContext(ctx))
	return u, mapError(err)
}

// ListUserEvents lists a user's contribution activity (GET /users/:id/events),
// most recent first. user may be a numeric id or username. action optionally
// filters by event type (e.g. pushed, merged, commented).
func (s *Service) ListUserEvents(ctx context.Context, user, action string, page int) ([]*gitlab.ContributionEvent, error) {
	id, err := s.resolveUserID(ctx, user)
	if err != nil {
		return nil, err
	}
	opts := &gitlab.ListContributionEventsOptions{
		ListOptions: listOpts(page),
		Sort:        gitlab.Ptr("desc"),
	}
	if action != "" {
		opts.Action = gitlab.Ptr(gitlab.EventTypeValue(action))
	}
	events, _, err := s.client.Users.ListUserContributionEvents(id, opts, gitlab.WithContext(ctx))
	return events, mapError(err)
}

// resolveUserID turns a numeric id or username into a numeric user id. The
// /users/:id/events and /users/:id endpoints require the numeric id, so a
// username is looked up via ListUsers first.
func (s *Service) resolveUserID(ctx context.Context, user string) (int64, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		return 0, fmt.Errorf("%w: user is required", ErrValidation)
	}
	if id, err := strconv.ParseInt(user, 10, 64); err == nil {
		return id, nil
	}
	username := strings.TrimPrefix(user, "@")
	users, _, err := s.client.Users.ListUsers(
		&gitlab.ListUsersOptions{Username: gitlab.Ptr(username)},
		gitlab.WithContext(ctx),
	)
	if err != nil {
		return 0, mapError(err)
	}
	if len(users) == 0 {
		return 0, fmt.Errorf("%w: no user found with username %q", ErrNotFound, username)
	}
	return users[0].ID, nil
}
