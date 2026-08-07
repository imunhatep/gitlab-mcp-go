package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

type fakeSearch struct{}

func (f *fakeSearch) Search(context.Context, string, string, string, string, string, int) (any, error) {
	return nil, nil
}

func TestRegisterSearchNames(t *testing.T) {
	s := server.NewMCPServer("t", "0")
	names := RegisterSearch(s, &fakeSearch{}, &config.Config{})
	assert.ElementsMatch(t, []string{"search"}, names)
}
