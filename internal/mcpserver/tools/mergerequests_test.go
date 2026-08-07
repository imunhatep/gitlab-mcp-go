package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
)

type fakeMRs struct{}

func (fakeMRs) ListMergeRequests(context.Context, string, string, int) ([]*gitlab.BasicMergeRequest, error) {
	return nil, nil
}
func (fakeMRs) GetMergeRequest(context.Context, string, int) (*gitlab.MergeRequest, error) {
	return nil, nil
}
func (fakeMRs) GetMergeRequestChanges(context.Context, string, int) ([]*gitlab.MergeRequestDiff, error) {
	return nil, nil
}
func (fakeMRs) GetMergeRequestDiscussions(context.Context, string, int) ([]*gitlab.Discussion, error) {
	return nil, nil
}
func (fakeMRs) GetMergeRequestApprovals(context.Context, string, int) (*gitlab.MergeRequestApprovals, error) {
	return nil, nil
}
func (fakeMRs) CreateMergeRequestNote(context.Context, string, int, string) (*gitlab.Note, error) {
	return nil, nil
}
func (fakeMRs) ApproveMergeRequest(context.Context, string, int) (*gitlab.MergeRequestApprovals, error) {
	return nil, nil
}
func (fakeMRs) UnapproveMergeRequest(context.Context, string, int) error { return nil }
func (fakeMRs) CreateMergeRequest(context.Context, string, string, string, string, string) (*gitlab.MergeRequest, error) {
	return nil, nil
}
func (fakeMRs) UpdateMergeRequest(context.Context, string, int, string, string, string) (*gitlab.MergeRequest, error) {
	return nil, nil
}

func TestRegisterMergeRequestsReadOnlyGating(t *testing.T) {
	ro := RegisterMergeRequests(server.NewMCPServer("t", "0"), fakeMRs{}, &config.Config{ReadOnly: true})
	for _, w := range []string{"create_merge_request_note", "approve_merge_request", "unapprove_merge_request", "create_merge_request", "update_merge_request"} {
		assert.NotContains(t, ro, w)
	}
	assert.Contains(t, ro, "get_merge_request")

	rw := RegisterMergeRequests(server.NewMCPServer("t", "0"), fakeMRs{}, &config.Config{ReadOnly: false})
	assert.Contains(t, rw, "create_merge_request_note")
	assert.Contains(t, rw, "approve_merge_request")
	assert.Contains(t, rw, "unapprove_merge_request")
	assert.Contains(t, rw, "create_merge_request")
	assert.Contains(t, rw, "update_merge_request")
}
