// SPDX-License-Identifier: GPL-2.0-only

// Package bridge is the pure-Go MCP server for the oblikovati-mcp-bridge add-in: it
// exposes the host's JSON method contract as MCP tools (and, later, resources) over
// streamable HTTP/SSE. Its only dependency on the host is the HostCaller interface,
// so it has no cgo and is fully testable with a fake caller and the SDK's in-memory
// transport.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"oblikovati.org/api/client"
)

// version is the add-in/server version reported to MCP clients.
const version = "0.2.0"

// HostCaller is the bridge's sole dependency on the host: forward a JSON method
// request, get a JSON result (or an error carrying the host's message). It is the
// Apache-2.0 contract's [client.Caller] — the same abstraction the typed
// api/client uses — so the cgo layer implements it over the C ABI, tests use a
// fake, and any add-in built on this transport stays decoupled from the GPL host.
type HostCaller = client.Caller

// Server is the MCP server exposed over streamable HTTP. Start/Stop manage the HTTP
// listener; the *mcp.Server holds the registered tools/resources.
type Server struct {
	caller      HostCaller
	mcp         *mcp.Server
	events      *eventBuffer
	toolsets    toolsetFilter
	tools       int // how many tools registered, for the activation log line
	stateMu     sync.Mutex
	http        *http.Server
	addr        string // resolved listen address, valid after Listen/Start
	clientAppID int    // registered ClientApplications ID on live host, 0 if unset
	healthy     bool   // true while HTTP listener is active
}

// NewServer builds the MCP server and registers all tools permitted by the
// OBK_MCP_TOOLSETS environment variable (all tools when unset or "all").
// It errors on a nil caller.
//
//	srv, err := bridge.NewServer(caller)
func NewServer(caller HostCaller) (*Server, error) {
	return newServerWithToolsets(caller, toolsetsFromEnv())
}

// NewServerWithToolsets builds the MCP server with an explicit comma-separated
// toolset filter (e.g. "surfacing", "sketch,inspect", or "all").
func NewServerWithToolsets(caller HostCaller, toolsets string) (*Server, error) {
	return newServerWithToolsets(caller, parseToolsets(toolsets))
}

func newServerWithToolsets(caller HostCaller, filter toolsetFilter) (*Server, error) {
	if caller == nil {
		return nil, errors.New("bridge: HostCaller is nil, expected non-nil client.Caller")
	}
	impl := &mcp.Implementation{Name: "oblikovati-mcp-bridge", Title: "Oblikovati", Version: version}
	s := &Server{
		caller:   caller,
		mcp:      mcp.NewServer(impl, &mcp.ServerOptions{Instructions: instructions}),
		events:   &eventBuffer{},
		toolsets: filter,
	}
	s.registerTools()
	s.registerResources()
	s.registerEventsResource()
	return s, nil
}

// Listen binds the TCP listener at /mcp on listenAddr and starts serving HTTP on a
// background goroutine without issuing synchronous host RPCs (used directly by C-ABI
// activation before the host frame loop begins draining).
//
//	err := srv.Listen("127.0.0.1:7800")
func (s *Server) Listen(listenAddr string) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		s.markUnhealthy()
		return fmt.Errorf("bridge: listen %q (expected free host:port): %w", listenAddr, err)
	}
	httpSrv := newMCPHTTPServer(s.mcp)
	s.setActiveListener(ln.Addr().String(), httpSrv)
	go func() { _ = httpSrv.Serve(ln) }()
	return nil
}

// Start binds the MCP HTTP endpoint on listenAddr and announces Tier 1 headless
// telemetry to the host (ClientApplications identity + status bar, or non-blocking
// Message Center + status bar warning on bind conflict).
//
//	err := srv.Start("127.0.0.1:7800")
func (s *Server) Start(listenAddr string) error {
	if err := s.Listen(listenAddr); err != nil {
		s.ReportBindConflict(listenAddr, err)
		return err
	}
	s.AnnounceActive()
	return nil
}

// Addr is the resolved listen address (host:port), valid after Listen or Start.
//
//	endpoint := srv.Addr()
func (s *Server) Addr() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.addr
}

// ToolCount is how many tools this server registered. It goes in the activation log so the
// operator can see WHICH build answered — a client that lands on another instance's port gets a
// different, usually older, tool surface (#2035).
//
//	n := srv.ToolCount()
func (s *Server) ToolCount() int {
	return s.tools
}

// Stop gracefully shuts the HTTP server down and releases host telemetry (no-op if never started).
//
//	_ = srv.Stop()
func (s *Server) Stop() error {
	httpSrv := s.clearActiveListener()
	if httpSrv == nil {
		return nil
	}
	s.ReleaseHost()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return httpSrv.Shutdown(ctx)
}

func newMCPHTTPServer(mcpSrv *mcp.Server) *http.Server {
	// The SDK default of 4 MiB is too small for a tool call with an embedded image or a B-Rep
	// definition. The server listens on the loopback address, thus it needs no limit.
	options := &mcp.StreamableHTTPOptions{MaxRequestBodyBytes: -1}
	streamHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpSrv }, options)
	mux := http.NewServeMux()
	mux.Handle("/mcp", streamHandler)
	return &http.Server{Handler: mux}
}

func (s *Server) setActiveListener(resolvedAddr string, httpSrv *http.Server) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.addr = resolvedAddr
	s.http = httpSrv
	s.healthy = true
}

func (s *Server) clearActiveListener() *http.Server {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	httpSrv := s.http
	s.http = nil
	s.healthy = false
	return httpSrv
}

func (s *Server) markUnhealthy() {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.healthy = false
}
