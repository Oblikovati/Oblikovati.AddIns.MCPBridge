// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestLargeToolCallReachesTheHost: the MCP SDK refuses a request of more than 4 MiB by default since
// v1.8. A tool call can be larger, for example with an embedded image or a B-Rep definition.
func TestLargeToolCallReachesTheHost(t *testing.T) {
	host := &fakeHost{}
	s, err := NewServer(host)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := s.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer func() { _ = s.Stop() }()
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "large-call"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: "http://" + s.Addr() + "/mcp"}, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer func() { _ = cs.Close() }()

	large := strings.Repeat("a", mcp.DefaultMaxRequestBodyBytes+1)
	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_parameter", Arguments: map[string]any{"name": large}}); err != nil {
		t.Fatalf("a call of %d bytes: %v", len(large), err)
	}
	if len(host.lastReq) <= len(large) {
		t.Errorf("the host received %d bytes, want more than %d", len(host.lastReq), len(large))
	}
}
