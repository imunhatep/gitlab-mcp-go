package tools

import (
	"errors"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
)

// Fake credentials, assembled so no literal token sits in the source.
var (
	fakeRunnersToken = "GR1348941" + "fakeRunnerRegToken1"
	fakePAT          = "glpat-" + "fakePersonalToken123"
	fakeRunnerAuth   = "glrt-" + "fakeRunnerAuthToken"
)

func resultText(t *testing.T, r *mcp.CallToolResult) string {
	t.Helper()
	require.Len(t, r.Content, 1)
	tc, ok := mcp.AsTextContent(r.Content[0])
	require.True(t, ok)
	return tc.Text
}

func TestJSONResultRedactsProjectSecrets(t *testing.T) {
	projects := []*gitlab.Project{{
		ID:                     9007199254740993, // > 2^53: must survive the round trip exactly
		PathWithNamespace:      "team/app",
		RunnersToken:           fakeRunnersToken,
		ImportURL:              "https://oauth2:" + fakePAT + "@github.example.com/org/app.git",
		CIJobTokenScopeEnabled: true,
		ForkedFromProject: &gitlab.ForkParent{
			PathWithNamespace: "team/upstream",
		},
	}}

	out := resultText(t, must(jsonResult(projects)))

	assert.NotContains(t, out, fakeRunnersToken)
	assert.NotContains(t, out, fakePAT)
	assert.Contains(t, out, `"runners_token": "[REDACTED]"`)
	assert.Contains(t, out, `"import_url": "https://oauth2:[REDACTED]@github.example.com/org/app.git"`)
	assert.Contains(t, out, `"ci_job_token_scope_enabled": true`)
	assert.Contains(t, out, `"id": 9007199254740993`)
	assert.Contains(t, out, `"team/upstream"`)
}

func TestJSONResultRedactsNestedProjectInJob(t *testing.T) {
	jobs := []*gitlab.Job{{ID: 1, Project: &gitlab.Project{RunnersToken: fakeRunnersToken}}}

	out := resultText(t, must(jsonResult(jobs)))

	assert.NotContains(t, out, fakeRunnersToken)
	assert.Contains(t, out, `"runners_token": "[REDACTED]"`)
}

func TestJSONResultRedactsGroupAndRunnerTokens(t *testing.T) {
	out := resultText(t, must(jsonResult(map[string]any{
		"groups":  []*gitlab.Group{{ID: 1, RunnersToken: fakeRunnersToken}},
		"runners": []*gitlab.Runner{{ID: 2, Token: fakeRunnerAuth}},
		"details": &gitlab.RunnerDetails{ID: 3, Token: fakeRunnerAuth},
	})))

	assert.NotContains(t, out, fakeRunnersToken)
	assert.NotContains(t, out, fakeRunnerAuth)
	assert.Contains(t, out, `"token_expires_at"`, "non-secret token metadata is kept")
}

func TestJSONResultKeepsEmptySecretFields(t *testing.T) {
	out := resultText(t, must(jsonResult(&gitlab.Project{ID: 1})))
	assert.Contains(t, out, `"runners_token": ""`)
}

func TestJSONResultScrubsTokensInFreeText(t *testing.T) {
	log := &gitlabx.FileContent{Content: "export TOKEN=" + fakePAT + "\n" +
		"register --token " + fakeRunnersToken + "\n" +
		"git clone https://ci:hunter2@gitlab.example.com/a/b.git\n" +
		"see https://gitlab.example.com/a/b and glpat-short"}

	out := resultText(t, must(jsonResult(log)))

	assert.NotContains(t, out, fakePAT)
	assert.NotContains(t, out, fakeRunnersToken)
	assert.NotContains(t, out, "hunter2")
	assert.Contains(t, out, "export TOKEN=glpat-[REDACTED]")
	assert.Contains(t, out, "register --token GR1348941[REDACTED]")
	assert.Contains(t, out, "https://ci:[REDACTED]@gitlab.example.com/a/b.git")
	assert.Contains(t, out, "see https://gitlab.example.com/a/b and glpat-short")
}

func TestErrResultScrubsTokens(t *testing.T) {
	out := resultText(t, must(errResult(errors.New("bad token "+fakePAT))))
	assert.NotContains(t, out, fakePAT)
}

func TestIsSecretKey(t *testing.T) {
	for _, k := range []string{"token", "runners_token", "registration_token", "password", "auth_password", "secret", "webhook_secret", "Token"} {
		assert.True(t, isSecretKey(k), k)
	}
	for _, k := range []string{"token_expires_at", "ci_job_token_scope_enabled", "runner_token_expiration_interval", "tokens", "description"} {
		assert.False(t, isSecretKey(k), k)
	}
}

func must(r *mcp.CallToolResult, err error) *mcp.CallToolResult {
	if err != nil {
		panic(err)
	}
	return r
}
