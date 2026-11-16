// Package mcpserver builds and runs the MCP HTTP server.
package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"github.com/rs/zerolog/log"

	"github.com/imunhatep/gitlab-mcp-go/internal/config"
	"github.com/imunhatep/gitlab-mcp-go/internal/gitlabx"
	"github.com/imunhatep/gitlab-mcp-go/internal/mcpserver/tools"
	"github.com/imunhatep/gitlab-mcp-go/internal/version"
)

// New builds the MCP server and registers every tool group. Write tools are
// registered only when cfg.ReadOnly is false.
func New(cfg *config.Config, svc *gitlabx.Service) *server.MCPServer {
	s := server.NewMCPServer(
		"gitlab-mcp",
		version.Version,
		server.WithToolCapabilities(true),
		server.WithRecovery(),
		server.WithHooks((&mcpLogger{}).hooks()),
	)
	tools.RegisterProjects(s, svc, cfg)
	tools.RegisterUsers(s, svc, cfg)
	tools.RegisterSearch(s, svc, cfg)
	tools.RegisterPipelines(s, svc, cfg)
	tools.RegisterArtifacts(s, svc, cfg)
	tools.RegisterMergeRequests(s, svc, cfg)
	tools.RegisterSettings(s, svc, cfg)
	return s
}

const (
	// heartbeatInterval is how often an idle listening stream carries a
	// ping, well inside client idle limits.
	heartbeatInterval = 30 * time.Second
	// sessionIdleTTL releases the state of sessions that saw no request and
	// no heartbeat for this long.
	sessionIdleTTL = 30 * time.Minute
)

// newMux builds the HTTP routes. A single MCPServer instance backs both
// transports:
//   - Streamable HTTP (the current MCP spec) at /mcp
//   - HTTP+SSE (the 2024-11-05 legacy transport) with the event stream at
//     /sse and client->server messages at /message
//
// SSE is mounted for clients that only speak the older transport. Both share
// the same tool registry, so the read-only gating and every tool behave
// identically regardless of which transport a client connects with.
func newMux(cfg *config.Config, svc *gitlabx.Service) *http.ServeMux {
	mcp := New(cfg, svc)

	// Claude Code drops a GET /mcp listening stream that has carried nothing
	// for ~6 minutes, and after three such drops in a row it discards the
	// session and re-initializes (logs showed one re-init per ~18 minutes per
	// client, around the clock). The heartbeat pings on that stream, which
	// resets the client's error count. Sessions whose client goes away
	// without a DELETE are otherwise never released; the idle TTL sweeps
	// them, and the heartbeat keeps live ones from counting as idle.
	httpOpts := []server.StreamableHTTPOption{
		server.WithHeartbeatInterval(heartbeatInterval),
		server.WithSessionIdleTTL(sessionIdleTTL),
	}
	sseOpts := []server.SSEOption{
		server.WithKeepAlive(true),
		server.WithKeepAliveInterval(heartbeatInterval),
	}

	mux := http.NewServeMux()
	// Each transport is wrapped so the HTTP layer (client IP, method, path,
	// headers/body, status/size/latency) is logged and tagged with which
	// protocol served the request.
	mux.Handle("/mcp", logHTTP("streamable-http", server.NewStreamableHTTPServer(mcp, httpOpts...)))

	// The SSE server routes both /sse and /message through its ServeHTTP,
	// which also applies DNS-rebinding protection (the standalone SSEHandler
	// and MessageHandler do not).
	sse := server.NewSSEServer(mcp, sseOpts...)
	mux.Handle("/sse", logHTTP("sse", sse))
	mux.Handle("/message", logHTTP("sse", sse))

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

// Run serves MCP over both transports — Streamable HTTP at /mcp and HTTP+SSE
// at /sse and /message — plus a /healthz liveness endpoint.
func Run(ctx context.Context, cfg *config.Config, svc *gitlabx.Service) error {
	mux := newMux(cfg, svc)

	httpSrv := &http.Server{Addr: cfg.Listen, Handler: mux}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Info().Str("listen", cfg.Listen).Bool("read_only", cfg.ReadOnly).
		Str("streamable_http", "/mcp").Str("sse", "/sse").Str("sse_message", "/message").
		Msg("[mcpserver] starting")
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
