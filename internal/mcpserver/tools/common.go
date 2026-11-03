// Package tools registers MCP tools backed by the GitLab service.
package tools

import (
	"encoding/json"

	"github.com/mark3labs/mcp-go/mcp"
)

// jsonResult encodes v as the tool result, with secrets redacted. Every tool
// must return through here or errResult so nothing bypasses redaction.
func jsonResult(v any) (*mcp.CallToolResult, error) {
	clean, err := redactJSON(v)
	if err != nil {
		return mcp.NewToolResultError("failed to encode result: " + err.Error()), nil
	}
	b, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return mcp.NewToolResultError("failed to encode result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

func errResult(err error) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultError(redactString(err.Error())), nil
}

// optPage reads an optional 1-based "page" argument, defaulting to 1.
func optPage(req mcp.CallToolRequest) int {
	p := req.GetInt("page", 1)
	if p < 1 {
		return 1
	}
	return p
}
