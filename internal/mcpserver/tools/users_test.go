package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

type fakeUsers struct{}

func (fakeUsers) ListUsers(context.Context, string, int) ([]*gitlab.User, error) { return nil, nil }
func (fakeUsers) GetCurrentUser(context.Context) (*gitlab.User, error)           { return nil, nil }
func (fakeUsers) GetUser(context.Context, string) (*gitlab.User, error)          { return nil, nil }
func (fakeUsers) ListUserEvents(context.Context, string, string, int) ([]*gitlab.ContributionEvent, error) {
	return nil, nil
}

func TestRegisterUsersNames(t *testing.T) {
	s := server.NewMCPServer("t", "0")
	names := RegisterUsers(s, fakeUsers{}, &config.Config{})
	assert.ElementsMatch(t, []string{
		"list_users", "get_current_user", "get_user", "get_user_activity",
	}, names)
}
